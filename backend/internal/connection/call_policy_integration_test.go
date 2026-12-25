package connection_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func callService(e *followEnv) *connection.CallService {
	return connection.NewCallService(connectioninfra.NewSQLConnectionRepository(e.ms.DB(), e.ms.DriverName()))
}

func TestCallContactPolicyMatrix(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			room := dmRoom(t, e, "a", "b")
			// Target account privacy and caller's own inbound policy are independent.
			e.exec(`UPDATE users SET call_privacy='nobody',dm_privacy='friends' WHERE id='a'`)
			e.exec(`UPDATE users SET dm_privacy='friends',is_private_account=TRUE WHERE id='b'`)
			e.ms.ConfigureDMContactPolicy(true, nil)
			for _, rel := range []string{"none", "pending", "reverse", "follower", "mutual"} {
				e.exec(`DELETE FROM user_follows`)
				if rel == "pending" {
					e.mutate("a", "b", "follow")
				}
				if rel == "reverse" || rel == "mutual" {
					e.mutate("b", "a", "follow")
				}
				if rel == "follower" || rel == "mutual" {
					r := e.mutate("a", "b", "follow")
					e.review("b", r.OutgoingRequestID, "accept")
				}
				for _, rule := range []string{"everyone", "friends", "followers", "nobody"} {
					t.Run(rel+"/"+rule, func(t *testing.T) {
						e.exec(`UPDATE users SET call_privacy=? WHERE id='b'`, rule)
						want := rule == "everyone" || rule == "friends" && rel == "mutual" || rule == "followers" && (rel == "follower" || rel == "mutual")
						ok, code := s.IsCallAllowed(e.ctx, "default", "a", room)
						if ok != want || !want && code != "CONTACT_RESTRICTED" {
							t.Fatalf("offer %v %s want %v", ok, code, want)
						}
						prepared, err := s.Prepare(e.ctx, "a", "b")
						if want && (err != nil || prepared != room) || !want && !errors.Is(err, connection.ErrContactRestricted) {
							t.Fatalf("prepare %s %v want %v", prepared, err, want)
						}
						for _, actor := range []string{"a", "b"} {
							dmPerm(t, e, room, actor, "unopened")
						}
					})
				}
			}
			// Even a mutual call never grants the reply exception.
			e.exec(`DELETE FROM user_follows`)
			dmDenied(t, e, "after-call", room, "a", store.ErrContactRestricted)
			e.exec(`UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=?`, room)
			e.exec(`UPDATE users SET call_privacy='nobody' WHERE id='b'`)
			if ok, _ := s.IsCallAllowed(e.ctx, "default", "a", room); ok {
				t.Fatal("DM permission authorized call")
			}
		})
	}
}

func TestCallContactPrepareAndRecheck(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			e.exec(`UPDATE users SET call_privacy='everyone',dm_privacy='friends',is_private_account=TRUE WHERE id='b'`)
			room, err := s.Prepare(e.ctx, "a", "b")
			if err != nil || room == "" {
				t.Fatal(room, err)
			}
			if again, err := dmRoomID(e, "a", "b"); err != nil || again != room {
				t.Fatal("different chat room", again, err)
			}
			dmPerm(t, e, room, "a", "unopened")
			dmPerm(t, e, room, "b", "unopened")
			e.count(`SELECT COUNT(*) FROM messages`, 0)
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			e.ms.ConfigureDMContactPolicy(true, nil)
			dmDenied(t, e, "no-dm", room, "a", store.ErrContactRestricted)
			if e.ms.CanSendContactTyping(e.ctx, "default", room, "a") {
				t.Fatal("prepare opened typing")
			}
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); !ok {
				t.Fatal(code)
			}
			nobody := "nobody"
			if _, err = e.svc.Privacy(e.ctx, "b", &connection.PrivacyPatch{Call: &nobody}); err != nil {
				t.Fatal(err)
			}
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_RESTRICTED" {
				t.Fatal("stale prepare bypass", ok, code)
			}
			e.exec(`UPDATE users SET call_privacy='everyone' WHERE id IN ('a','b')`)
			for _, actor := range []string{"a", "b"} {
				e.mutate(actor, map[string]string{"a": "b", "b": "a"}[actor], "block")
				for _, caller := range []string{"a", "b"} {
					if ok, code := s.IsCallAllowed(e.ctx, "default", caller, room); ok || code != "CONTACT_RESTRICTED" {
						t.Fatal("block bypass", caller, ok, code)
					}
				}
				e.mutate(actor, map[string]string{"a": "b", "b": "a"}[actor], "unblock")
			}
			// Prepare must not undo a revoked/allowed decision, clear or history.
			e.exec(`UPDATE conversation_members SET reply_permission='revoked' WHERE conversation_id=? AND user_id='b'`, room)
			if again, err := s.Prepare(e.ctx, "a", "b"); err != nil || again != room {
				t.Fatal(again, err)
			}
			dmPerm(t, e, room, "b", "revoked")
			if ok, _ := s.IsCallAllowed(e.ctx, "default", "a", room); !ok {
				t.Fatal("revoked DM blocked call")
			}
		})
	}
}

