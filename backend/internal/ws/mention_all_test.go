package ws

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestHub_MentionAllAndCooldown(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "ws_mention_all.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())

	alice, _ := us.Register("alice_ws_all", "Alice", "password123")
	bob, _ := us.Register("bob_ws_all", "Bob", "password123")
	charlie, _ := us.Register("charlie_ws_all", "Charlie", "password123")
	grp, err := gs.CreateGroup("Grup WS All", "", "", alice.ID, "", false, []string{bob.ID, charlie.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	hub := NewHub(store.NewMemoryClientStore(), ms)
	hub.SetRoomAuth(us)
	hub.mentionAllCooldownTTL = 10 * time.Second

	aliceClient := &Client{
		ID:       alice.ID,
		DeviceID: "dev-alice",
		Nickname: "Alice",
		send:     make(chan Message, 16),
		hub:      hub,
	}
	hub.Register(aliceClient)
	hub.JoinRoom(aliceClient, grp.ID)
	// Kuras frame awal (room_users) dari JoinRoom
	for len(aliceClient.send) > 0 {
		<-aliceClient.send
	}

	// 1. Kirim @all pertama -> sukses tersimpan dan tercatat di message_mentions untuk Bob & Charlie (bukan Alice)
	hub.BroadcastRoom(grp.ID, Message{
		ID:        "msg-all-1",
		Type:      TypeMessage,
		From:      alice.ID,
		Nickname:  "Alice",
		To:        grp.ID,
		Room:      grp.ID,
		Content:   "@all rapat jam 2",
		Mentions:  []string{"all", alice.ID},
		Timestamp: time.Now().UTC(),
	}, aliceClient.getSenderKey())

	ctx := context.Background()
	bobCount, _ := ms.GetUnreadMentionCounts(ctx, bob.ID)
	charlieCount, _ := ms.GetUnreadMentionCounts(ctx, charlie.ID)
	aliceCount, _ := ms.GetUnreadMentionCounts(ctx, alice.ID)
	if bobCount[grp.ID] != 1 || charlieCount[grp.ID] != 1 || aliceCount[grp.ID] != 0 {
		t.Fatalf("unexpected mention counts after @all: bob=%d charlie=%d alice=%d", bobCount[grp.ID], charlieCount[grp.ID], aliceCount[grp.ID])
	}

	// 2. Kirim @all kedua segera -> harus ditolak dengan MENTION_ALL_COOLDOWN dan tidak tersimpan
	hub.BroadcastRoom(grp.ID, Message{
		ID:        "msg-all-2",
		RequestID: "req-cooldown",
		Type:      TypeMessage,
		From:      alice.ID,
		Nickname:  "Alice",
		To:        grp.ID,
		Room:      grp.ID,
		Content:   "@all spam",
		Mentions:  []string{"all"},
		Timestamp: time.Now().UTC(),
	}, aliceClient.getSenderKey())

	select {
	case errFrame := <-aliceClient.send:
		if errFrame.Type != TypeSystem || errFrame.Code != CodeMentionAllCooldown {
			t.Fatalf("expected TypeSystem/%s, got %+v", CodeMentionAllCooldown, errFrame)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("expected MENTION_ALL_COOLDOWN error frame for alice")
	}

	bobCountAfter, _ := ms.GetUnreadMentionCounts(ctx, bob.ID)
	if bobCountAfter[grp.ID] != 1 {
		t.Fatalf("cooldown-blocked message must not add mention count, got %d", bobCountAfter[grp.ID])
	}

	// 3. @all di DM harus dibuang diam-diam (tidak boleh memicu cooldown atau disimpan sebagai "all")
	dmRoom, err := us.GetOrCreateDirectConversation(alice.ID, bob.ID)
	if err != nil {
		t.Fatalf("GetOrCreateDirectConversation: %v", err)
	}
	sanitizedDM, cd := hub.sanitizeAndCheckMentions(dmRoom, alice.ID, []string{"all", bob.ID})
	if cd {
		t.Fatalf("DM must never trigger @all cooldown")
	}
	if len(sanitizedDM) != 1 || sanitizedDM[0] != bob.ID {
		t.Fatalf("expected only bob.ID in DM mentions, got %v", sanitizedDM)
	}
}
