package store

import (
	"context"
	"testing"
)

func finishContactBackfill(t *testing.T, s *SQLMessageStore) {
	t.Helper()
	for _, tenant := range []string{"default", "other"} {
		if err := s.BeginFollowContactBackfill(context.Background(), tenant); err != nil {
			t.Fatal(err)
		}
		for _, phase := range []string{"users", "relations", "dm"} {
			for {
				p, err := s.BackfillFollowContactBatch(context.Background(), tenant, phase, 2)
				if err != nil {
					t.Fatal(err)
				}
				if p.Completed {
					break
				}
			}
		}
	}
}

func historicalCutover(t *testing.T, driver string) *SQLMessageStore {
	t.Helper()
	s := followTestDB(t, driver)
	followLegacyFixture(t, s)
	if _, err := PrepareFollowContactMigration(context.Background(), s.db, driver); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFollowContactCutoverHistoricalRecovery(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			s := historicalCutover(t, driver)
			ctx := context.Background()
			if active, err := s.ResolveFollowContactRuntime(ctx); active || err != nil {
				t.Fatal(active, err)
			}
			if _, err := s.ActivateFollowContact(ctx); err == nil {
				t.Fatal("activation without pause")
			}
			if err := s.PauseFollowContact(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ResolveFollowContactRuntime(ctx); err == nil {
				t.Fatal("paused startup allowed")
			}
			if _, err := s.ActivateFollowContact(ctx); err == nil {
				t.Fatal("incomplete ledger allowed")
			}
			// Persist a partial batch, then restart the migration handle without resetting it.
			if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.BackfillFollowContactBatch(ctx, "default", "users", 1); err != nil {
				t.Fatal(err)
			}
			restarted, err := PrepareFollowContactMigration(ctx, s.db, driver)
			if err != nil {
				t.Fatal(err)
			}
			if err = restarted.PauseFollowContact(ctx); err != nil {
				t.Fatal(err)
			}
			finishContactBackfill(t, restarted)
			p, err := restarted.PreflightFollowContact(ctx)
			if err != nil || !p.SourceUnchanged || p.UnmappedUsers != 0 || p.IncompletePhases != 0 {
				t.Fatalf("preflight %+v %v", p, err)
			}
			if p.Counts["users"] != 9 || p.Counts["relations"] != 8 || p.Counts["rooms"] != 11 {
				t.Fatalf("counts %+v", p.Counts)
			}
			t.Logf("reconciled aggregate source counts: %+v", p.Counts)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows`, 4)
			followCount(t, s, `SELECT COUNT(*) FROM follow_legacy_archive`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM user_connections WHERE status='blocked'`, 1)
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE reply_permission='allowed'`, 4)
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE reply_permission='revoked'`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE reply_permission='unopened'`, 15)
			if _, err = restarted.ActivateFollowContact(ctx); err != nil {
				t.Fatal(err)
			}
			if active, err := restarted.ResolveFollowContactRuntime(ctx); !active || err != nil {
				t.Fatal(active, err)
			}
			if err = restarted.PauseFollowContact(ctx); err == nil {
				t.Fatal("active returned to legacy pause")
			}
			// Recovery/restart/rerun cannot resurrect an unfollow, a revoked permission or privacy.
			followExec(t, s, `DELETE FROM user_follows WHERE tenant_id='default' AND follower_id='a' AND followee_id='b'`)
			followExec(t, s, `UPDATE conversation_members SET reply_permission='revoked' WHERE conversation_id='dm_both' AND user_id='a'`)
			followExec(t, s, `UPDATE users SET call_privacy='nobody' WHERE id='b'`)
			finishContactBackfill(t, restarted)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE follower_id='a' AND followee_id='b'`, 0)
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE conversation_id='dm_both' AND user_id='a' AND reply_permission='revoked'`, 1)
			followCount(t, s, `SELECT COUNT(*) FROM users WHERE id='b' AND call_privacy='nobody'`, 1)
			if _, err = restarted.ActivateFollowContact(ctx); err != nil {
				t.Fatal("idempotent activation", err)
			}
		})
	}
}

func TestFollowContactCutoverRejectsDelta(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			for _, change := range []struct{ name, sql string }{
				{"same_count_status", `UPDATE user_connections SET status='declined' WHERE id='01'`},
				{"metadata", `UPDATE users SET metadata='{"privacy":{"allow_calls":"friends"}}' WHERE id='a'`},
				{"sender", `UPDATE messages SET from_id='b' WHERE room_id='dm_both' AND from_id='a'`},
				{"membership", `DELETE FROM conversation_members WHERE conversation_id='dm_empty' AND user_id='a'`},
			} {
				t.Run(change.name, func(t *testing.T) {
					s := historicalCutover(t, driver)
					ctx := context.Background()
					if err := s.PauseFollowContact(ctx); err != nil {
						t.Fatal(err)
					}
					finishContactBackfill(t, s)
					followExec(t, s, change.sql)
					p, err := s.PreflightFollowContact(ctx)
					if err != nil || p.SourceUnchanged {
						t.Fatalf("delta %+v %v", p, err)
					}
					if _, err = s.ActivateFollowContact(ctx); err == nil {
						t.Fatal("source delta activated")
					}
					if err = s.PauseFollowContact(ctx); err != nil {
						t.Fatal(err)
					}
					p, err = s.PreflightFollowContact(ctx)
					if err != nil || p.SourceUnchanged {
						t.Fatal("pause recertified changed source")
					}
					if _, err = s.ResolveFollowContactRuntime(ctx); err == nil {
						t.Fatal("failed cutover resumed writers")
					}
				})
			}
		})
	}
}

func TestFollowContactCutoverRejectsUncertifiedSnapshot(t *testing.T) {
	s := historicalCutover(t, "sqlite")
	ctx := context.Background()
	if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseFollowContact(ctx); err == nil {
		t.Fatal("retroactive snapshot certification")
	}
}
