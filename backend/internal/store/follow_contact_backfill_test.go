package store

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func followTestDB(t *testing.T, driver string) *SQLMessageStore {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "follow.db") + "?_pragma=busy_timeout(5000)"
	if driver == "postgres" {
		var ok bool
		dsn, ok = pgtest.NewDSN(t)
		if !ok {
			t.Skip("PG_TEST_ADMIN_DSN is not set")
		}
	}
	s, err := NewSQLMessageStore(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func followExec(t *testing.T, s *SQLMessageStore, query string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(rebindQuery(s.driverName, query), args...); err != nil {
		t.Fatal(err)
	}
}

func followCount(t *testing.T, s *SQLMessageStore, query string, want int, args ...any) {
	t.Helper()
	var got int
	if err := s.db.QueryRow(rebindQuery(s.driverName, query), args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s: got %d want %d", query, got, want)
	}
}

// Populate before installing P1 DDL, so nullable legacy/default behavior is real.
func followLegacyFixture(t *testing.T, s *SQLMessageStore) {
	t.Helper()
	for _, table := range []string{"user_follows", "follow_legacy_archive", "data_migrations", "follow_contact_work"} {
		followExec(t, s, "DROP TABLE "+table)
	}
	for _, col := range []struct{ table, name string }{{"users", "dm_privacy"}, {"users", "call_privacy"}, {"conversation_members", "reply_permission"}} {
		followExec(t, s, "ALTER TABLE "+col.table+" DROP COLUMN "+col.name)
	}
	now := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, u := range []struct {
		id, tenant, metadata string
		private              bool
	}{
		{"a", "default", `{}`, false}, {"b", "default", `{"privacy":{"allow_direct_messages":"friends"}}`, false},
		{"c", "default", `{"privacy":{"allow_calls":"everyone"}}`, true},
		{"d", "default", `{"privacy":{"allow_calls":"friends"}}`, false},
		{"e", "default", `{"privacy":{"allow_calls":123,"allow_direct_messages":"friends"}}`, false},
		{"f", "default", `{"privacy":[]}`, false},
		{"erased", "default", `{}`, true}, {"x", "other", `{}`, false}, {"y", "other", `{}`, false},
	} {
		followExec(t, s, `INSERT INTO users(id,tenant_id,username,display_name,password_hash,metadata,is_private_account,created_at) VALUES(?,?,?,?,?,?,?,?)`, u.id, u.tenant, u.id, u.id, "hash", u.metadata, u.private, now)
	}
	followExec(t, s, `UPDATE users SET username='deleted_erased',password_hash='' WHERE id='erased'`)
	followExec(t, s, `INSERT INTO tenants(id,name,slug,is_active,created_at,updated_at) VALUES('other','Other','other',TRUE,?,?)`, now, now)
	for _, r := range []struct{ id, tenant, a, b, status string }{
		{"01", "default", "a", "b", "accepted"}, {"02", "default", "a", "c", "pending"},
		{"03", "default", "b", "c", "declined"}, {"04", "default", "a", "d", "blocked"},
		{"05", "default", "a", "x", "accepted"}, {"06", "default", "a", "missing", "accepted"},
		{"07", "default", "a", "erased", "accepted"}, {"08", "other", "x", "y", "accepted"},
	} {
		followExec(t, s, `INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, r.id, r.tenant, r.a, r.b, r.status, now, now)
	}
	for _, r := range []struct {
		id, tenant, kind string
		members          []string
	}{
		{"dm_both", "default", "direct", []string{"a", "b"}},
		{"dm_one", "default", "direct", []string{"b", "c"}},
		{"dm_empty", "default", "direct", []string{"a", "c"}},
		{"dm_blocked", "default", "direct", []string{"a", "d"}},
		{"dm_foreign", "default", "direct", []string{"a", "e"}},
		{"dm_cross", "default", "direct", []string{"a", "x"}},
		{"dm_orphan", "default", "direct", []string{"a", "missing"}},
		{"dm_self", "default", "direct", []string{"a"}},
		{"dm_erased", "default", "direct", []string{"a", "erased"}},
		{"dm_other", "other", "direct", []string{"x", "y"}},
		{"grp_test", "default", "group", []string{"a", "b"}},
	} {
		followExec(t, s, `INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES(?,?,?,?,?)`, r.id, r.tenant, r.kind, now, now)
		for _, uid := range r.members {
			followExec(t, s, `INSERT INTO conversation_members(conversation_id,user_id,joined_at,cleared_at) VALUES(?,?,?,?)`, r.id, uid, now, now.Add(time.Hour))
		}
	}
	for _, m := range []struct{ id, room, from string }{
		{"m1", "dm_both", "a"}, {"m2", "dm_both", "b"}, {"m3", "dm_one", "b"},
		{"m4", "dm_blocked", "a"}, {"m5", "dm_foreign", "server"}, {"m6", "dm_foreign", "x"},
		{"m7", "dm_cross", "a"}, {"m8", "dm_orphan", "a"}, {"m9", "dm_other", "x"},
		{"m10", "dm_erased", "a"},
	} {
		// No plaintext is needed to prove historical participation.
		followExec(t, s, `INSERT INTO messages(id,room_id,from_id,from_nickname,to_id,content,created_at,is_deleted,deleted_for_users) VALUES(?,?,?,'','','',?,TRUE,'["b","c"]')`, m.id, m.room, m.from, now)
	}
	if _, err := PrepareFollowContactMigration(context.Background(), s.db, s.driverName); err != nil {
		t.Fatal(err)
	}
	if s.driverName == "postgres" {
		pgtest.ProductionShape(t, s.db)
	}
}

func followDrain(t *testing.T, s *SQLMessageStore, tenant, phase string, limit int) FollowContactBatch {
	t.Helper()
	for i := 0; i < 100; i++ {
		b, err := s.BackfillFollowContactBatch(context.Background(), tenant, phase, limit)
		if err != nil {
			t.Fatal(err)
		}
		if b.Completed {
			if b.Processed != b.Total {
				t.Fatal(b)
			}
			return b
		}
	}
	t.Fatal("batch did not finish")
	return FollowContactBatch{}
}

func TestFollowContactMigration(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			s := followTestDB(t, driver)
			followLegacyFixture(t, s)
			ctx := context.Background()
			followCount(t, s, `SELECT COUNT(*) FROM users WHERE dm_privacy IS NULL AND call_privacy IS NULL`, 9)
			followCount(t, s, `SELECT COUNT(*) FROM data_migrations`, 0)
			if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			// An account registered after the snapshot cannot be reclassified as legacy.
			us := NewSQLUserStore(s.db, driver)
			fresh, err := us.Register("fresh", "Fresh", "")
			if err != nil {
				t.Fatal(err)
			}
			followCount(t, s, `SELECT COUNT(*) FROM follow_contact_work WHERE phase='users' AND object_id=?`, 0, fresh.ID)
			// Existing decisions are never overwritten, including on first execution.
			followExec(t, s, `UPDATE conversation_members SET reply_permission='revoked' WHERE conversation_id='dm_both' AND user_id='a'`)
			followExec(t, s, `UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id='dm_blocked' AND user_id='a'`)
			followExec(t, s, `UPDATE users SET dm_privacy='followers' WHERE id='e'`)
			for _, phase := range followContactPhases {
				b := followDrain(t, s, "default", phase, 1)
				t.Logf("%s: processed=%d stats=%v", phase, b.Processed, b.Stats)
				if phase == "relations" && (b.Stats["accepted_pairs"] != 1 || b.Stats["invalid_pair"] != 3 || b.Stats["blocked"] != 1 || b.Stats["archived_pending"] != 1 || b.Stats["archived_declined"] != 1) {
					t.Fatal(b)
				}
				if phase == "dm" && (b.Stats["non_member_messages"] != 2 || b.Stats["invalid_tenant_or_user"] != 3 || b.Stats["invalid_members"] != 1) {
					t.Fatal(b)
				}
			}
			for _, u := range []struct{ id, dm, call string }{
				{"a", "everyone", "everyone"}, {"b", "friends", "everyone"}, {"c", "friends", "friends"},
				{"d", "everyone", "friends"}, {"e", "followers", "everyone"}, {"f", "friends", "friends"}, {fresh.ID, "everyone", "friends"},
			} {
				followCount(t, s, `SELECT COUNT(*) FROM users WHERE id=? AND dm_privacy=? AND call_privacy=?`, 1, u.id, u.dm, u.call)
			}
			followCount(t, s, `SELECT COUNT(*) FROM users WHERE tenant_id='other' AND dm_privacy IS NULL`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE created_at=?`, 2, time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC))
			followCount(t, s, `SELECT COUNT(*) FROM follow_legacy_archive`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM user_connections WHERE status='blocked'`, 1)
			for _, r := range []struct{ room, user, permission string }{
				{"dm_both", "a", "revoked"}, {"dm_both", "b", "allowed"},
				{"dm_one", "b", "allowed"}, {"dm_one", "c", "unopened"},
				{"dm_empty", "a", "unopened"}, {"dm_empty", "c", "unopened"},
				{"dm_blocked", "a", "revoked"}, {"dm_blocked", "d", "revoked"},
				{"dm_foreign", "a", "unopened"}, {"dm_other", "x", "unopened"},
				{"dm_cross", "a", "unopened"}, {"dm_orphan", "a", "unopened"},
			} {
				followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE conversation_id=? AND user_id=? AND reply_permission=?`, 1, r.room, r.user, r.permission)
			}
			// Rerun after simulated activation: deletion/revocation/settings survive.
			followExec(t, s, `DELETE FROM user_follows WHERE follower_id='a'`)
			followExec(t, s, `UPDATE conversation_members SET reply_permission='revoked' WHERE conversation_id='dm_one' AND user_id='b'`)
			followExec(t, s, `UPDATE users SET call_privacy='nobody' WHERE id='a'`)
			if err := s.autoMigrate(); err != nil {
				t.Fatal(err)
			}
			if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			for _, phase := range followContactPhases {
				followDrain(t, s, "default", phase, 100)
			}
			followCount(t, s, `SELECT COUNT(*) FROM user_follows`, 1)
			followCount(t, s, `SELECT COUNT(*) FROM users WHERE id='a' AND call_privacy='nobody'`, 1)
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE conversation_id='dm_one' AND user_id='b' AND reply_permission='revoked'`, 1)
			if err := s.BeginFollowContactBackfill(ctx, "other"); err != nil {
				t.Fatal(err)
			}
			for _, phase := range followContactPhases {
				followDrain(t, s, "other", phase, 2)
			}
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE tenant_id='other'`, 2)
			// Account erasure removes both directions and the legacy archive.
			for _, pair := range [][3]string{{"post1", "b", "c"}, {"post2", "c", "b"}} {
				followExec(t, s, `INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES(?,'default',?,?,'pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, pair[0], pair[1], pair[2])
			}
			followExec(t, s, `INSERT INTO follow_legacy_archive(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES('archive_reverse','default','c','b','pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE follower_id='b' OR followee_id='b'`, 3)
			if err := NewSQLAccountEraser(s.db, driver).EraseUser(ctx, "b"); err != nil {
				t.Fatal(err)
			}
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE follower_id='b' OR followee_id='b'`, 0)
			followCount(t, s, `SELECT COUNT(*) FROM follow_legacy_archive WHERE requester_id='b' OR receiver_id='b'`, 0)
			followCount(t, s, `SELECT COUNT(*) FROM user_follows WHERE tenant_id='other'`, 2)
		})
	}
}

func TestFollowContactAtomicCheckpoint(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			s := followTestDB(t, driver)
			followLegacyFixture(t, s)
			ctx := context.Background()
			if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			if driver == "sqlite" {
				followExec(t, s, `CREATE TRIGGER fail_follow BEFORE INSERT ON user_follows WHEN NEW.follower_id='b' BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
			} else {
				followExec(t, s, `CREATE FUNCTION fail_follow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.follower_id='b' THEN RAISE EXCEPTION 'injected failure'; END IF; RETURN NEW; END $$`)
				followExec(t, s, `CREATE TRIGGER fail_follow BEFORE INSERT ON user_follows FOR EACH ROW EXECUTE FUNCTION fail_follow()`)
			}
			if _, err := s.BackfillFollowContactBatch(ctx, "default", "relations", 100); err == nil {
				t.Fatal("expected injected failure")
			}
			followCount(t, s, `SELECT COUNT(*) FROM user_follows`, 0)
			followCount(t, s, `SELECT COUNT(*) FROM data_migrations WHERE phase='relations' AND processed=0 AND cursor_id='' AND completed_at IS NULL`, 1)
			if driver == "sqlite" {
				followExec(t, s, `DROP TRIGGER fail_follow`)
			} else {
				followExec(t, s, `DROP TRIGGER fail_follow ON user_follows`)
			}
			// Simulated restart and two workers sharing one tenant/checkpoint.
			if err := s.autoMigrate(); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for range 2 {
				wg.Go(func() {
					for {
						b, err := s.BackfillFollowContactBatch(ctx, "default", "relations", 1)
						if err != nil {
							errs <- err
							return
						}
						if b.Completed {
							return
						}
					}
				})
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				t.Fatal(err)
			}
			followCount(t, s, `SELECT COUNT(*) FROM user_follows`, 2)
			followCount(t, s, `SELECT COUNT(*) FROM data_migrations WHERE phase='relations' AND processed=total AND completed_at IS NOT NULL`, 1)
			// A corrupt/missing snapshot must not be marked complete or commit data.
			followExec(t, s, `UPDATE data_migrations SET total=total+1 WHERE phase='users'`)
			if _, err := s.BackfillFollowContactBatch(ctx, "default", "users", 100); err == nil {
				t.Fatal("expected reconciliation failure")
			}
			followCount(t, s, `SELECT COUNT(*) FROM users WHERE tenant_id='default' AND dm_privacy IS NOT NULL`, 0)
		})
	}
}

