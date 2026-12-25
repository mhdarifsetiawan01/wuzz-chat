package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Cutover is deliberately offline and global: stop every writer/worker before
// PauseFollowContact. A paused database refuses application startup. No dual write.
// The digest covers migration inputs, never message content or credentials.
type FollowContactPreflight struct {
	State            string           `json:"state"`
	SourceUnchanged  bool             `json:"source_unchanged"`
	IncompletePhases int              `json:"incomplete_phases"`
	UnmappedUsers    int              `json:"unmapped_users"`
	Counts           map[string]int64 `json:"source_counts"`
}

func (s *SQLMessageStore) FollowContactState(ctx context.Context) (string, error) {
	var state string
	err := s.db.QueryRowContext(ctx, `SELECT state FROM follow_contact_cutover WHERE id=1`).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "legacy", nil
	}
	if err != nil {
		return "", err
	}
	if state != "paused" && state != "active" {
		return "", errors.New("invalid contact cutover state")
	}
	return state, nil
}

// Source queries are fixed, ordered, and limited to identity/evidence fields.
// New contact enums and reply_permission are backfill outputs, excluded here.
var contactSources = []struct{ name, query string }{
	{"tenants", `SELECT id FROM tenants ORDER BY id`},
	{"users", `SELECT id,tenant_id,username,CASE WHEN password_hash='' THEN 1 ELSE 0 END,COALESCE(is_private_account,FALSE),COALESCE(CAST(metadata AS TEXT),'') FROM users ORDER BY id`},
	{"relations", `SELECT id,tenant_id,requester_id,receiver_id,status,created_at,updated_at FROM user_connections ORDER BY id`},
	{"rooms", `SELECT id,tenant_id,type FROM conversations ORDER BY id`},
	{"members", `SELECT conversation_id,user_id FROM conversation_members ORDER BY conversation_id,user_id`},
	{"messages", `SELECT id,room_id,from_id FROM messages ORDER BY id`},
}

func contactSourceDigest(ctx context.Context, tx *sql.Tx) (string, map[string]int64, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	counts := map[string]int64{}
	for _, source := range contactSources {
		if err := enc.Encode(source.name); err != nil {
			return "", nil, err
		}
		rows, err := tx.QueryContext(ctx, source.query)
		if err != nil {
			return "", nil, err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", nil, err
		}
		counts[source.name] = 0
		for rows.Next() {
			values, ptr := make([]any, len(cols)), make([]any, len(cols))
			for i := range values {
				ptr[i] = &values[i]
			}
			if err = rows.Scan(ptr...); err != nil {
				rows.Close()
				return "", nil, err
			}
			for i, v := range values {
				if b, ok := v.([]byte); ok {
					values[i] = string(b)
				}
			}
			if err = enc.Encode(values); err != nil {
				rows.Close()
				return "", nil, err
			}
			counts[source.name]++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return "", nil, err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), counts, nil
}

func (s *SQLMessageStore) cutoverTx(ctx context.Context) (*sql.Tx, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if s.driverName == "postgres" {
		// Shared with every cutover operation, including the first pause.
		_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(92624107)`)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE follow_contact_cutover SET id=id WHERE id=1`)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

// Pause must precede the first snapshot. Existing P1 snapshots cannot be certified
// retroactively because their source values were never captured.
func (s *SQLMessageStore) PauseFollowContact(ctx context.Context) error {
	tx, err := s.cutoverTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state string
	err = tx.QueryRowContext(ctx, `SELECT state FROM follow_contact_cutover WHERE id=1`).Scan(&state)
	if err == nil {
		if state == "paused" {
			return tx.Commit()
		}
		return errors.New("contact policy already active; use recovery, never legacy rollback")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var n int
	if err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM data_migrations WHERE version=?`), FollowContactMigrationVersion).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return errors.New("uncertified existing snapshot; restore pre-backfill copy or use a reviewed new migration version")
	}
	digest, _, err := contactSourceDigest(ctx, tx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, rebindQuery(s.driverName, `INSERT INTO follow_contact_cutover(id,state,source_digest,paused_at) VALUES(1,'paused',?,?)`), digest, time.Now().UTC())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLMessageStore) preflightContactTx(ctx context.Context, tx *sql.Tx) (FollowContactPreflight, error) {
	p := FollowContactPreflight{}
	var baseline string
	if err := tx.QueryRowContext(ctx, `SELECT state,source_digest FROM follow_contact_cutover WHERE id=1`).Scan(&p.State, &baseline); err != nil {
		return p, err
	}
	digest, counts, err := contactSourceDigest(ctx, tx)
	if err != nil {
		return p, err
	}
	p.Counts, p.SourceUnchanged = counts, digest == baseline
	// Tenants without users still need the three empty phase markers.
	err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM tenants t CROSS JOIN
		(SELECT 'users' AS phase UNION ALL SELECT 'relations' UNION ALL SELECT 'dm') p
		WHERE NOT EXISTS(SELECT 1 FROM data_migrations m WHERE m.version=? AND m.tenant_id=t.id AND m.phase=p.phase
		AND m.completed_at IS NOT NULL AND m.processed=m.total
		AND m.total=(SELECT COUNT(*) FROM follow_contact_work w WHERE w.version=m.version AND w.tenant_id=m.tenant_id AND w.phase=m.phase))`), FollowContactMigrationVersion).Scan(&p.IncompletePhases)
	if err != nil {
		return p, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE dm_privacy IS NULL OR call_privacy IS NULL
		OR dm_privacy NOT IN ('everyone','friends','followers') OR call_privacy NOT IN ('everyone','friends','followers','nobody')`).Scan(&p.UnmappedUsers)
	return p, err
}

func (s *SQLMessageStore) PreflightFollowContact(ctx context.Context) (FollowContactPreflight, error) {
	tx, err := s.cutoverTx(ctx)
	if err != nil {
		return FollowContactPreflight{}, err
	}
	defer tx.Rollback()
	p, err := s.preflightContactTx(ctx, tx)
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}

func (s *SQLMessageStore) ActivateFollowContact(ctx context.Context) (FollowContactPreflight, error) {
	tx, err := s.cutoverTx(ctx)
	if err != nil {
		return FollowContactPreflight{}, err
	}
	defer tx.Rollback()
	var state string
	if err = tx.QueryRowContext(ctx, `SELECT state FROM follow_contact_cutover WHERE id=1`).Scan(&state); err != nil {
		return FollowContactPreflight{}, err
	}
	if state == "active" {
		return FollowContactPreflight{State: state}, tx.Commit()
	}
	p, err := s.preflightContactTx(ctx, tx)
	if err != nil {
		return p, err
	}
	if !p.SourceUnchanged || p.IncompletePhases != 0 || p.UnmappedUsers != 0 {
		return p, fmt.Errorf("cutover blocked: delta=%t incomplete=%d unmapped=%d", !p.SourceUnchanged, p.IncompletePhases, p.UnmappedUsers)
	}
	_, err = tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE follow_contact_cutover SET state='active',activated_at=? WHERE id=1 AND state='paused'`), time.Now().UTC())
	if err != nil {
		return p, err
	}
	p.State = "active"
	return p, tx.Commit()
}

// ResolveFollowContactRuntime is called before services/workers are constructed.
// Once sealed, enforcement cannot be switched off through an environment value.
func (s *SQLMessageStore) ResolveFollowContactRuntime(ctx context.Context) (bool, error) {
	state, err := s.FollowContactState(ctx)
	if err != nil {
		return false, err
	}
	if state == "paused" {
		return false, errors.New("contact migration paused: application writers must remain stopped")
	}
	return state == "active", nil
}
