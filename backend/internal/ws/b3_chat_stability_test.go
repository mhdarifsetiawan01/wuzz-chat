package ws

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type failingMessageStore struct {
	*store.MemoryMessageStore
	failSave bool
}

func (f *failingMessageStore) Save(msg store.StoredMessage) error {
	if f.failSave {
		return errors.New("db connection timeout")
	}
	return f.MemoryMessageStore.Save(msg)
}

func (f *failingMessageStore) SaveWithResult(msg store.StoredMessage) (bool, error) {
	if f.failSave {
		return false, errors.New("db connection timeout")
	}
	return f.MemoryMessageStore.SaveWithResult(msg)
}

func TestB3_IsPeerOnline_ComparesUserIDNotSessionKey(t *testing.T) {
	hub := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())

	c1 := &Client{
		ID:         "user-alice",
		DeviceID:   "dev-1",
		SessionKey: "user-alice:dev-1",
		Nickname:   "Alice",
		TenantID:   "default",
		send:       make(chan Message, 16),
		hub:        hub,
	}
	hub.Register(c1)
	hub.JoinRoom(c1, "dm_default_alice_bob")

	// Kosongkan pesan room_users
	for len(c1.send) > 0 {
		<-c1.send
	}

	// Bob OFFLINE -> initial status WAJIB StatusSent (bukan StatusDelivered!)
	c1.onMessage(Message{
		ID:        "msg-offline-1",
		RequestID: "req-1",
		Type:      TypeMessage,
		Room:      "dm_default_alice_bob",
		Content:   "Halo Bob offline",
	})

	gotReceipt := <-c1.send
	if gotReceipt.Type != TypeReceipt || gotReceipt.Status != StatusSent {
		t.Fatalf("expected StatusSent when peer is offline, got %+v", gotReceipt)
	}
	gotAck := <-c1.send
	if gotAck.Type != TypeAck || gotAck.Status != "ok" {
		t.Fatalf("expected ACK ok, got %+v", gotAck)
	}

	// Sekarang Bob ONLINE -> initial status HARUS StatusDelivered
	c2 := &Client{
		ID:         "user-bob",
		DeviceID:   "dev-2",
		SessionKey: "user-bob:dev-2",
		Nickname:   "Bob",
		TenantID:   "default",
		send:       make(chan Message, 16),
		hub:        hub,
	}
	hub.Register(c2)
	hub.JoinRoom(c2, "dm_default_alice_bob")
	for len(c1.send) > 0 {
		<-c1.send
	}

	c1.onMessage(Message{
		ID:        "msg-online-2",
		RequestID: "req-2",
		Type:      TypeMessage,
		Room:      "dm_default_alice_bob",
		Content:   "Halo Bob online",
	})

	gotReceipt2 := <-c1.send
	if gotReceipt2.Type != TypeReceipt || gotReceipt2.Status != StatusDelivered {
		t.Fatalf("expected StatusDelivered when peer is online, got %+v", gotReceipt2)
	}
}

func TestB3_Unregister_DoesNotEvictNewSameDeviceClient(t *testing.T) {
	hub := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())

	cOld := &Client{
		ID:         "user-alice",
		DeviceID:   "dev-phone",
		SessionKey: "user-alice:dev-phone",
		Nickname:   "Alice",
		TenantID:   "default",
		send:       make(chan Message, 16),
		hub:        hub,
	}
	cNew := &Client{
		ID:         "user-alice",
		DeviceID:   "dev-phone",
		SessionKey: "user-alice:dev-phone",
		Nickname:   "Alice",
		TenantID:   "default",
		send:       make(chan Message, 16),
		hub:        hub,
	}

	hub.Register(cOld)
	hub.Register(cNew)
	hub.JoinRoom(cNew, "dm_room")
	for len(cNew.send) > 0 {
		<-cNew.send
	}

	// Simulasikan defer hub.Unregister(cOld) yang berjalan terlambat setelah reconnect perangkat sama
	hub.Unregister(cOld)

	// cNew HARUS tetap terdaftar dan menerima broadcast!
	hub.mu.RLock()
	curClient := hub.clients["user-alice:dev-phone"]
	curDev := hub.userClients["user-alice"]["dev-phone"]
	hub.mu.RUnlock()
	if curClient != cNew || curDev != cNew {
		t.Fatalf("stale Unregister evicted new same-device client! curClient=%p curDev=%p cNew=%p", curClient, curDev, cNew)
	}

	hub.broadcastLocal("dm_room", Message{
		ID:      "m-after-reconnect",
		Type:    TypeMessage,
		Room:    "dm_room",
		From:    "user-bob",
		Content: "Masuk setelah reconnect",
	}, "user-bob")

	select {
	case msg := <-cNew.send:
		if msg.ID != "m-after-reconnect" {
			t.Fatalf("unexpected msg on cNew: %+v", msg)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("cNew did not receive broadcast (ghost socket!)")
	}
}

