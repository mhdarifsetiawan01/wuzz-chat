package ws

import (
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestHub_LeaveRoom_RemovesOnlyTargetClientAndPreservesConnection(t *testing.T) {
	hub := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())

	alice := &Client{
		ID:       "u-alice",
		DeviceID: "dev-alice",
		Nickname: "Alice",
		send:     make(chan Message, 16),
		hub:      hub,
	}
	bob := &Client{
		ID:       "u-bob",
		DeviceID: "dev-bob",
		Nickname: "Bob",
		send:     make(chan Message, 16),
		hub:      hub,
	}

	hub.Register(alice)
	hub.Register(bob)

	roomID := "grp_leave_test_1"
	hub.JoinRoom(alice, roomID)
	hub.JoinRoom(bob, roomID)

	hub.mu.RLock()
	if got := len(hub.rooms[roomID]); got != 2 {
		hub.mu.RUnlock()
		t.Fatalf("expected 2 members in room, got %d", got)
	}
	hub.mu.RUnlock()

	// Bob keluar dari room via LeaveRoom (tanpa disconnect WS)
	hub.LeaveRoom(bob, roomID)

	hub.mu.RLock()
	room := hub.rooms[roomID]
	if len(room) != 1 {
		hub.mu.RUnlock()
		t.Fatalf("expected 1 member remaining in room, got %d", len(room))
	}
	if _, stillInRoom := room[bob.SessionKey]; stillInRoom {
		hub.mu.RUnlock()
		t.Fatalf("bob must not remain in room after LeaveRoom")
	}
	if _, stillRegistered := hub.clients[bob.SessionKey]; !stillRegistered {
		hub.mu.RUnlock()
		t.Fatalf("bob global WS registration must remain intact after per-room LeaveRoom")
	}
	hub.mu.RUnlock()

	if bob.RoomID != "" {
		t.Fatalf("expected bob.RoomID to be cleared, got %q", bob.RoomID)
	}

	// Alice juga keluar -> map room dibersihkan (tidak bocor memori)
	hub.LeaveRoom(alice, roomID)
	hub.mu.RLock()
	if _, exists := hub.rooms[roomID]; exists {
		hub.mu.RUnlock()
		t.Fatalf("expected empty room entry to be deleted from hub.rooms")
	}
	hub.mu.RUnlock()

	// Idempoten: LeaveRoom berulang aman (no panic)
	hub.LeaveRoom(alice, roomID)
	hub.LeaveRoom(nil, roomID)
	hub.LeaveRoom(alice, "")
}