func TestFollowContactFreshDefaultsAndConstraints(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			s := followTestDB(t, driver)
			ctx := context.Background()
			if driver == "postgres" {
				pgtest.ProductionShape(t, s.db)
			}
			us := NewSQLUserStore(s.db, driver)
			a, err := us.Register("signup", "Signup", "")
			if err != nil {
				t.Fatal(err)
			}
			b, err := us.UpsertExternalUserWithContext(ctx, "external", "External", "")
			if err != nil {
				t.Fatal(err)
			}
			c, err := NewSQLOAuthStore(s.db, driver).CreateUserWithOAuth(ctx, "oauth", "OAuth", "google", "subject", "")
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{a.ID, b.ID, c} {
				followCount(t, s, `SELECT COUNT(*) FROM users WHERE id=? AND is_private_account=FALSE AND dm_privacy='everyone' AND call_privacy='friends'`, 1, id)
			}
			for _, query := range []string{
				`UPDATE users SET dm_privacy='nobody'`, `UPDATE users SET call_privacy='invalid'`,
			} {
				if _, err := s.db.Exec(query); err == nil {
					t.Fatal("invalid enum accepted")
				}
			}
			room, err := us.GetOrCreateDirectConversation(a.ID, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			followCount(t, s, `SELECT COUNT(*) FROM conversation_members WHERE conversation_id=? AND reply_permission='unopened'`, 2, room)
			if _, err := s.db.Exec(`UPDATE conversation_members SET reply_permission='invalid'`); err == nil {
				t.Fatal("invalid reply permission accepted")
			}
			for _, pair := range [][2]string{{a.ID, a.ID}, {a.ID, b.ID}} {
				status := "accepted"
				if pair[0] != pair[1] {
					status = "blocked"
				}
				_, err := s.db.Exec(rebindQuery(driver, `INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES('invalid','default',?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`), pair[0], pair[1], status)
				if err == nil {
					t.Fatal("invalid follow accepted")
				}
			}
			if driver == "sqlite" {
				s.db.SetMaxOpenConns(1)
				followExec(t, s, `PRAGMA foreign_keys=ON`)
			}
			_, err = s.db.Exec(rebindQuery(driver, `INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES('foreign','other',?,?,'accepted',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`), a.ID, b.ID)
			if err == nil {
				t.Fatal("cross tenant follow accepted")
			}
			if err := s.BeginFollowContactBackfill(ctx, "missing"); err == nil {
				t.Fatal("unknown tenant accepted")
			}
			if _, err := s.BackfillFollowContactBatch(ctx, "default", "users", 1); err == nil {
				t.Fatal("uninitialized migration accepted")
			}
		})
	}
}

