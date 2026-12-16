package ws

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestLiveChatMessage_EphemeralBroadcastAndMuteBlock(t *testing.T) {
	cs := store.NewMemoryClientStore()
	ms := store.NewMemoryMessageStore()
	hub := NewHub(cs, ms)

	const groupID = "grp_live_ws_test"
	const liveID = "live_ws_1"

	muted := false
	hub.SetLiveChatValidator(func(_ context.Context, gotLiveID, userID, tenantID, content string) (string, string, string, error) {
		if gotLiveID != liveID {
			return "", "", "", store.ErrLiveNotFound
		}
		if muted {
			return "", "", "", store.ErrLiveChatMuted
		}
		return groupID, "Penonton Uji", content, nil
	})

	sender := NewClient("user_sender", "Sender", nil, hub)
	receiver := NewClient("user_receiver", "Receiver", nil, hub)
	hub.Register(sender)
	hub.Register(receiver)
	hub.JoinRoom(sender, groupID)
	hub.JoinRoom(receiver, groupID)

	// Drain initial room_users notifications
	drain := func(c *Client) {
		for {
			select {
			case <-c.send:
			default:
				return
			}
		}
	}
	drain(sender)
	drain(receiver)

	// 1. Pesan live chat valid -> disiarkan secara ephemeral ke anggota grup
	sender.handleMessage(Message{
		Type:     TypeLiveChatMessage,
		From:     sender.ID,
		Room:     "live_room:" + liveID,
		Content:  "Halo Host!",
		TenantID: "default",
	})

	select {
	case got := <-receiver.send:
		if got.Type != TypeLiveChatMessage || got.Room != groupID {
			t.Fatalf("pesan diterima tidak sesuai: type=%s room=%s", got.Type, got.Room)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(got.Content), &payload); err != nil {
			t.Fatalf("unmarshal payload live_chat_message: %v", err)
		}
		if payload["live_id"] != liveID || payload["content"] != "Halo Host!" || payload["sender_id"] != sender.ID {
			t.Fatalf("isi payload live_chat_message salah: %+v", payload)
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout menunggu broadcast TypeLiveChatMessage")
	}

	drain(sender)
	drain(receiver)

	// 2. Saat penonton di-mute -> pesan ditolak (sendError ke pengirim, TIDAK disiarkan ke penerima)
	muted = true
	sender.handleMessage(Message{
		Type:     TypeLiveChatMessage,
		From:     sender.ID,
		Room:     liveID,
		Content:  "Pesan saat dibisukan",
		TenantID: "default",
	})

	select {
	case errMsg := <-sender.send:
		if errMsg.Type != TypeSystem || !errors.Is(store.ErrLiveChatMuted, store.ErrLiveChatMuted) || errMsg.Content == "" {
			t.Fatalf("pengirim muted harus menerima pesan error sistem: %+v", errMsg)
		}
	case <-time.After(time.Second):
		t.Fatalf("pengirim muted seharusnya menerima pesan error")
	}

	select {
	case unexpected := <-receiver.send:
		t.Fatalf("penerima tidak boleh menerima pesan dari penonton yang di-mute: %+v", unexpected)
	case <-time.After(100 * time.Millisecond):
		// OK: tidak ada broadcast
	}

	// 3. Pastikan live_chat_message 100% ephemeral (0 pesan tersimpan di message store)
	if hist, err := ms.GetRoomHistory(groupID, 50); err != nil || len(hist) != 0 {
		t.Fatalf("live_chat_message tidak boleh disimpan ke tabel messages: len=%d err=%v", len(hist), err)
	}
}

func TestLiveChatMessage_InternalErrorMaskedAndOversizedLiveIDRejected(t *testing.T) {
	cs := store.NewMemoryClientStore()
	ms := store.NewMemoryMessageStore()
	hub := NewHub(cs, ms)

	validatorCalls := 0
	hub.SetLiveChatValidator(func(_ context.Context, gotLiveID, userID, tenantID, content string) (string, string, string, error) {
		validatorCalls++
		return "", "", "", errors.New("pq: password authentication failed for user postgres")
	})

	sender := NewClient("user_err_test", "Tester", nil, hub)
	hub.Register(sender)

	// 1. liveID > 64 karakter harus ditolak sebelum menyentuh validator/DB
	sender.handleMessage(Message{
		Type:     TypeLiveChatMessage,
		From:     sender.ID,
		Room:     "live_room:live_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Content:  "halo",
		TenantID: "default",
	})
	if validatorCalls != 0 {
		t.Fatalf("oversized liveID tidak boleh memanggil validator, got calls=%d", validatorCalls)
	}
	select {
	case errMsg := <-sender.send:
		if errMsg.Type != TypeSystem || errMsg.Content == "" {
			t.Fatalf("harus menerima error sistem untuk oversized liveID: %+v", errMsg)
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout menunggu error oversized liveID")
	}

	// 2. Error internal database tidak boleh bocor ke klien WebSocket
	sender.handleMessage(Message{
		Type:     TypeLiveChatMessage,
		From:     sender.ID,
		Room:     "live_room:live_valid_1",
		Content:  "halo",
		TenantID: "default",
	})
	if validatorCalls != 1 {
		t.Fatalf("validator seharusnya dipanggil 1x, got %d", validatorCalls)
	}
	select {
	case errMsg := <-sender.send:
		if errMsg.Type != TypeSystem {
			t.Fatalf("expected TypeSystem, got %s", errMsg.Type)
		}
		if errMsg.Content == "ERROR: pq: password authentication failed for user postgres" {
			t.Fatalf("error internal DB bocor ke klien: %q", errMsg.Content)
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout menunggu error masked")
	}
}