func dmRoomID(e *followEnv, a, b string) (string, error) {
	return store.NewSQLUserStore(e.ms.DB(), e.ms.DriverName()).GetOrCreateDirectConversation(a, b)
}

func TestCallContactIsolationAndFailure(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			e.exec(`UPDATE users SET call_privacy='everyone'`)
			room := dmRoom(t, e, "a", "b")
			for _, tc := range []struct{ tenant, caller, room string }{
				{"other", "a", room}, {"default", "x", room}, {"default", "c", room},
				{"default", "a", "dm_missing"}, {"default", "a", "grp_fake"}, {"default", "a", dmRoom(t, e, "a", "a")},
			} {
				if ok, code := s.IsCallAllowed(e.ctx, tc.tenant, tc.caller, tc.room); ok || code != "NOT_FOUND" {
					t.Fatal(tc, ok, code)
				}
			}
			for _, tc := range []struct{ tenant, actor, target string }{
				{"default", "a", "x"}, {"other", "a", "b"}, {"default", "missing", "b"}, {"default", "a", "missing"},
			} {
				if _, err := s.Prepare(tenantshared.WithTenant(e.ctx, tc.tenant), tc.actor, tc.target); !errors.Is(err, connection.ErrConnectionNotFound) {
					t.Fatal(tc, err)
				}
			}
			e.exec(`UPDATE conversations SET type='group' WHERE id=?`, room)
			if ok, _ := s.IsCallAllowed(e.ctx, "default", "a", room); ok {
				t.Fatal("prefix trusted over type")
			}
			e.exec(`UPDATE conversations SET type='direct' WHERE id=?`, room)
			e.exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?,'c',?)`, room, time.Now().UTC())
			if ok, _ := s.IsCallAllowed(e.ctx, "default", "a", room); ok {
				t.Fatal("three member direct")
			}
			if _, err := s.Prepare(e.ctx, "a", "b"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal("collision repaired malformed room", err)
			}
			e.exec(`DELETE FROM conversation_members WHERE conversation_id=? AND user_id='c'`, room)
			e.exec(`UPDATE users SET username='deleted_b',password_hash='' WHERE id='b'`)
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "NOT_FOUND" {
				t.Fatal("tombstone", ok, code)
			}
			e.exec(`UPDATE users SET username='b',password_hash='hash',call_privacy=NULL WHERE id='b'`)
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_POLICY_UNAVAILABLE" {
				t.Fatal("null policy", ok, code)
			}
			e.exec(`UPDATE users SET call_privacy='everyone',dm_privacy=NULL WHERE id='b'`)
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); !ok {
				t.Fatal("call coupled to DM column", code)
			}
			e.exec(`ALTER TABLE user_follows RENAME TO user_follows_unavailable`)
			if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_POLICY_UNAVAILABLE" {
				t.Fatal("DB fail open or leaked", ok, code)
			}
		})
	}
}

func TestCallContactPrepareConcurrentAndRollback(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			e.exec(`UPDATE users SET call_privacy='everyone'`)
			var wg sync.WaitGroup
			rooms := make(chan string, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					room, err := s.Prepare(context.Background(), "a", "b")
					if err != nil {
						t.Error(err)
					}
					rooms <- room
				}()
			}
			wg.Wait()
			if a, b := <-rooms, <-rooms; a == "" || a != b {
				t.Fatal(a, b)
			}
			e.count(`SELECT COUNT(*) FROM conversations`, 1)
			e.count(`SELECT COUNT(*) FROM conversation_members`, 2)
			// Force member insert failure: the newly created conversation rolls back.
			if driver == "postgres" {
				e.exec(`CREATE FUNCTION fail_call_member() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture'; END $$`)
				e.exec(`CREATE TRIGGER fail_call BEFORE INSERT ON conversation_members FOR EACH ROW EXECUTE FUNCTION fail_call_member()`)
			} else {
				e.exec(`CREATE TRIGGER fail_call BEFORE INSERT ON conversation_members BEGIN SELECT RAISE(ABORT,'fixture'); END`)
			}
			if _, err := s.Prepare(e.ctx, "c", "d"); err == nil {
				t.Fatal("injected insert succeeded")
			}
			e.count(`SELECT COUNT(*) FROM conversations`, 1)
			e.count(`SELECT COUNT(*) FROM conversation_members`, 2)
		})
	}
}

