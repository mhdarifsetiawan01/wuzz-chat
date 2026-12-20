package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestB3_MarkUserMessagesAsDelivered_ScopedToMemberRoomsOnly(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b3_delivered_scope.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	alice, _ := us.Register("alice_b3", "Alice", "password123")
	bob, _ := us.Register("bob_b3", "Bob", "password123")
	charlie, _ := us.Register("charlie_b3", "Charlie", "password123")
	dave, _ := us.Register("dave_b3", "Dave", "password123")

	dmAB, _ := us.GetOrCreateDirectConversation(alice.ID, bob.ID)
	dmCD, _ := us.GetOrCreateDirectConversation(charlie.ID, dave.ID)

	now := time.Now().UTC()
	_ = ms.Save(store.StoredMessage{ID: "m-ab", RoomID: dmAB, FromID: alice.ID, Content: "hi bob", Status: "sent", Timestamp: now})
	_ = ms.Save(store.StoredMessage{ID: "m-cd", RoomID: dmCD, FromID: charlie.ID, Content: "hi dave", Status: "sent", Timestamp: now})

	// Bob online -> HANYA m-ab yang berubah menjadi delivered; m-cd (milik Charlie & Dave) WAJIB tetap 'sent'!
	rooms, err := ms.MarkUserMessagesAsDelivered(bob.ID)
	if err != nil {
		t.Fatalf("MarkUserMessagesAsDelivered: %v", err)
	}
	if len(rooms) != 1 || rooms[0] != dmAB {
		t.Fatalf("expected only %s in affected rooms, got %v", dmAB, rooms)
	}

	msgAB, _ := ms.GetMessageByID("m-ab")
	msgCD, _ := ms.GetMessageByID("m-cd")
	if msgAB.Status != "delivered" {
		t.Fatalf("expected m-ab status 'delivered', got %q", msgAB.Status)
	}
	if msgCD.Status != "sent" {
		t.Fatalf("CRITICAL BUG: unrelated room m-cd flipped to %q when Bob came online!", msgCD.Status)
	}

	// Cek GetConversationMemberIDs
	ids, err := us.GetConversationMemberIDs(dmAB)
	if err != nil || len(ids) != 2 {
		t.Fatalf("expected 2 member IDs for dmAB, got %v (err=%v)", ids, err)
	}
}

func TestB3_ConversationsAndSearch_ExcludeDeletedForMeAndServer(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b3_convs_search.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	alice, _ := us.Register("alice_cs", "Alice", "password123")
	bob, _ := us.Register("bob_cs", "Bob", "password123")
	dmAB, _ := us.GetOrCreateDirectConversation(alice.ID, bob.ID)

	t1 := time.Now().UTC().Add(-3 * time.Minute)
	t2 := time.Now().UTC().Add(-2 * time.Minute)
	t3 := time.Now().UTC().Add(-1 * time.Minute)
	t4 := time.Now().UTC()

	// 1. Pesan normal (unread untuk Bob)
	_ = ms.Save(store.StoredMessage{ID: "m1", RoomID: dmAB, FromID: alice.ID, Content: "pesan normal rahasia", Status: "sent", Timestamp: t1})
	// 2. Pesan sistem dari 'server' (tidak boleh dihitung unread)
	_ = ms.Save(store.StoredMessage{ID: "m2", RoomID: dmAB, FromID: "server", Content: "info sistem", Status: "sent", Timestamp: t2})
	// 3. Pesan yang dihapus untuk semua orang (is_deleted=true, tidak boleh dihitung unread)
	_ = ms.Save(store.StoredMessage{ID: "m3", RoomID: dmAB, FromID: alice.ID, Content: "dihapus", Status: "sent", IsDeleted: true, Timestamp: t3})
	// 4. Pesan terbaru yang dihapus untuk Bob sendiri (delete-for-me -> tidak boleh jadi last_message, unread, maupun hasil search Bob)
	_ = ms.Save(store.StoredMessage{
		ID: "m4", RoomID: dmAB, FromID: alice.ID, Content: "rahasia tersembunyi",
		Status: "sent", DeletedForUsers: `["` + bob.ID + `"]`, Timestamp: t4,
	})

	convs, err := us.GetUserConversationsWithContext(context.Background(), bob.ID)
	if err != nil || len(convs) != 1 {
		t.Fatalf("expected 1 conversation, got %d (err=%v)", len(convs), err)
	}
	if convs[0].UnreadCount != 1 {
		t.Fatalf("expected unread_count=1 (only m1), got %d", convs[0].UnreadCount)
	}
	if convs[0].LastMessage == "rahasia tersembunyi" {
		t.Fatalf("last_message leaked deleted-for-me message to Bob!")
	}

	// SearchMessages untuk Bob tidak boleh mengembalikan m4
	found, err := ms.SearchMessages(dmAB, bob.ID, "rahasia", 20)
	if err != nil {
		t.Fatalf("SearchMessages: %v", err)
	}
	if len(found) != 1 || found[0].ID != "m1" {
		t.Fatalf("expected only m1 in search results for Bob (excluding deleted_for_users m4), got %+v", found)
	}
}
