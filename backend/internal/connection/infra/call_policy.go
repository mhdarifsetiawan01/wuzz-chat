package infra

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/connection"
)

var _ connection.CallRepository = (*SQLConnectionRepository)(nil)

func (r *SQLConnectionRepository) allowCall(ctx context.Context, tx *sql.Tx, tenant, caller, peer string) error {
	if caller == peer {
		return connection.ErrContactRestricted
	}
	u, err := r.contactUser(ctx, tx, tenant, peer)
	if err != nil {
		return err
	}
	owner, err := r.blockOwner(ctx, tx, tenant, caller, peer)
	if err != nil {
		return err
	}
	if owner != "" {
		return connection.ErrContactRestricted
	}
	if !u.call.Valid || (u.call.String != "everyone" && u.call.String != "friends" && u.call.String != "followers" && u.call.String != "nobody") {
		return connection.ErrContactUnavailable
	}
	var outgoing, incoming int
	err = tx.QueryRowContext(ctx, r.q(`SELECT
	 (SELECT COUNT(*) FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=? AND status='accepted'),
	 (SELECT COUNT(*) FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=? AND status='accepted')`), tenant, caller, peer, tenant, peer, caller).Scan(&outgoing, &incoming)
	if err != nil {
		return err
	}
	if !connection.AllowsContact(u.call.String, outgoing > 0, outgoing > 0 && incoming > 0) {
		return connection.ErrContactRestricted
	}
	return nil
}

type callQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Read IDs for lock discovery only; authority is read again after account locks.
func (r *SQLConnectionRepository) callPeer(ctx context.Context, db callQuery, tenant, caller, room string, lock bool) (string, error) {
	q := `SELECT type FROM conversations WHERE tenant_id=? AND id=?`
	if lock && r.isPostgres() {
		q += ` FOR UPDATE`
	}
	var kind string
	err := db.QueryRowContext(ctx, r.q(q), tenant, room).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) || err == nil && kind != "direct" {
		return "", connection.ErrConnectionNotFound
	}
	if err != nil {
		return "", err
	}
	rows, err := db.QueryContext(ctx, r.q(`SELECT user_id FROM conversation_members WHERE conversation_id=? ORDER BY user_id`), room)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	if len(ids) != 2 || ids[0] != caller && ids[1] != caller {
		return "", connection.ErrConnectionNotFound
	}
	if ids[0] == caller {
		return ids[1], nil
	}
	return ids[0], nil
}

func (r *SQLConnectionRepository) AuthorizeCall(ctx context.Context, tenant, caller, room string) error {
	peer, err := r.callPeer(ctx, r.db, tenant, caller, room, false)
	if err != nil {
		return err
	}
	return r.contactTx(ctx, tenant, caller, peer, func(tx *sql.Tx) error {
		current, err := r.callPeer(ctx, tx, tenant, caller, room, true)
		if err != nil {
			return err
		}
		if current != peer {
			return connection.ErrConnectionNotFound
		}
		return r.allowCall(ctx, tx, tenant, caller, peer)
	})
}

func (r *SQLConnectionRepository) PrepareCall(ctx context.Context, tenant, caller, peer string) (room string, err error) {
	err = r.contactTx(ctx, tenant, caller, peer, func(tx *sql.Tx) error {
		if err := r.allowCall(ctx, tx, tenant, caller, peer); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, r.q(`SELECT c.id FROM conversations c
		 WHERE c.tenant_id=? AND c.type='direct'
		 AND EXISTS(SELECT 1 FROM conversation_members m WHERE m.conversation_id=c.id AND m.user_id=?)
		 AND EXISTS(SELECT 1 FROM conversation_members m WHERE m.conversation_id=c.id AND m.user_id=?)
		 AND (SELECT COUNT(*) FROM conversation_members m WHERE m.conversation_id=c.id)=2 ORDER BY c.id LIMIT 1`), tenant, caller, peer).Scan(&room)
		if err == nil {
			if !strings.HasPrefix(room, "dm_") {
				return connection.ErrConnectionNotFound
			}
			return nil // Existing reply permissions and history remain untouched.
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		a, b := caller, peer
		if a > b {
			a, b = b, a
		}
		// Same deterministic room as SQLUserStore, including long-ID fallback.
		room = fmt.Sprintf("dm_%s_%s_%s", tenant, a, b)
		if len(room) > 128 {
			room = fmt.Sprintf("dm_%x", sha256.Sum256([]byte(tenant+":"+a+":"+b)))
		}
		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx, r.q(`INSERT INTO conversations(id,tenant_id,type,title,is_e2ee,created_at,updated_at) VALUES(?,?,'direct','',TRUE,?,?) ON CONFLICT(id) DO NOTHING`), room, tenant, now, now)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			// Never add members to an ID collision or malformed existing room.
			found, err := r.callPeer(ctx, tx, tenant, caller, room, true)
			if err != nil {
				return err
			}
			if found != peer {
				return connection.ErrConnectionNotFound
			}
			return nil
		}
		_, err = tx.ExecContext(ctx, r.q(`INSERT INTO conversation_members(conversation_id,user_id,joined_at,reply_permission) VALUES(?,?,?,'unopened'),(?,?,?,'unopened')`), room, caller, now, room, peer, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return room, nil
}