func TestB3_OnMessage_DBFailureSendsAckErrorAndAllowsRetry(t *testing.T) {
	fms := &failingMessageStore{
		MemoryMessageStore: store.NewMemoryMessageStore(),
		failSave:           true,
	}
	hub := NewHub(store.NewMemoryClientStore(), fms)

	c1 := &Client{ID: "u1", DeviceID: "d1", SessionKey: "u1:d1", Nickname: "Alice", TenantID: "default", send: make(chan Message, 16), hub: hub}
	c2 := &Client{ID: "u2", DeviceID: "d2", SessionKey: "u2:d2", Nickname: "Bob", TenantID: "default", send: make(chan Message, 16), hub: hub}
	hub.Register(c1)
	hub.Register(c2)
	hub.JoinRoom(c1, "room-fail")
	hub.JoinRoom(c2, "room-fail")
	for len(c1.send) > 0 {
		<-c1.send
	}
	for len(c2.send) > 0 {
		<-c2.send
	}

	// 1. DB gagal -> c1 dapat error + ACK error, c2 TIDAK dapat broadcast, dedup TIDAK terisi
	c1.onMessage(Message{ID: "m-retry-1", RequestID: "req-f1", Type: TypeMessage, Room: "room-fail", Content: "Halo"})

	var gotErrAck bool
	for len(c1.send) > 0 {
		m := <-c1.send
		if m.Type == TypeAck && m.RequestID == "req-f1" && m.Status == "error" {
			gotErrAck = true
		}
	}
	if !gotErrAck {
		t.Fatalf("expected ACK error when DB save fails")
	}
	if len(c2.send) != 0 {
		t.Fatalf("peer must NOT receive broadcast when DB save fails, got %d msgs", len(c2.send))
	}

	// 2. DB pulih -> retry ID yang sama HARUS berhasil disimpan dan di-broadcast!
	fms.failSave = false
	c1.onMessage(Message{ID: "m-retry-1", RequestID: "req-f2", Type: TypeMessage, Room: "room-fail", Content: "Halo"})

	select {
	case m := <-c2.send:
		if m.ID != "m-retry-1" {
			t.Fatalf("expected retried message on peer, got %+v", m)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("peer did not receive retried message after DB recovery")
	}
}

func TestB3_OnReceipt_RejectsRegressionAndSelfReceipt_AndPreservesE2EEReply(t *testing.T) {
	ms := store.NewMemoryMessageStore()
	hub := NewHub(store.NewMemoryClientStore(), ms)

	c1 := &Client{ID: "u1", DeviceID: "d1", SessionKey: "u1:d1", Nickname: "Alice", TenantID: "default", send: make(chan Message, 16), hub: hub}
	c2 := &Client{ID: "u2", DeviceID: "d2", SessionKey: "u2:d2", Nickname: "Bob", TenantID: "default", send: make(chan Message, 16), hub: hub}
	hub.Register(c1)
	hub.Register(c2)
	hub.JoinRoom(c1, "room-rec")
	hub.JoinRoom(c2, "room-rec")
	for len(c1.send) > 0 {
		<-c1.send
	}
	for len(c2.send) > 0 {
		<-c2.send
	}

	longCipher := "e2ee:v1:" + strings.Repeat("A", 650)
	c1.onMessage(Message{
		ID:      "m-rec-1",
		Type:    TypeMessage,
		Room:    "room-rec",
		Content: "balasan",
		ReplyTo: &ReplyTarget{ID: "orig", Nickname: "Bob", Content: longCipher},
	})
	for len(c1.send) > 0 {
		<-c1.send
	}
	gotOnPeer := <-c2.send
	if gotOnPeer.ReplyTo == nil || gotOnPeer.ReplyTo.Content != longCipher {
		t.Fatalf("e2ee reply_to.content must NOT be truncated (got len=%d)", len(gotOnPeer.ReplyTo.Content))
	}

	// Self-receipt oleh pengirim (c1) tidak boleh mengubah status ke read
	c1.onReceipt(Message{ID: "m-rec-1", Type: TypeReceipt, Room: "room-rec", Status: StatusRead})
	hist, _ := ms.GetRoomHistory("room-rec", 10)
	if hist[0].Status == "read" {
		t.Fatalf("sender self-receipt must NOT mark own message as read")
	}

	// Bob menandai read -> sukses
	c2.onReceipt(Message{ID: "m-rec-1", Type: TypeReceipt, Room: "room-rec", Status: StatusRead})
	<-c1.send // consume read receipt

	// Bob mengirim delivered setelah read -> TIDAK boleh downgrade ke delivered maupun broadcast
	c2.onReceipt(Message{ID: "m-rec-1", Type: TypeReceipt, Room: "room-rec", Status: StatusDelivered})
	if len(c1.send) != 0 {
		t.Fatalf("delivered after read must NOT broadcast regression receipt")
	}
	hist2, _ := ms.GetRoomHistory("room-rec", 10)
	if hist2[0].Status != "read" {
		t.Fatalf("status must remain 'read', got %q", hist2[0].Status)
	}

	// Typing 3x tidak boleh menghabiskan kuota pesan
	for i := 0; i < 3; i++ {
		c1.onTyping(Message{Type: TypeTyping, Room: "room-rec"})
	}
	if !c1.allowRateLimit(10, 2*time.Second) {
		t.Fatalf("typing rate limit should be isolated from message rate limit")
	}
}
