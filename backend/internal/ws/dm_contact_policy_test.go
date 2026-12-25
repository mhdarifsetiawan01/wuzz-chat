package ws

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type contactBrokerSpy struct {
	*broker.InMemoryBroker
	calls atomic.Int32
}

func (b *contactBrokerSpy) Publish(ctx context.Context, channel string, data []byte) error {
	b.calls.Add(1)
	return nil
}

type contactPushSpyStore struct {
	store.UserStore
	calls atomic.Int32
}

func (s *contactPushSpyStore) GetConversationMemberIDs(room string) ([]string, error) {
	s.calls.Add(1)
	return nil, nil
}

func TestDMContactSocketEnforcement(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "dm.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), "sqlite")
	for _, id := range []string{"a", "b"} {
		if _, err = ms.DB().Exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,?, 'hash','everyone','friends',?)`, id, id, id, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	room, err := us.GetOrCreateDirectConversation("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	ms.ConfigureDMContactPolicy(true, nil)
	h := NewHub(store.NewMemoryClientStore(), ms)
	h.SetRoomAuth(us)
	a, b := newTypingTestClient(h, "a", "default", "A"), newTypingTestClient(h, "b", "default", "B")
	for _, c := range []*Client{a, b} {
		h.Register(c)
		h.JoinRoom(c, room)
	}
	drain := func() {
		for _, c := range []*Client{a, b} {
			for len(c.send) > 0 {
				<-c.send
			}
		}
	}
	drain()
	// Push's recipient lookup and broker publication expose all post-save side effects.
	ps := &contactPushSpyStore{UserStore: us}
	h.SetPushService(push.NewService(ps))
	bs := &contactBrokerSpy{InMemoryBroker: broker.NewInMemoryBroker()}
	h.SetBroker(bs)
	if _, err = ms.DB().Exec(`UPDATE users SET dm_privacy='friends' WHERE id='b'`); err != nil {
		t.Fatal(err)
	}
	a.onTyping(Message{Type: TypeTyping, Room: room})
	if len(b.send) > 0 || bs.calls.Load() != 0 {
		t.Fatal("typing contacted unopened peer")
	}
	a.onMessage(Message{Type: TypeMessage, ID: "blocked-rule", RequestID: "r1", Room: room, Content: "opaque"})
	if len(b.send) != 0 || bs.calls.Load() != 0 {
		t.Fatal("denied message fanout")
	}
	var code string
	for len(a.send) > 0 {
		m := <-a.send
		if m.Type == TypeAck {
			code = m.Code
			if m.Status != "error" {
				t.Fatal(m)
			}
		}
	}
	if code != "CONTACT_RESTRICTED" {
		t.Fatal("ack code", code)
	}
	// B initiates successfully; then a fresh query, despite the connected socket, enforces revoke.
	b.onMessage(Message{Type: TypeMessage, ID: "first", RequestID: "r2", Room: room, Content: "e2ee:v1:opaque", ReplyTo: &ReplyTarget{ID: "q", Content: "e2ee:v1:preview"}})
	if len(a.send) != 1 {
		t.Fatal("first message delivery", len(a.send))
	}
	m := <-a.send
	if m.Content != "e2ee:v1:opaque" || m.ReplyTo.Content != "e2ee:v1:preview" {
		t.Fatal("payload changed", m)
	}
	drain()
	calls := bs.calls.Load()
	if err = ms.RevokeReplyPermission(context.Background(), "default", room, "b"); err != nil {
		t.Fatal(err)
	}
	a.onTyping(Message{Type: TypeTyping, Room: room})
	if len(b.send) > 0 {
		t.Fatal("typing after revoke")
	}
	// Cache entry from B's successful message cannot ACK another sender's same ID.
	a.onMessage(Message{Type: TypeMessage, ID: "first", RequestID: "collision", Room: room, Content: "different"})
	var conflict bool
	for len(a.send) > 0 {
		m := <-a.send
		if m.Type == TypeAck && m.Code == "MESSAGE_SCOPE_CONFLICT" {
			conflict = true
		}
	}
	if !conflict {
		t.Fatal("unscoped cache retry")
	}
	// Valid retry of B's first message does not fanout, push or reopen B.
	b.onMessage(Message{Type: TypeMessage, ID: "first", RequestID: "retry", Room: room, Content: "e2ee:v1:opaque"})
	drain()
	var permission string
	_ = ms.DB().QueryRow(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id='b'`, room).Scan(&permission)
	if permission != "revoked" || bs.calls.Load() != calls {
		t.Fatal("retry changed permission or published", permission)
	}
	// Block after both sockets are connected is checked at the final insert.
	follows := connection.NewFollowService(connectioninfra.NewSQLConnectionRepository(ms.DB(), "sqlite"), config.ConfigConnection{})
	if _, err = follows.Mutate(context.Background(), "b", "a", "block"); err != nil {
		t.Fatal(err)
	}
	a.onMessage(Message{Type: TypeMessage, ID: "socket-block", RequestID: "r3", Room: room, Content: "opaque"})
	if len(b.send) != 0 || bs.calls.Load() != calls {
		t.Fatal("block bypassed connected socket")
	}
	drain()
	// Raw BroadcastRoom callers must also persist successfully before local/cluster fanout.
	h.BroadcastRoom(room, Message{Type: TypeMessage, ID: "raw-block", From: "a", Room: room, Content: "opaque", TenantID: "default", Timestamp: time.Now().UTC()}, a.SessionKey)
	if len(b.send) != 0 || bs.calls.Load() != calls {
		t.Fatal("raw broadcast bypassed persistence")
	}
	// Observe the one successful push dispatch, then establish no extra dispatch after rejection/retry.
	deadline := time.Now().Add(time.Second)
	for ps.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if ps.calls.Load() != 1 {
		t.Fatal("push dispatch count", ps.calls.Load())
	}
}

func TestDMContactBroadcastFailureHasNoFanout(t *testing.T) {
	ms := &failingMessageStore{MemoryMessageStore: store.NewMemoryMessageStore(), failSave: true}
	h := NewHub(store.NewMemoryClientStore(), ms)
	receiver := newTypingTestClient(h, "receiver", "default", "Receiver")
	h.Register(receiver)
	h.JoinRoom(receiver, "room")
	for len(receiver.send) > 0 {
		<-receiver.send
	}
	b := &contactBrokerSpy{InMemoryBroker: broker.NewInMemoryBroker()}
	h.SetBroker(b)
	ps := &contactPushSpyStore{}
	h.SetPushService(push.NewService(ps))
	h.BroadcastRoom("room", Message{Type: TypeMessage, ID: "failed", From: "sender", Room: "room", Content: "x"}, "sender")
	if len(receiver.send) != 0 || b.calls.Load() != 0 || ps.calls.Load() != 0 {
		t.Fatal("failed save emitted fanout/push")
	}
}
