package ws

import (
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestB4_CallingHardeningAndRealtimePresence(t *testing.T) {
	hub := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())

	alice := &Client{ID: "u-alice", DeviceID: "d1", SessionKey: "u-alice:d1", Nickname: "Alice", TenantID: "default", send: make(chan Message, 32), hub: hub}
	bob := &Client{ID: "u-bob", DeviceID: "d2", SessionKey: "u-bob:d2", Nickname: "Bob", TenantID: "default", send: make(chan Message, 32), hub: hub}

	dmRoom := "dm_default_u-alice_u-bob"

	// 1. IsUserOnline + Presence real-time saat Bob masuk & keluar
	hub.Register(alice)
	hub.JoinRoom(alice, dmRoom)
	for len(alice.send) > 0 {
		<-alice.send
	}
	if hub.IsUserOnline("u-bob", "default") {
		t.Fatalf("expected Bob offline before Register")
	}

	hub.Register(bob)
	if !hub.IsUserOnline("u-bob", "default") {
		t.Fatalf("expected Bob online after Register")
	}
	select {
	case pMsg := <-alice.send:
		if pMsg.Type != TypePresence || pMsg.From != "u-bob" || pMsg.Status != "online" {
			t.Fatalf("expected online presence event for Bob on Alice, got %+v", pMsg)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("timeout waiting for online presence event")
	}

	// 2. Group call_offer harus ditolak
	alice.onCallSignaling(Message{ID: "grp-call", Type: TypeCallOffer, Room: "grp_123", SDP: "v=0"})
	select {
	case errMsg := <-alice.send:
		if errMsg.Type != TypeSystem || !strings.Contains(errMsg.Content, "1-on-1") {
			t.Fatalf("expected group call rejection error, got %+v", errMsg)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("expected rejection error for group call_offer")
	}

	// 3. Large SDP (>3500B) disimpan di ActiveCallState dan dipulihkan saat Bob join (cold-start)
	largeSDP := "v=0\r\n" + strings.Repeat("a=candidate:1 1 UDP 2122252543 192.0.2.1 50000 typ host\r\n", 80)
	alice.onCallSignaling(Message{ID: "call-big-1", Type: TypeCallOffer, Room: dmRoom, SDP: largeSDP})
	bob.onJoin(Message{Type: TypeJoin, Room: dmRoom})
	var recoveredOffer bool
	deadline := time.After(300 * time.Millisecond)
drainBob:
	for {
		select {
		case m := <-bob.send:
			if m.Type == TypeCallOffer && m.ID == "call-big-1" && m.SDP == largeSDP {
				recoveredOffer = true
				break drainBob
			}
		case <-deadline:
			break drainBob
		}
	}
	if !recoveredOffer {
		t.Fatalf("expected cold-start Bob onJoin to recover stripped large SDP offer")
	}

	// 4. Caller disconnect saat ringing -> membersihkan activeCalls dan mengirim TypeCallEnd ke Bob
	hub.Unregister(alice)
	var gotCallEnd, gotOffline bool
	deadline2 := time.After(300 * time.Millisecond)
drainAfterUnreg:
	for !(gotCallEnd && gotOffline) {
		select {
		case m := <-bob.send:
			if m.Type == TypeCallEnd && m.Room == dmRoom {
				gotCallEnd = true
			}
			if m.Type == TypePresence && m.From == "u-alice" && m.Status == "offline" {
				gotOffline = true
			}
		case <-deadline2:
			break drainAfterUnreg
		}
	}
	if !gotCallEnd {
		t.Fatalf("expected TypeCallEnd on Bob when caller disconnects while ringing")
	}
	if !gotOffline {
		t.Fatalf("expected offline presence event for Alice on Bob")
	}

	// 5. Answer setelah call sudah dibatalkan tidak boleh menghidupkan ulang activeCalls
	bob.onCallSignaling(Message{ID: "call-big-1", Type: TypeCallAnswer, Room: dmRoom, SDP: "v=0-ans"})
	hub.activeCallsMu.RLock()
	_, resurrected := hub.activeCalls[dmRoom]
	hub.activeCallsMu.RUnlock()
	if resurrected {
		t.Fatalf("cancelled call must NOT be resurrected as answered")
	}
}
