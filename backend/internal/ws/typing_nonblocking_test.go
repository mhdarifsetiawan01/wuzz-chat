package ws

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type slowTypingMessageStore struct {
	*store.MemoryMessageStore
	delay     time.Duration
	callCount atomic.Int32
	started   chan struct{}
	release   chan struct{}
}

func (s *slowTypingMessageStore) DMContactPolicyEnabled() bool { return true }

func (s *slowTypingMessageStore) CanSendContactTyping(ctx context.Context, tenant, room, actor string) bool {
	if s.callCount.Add(1) == 1 && s.started != nil {
		close(s.started)
	}
	if s.release != nil {
		<-s.release
	} else if s.delay > 0 {
		time.Sleep(s.delay)
	}
	return true
}

type spyRoomAuth struct {
	inner        RoomAuthorizationChecker
	inConvCalls  atomic.Int32
	expiredCalls atomic.Int32
}

func (s *spyRoomAuth) GetConversationMemberUsernames(roomID string) ([]string, error) {
	if s.inner == nil {
		return nil, nil
	}
	return s.inner.GetConversationMemberUsernames(roomID)
}

func (s *spyRoomAuth) IsUserInConversation(conversationID, userID string) (bool, error) {
	s.inConvCalls.Add(1)
	if s.inner == nil {
		return true, nil
	}
	return s.inner.IsUserInConversation(conversationID, userID)
}

func (s *spyRoomAuth) IsConversationExpired(conversationID string) bool {
	s.expiredCalls.Add(1)
	if s.inner == nil {
		return false
	}
	return s.inner.IsConversationExpired(conversationID)
}