func TestMapLegacyContactPrivacy(t *testing.T) {
	for _, tt := range []struct{ raw, dm, call, category string }{
		{"", "everyone", "everyone", "public_missing"},
		{`{}`, "everyone", "everyone", "public_valid"},
		{`{"privacy":null}`, "everyone", "everyone", "public_valid"},
		{`{"privacy":{"allow_direct_messages":null,"allow_calls":""}}`, "everyone", "everyone", "public_valid"},
		{`{"privacy":{"allow_direct_messages":"friends","allow_calls":"friends"}}`, "friends", "friends", "public_valid"},
		{`{"privacy":{"allow_direct_messages":"Friends","allow_calls":"friends"}}`, "everyone", "friends", "public_invalid_enum"},
		{`{"privacy":{"allow_direct_messages":false,"allow_calls":"nobody"}}`, "everyone", "everyone", "public_invalid_enum"},
		{`{"privacy":[]}`, "friends", "friends", "quarantined"},
		{`{"privacy":"bad"}`, "friends", "friends", "quarantined"},
		{`[]`, "friends", "friends", "quarantined"}, {`null`, "friends", "friends", "quarantined"},
		{`{bad`, "friends", "friends", "quarantined"},
	} {
		got, category := mapLegacyContactPrivacy(false, tt.raw)
		if got.DM != tt.dm || got.Call != tt.call || category != tt.category {
			t.Fatalf("mapping %s: %+v %s", tt.raw, got, category)
		}
		got, _ = mapLegacyContactPrivacy(true, tt.raw)
		if got.DM != "friends" || got.Call != "friends" {
			t.Fatal(got)
		}
	}
}

