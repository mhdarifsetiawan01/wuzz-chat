package connection_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func dmRoom(t *testing.T, e *followEnv, a, b string) string {
	t.Helper()
	room, err := store.NewSQLUserStore(e.ms.DB(), e.ms.DriverName()).GetOrCreateDirectConversation(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return room
}
func dmMsg(id, room, actor string) store.StoredMessage {
	return store.StoredMessage{TenantID: "default", ID: id, RoomID: room, FromID: actor, Nickname: actor, Content: "e2ee:v1:opaque", Timestamp: time.Now().UTC()}
}
func dmSave(t *testing.T, e *followEnv, id, room, actor string) {
	t.Helper()
	ok, err := e.ms.SaveWithResult(dmMsg(id, room, actor))
	if err != nil || !ok {
		t.Fatalf("save %s: %v %v", id, ok, err)
	}
}
func dmPerm(t *testing.T, e *followEnv, room, actor, want string) {
	t.Helper()
	var got string
	if err := e.ms.DB().QueryRow(e.query(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id=?`), room, actor).Scan(&got); err != nil || got != want {
		t.Fatalf("permission %s %s = %s want %s (%v)", room, actor, got, want, err)
	}
}
func dmDenied(t *testing.T, e *followEnv, id, room, actor string, want error) {
	t.Helper()
	ok, err := e.ms.SaveWithResult(dmMsg(id, room, actor))
	if ok || !errors.Is(err, want) {
		t.Fatalf("denied %s = %v %v want %v", id, ok, err, want)
	}
}

func TestDMContactLifecycle(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			room := dmRoom(t, e, "a", "b")
			us := store.NewSQLUserStore(e.ms.DB(), driver)
			var events []store.ContactEvent
			e.ms.ConfigureDMContactPolicy(true, func(ev store.ContactEvent) {
				// Querying the committed change is safe from this callback (no tx/pool lock held).
				if ev.TenantID != "default" {
					t.Error("event tenant")
				}
				events = append(events, ev)
			})
			e.exec(`UPDATE users SET dm_privacy='friends' WHERE id='b'`)
			dmDenied(t, e, "denied", room, "a", store.ErrContactRestricted)
			dmPerm(t, e, room, "a", "unopened")
			dmPerm(t, e, room, "b", "unopened")
			if e.ms.CanSendContactTyping(e.ctx, "default", room, "b") {
				t.Fatal("typing initiated empty DM")
			}
			dmSave(t, e, "first", room, "b") // A allows everyone, both sides open atomically.
			dmPerm(t, e, room, "a", "allowed")
			dmPerm(t, e, room, "b", "allowed")
			if !e.ms.CanSendContactTyping(e.ctx, "default", room, "a") {
				t.Fatal("open typing denied")
			}
			before := len(events)
			if err := e.ms.ClearOwnConversation(e.ctx, "default", room, "b"); err != nil {
				t.Fatal(err)
			}
			if len(events) != before+1 || events[len(events)-1].UserID != "b" || events[len(events)-1].ClearedAt.IsZero() {
				t.Fatalf("clear events %+v", events)
			}
			dmPerm(t, e, room, "b", "allowed")
			list, err := us.GetUserConversations("b")
			if err != nil || len(list) != 0 {
				t.Fatalf("clear list: %+v %v", list, err)
			}
			afterClear := dmMsg("after-clear", room, "a")
			afterClear.Timestamp = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			if ok, err := e.ms.SaveWithResult(afterClear); err != nil || !ok {
				t.Fatal("server cutoff timestamp", ok, err)
			}
			history, err := e.ms.GetRoomHistoryForUser(room, "b", 50)
			if err != nil || len(history) != 1 || history[0].ID != "after-clear" {
				t.Fatalf("history after clear: %+v %v", history, err)
			}
			history, err = e.ms.GetRoomHistoryForUser(room, "a", 50)
			if err != nil || len(history) != 2 {
				t.Fatalf("peer history: %d %v", len(history), err)
			}
			list, err = us.GetUserConversations("b")
			if err != nil || len(list) != 1 {
				t.Fatalf("new message list: %+v %v", list, err)
			}
			if err = e.ms.RevokeReplyPermission(e.ctx, "default", room, "b"); err != nil {
				t.Fatal(err)
			}
			before = len(events)
			if err = e.ms.RevokeReplyPermission(e.ctx, "default", room, "b"); err != nil || len(events) != before {
				t.Fatal("revoke retry emitted event", err)
			}
			dmPerm(t, e, room, "b", "revoked")
			dmPerm(t, e, room, "a", "allowed")
			dmDenied(t, e, "after-revoke", room, "a", store.ErrContactRestricted)
			if e.ms.CanSendContactTyping(e.ctx, "default", room, "a") {
				t.Fatal("revoked typing")
			}
			// Retry of B's previously saved first message must not restore B's permission.
			ok, err := e.ms.SaveWithResult(dmMsg("first", room, "b"))
			if err != nil || ok {
				t.Fatal("scoped retry", ok, err)
			}
			dmPerm(t, e, room, "b", "revoked")
			if len(events) != before {
				t.Fatal("retry event")
			}
			e.exec(`UPDATE users SET dm_privacy='everyone' WHERE id='b'`)
			dmSave(t, e, "rule-allows", room, "a")
			dmPerm(t, e, room, "b", "revoked")
			if e.ms.CanSendContactTyping(e.ctx, "default", room, "a") {
				t.Fatal("opener rule cannot permit typing")
			}
			// Editing, receipts and deleting content are independent of permission.
			if _, err = e.ms.EditMessage("rule-allows", "a", "e2ee:v1:edited"); err != nil {
				t.Fatal(err)
			}
			if _, err = e.ms.UpdateMessageStatusForUser("rule-allows", room, "b", "read"); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, room, "b", "revoked")
			if _, err = e.ms.DeleteMessage("rule-allows", "a", true); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, room, "b", "revoked")
			dmSave(t, e, "restore-by-owner", room, "b")
			dmPerm(t, e, room, "b", "allowed")
			dmSave(t, e, "reply", room, "a")
			// Existing persisted ID cannot authorize a different room or sender.
			other := dmRoom(t, e, "a", "c")
			dmDenied(t, e, "first", other, "a", store.ErrMessageScope)
			dmDenied(t, e, "first", room, "a", store.ErrMessageScope)
			forged := dmMsg("forged-tenant", room, "a")
			forged.TenantID = "other"
			if ok, err = e.ms.SaveWithResult(forged); ok || !errors.Is(err, store.ErrContactRoom) {
				t.Fatal("forged tenant", ok, err)
			}
		})
	}
}

func TestDMContactHistoryRulesAndRoomValidation(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			room := dmRoom(t, e, "a", "b")
			// Historical message survives deleted/clear markers; it cannot trigger fresh two-way opening.
			old := dmMsg("historical", room, "b")
			old.IsDeleted = true
			old.DeletedForUsers = `["a"]`
			if err := e.ms.Save(old); err != nil {
				t.Fatal(err)
			}
			e.exec(`UPDATE conversation_members SET reply_permission='unopened' WHERE conversation_id=?`, room)
			e.ms.ConfigureDMContactPolicy(true, nil)
			dmSave(t, e, "historic-rule", room, "a")
			dmPerm(t, e, room, "a", "allowed")
			dmPerm(t, e, room, "b", "unopened")
			dmSave(t, e, "historic-owner", room, "b")
			dmPerm(t, e, room, "b", "allowed")
			// A one-way backfill lets B reply to A, while A must satisfy B's opener policy.
			e.exec(`UPDATE conversation_members SET reply_permission='unopened' WHERE conversation_id=? AND user_id='b'`, room)
			e.exec(`UPDATE users SET dm_privacy='followers' WHERE id='b'`)
			dmDenied(t, e, "not-follower", room, "a", store.ErrContactRestricted)
			e.private("b", true)
			e.mutate("a", "b", "follow") // pending is insufficient
			dmDenied(t, e, "pending-follower", room, "a", store.ErrContactRestricted)
			r, err := e.svc.Status(e.ctx, "a", "b")
			if err != nil {
				t.Fatal(err)
			}
			e.review("b", r.OutgoingRequestID, "accept")
			dmSave(t, e, "accepted-follower", room, "a")
			dmPerm(t, e, room, "b", "unopened")
			// Bad/NULL settings fail closed when there is no reply exception.
			e.exec(`UPDATE users SET dm_privacy=NULL WHERE id='b'`)
			dmDenied(t, e, "null-privacy", room, "a", store.ErrContactUnavailable)
			// Self-chat retains its existing canonical room and never grants peer permission.
			self := dmRoom(t, e, "a", "a")
			dmSave(t, e, "self", self, "a")
			dmPerm(t, e, self, "a", "unopened")
			if err = e.ms.RevokeReplyPermission(e.ctx, "default", self, "a"); !errors.Is(err, store.ErrContactRoom) {
				t.Fatal("self revoke", err)
			}
			e.exec(`INSERT INTO conversations(id,tenant_id,type,title,created_at,updated_at) VALUES('grp_dmtest','default','group','G',?,?)`, time.Now().UTC(), time.Now().UTC())
			e.exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES('grp_dmtest','a',?)`, time.Now().UTC())
			dmSave(t, e, "group", "grp_dmtest", "a")
			if !e.ms.CanSendContactTyping(e.ctx, "default", "grp_dmtest", "a") {
				t.Fatal("group typing")
			}
			if err = e.ms.RevokeReplyPermission(e.ctx, "default", "grp_dmtest", "a"); !errors.Is(err, store.ErrContactRoom) {
				t.Fatal("group revoke", err)
			}
			dmDenied(t, e, "outsider", room, "c", store.ErrContactRoom)
			e.exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?, 'c', ?)`, room, time.Now().UTC())
			dmDenied(t, e, "three-members", room, "a", store.ErrContactRoom)
			e.exec(`DELETE FROM conversation_members WHERE conversation_id=? AND user_id='c'`, room)
			e.exec(`DELETE FROM conversation_members WHERE conversation_id=? AND user_id='b'`, room)
			e.exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?,'x',?)`, room, time.Now().UTC())
			dmDenied(t, e, "foreign-member", room, "a", store.ErrContactRoom)
			e.exec(`DELETE FROM conversation_members WHERE conversation_id=? AND user_id='x'`, room)
			e.exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?,'b',?)`, room, time.Now().UTC())
			e.exec(`UPDATE users SET username='deleted_b',password_hash='' WHERE id='b'`)
			dmDenied(t, e, "tombstone", room, "a", store.ErrContactRoom)
		})
	}
}

func TestDMContactForwardAtomicAndFailure(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			source := dmRoom(t, e, "a", "b")
			allowed := dmRoom(t, e, "a", "c")
			denied := dmRoom(t, e, "a", "d")
			e.ms.ConfigureDMContactPolicy(true, nil)
			dmSave(t, e, "source", source, "a")
			e.exec(`UPDATE users SET dm_privacy='friends' WHERE id='d'`)
			msgs, err := e.ms.ForwardMessageForTenant("default", "source", "a", "A", []string{allowed, denied}, "")
			if !errors.Is(err, store.ErrContactRestricted) || len(msgs) != 0 {
				t.Fatalf("partial forward %v %v", msgs, err)
			}
			e.count(`SELECT COUNT(*) FROM messages WHERE is_forwarded=TRUE`, 0)
			dmPerm(t, e, allowed, "a", "unopened")
			dmPerm(t, e, allowed, "c", "unopened")
			// A DB insert failure must also roll permission updates back, without notifying.
			var notifications atomic.Int32
			e.ms.ConfigureDMContactPolicy(true, func(store.ContactEvent) { notifications.Add(1) })
			if driver == "postgres" {
				e.exec(`CREATE FUNCTION fail_dm_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.id='fail' THEN RAISE EXCEPTION 'test failure'; END IF; RETURN NEW; END $$`)
				e.exec(`CREATE TRIGGER fail_dm_insert BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION fail_dm_insert()`)
			} else {
				e.exec(`CREATE TRIGGER fail_dm_insert BEFORE INSERT ON messages WHEN NEW.id='fail' BEGIN SELECT RAISE(ABORT,'test failure'); END`)
			}
			if ok, err := e.ms.SaveWithResult(dmMsg("fail", allowed, "a")); ok || err == nil {
				t.Fatal("expected insert failure")
			}
			dmPerm(t, e, allowed, "a", "unopened")
			dmPerm(t, e, allowed, "c", "unopened")
			if notifications.Load() != 0 {
				t.Fatal("event before commit")
			}
			e.exec(`UPDATE users SET dm_privacy='everyone' WHERE id='d'`)
			msgs, err = e.ms.ForwardMessageForTenant("default", "source", "a", "A", []string{allowed, denied, allowed}, "")
			if err != nil || len(msgs) != 2 {
				t.Fatalf("forward %v %v", msgs, err)
			}
			for _, m := range msgs {
				if m.Content != "e2ee:v1:opaque" || !m.IsForwarded {
					t.Fatal("payload changed", m)
				}
			}
			dmPerm(t, e, allowed, "c", "allowed")
			dmPerm(t, e, denied, "d", "allowed")
			if err = e.ms.ClearOwnConversation(e.ctx, "default", source, "a"); err != nil {
				t.Fatal(err)
			}
			if _, err = e.ms.ForwardMessageForTenant("default", "source", "a", "A", []string{allowed}, ""); !errors.Is(err, store.ErrContactRoom) {
				t.Fatal("cleared source", err)
			}
			if _, err = e.ms.ForwardMessageForTenant("other", msgs[0].ID, "a", "A", []string{source}, ""); !errors.Is(err, store.ErrContactRoom) {
				t.Fatal("wrong transport tenant", err)
			}
		})
	}
}

func TestDMContactConcurrentSendRevokeBlockRetry(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			room := dmRoom(t, e, "a", "b")
			e.ms.ConfigureDMContactPolicy(true, nil)
			dmSave(t, e, "first", room, "b")
			e.exec(`UPDATE users SET dm_privacy='friends' WHERE id='b'`)
			for i := 0; i < 8; i++ {
				e.exec(`UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=?`, room)
				start := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(2)
				var sendErr, revokeErr error
				go func() {
					defer wg.Done()
					<-start
					_, sendErr = e.ms.SaveWithResult(dmMsg(fmt.Sprintf("race-send-%d", i), room, "a"))
				}()
				go func() {
					defer wg.Done()
					<-start
					revokeErr = e.ms.RevokeReplyPermission(context.Background(), "default", room, "b")
				}()
				close(start)
				wg.Wait()
				if revokeErr != nil || sendErr != nil && !errors.Is(sendErr, store.ErrContactRestricted) {
					t.Fatal("race", sendErr, revokeErr)
				}
				dmPerm(t, e, room, "b", "revoked")
				dmPerm(t, e, room, "a", "allowed")
				dmDenied(t, e, fmt.Sprintf("after-%d", i), room, "a", store.ErrContactRestricted)
			}
			// Two concurrent retries insert once, and revoke after commit remains effective.
			var inserted atomic.Int32
			var wg sync.WaitGroup
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					ok, err := e.ms.SaveWithResult(dmMsg("same-retry", room, "b"))
					if err != nil {
						t.Error(err)
					}
					if ok {
						inserted.Add(1)
					}
				}()
			}
			wg.Wait()
			if inserted.Load() != 1 {
				t.Fatal("duplicate insert", inserted.Load())
			}
			for i := 0; i < 8; i++ {
				if i > 0 {
					e.mutate("b", "a", "unblock")
				}
				start := make(chan struct{})
				wg.Add(2)
				var sendErr, blockErr error
				go func() {
					defer wg.Done()
					<-start
					_, sendErr = e.ms.SaveWithResult(dmMsg(fmt.Sprintf("block-send-%d", i), room, "a"))
				}()
				go func() { defer wg.Done(); <-start; _, blockErr = e.svc.Mutate(e.ctx, "b", "a", "block") }()
				close(start)
				wg.Wait()
				if blockErr != nil || sendErr != nil && !errors.Is(sendErr, store.ErrContactRestricted) {
					t.Fatal("block race", sendErr, blockErr)
				}
				dmPerm(t, e, room, "a", "revoked")
				dmPerm(t, e, room, "b", "revoked")
				dmDenied(t, e, fmt.Sprintf("post-block-%d", i), room, "b", store.ErrContactRestricted)
			}
			e.mutate("b", "a", "unblock")
			dmDenied(t, e, "after-unblock", room, "a", store.ErrContactRestricted)
		})
	}
}

func TestDMContactRevokeFailureAndSystem(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			room := dmRoom(t, e, "a", "b")
			var events atomic.Int32
			e.ms.ConfigureDMContactPolicy(true, func(store.ContactEvent) { events.Add(1) })
			// A persisted server event, an empty send and an unused room do not open a DM.
			server := dmMsg("system", room, "server")
			if err := e.ms.Save(server); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, room, "a", "unopened")
			dmPerm(t, e, room, "b", "unopened")
			empty := dmMsg("empty", room, "a")
			empty.Content = ""
			if ok, err := e.ms.SaveWithResult(empty); ok || !errors.Is(err, store.ErrContactRestricted) {
				t.Fatal("empty send", ok, err)
			}
			if events.Load() != 0 {
				t.Fatal("system/empty opened permission")
			}
			// A real attachment message counts, its upload alone did not create a message.
			attachment := dmMsg("attachment", room, "a")
			attachment.Content = ""
			attachment.MediaURL = "https://media.example/file"
			attachment.MediaType = "image"
			if ok, err := e.ms.SaveWithResult(attachment); err != nil || !ok {
				t.Fatal("attachment", ok, err)
			}
			dmPerm(t, e, room, "a", "allowed")
			dmPerm(t, e, room, "b", "allowed")
			events.Store(0)
			if driver == "postgres" {
				e.exec(`CREATE FUNCTION fail_dm_revoke() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reply_permission='revoked' THEN RAISE EXCEPTION 'test failure'; END IF; RETURN NEW; END $$`)
				e.exec(`CREATE TRIGGER fail_dm_revoke BEFORE UPDATE ON conversation_members FOR EACH ROW EXECUTE FUNCTION fail_dm_revoke()`)
			} else {
				e.exec(`CREATE TRIGGER fail_dm_revoke BEFORE UPDATE ON conversation_members WHEN NEW.reply_permission='revoked' BEGIN SELECT RAISE(ABORT,'test failure'); END`)
			}
			if err := e.ms.RevokeReplyPermission(e.ctx, "default", room, "b"); err == nil {
				t.Fatal("expected failed revoke")
			}
			dmPerm(t, e, room, "b", "allowed")
			if events.Load() != 0 {
				t.Fatal("failed revoke notification")
			}
			e.count(`SELECT COUNT(*) FROM messages`, 2)
			// clear has its own transaction and still never updates reply_permission.
			if err := e.ms.ClearOwnConversation(e.ctx, "default", room, "b"); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, room, "b", "allowed")
		})
	}
}