func TestReadPumpTyping_NonBlockingAndCoalesced(t *testing.T) {
	ms := &slowTypingMessageStore{
		MemoryMessageStore: store.NewMemoryMessageStore(),
		started:            make(chan struct{}),
		release:            make(chan struct{}),
	}
	h := NewHub(store.NewMemoryClientStore(), ms)
	a := newTypingTestClient(h, "a", "default", "A")
	b := newTypingTestClient(h, "b", "default", "B")
	h.Register(a)
	h.Register(b)
	h.JoinRoom(a, "dm_default_a_b")
	h.JoinRoom(b, "dm_default_a_b")
	for len(a.send) > 0 {
		<-a.send
	}
	for len(b.send) > 0 {
		<-b.send
	}

	start := time.Now()
	// 1. ReadPump dispatches typing asynchronously without blocking.
	a.handleMessageWithMode(Message{Type: TypeTyping, Room: "dm_default_a_b"}, true)
	// Wait until the first async typing check has entered CanSendContactTyping.
	select {
	case <-ms.started:
	case <-time.After(time.Second):
		t.Fatal("async typing goroutine did not start")
	}
	// 2. Overlapping typing burst while in-flight is coalesced (dropped, no second goroutine).
	a.handleMessageWithMode(Message{Type: TypeTyping, Room: "dm_default_a_b"}, true)

	// 3. Immediately process TypeMessage while typing is STILL blocked in CanSendContactTyping!
	a.handleMessageWithMode(Message{
		Type:      TypeMessage,
		ID:        "msg-fast-1",
		RequestID: "req-fast-1",
		Room:      "dm_default_a_b",
		Content:   "halo cepat",
	}, true)

	elapsed := time.Since(start)
	if elapsed > 200*time.Millisecond {
		t.Fatalf("TypeMessage was blocked by in-flight typing: elapsed=%v", elapsed)
	}

	// Verify sender got receipt+ack and peer got the message BEFORE typing even finished.
	var gotAck bool
	for len(a.send) > 0 {
		m := <-a.send
		if m.Type == TypeAck && m.RequestID == "req-fast-1" && m.Status == "ok" {
			gotAck = true
		}
	}
	if !gotAck {
		t.Fatal("expected immediate ACK for TypeMessage while typing was still in-flight")
	}
	var gotMsg bool
	for len(b.send) > 0 {
		m := <-b.send
		if m.Type == TypeMessage && m.ID == "msg-fast-1" {
			gotMsg = true
		}
	}
	if !gotMsg {
		t.Fatal("expected peer to receive TypeMessage while typing was still in-flight")
	}

	// Release slow typing and verify only 1 call occurred (coalesced) and peer gets typing event.
	close(ms.release)
	deadline := time.Now().Add(time.Second)
	var gotTyping bool
	for !gotTyping && time.Now().Before(deadline) {
		select {
		case m := <-b.send:
			if m.Type == TypeTyping {
				gotTyping = true
			}
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	if !gotTyping {
		t.Fatal("expected peer to receive typing event after async completion")
	}
	if calls := ms.callCount.Load(); calls != 1 {
		t.Fatalf("expected coalesced typing call count=1, got %d", calls)
	}
}

func TestDMTyping_SkipsRedundantRoomAuthWhenPolicyActive(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "dm_typing.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), "sqlite")
	now := time.Now().UTC()
	for _, id := range []string{"a", "b", "outsider"} {
		if _, err := ms.DB().Exec(
			`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,?, 'hash','everyone','friends',?)`,
			id, id, id, now,
		); err != nil {
			t.Fatal(err)
		}
	}
	room, err := us.GetOrCreateDirectConversation("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(`UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=?`, room); err != nil {
		t.Fatal(err)
	}
	ms.ConfigureDMContactPolicy(true, nil)

	spyAuth := &spyRoomAuth{inner: us}
	h := NewHub(store.NewMemoryClientStore(), ms)
	h.SetRoomAuth(spyAuth)
	a := newTypingTestClient(h, "a", "default", "A")
	b := newTypingTestClient(h, "b", "default", "B")
	outsider := newTypingTestClient(h, "outsider", "default", "Out")
	h.Register(a)
	h.Register(b)
	h.Register(outsider)
	h.JoinRoom(a, room)
	h.JoinRoom(b, room)
	for len(b.send) > 0 {
		<-b.send
	}
	spyAuth.inConvCalls.Store(0)

	// Valid DM typing: must NOT call IsUserInConversation (handled inside CanSendContactTyping).
	a.onTyping(Message{Type: TypeTyping, Room: room})
	if spyAuth.inConvCalls.Load() != 0 {
		t.Fatalf("expected 0 IsUserInConversation calls for DM typing with active policy, got %d", spyAuth.inConvCalls.Load())
	}
	if len(b.send) != 1 {
		t.Fatalf("expected peer to receive typing event, got %d", len(b.send))
	}
	<-b.send

	// Outsider DM typing: still denied fail-closed with 0 IsUserInConversation calls.
	outsider.onTyping(Message{Type: TypeTyping, Room: room})
	if spyAuth.inConvCalls.Load() != 0 {
		t.Fatalf("expected 0 IsUserInConversation calls for outsider DM typing, got %d", spyAuth.inConvCalls.Load())
	}
	if len(b.send) != 0 {
		t.Fatal("outsider typing leaked to room")
	}
}

func TestDMMessage_SkipsRedundantPreSaveGatesAndEnforcesOutsider(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "dm_gates.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), "sqlite")
	now := time.Now().UTC()
	for _, id := range []string{"a", "b", "outsider"} {
		if _, err := ms.DB().Exec(
			`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,?, 'hash','everyone','friends',?)`,
			id, id, id, now,
		); err != nil {
			t.Fatal(err)
		}
	}
	room, err := us.GetOrCreateDirectConversation("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	ms.ConfigureDMContactPolicy(true, nil)

	spyAuth := &spyRoomAuth{inner: us}
	h := NewHub(store.NewMemoryClientStore(), ms)
	h.SetRoomAuth(spyAuth)
	a := newTypingTestClient(h, "a", "default", "A")
	b := newTypingTestClient(h, "b", "default", "B")
	outsider := newTypingTestClient(h, "outsider", "default", "Out")
	h.Register(a)
	h.Register(b)
	h.Register(outsider)
	h.JoinRoom(a, room)
	h.JoinRoom(b, room)
	for len(a.send) > 0 {
		<-a.send
	}
	for len(b.send) > 0 {
		<-b.send
	}
	spyAuth.inConvCalls.Store(0)
	spyAuth.expiredCalls.Store(0)

	// 1. Valid DM message: 0 IsUserInConversation + 0 IsConversationExpired calls, message delivered.
	a.onMessage(Message{Type: TypeMessage, ID: "dm-fast-1", RequestID: "req-1", Room: room, Content: "halo"})
	if spyAuth.inConvCalls.Load() != 0 {
		t.Fatalf("expected 0 IsUserInConversation calls on DM message, got %d", spyAuth.inConvCalls.Load())
	}
	if spyAuth.expiredCalls.Load() != 0 {
		t.Fatalf("expected 0 IsConversationExpired calls on DM message, got %d", spyAuth.expiredCalls.Load())
	}
	if len(b.send) != 1 {
		t.Fatalf("expected peer to receive DM message, got %d", len(b.send))
	}
	<-b.send

	// 2. Outsider DM message: 0 pre-save gate calls, still rejected atomically by saveContactMessages with error ACK & 0 fanout.
	outsider.onMessage(Message{Type: TypeMessage, ID: "dm-out-1", RequestID: "req-out", Room: room, Content: "intruder"})
	if spyAuth.inConvCalls.Load() != 0 || spyAuth.expiredCalls.Load() != 0 {
		t.Fatalf("expected 0 pre-save gate calls for outsider DM, got inConv=%d expired=%d", spyAuth.inConvCalls.Load(), spyAuth.expiredCalls.Load())
	}
	if len(b.send) != 0 {
		t.Fatal("outsider message leaked to peer")
	}
	var gotErrAck bool
	for len(outsider.send) > 0 {
		m := <-outsider.send
		if m.Type == TypeAck && m.RequestID == "req-out" && m.Status == "error" {
			gotErrAck = true
		}
	}
	if !gotErrAck {
		t.Fatal("expected error ACK for outsider DM message")
	}
}
