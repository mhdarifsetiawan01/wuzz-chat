package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var followContactPhases = []string{"users", "relations", "dm"}

// FollowContactBatch is an aggregate checkpoint, safe to log without user data.
type FollowContactBatch struct {
	Phase     string
	Processed int64
	Total     int64
	Completed bool
	Stats     map[string]int64
}

// BeginFollowContactBackfill freezes the scope, not source values. Operators must
// pause legacy contact/profile/message/erase writers until backfill and final
// reconciliation finish. This never activates the new policy. Repeated begin
// calls preserve checkpoints, even when all phases have completed.
func (s *SQLMessageStore) BeginFollowContactBackfill(ctx context.Context, tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return errors.New("tenant is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// First-install locking is separate from phase locking, and scoped by tenant.
	if s.driverName == "postgres" {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(92624102, hashtext($1))`, tenantID); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE data_migrations SET total=total WHERE 1=0`); err != nil {
			return err
		}
	}
	var tenantExists int
	if err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM tenants WHERE id=?`), tenantID).Scan(&tenantExists); err != nil {
		return err
	}
	if tenantExists != 1 {
		return errors.New("tenant not found")
	}
	for _, phase := range followContactPhases {
		result, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `INSERT INTO data_migrations(version,tenant_id,phase,total)
			VALUES(?,?,?,0) ON CONFLICT(version,tenant_id,phase) DO NOTHING`), FollowContactMigrationVersion, tenantID, phase)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		source := map[string]string{
			"users":     "SELECT id FROM users WHERE tenant_id=?",
			"relations": "SELECT id FROM user_connections WHERE tenant_id=?",
			"dm":        "SELECT id FROM conversations WHERE tenant_id=? AND type='direct'",
		}[phase]
		if _, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `INSERT INTO follow_contact_work(version,tenant_id,phase,object_id)
			SELECT ?,?,?,id FROM (`+source+`) AS source`), FollowContactMigrationVersion, tenantID, phase, tenantID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE data_migrations SET total=(SELECT COUNT(*) FROM follow_contact_work
			WHERE version=? AND tenant_id=? AND phase=?) WHERE version=? AND tenant_id=? AND phase=?`),
			FollowContactMigrationVersion, tenantID, phase, FollowContactMigrationVersion, tenantID, phase); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BackfillFollowContactBatch commits data, aggregate counts and cursor together.