func TestCallContactOfferRaces(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			room := dmRoom(t, e, "a", "b")
			for _, op := range []string{"privacy", "block"} {
				for i := 0; i < 8; i++ {
					e.exec(`UPDATE users SET call_privacy='everyone' WHERE id='b'`)
					var wg sync.WaitGroup
					wg.Add(2)
					go func() {
						defer wg.Done()
						ok, code := s.IsCallAllowed(context.Background(), "default", "a", room)
						if !ok && code != "CONTACT_RESTRICTED" {
							t.Errorf("race: %s", code)
						}
					}()
					go func() {
						defer wg.Done()
						var err error
						if op == "block" {
							_, err = e.svc.Mutate(context.Background(), "b", "a", "block")
						} else {
							nobody := "nobody"
							_, err = e.svc.Privacy(context.Background(), "b", &connection.PrivacyPatch{Call: &nobody})
						}
						if err != nil {
							t.Error(err)
						}
					}()
					wg.Wait()
					if ok, code := s.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_RESTRICTED" {
						t.Fatal(fmt.Sprintf("%s %d: %v %s", op, i, ok, code))
					}
					if op == "block" {
						e.mutate("b", "a", "unblock")
					}
				}
			}
		})
	}
}

func TestCallContactCheckerGate(t *testing.T) {
	e := newFollowEnv(t, "sqlite")
	us := store.NewSQLUserStore(e.ms.DB(), "sqlite")
	legacy := connection.NewConnectionService(connectioninfra.NewSQLConnectionRepository(e.ms.DB(), "sqlite"), us, e.cfg)
	checker := connection.NewPrivacyCallChecker(us, legacy)
	room := dmRoom(t, e, "a", "b")
	e.exec(`UPDATE users SET call_privacy='nobody' WHERE id='b'`)
	checker.ConfigureContactPolicy(callService(e), false)
	if ok, _ := checker.IsCallAllowed(e.ctx, "default", "a", room); !ok {
		t.Fatal("closed gate changed legacy policy")
	}
	checker.ConfigureContactPolicy(callService(e), true)
	if ok, code := checker.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_RESTRICTED" {
		t.Fatal(ok, code)
	}
	checker.ConfigureContactPolicy(nil, true)
	if ok, code := checker.IsCallAllowed(e.ctx, "default", "a", room); ok || !strings.Contains(code, "UNAVAILABLE") {
		t.Fatal(ok, code)
	}
}

func TestCallContactTenantAndLongRoomIDs(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			s := callService(e)
			e.exec(`UPDATE users SET call_privacy='everyone' WHERE id='x'`)
			e.exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES('y','other','y','Y','hash','friends','everyone',?)`, time.Now().UTC())
			room, err := s.Prepare(tenantshared.WithTenant(e.ctx, "other"), "x", "y")
			if err != nil || room == "" {
				t.Fatal(room, err)
			}
			if ok, code := s.IsCallAllowed(e.ctx, "other", "x", room); !ok {
				t.Fatal(code)
			}
			if ok, code := s.IsCallAllowed(e.ctx, "default", "x", room); ok || code != "NOT_FOUND" {
				t.Fatal("tenant fallback", ok, code)
			}
			if _, err := s.Prepare(e.ctx, "x", "y"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal("prepare tenant fallback", err)
			}
			a, b := strings.Repeat("l", 64), strings.Repeat("m", 64)
			for i, id := range []string{a, b} {
				e.exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,'Long','hash','friends','everyone',?)`, id, fmt.Sprintf("long%d", i), time.Now().UTC())
			}
			room, err = s.Prepare(e.ctx, a, b)
			if err != nil || len(room) != 67 {
				t.Fatal("hashed room", room, err)
			}
			if same, err := dmRoomID(e, a, b); err != nil || room != same {
				t.Fatal("hash differs from chat", same, err)
			}
			if ok, code := s.IsCallAllowed(e.ctx, "default", a, room); !ok {
				t.Fatal(code)
			}
		})
	}
}
