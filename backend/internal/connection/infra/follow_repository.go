package infra

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/connection"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/google/uuid"
)

var _ connection.FollowRepository = (*SQLConnectionRepository)(nil)

func (r *SQLConnectionRepository) q(query string) string {
	if !r.isPostgres() {
		return query
	}
	i := 0
	return replacePlaceholders(query, &i)
}
func replacePlaceholders(query string, i *int) string {
	var b strings.Builder
	for _, c := range query {
		if c == '?' {
			*i++
			b.WriteString("$" + strconv.Itoa(*i))
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

type contactUser struct {
	private  bool
	dm, call sql.NullString
}

func (r *SQLConnectionRepository) contactUser(ctx context.Context, tx *sql.Tx, t, id string) (*contactUser, error) {
	u := &contactUser{}
	var username, password string
	err := tx.QueryRowContext(ctx, r.q(`SELECT COALESCE(is_private_account,FALSE),dm_privacy,call_privacy,username,password_hash FROM users WHERE tenant_id=? AND id=?`), t, id).Scan(&u.private, &u.dm, &u.call, &username, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, connection.ErrConnectionNotFound
	}
	if err != nil {
		return nil, err
	}
	tombstone := "deleted_" + strings.ReplaceAll(id, "-", "")
	if len(tombstone) > 60 {
		tombstone = tombstone[:60]
	}
	if username == tombstone && password == "" {
		return nil, connection.ErrConnectionNotFound
	}
	return u, nil
}

func (r *SQLConnectionRepository) contactTx(ctx context.Context, t, a, b string, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = store.LockContactUsers(ctx, tx, r.driverName, t, a, b); err != nil {
		return err
	}
	for _, id := range []string{a, b} {
		if _, err = r.contactUser(ctx, tx, t, id); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *SQLConnectionRepository) blockOwner(ctx context.Context, tx *sql.Tx, t, a, b string) (string, error) {
	var owner string
	err := tx.QueryRowContext(ctx, r.q(`SELECT requester_id FROM user_connections WHERE tenant_id=? AND status='blocked' AND ((requester_id=? AND receiver_id=?) OR (requester_id=? AND receiver_id=?))`), t, a, b, b, a).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}
func (r *SQLConnectionRepository) relationship(ctx context.Context, tx *sql.Tx, t, a, b string) (*connection.Relationship, error) {
	u, err := r.contactUser(ctx, tx, t, b)
	if err != nil {
		return nil, err
	}
	result := &connection.Relationship{TargetID: b, Outgoing: "none", Incoming: "none", IsPrivate: u.private}
	owner, err := r.blockOwner(ctx, tx, t, a, b)
	if err != nil {
		return nil, err
	}
	if owner != "" {
		result.BlockedByMe = owner == a
		return result, nil
	}
	if !u.dm.Valid || !u.call.Valid {
		return nil, connection.ErrContactUnavailable
	}
	if a == b {
		result.CanStartDM = true
		result.CanSendDM = true
		return result, nil
	}
	rows, err := tx.QueryContext(ctx, r.q(`SELECT id,follower_id,status FROM user_follows WHERE tenant_id=? AND ((follower_id=? AND followee_id=?) OR (follower_id=? AND followee_id=?))`), t, a, b, b, a)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, from, status string
		if err = rows.Scan(&id, &from, &status); err != nil {
			rows.Close()
			return nil, err
		}
		if status != "accepted" && status != "pending" {
			continue
		}
		if from == a {
			result.Outgoing = status
			if status == "pending" {
				result.OutgoingRequestID = id
			}
		} else {
			result.Incoming = status
			if status == "pending" {
				result.IncomingRequestID = id
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	result.IsMutual = result.Outgoing == "accepted" && result.Incoming == "accepted"
	result.CanStartDM = connection.AllowsContact(u.dm.String, result.Outgoing == "accepted", result.IsMutual)
	result.CanCall = connection.AllowsContact(u.call.String, result.Outgoing == "accepted", result.IsMutual)
	result.CanSendDM = result.CanStartDM
	// Only a valid two-member direct room can grant the existing reply exception.
	var n int
	err = tx.QueryRowContext(ctx, r.q(`SELECT COUNT(*) FROM conversation_members cm
		JOIN conversations c ON c.id=cm.conversation_id
		WHERE c.tenant_id=? AND c.type='direct' AND cm.user_id=? AND cm.reply_permission='allowed'
		AND EXISTS (SELECT 1 FROM conversation_members me WHERE me.conversation_id=c.id AND me.user_id=?)
		AND (SELECT COUNT(*) FROM conversation_members all_members WHERE all_members.conversation_id=c.id)=2`), t, b, a).Scan(&n)
	if err != nil {
		return nil, err
	}
	result.CanSendDM = result.CanSendDM || n > 0
	return result, nil
}
func (r *SQLConnectionRepository) Relationship(ctx context.Context, t, a, b string) (out *connection.Relationship, err error) {
	err = r.contactTx(ctx, t, a, b, func(tx *sql.Tx) error { var e error; out, e = r.relationship(ctx, tx, t, a, b); return e })
	return
}

func (r *SQLConnectionRepository) MutateFollow(ctx context.Context, t, a, b, op string, cfg config.ConfigConnection) (out *connection.Relationship, changed bool, err error) {
	err = r.contactTx(ctx, t, a, b, func(tx *sql.Tx) error {
		now := time.Now().UTC()
		exec := func(q string, args ...any) error { _, e := tx.ExecContext(ctx, r.q(q), args...); return e }
		owner, e := r.blockOwner(ctx, tx, t, a, b)
		if e != nil {
			return e
		}
		switch op {
		case "block":
			// Never let the blocked party take ownership of the existing block.
			if owner != "" && owner != a {
				return connection.ErrContactRestricted
			}
			if owner == "" {
				if e = exec(`DELETE FROM user_connections WHERE tenant_id=? AND ((requester_id=? AND receiver_id=?) OR (requester_id=? AND receiver_id=?))`, t, a, b, b, a); e != nil {
					return e
				}
				if e = exec(`INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,source_type,created_at,updated_at) VALUES(?,?,?,?,'blocked','in_app_request',?,?)`, uuid.NewString(), t, a, b, now, now); e != nil {
					return e
				}
				changed = true
			}
			res, e := tx.ExecContext(ctx, r.q(`DELETE FROM user_follows WHERE tenant_id=? AND ((follower_id=? AND followee_id=?) OR (follower_id=? AND followee_id=?))`), t, a, b, b, a)
			if e != nil {
				return e
			}
			n, _ := res.RowsAffected()
			changed = changed || n > 0
			// P3 uses this same transaction/lock protocol when inserting or revoking.
			if e = exec(`UPDATE conversation_members SET reply_permission='revoked' WHERE user_id IN (?,?) AND conversation_id IN (
				SELECT c.id FROM conversations c WHERE c.tenant_id=? AND c.type='direct'
				AND (SELECT COUNT(*) FROM conversation_members m WHERE m.conversation_id=c.id)=2
				AND EXISTS(SELECT 1 FROM conversation_members m WHERE m.conversation_id=c.id AND m.user_id=?)
				AND EXISTS(SELECT 1 FROM conversation_members m WHERE m.conversation_id=c.id AND m.user_id=?))`, a, b, t, a, b); e != nil {
				return e
			}
		case "unblock":
			if owner != a {
				return connection.ErrConnectionNotFound
			}
			if e = exec(`DELETE FROM user_connections WHERE tenant_id=? AND requester_id=? AND receiver_id=? AND status='blocked'`, t, a, b); e != nil {
				return e
			}
			changed = true
		case "unfollow":
			res, e := tx.ExecContext(ctx, r.q(`DELETE FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=? AND status IN ('pending','accepted')`), t, a, b)
			if e != nil {
				return e
			}
			n, _ := res.RowsAffected()
			changed = n > 0
		case "follow":
			if owner != "" {
				return connection.ErrContactRestricted
			}
			var id, status string
			var updated time.Time
			e = tx.QueryRowContext(ctx, r.q(`SELECT id,status,updated_at FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=?`), t, a, b).Scan(&id, &status, &updated)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return e
			}
			if status == "accepted" || status == "pending" {
				break
			}
			if status == "declined" && now.Sub(updated) < time.Duration(cfg.DeclineCooldownHours)*time.Hour {
				remaining := time.Duration(cfg.DeclineCooldownHours)*time.Hour - now.Sub(updated)
				return &connection.FollowRetryError{Err: connection.ErrCooldownActive, Seconds: int(remaining/time.Second) + 1}
			}
			var daily, minute int
			if e = exec(`DELETE FROM follow_attempts WHERE tenant_id=? AND actor_id=? AND created_at<?`, t, a, now.Add(-24*time.Hour)); e != nil {
				return e
			}
			if e = tx.QueryRowContext(ctx, r.q(`SELECT COUNT(*),COALESCE(SUM(CASE WHEN created_at>=? THEN 1 ELSE 0 END),0) FROM follow_attempts WHERE tenant_id=? AND actor_id=? AND created_at>=?`), now.Add(-time.Minute), t, a, now.Add(-24*time.Hour)).Scan(&daily, &minute); e != nil {
				return e
			}
			if cfg.RateLimitPerMinute > 0 && minute >= cfg.RateLimitPerMinute {
				return connection.ErrRateLimitExceeded
			}
			if cfg.DailyLimit > 0 && daily >= cfg.DailyLimit {
				return &connection.FollowRetryError{Err: connection.ErrDailyLimitExceeded, Seconds: 86400}
			}
			u, e := r.contactUser(ctx, tx, t, b)
			if e != nil {
				return e
			}
			status = "accepted"
			if u.private {
				var pending int
				if e = tx.QueryRowContext(ctx, r.q(`SELECT COUNT(*) FROM user_follows WHERE tenant_id=? AND followee_id=? AND status='pending'`), t, b).Scan(&pending); e != nil {
					return e
				}
				if cfg.MaxPendingRequests > 0 && pending >= cfg.MaxPendingRequests {
					return connection.ErrMaxPendingExceeded
				}
				status = "pending"
			}
			if e = exec(`DELETE FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=?`, t, a, b); e != nil {
				return e
			}
			id = uuid.NewString()
			if e = exec(`INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, id, t, a, b, status, now, now); e != nil {
				return e
			}
			if e = exec(`INSERT INTO follow_attempts(id,tenant_id,actor_id,created_at) VALUES(?,?,?,?)`, id, t, a, now); e != nil {
				return e
			}
			changed = true
		}
		if op == "block" || op == "unblock" || op == "unfollow" {
			out = &connection.Relationship{TargetID: b}
			return nil
		}
		out, e = r.relationship(ctx, tx, t, a, b)
		return e
	})
	if err != nil {
		changed = false
	}
	return
}

func (r *SQLConnectionRepository) RemoveFollower(ctx context.Context, tenant, owner, follower, followID string) error {
	return r.contactTx(ctx, tenant, owner, follower, func(tx *sql.Tx) error {
		// Match the exact generation shown to the owner, even after unfollow/refollow.
		res, err := tx.ExecContext(ctx, r.q(`DELETE FROM user_follows WHERE tenant_id=? AND followee_id=? AND follower_id=? AND id=? AND status='accepted'`), tenant, owner, follower, followID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return connection.ErrConnectionNotFound
		}
		return nil
	})
}

func (r *SQLConnectionRepository) ReviewFollow(ctx context.Context, t, actor, id, decision string) (out *connection.Relationship, changed bool, err error) {
	// Discovery is not authorization: recheck ID, recipient and status after locks.
	var from, to, tenant string
	err = r.db.QueryRowContext(ctx, r.q(`SELECT tenant_id,follower_id,followee_id FROM user_follows WHERE id=?`), id).Scan(&tenant, &from, &to)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, connection.ErrFollowStale
	}
	if err != nil {
		return
	}
	if tenant != t {
		return nil, false, connection.ErrConnectionNotFound
	}
	if to != actor {
		return nil, false, connection.ErrForbidden
	}
	err = r.contactTx(ctx, t, actor, from, func(tx *sql.Tx) error {
		owner, e := r.blockOwner(ctx, tx, t, actor, from)
		if e != nil {
			return e
		}
		if owner != "" {
			return connection.ErrContactRestricted
		}
		status := "accepted"
		if decision == "decline" {
			status = "declined"
		}
		res, e := tx.ExecContext(ctx, r.q(`UPDATE user_follows SET status=?,updated_at=? WHERE tenant_id=? AND id=? AND followee_id=? AND follower_id=? AND status='pending'`), status, time.Now().UTC(), t, id, actor, from)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return connection.ErrFollowStale
		}
		out, e = r.relationship(ctx, tx, t, actor, from)
		return e
	})
	return out, err == nil, err
}

func (r *SQLConnectionRepository) ContactPrivacy(ctx context.Context, t, actor string, patch *connection.PrivacyPatch) (out *connection.ContactPrivacy, err error) {
	err = r.contactTx(ctx, t, actor, actor, func(tx *sql.Tx) error {
		var audienceChanged bool
		if patch != nil {
			if !patch.Valid() {
				return connection.ErrInvalidFollow
			}
			for _, f := range []struct {
				col     string
				value   any
				present bool
			}{
				{"is_private_account", patch.IsPrivate, patch.IsPrivate != nil}, {"dm_privacy", patch.DM, patch.DM != nil}, {"call_privacy", patch.Call, patch.Call != nil},
			} {
				if f.present {
					q := `UPDATE users SET ` + f.col + `=? WHERE tenant_id=? AND id=?`
					args := []any{f.value, t, actor}
					if f.col == "is_private_account" {
						q += " AND (is_private_account IS NULL OR is_private_account<>?)"
						args = append(args, f.value)
					}
					res, e := tx.ExecContext(ctx, r.q(q), args...)
					if e != nil {
						return e
					}
					changed, e := res.RowsAffected()
					if e != nil {
						return e
					}
					if f.col == "is_private_account" {
						audienceChanged = changed == 1
					}
				}
			}
		}
		u, e := r.contactUser(ctx, tx, t, actor)
		if e != nil {
			return e
		}
		if !u.dm.Valid || !u.call.Valid {
			return connection.ErrContactUnavailable
		}
		out = &connection.ContactPrivacy{AudienceChanged: audienceChanged, IsPrivate: u.private, DM: u.dm.String, Call: u.call.String}
		return nil
	})
	return
}

const visibleFollowUsers = ` AND EXISTS(SELECT 1 FROM users live WHERE live.tenant_id=f.tenant_id AND live.id=f.follower_id
	AND NOT(live.username=SUBSTR('deleted_' || REPLACE(live.id,'-',''),1,60) AND live.password_hash=''))
	AND EXISTS(SELECT 1 FROM users live WHERE live.tenant_id=f.tenant_id AND live.id=f.followee_id
	AND NOT(live.username=SUBSTR('deleted_' || REPLACE(live.id,'-',''),1,60) AND live.password_hash=''))
	AND NOT EXISTS(SELECT 1 FROM user_connections b WHERE b.tenant_id=f.tenant_id AND b.status='blocked'
	AND ((b.requester_id=f.follower_id AND b.receiver_id=f.followee_id) OR (b.receiver_id=f.follower_id AND b.requester_id=f.followee_id)))`

func (r *SQLConnectionRepository) ListFollows(ctx context.Context, t, actor, kind string, c connection.FollowCursor, limit int) ([]connection.FollowItem, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = r.contactUser(ctx, tx, t, actor); err != nil {
		return nil, err
	}
	owner, peer, status := "f.followee_id", "f.follower_id", "accepted"
	if kind == "following" || kind == "outgoing" {
		owner, peer = "f.follower_id", "f.followee_id"
	}
	if kind == "incoming" || kind == "outgoing" {
		status = "pending"
	}
	q := `SELECT f.id,f.status,f.created_at,u.id,u.username,u.display_name,COALESCE(u.avatar_url,''),COALESCE(u.is_verified,FALSE)
	FROM user_follows f JOIN users u ON u.id=` + peer + ` AND u.tenant_id=f.tenant_id
	WHERE f.tenant_id=? AND ` + owner + `=? AND f.status=?` + visibleFollowUsers
	args := []any{t, actor, status}
	if c.ID != "" {
		q += ` AND (f.created_at<? OR (f.created_at=? AND f.id<?))`
		args = append(args, c.Time, c.Time, c.ID)
	}
	q += ` ORDER BY f.created_at DESC,f.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, r.q(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []connection.FollowItem{}
	for rows.Next() {
		var it connection.FollowItem
		if err = rows.Scan(&it.ID, &it.Status, &it.CreatedAt, &it.User.ID, &it.User.Username, &it.User.DisplayName, &it.User.AvatarURL, &it.User.IsVerified); err != nil {
			return nil, err
		}
		if status == "pending" {
			it.RequestID = it.ID
		} else if kind == "followers" {
			it.FollowID = it.ID
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
func (r *SQLConnectionRepository) FollowCounts(ctx context.Context, t, actor, target string) (*connection.FollowCounts, error) {
	var out connection.FollowCounts
	err := r.db.QueryRowContext(ctx, r.q(`WITH profile AS (
		SELECT tenant_id,id,COALESCE(is_private_account,FALSE) AS private,CAST(? AS VARCHAR(64)) AS viewer
		FROM users WHERE tenant_id=? AND id=?
		AND NOT(username=SUBSTR('deleted_' || REPLACE(id,'-',''),1,60) AND password_hash='')
	), audience AS (
		SELECT p.*, EXISTS(SELECT 1 FROM user_connections b WHERE b.tenant_id=p.tenant_id AND b.status='blocked'
			AND ((b.requester_id=p.viewer AND b.receiver_id=p.id) OR (b.receiver_id=p.viewer AND b.requester_id=p.id))) AS blocked
		FROM profile p
	)
	SELECT p.private,p.blocked,
		NOT p.blocked AND (NOT p.private OR p.id=p.viewer OR EXISTS(
			SELECT 1 FROM user_follows f WHERE f.tenant_id=p.tenant_id AND f.follower_id=p.viewer
			AND f.followee_id=p.id AND f.status='accepted')),
		CASE WHEN p.blocked THEN 0 ELSE (SELECT COUNT(*) FROM user_follows f
			WHERE f.tenant_id=p.tenant_id AND f.followee_id=p.id AND f.status='accepted'`+visibleFollowUsers+`) END,
		CASE WHEN p.blocked THEN 0 ELSE (SELECT COUNT(*) FROM user_follows f
			WHERE f.tenant_id=p.tenant_id AND f.follower_id=p.id AND f.status='accepted'`+visibleFollowUsers+`) END
	FROM audience p`), actor, t, target).Scan(&out.Private, &out.Blocked, &out.CanViewProfile, &out.Followers, &out.FollowingTotal)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, connection.ErrConnectionNotFound
	}
	if err != nil {
		return nil, err
	}
	if actor == target {
		out.Following = &out.FollowingTotal
	}
	return &out, nil
}
