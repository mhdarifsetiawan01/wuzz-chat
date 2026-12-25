package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const FollowContactMigrationVersion = "follow_contact_v1"

type FollowStatus string
type ReplyPermission string

const (
	FollowPending  FollowStatus    = "pending"
	FollowAccepted FollowStatus    = "accepted"
	FollowDeclined FollowStatus    = "declined"
	ReplyUnopened  ReplyPermission = "unopened"
	ReplyAllowed   ReplyPermission = "allowed"
	ReplyRevoked   ReplyPermission = "revoked"
)

// ContactPrivacy is storage only in P1: no API or enforcement reads it yet.
// NULL database values mean that an old account still needs backfill.
type ContactPrivacy struct {
	DM   string
	Call string
}

type UserFollow struct {
	ID         string
	TenantID   string
	FollowerID string
	FolloweeID string
	Status     FollowStatus
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PrepareFollowContactMigration installs only P1's additive schema on an
// initialized WuzzChat database. It borrows db; the caller owns its lifecycle.
// Unlike NewSQLMessageStore this entry point does not run other startup jobs.
func PrepareFollowContactMigration(ctx context.Context, db *sql.DB, driverName string) (*SQLMessageStore, error) {
	if db == nil || (driverName != "sqlite" && driverName != "postgres") {
		return nil, fmt.Errorf("follow migration requires sqlite or postgres and an open database")
	}
	s := &SQLMessageStore{db: db, driverName: driverName}
	if err := s.ensureFollowContactSchema(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *SQLMessageStore) ensureFollowContactSchema(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// PostgreSQL serializes concurrent schema installers, including first install.
	if s.driverName == "postgres" {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(92624101)`); err != nil {
			return err
		}
	}
	for _, col := range []struct{ table, name, definition string }{
		{"users", "dm_privacy", `VARCHAR(16) CHECK (dm_privacy IN ('everyone','friends','followers'))`},
		{"users", "call_privacy", `VARCHAR(16) CHECK (call_privacy IN ('everyone','friends','followers','nobody'))`},
		{"conversation_members", "reply_permission", `VARCHAR(16) NOT NULL DEFAULT 'unopened' CHECK (reply_permission IN ('unopened','allowed','revoked'))`},
	} {
		if s.driverName == "postgres" {
			_, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", col.table, col.name, col.definition))
		} else {
			// PRAGMA works in the same transaction and does not swallow DDL errors.
			var rows *sql.Rows
			rows, err = tx.QueryContext(ctx, "PRAGMA table_info("+col.table+")")
			if err != nil {
				return err
			}
			found := false
			for rows.Next() {
				var cid, notnull, pk int
				var name, kind string
				var def sql.NullString
				if err = rows.Scan(&cid, &name, &kind, &notnull, &def, &pk); err != nil {
					rows.Close()
					return err
				}
				found = found || name == col.name
			}
			err = rows.Err()
			rows.Close()
			if err == nil && !found {
				_, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", col.table, col.name, col.definition))
			}
		}
		if err != nil {
			return fmt.Errorf("add %s.%s: %w", col.table, col.name, err)
		}
	}
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS follow_contact_cutover (
			id INTEGER PRIMARY KEY CHECK(id=1), state VARCHAR(16) NOT NULL CHECK(state IN ('paused','active')),
			source_digest VARCHAR(64) NOT NULL, paused_at TIMESTAMP NOT NULL, activated_at TIMESTAMP DEFAULT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_id ON users(tenant_id,id)`,
		`CREATE TABLE IF NOT EXISTS user_follows (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL,
			follower_id VARCHAR(64) NOT NULL,
			followee_id VARCHAR(64) NOT NULL,
			status VARCHAR(16) NOT NULL CHECK (status IN ('pending','accepted','declined')),
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			CHECK (follower_id <> followee_id),
			UNIQUE(tenant_id,follower_id,followee_id),
			FOREIGN KEY (tenant_id,follower_id) REFERENCES users(tenant_id,id) ON DELETE CASCADE,
			FOREIGN KEY (tenant_id,followee_id) REFERENCES users(tenant_id,id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_follow_out_cursor ON user_follows(tenant_id,follower_id,status,created_at DESC,id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_follow_in_cursor ON user_follows(tenant_id,followee_id,status,created_at DESC,id DESC)`,
		// P2 quota history survives unfollow/cancel; no target or message content.
		`CREATE TABLE IF NOT EXISTS follow_attempts (
			id VARCHAR(64) PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL,
			actor_id VARCHAR(64) NOT NULL, created_at TIMESTAMP NOT NULL,
			FOREIGN KEY (tenant_id,actor_id) REFERENCES users(tenant_id,id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_follow_attempt_actor ON follow_attempts(tenant_id,actor_id,created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_room_sender ON messages(room_id,from_id)`,
		`CREATE TABLE IF NOT EXISTS follow_legacy_archive (
			id VARCHAR(64) PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL,
			requester_id VARCHAR(64) NOT NULL, receiver_id VARCHAR(64) NOT NULL,
			status VARCHAR(16) NOT NULL CHECK (status IN ('pending','declined')),
			created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_follow_archive_requester ON follow_legacy_archive(tenant_id,requester_id)`,
		`CREATE INDEX IF NOT EXISTS idx_follow_archive_receiver ON follow_legacy_archive(tenant_id,receiver_id)`,
		`CREATE TABLE IF NOT EXISTS data_migrations (
			version VARCHAR(64) NOT NULL, tenant_id VARCHAR(64) NOT NULL, phase VARCHAR(16) NOT NULL,
			cursor_id VARCHAR(128) NOT NULL DEFAULT '', total BIGINT NOT NULL,
			processed BIGINT NOT NULL DEFAULT 0, stats TEXT NOT NULL DEFAULT '{}',
			completed_at TIMESTAMP DEFAULT NULL,
			PRIMARY KEY(version,tenant_id,phase)
		)`,
		// Immutable scope, snapshotted before batch 1. No message body or metadata.
		`CREATE TABLE IF NOT EXISTS follow_contact_work (
			version VARCHAR(64) NOT NULL, tenant_id VARCHAR(64) NOT NULL,
			phase VARCHAR(16) NOT NULL, object_id VARCHAR(128) NOT NULL,
			PRIMARY KEY(version,tenant_id,phase,object_id)
		)`,
	} {
		if _, err := tx.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("follow schema: %w", err)
		}
	}
	return tx.Commit()
}