// A failed batch is fully rolled back. Completed phases are permanent no-ops.
func (s *SQLMessageStore) BackfillFollowContactBatch(ctx context.Context, tenantID, phase string, limit int) (FollowContactBatch, error) {
	out := FollowContactBatch{Phase: phase}
	if !isFollowContactPhase(phase) || tenantID == "" || limit < 1 || limit > 1000 {
		return out, errors.New("invalid tenant, phase or batch size (1..1000)")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	q := func(query string) string { return rebindQuery(s.driverName, query) }
	// Lock all phases for this tenant. SQLite obtains its writer lock first;
	// PostgreSQL locks the tenant's ledger rows, serializing competing workers.
	res, err := tx.ExecContext(ctx, q(`UPDATE data_migrations SET total=total WHERE version=? AND tenant_id=?`), FollowContactMigrationVersion, tenantID)
	if err != nil {
		return out, err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 3 {
		return out, errors.New("backfill not initialized; call BeginFollowContactBackfill")
	}
	var cursor, rawStats string
	var completed sql.NullTime
	if err := tx.QueryRowContext(ctx, q(`SELECT cursor_id,total,processed,stats,completed_at FROM data_migrations WHERE version=? AND tenant_id=? AND phase=?`),
		FollowContactMigrationVersion, tenantID, phase).Scan(&cursor, &out.Total, &out.Processed, &rawStats, &completed); err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(rawStats), &out.Stats); err != nil {
		return out, fmt.Errorf("invalid checkpoint stats: %w", err)
	}
	if out.Stats == nil {
		return out, errors.New("invalid null checkpoint stats")
	}
	if completed.Valid {
		out.Completed = true
		return out, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, q(`SELECT object_id FROM follow_contact_work WHERE version=? AND tenant_id=? AND phase=? AND object_id>? ORDER BY object_id LIMIT ?`),
		FollowContactMigrationVersion, tenantID, phase, cursor, limit)
	if err != nil {
		return out, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		switch phase {
		case "users":
			err = s.backfillContactUser(ctx, tx, tenantID, id, out.Stats)
		case "relations":
			err = s.backfillContactRelation(ctx, tx, tenantID, id, out.Stats)
		case "dm":
			err = s.backfillContactDM(ctx, tx, tenantID, id, out.Stats)
		}
		if err != nil {
			return out, err
		}
		out.Processed++
		cursor = id
	}
	var remaining int64
	if err := tx.QueryRowContext(ctx, q(`SELECT COUNT(*) FROM follow_contact_work WHERE version=? AND tenant_id=? AND phase=? AND object_id>?`),
		FollowContactMigrationVersion, tenantID, phase, cursor).Scan(&remaining); err != nil {
		return out, err
	}
	if out.Processed+remaining != out.Total {
		return out, errors.New("checkpoint reconciliation mismatch; activation must remain disabled")
	}
	out.Completed = remaining == 0
	var done any
	if out.Completed {
		done = time.Now().UTC()
	}
	stats, err := json.Marshal(out.Stats)
	if err != nil {
		return out, err
	}
	if _, err := tx.ExecContext(ctx, q(`UPDATE data_migrations SET cursor_id=?,processed=?,stats=?,completed_at=? WHERE version=? AND tenant_id=? AND phase=?`),
		cursor, out.Processed, string(stats), done, FollowContactMigrationVersion, tenantID, phase); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func isFollowContactPhase(phase string) bool {
	for _, p := range followContactPhases {
		if p == phase {
			return true
		}
	}
	return false
}

// mapLegacyContactPrivacy intentionally matches equality-based legacy clients.
// Invalid JSON/container shapes are quarantined with friends/friends.
func mapLegacyContactPrivacy(private bool, metadata string) (ContactPrivacy, string) {
	if private {
		return ContactPrivacy{"friends", "friends"}, "private"
	}
	if strings.TrimSpace(metadata) == "" {
		return ContactPrivacy{"everyone", "everyone"}, "public_missing"
	}
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(metadata), &root) != nil || root == nil {
		return ContactPrivacy{"friends", "friends"}, "quarantined"
	}
	var privacy map[string]json.RawMessage
	if raw, ok := root["privacy"]; ok && string(raw) != "null" {
		if json.Unmarshal(raw, &privacy) != nil || privacy == nil {
			return ContactPrivacy{"friends", "friends"}, "quarantined"
		}
	}
	category := "public_valid"
	read := func(key string) string {
		raw, ok := privacy[key]
		if !ok || string(raw) == "null" {
			return "everyone"
		}
		var v string
		if json.Unmarshal(raw, &v) != nil {
			category = "public_invalid_enum"
			return "everyone"
		}
		if v == "friends" {
			return "friends"
		}
		if v != "everyone" && v != "" {
			category = "public_invalid_enum"
		}
		return "everyone"
	}
	dm, call := read("allow_direct_messages"), read("allow_calls")
	return ContactPrivacy{dm, call}, category
}

func (s *SQLMessageStore) backfillContactUser(ctx context.Context, tx *sql.Tx, tenant, id string, stats map[string]int64) error {
	var private bool
	var metadata string
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COALESCE(is_private_account,FALSE),COALESCE(CAST(metadata AS TEXT),'') FROM users WHERE tenant_id=? AND id=?`), tenant, id).Scan(&private, &metadata)
	if errors.Is(err, sql.ErrNoRows) {
		stats["missing"]++
		return nil
	}
	if err != nil {
		return err
	}
	p, category := mapLegacyContactPrivacy(private, metadata)
	res, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE users SET dm_privacy=COALESCE(dm_privacy,?),call_privacy=COALESCE(call_privacy,?) WHERE tenant_id=? AND id=? AND (dm_privacy IS NULL OR call_privacy IS NULL)`), p.DM, p.Call, tenant, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if n == 0 {
		stats["already_set"]++
	} else {
		stats[category]++
	}
	return err
}

func (s *SQLMessageStore) validContactUser(ctx context.Context, tx *sql.Tx, tenant, id string) (bool, error) {
	var username, password string
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT username,password_hash FROM users WHERE tenant_id=? AND id=?`), tenant, id).Scan(&username, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	tombstone := "deleted_" + strings.ReplaceAll(id, "-", "")
	if len(tombstone) > 60 {
		tombstone = tombstone[:60]
	}
	return !(username == tombstone && password == ""), nil
}

func (s *SQLMessageStore) contactBlocked(ctx context.Context, tx *sql.Tx, tenant, a, b string) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM user_connections WHERE tenant_id=? AND status='blocked' AND ((requester_id=? AND receiver_id=?) OR (requester_id=? AND receiver_id=?))`), tenant, a, b, b, a).Scan(&n)
	return n > 0, err
}