func TestFollowContactSchemaFailureAndEmptyBackfill(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			s := followTestDB(t, driver)
			ctx := context.Background()
			// A conflicting schema must fail visibly and roll back P1's new DDL.
			followExec(t, s, `DROP TABLE user_follows`)
			followExec(t, s, `ALTER TABLE users DROP COLUMN dm_privacy`)
			followExec(t, s, `CREATE TABLE user_follows (wrong_column TEXT)`)
			if _, err := PrepareFollowContactMigration(ctx, s.db, driver); err == nil {
				t.Fatal("expected schema failure")
			}
			if _, err := s.db.Query(`SELECT dm_privacy FROM users`); err == nil {
				t.Fatal("failed schema transaction must not retain added column")
			}
			followExec(t, s, `DROP TABLE user_follows`)
			if _, err := PrepareFollowContactMigration(ctx, s.db, driver); err != nil {
				t.Fatal(err)
			}
			if err := s.BeginFollowContactBackfill(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			for _, phase := range followContactPhases {
				b := followDrain(t, s, "default", phase, 100)
				if b.Total != 0 {
					t.Fatal(b)
				}
			}
			followCount(t, s, `SELECT COUNT(*) FROM data_migrations WHERE completed_at IS NOT NULL AND total=0 AND processed=0`, 3)
		})
	}
}