func (s *SQLMessageStore) backfillContactRelation(ctx context.Context, tx *sql.Tx, tenant, id string, stats map[string]int64) error {
	var a, b, status string
	var created, updated time.Time
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT requester_id,receiver_id,status,created_at,updated_at FROM user_connections WHERE tenant_id=? AND id=?`), tenant, id).Scan(&a, &b, &status, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		stats["missing"]++
		return nil
	}
	if err != nil {
		return err
	}
	valid := a != b
	for _, uid := range []string{a, b} {
		ok, err := s.validContactUser(ctx, tx, tenant, uid)
		if err != nil {
			return err
		}
		valid = valid && ok
	}
	if !valid {
		stats["invalid_pair"]++
		return nil
	}
	blocked, err := s.contactBlocked(ctx, tx, tenant, a, b)
	if err != nil {
		return err
	}
	if blocked {
		stats["blocked"]++
		return nil
	}
	switch status {
	case "accepted":
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			res, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES(?,?,?,?,'accepted',?,?) ON CONFLICT(tenant_id,follower_id,followee_id) DO NOTHING`), uuid.NewString(), tenant, pair[0], pair[1], created, updated)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			stats["inserted_directions"] += n
		}
		stats["accepted_pairs"]++
	case "pending", "declined":
		_, err = tx.ExecContext(ctx, rebindQuery(s.driverName, `INSERT INTO follow_legacy_archive(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`), id, tenant, a, b, status, created, updated)
		stats["archived_"+status]++
	default:
		stats["invalid_status"]++
	}
	return err
}

func (s *SQLMessageStore) backfillContactDM(ctx context.Context, tx *sql.Tx, tenant, id string, stats map[string]int64) error {
	q := func(query string) string { return rebindQuery(s.driverName, query) }
	var exists int
	if err := tx.QueryRowContext(ctx, q(`SELECT COUNT(*) FROM conversations WHERE tenant_id=? AND id=? AND type='direct'`), tenant, id).Scan(&exists); err != nil {
		return err
	}
	if exists != 1 {
		stats["missing"]++
		return nil
	}
	rows, err := tx.QueryContext(ctx, q(`SELECT user_id FROM conversation_members WHERE conversation_id=? ORDER BY user_id LIMIT 3`), id)
	if err != nil {
		return err
	}
	var members []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		members = append(members, uid)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(members) != 2 {
		stats["invalid_members"]++
		return nil
	}
	for _, uid := range members {
		valid, err := s.validContactUser(ctx, tx, tenant, uid)
		if err != nil {
			return err
		}
		if !valid {
			stats["invalid_tenant_or_user"]++
			return nil
		}
	}
	blocked, err := s.contactBlocked(ctx, tx, tenant, members[0], members[1])
	if err != nil {
		return err
	}
	for _, uid := range members {
		permission := ReplyUnopened
		if blocked {
			permission = ReplyRevoked
		} else {
			var evidence bool
			// Uses sender identity only, including tombstones and hidden history.
			if err := tx.QueryRowContext(ctx, q(`SELECT EXISTS(SELECT 1 FROM messages WHERE room_id=? AND from_id=?)`), id, uid).Scan(&evidence); err != nil {
				return err
			}
			if evidence {
				permission = ReplyAllowed
			}
		}
		// Keep prior decisions; a historical block must revoke both directions
		// even when a permission was already granted before this phase ran.
		res, err := tx.ExecContext(ctx, q(`UPDATE conversation_members SET reply_permission=? WHERE conversation_id=? AND user_id=? AND (reply_permission='unopened' OR ?)`), permission, id, uid, blocked)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			stats["preserved_decisions"]++
		}
		stats[string(permission)]++
	}
	// Foreign/system senders are counted without selecting message contents.
	var foreign int64
	if err := tx.QueryRowContext(ctx, q(`SELECT COUNT(*) FROM messages WHERE room_id=? AND from_id<>? AND from_id<>?`), id, members[0], members[1]).Scan(&foreign); err != nil {
		return err
	}
	stats["non_member_messages"] += foreign
	return nil
}
