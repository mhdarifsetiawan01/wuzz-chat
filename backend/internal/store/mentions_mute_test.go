package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func setupMentionMuteTestStores(t *testing.T) (*SQLMessageStore, *SQLUserStore, *SQLGroupStore) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "mentions_mute_test.db")
	ms, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore failed: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })
	us := NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := NewSQLGroupStore(ms.DB(), ms.DriverName())
	return ms, us, gs
}

func TestMentionStore_DirectAndAllLifecycle(t *testing.T) {
	ms, us, gs := setupMentionMuteTestStores(t)
	ctx := context.Background()

	alice, err := us.Register("alice_m1", "Alice", "password123")
	if err != nil {
		t.Fatalf("register alice: %v", err)
	}
	bob, err := us.Register("bob_m1", "Bob", "password123")
	if err != nil {
		t.Fatalf("register bob: %v", err)
	}
	charlie, err := us.Register("charlie_m1", "Charlie", "password123")
	if err != nil {
		t.Fatalf("register charlie: %v", err)
	}
	outsider, err := us.Register("outsider_m1", "Outsider", "password123")
	if err != nil {
		t.Fatalf("register outsider: %v", err)
	}

	grp, err := gs.CreateGroup("Grup Mention Test", "", "", alice.ID, "", false, []string{bob.ID, charlie.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	t1 := time.Now().UTC().Add(-2 * time.Minute)
	t2 := time.Now().UTC().Add(-1 * time.Minute)
	t3 := time.Now().UTC()

	// Pesan 1: Alice mention langsung Bob
	if err := ms.Save(StoredMessage{
		ID: "msg-1", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
		Content: "Halo @bob_m1", Mentions: `["` + bob.ID + `"]`, Timestamp: t1,
	}); err != nil {
		t.Fatalf("save msg-1: %v", err)
	}
	if err := ms.RecordMessageMentions(ctx, MentionRecordInput{
		RoomID: grp.ID, MessageID: "msg-1", SenderID: alice.ID,
		DirectUserIDs: []string{bob.ID, alice.ID}, // senderID harus diabaikan
		CreatedAt:     t1,
	}); err != nil {
		t.Fatalf("RecordMessageMentions msg-1: %v", err)
	}

	// Pesan 2: Alice kirim @all (Bob & Charlie masuk; Alice sendiri tidak; outsider belum join)
	if err := ms.Save(StoredMessage{
		ID: "msg-2", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
		Content: "@all rapat sekarang", Mentions: `["all"]`, Timestamp: t2,
	}); err != nil {
		t.Fatalf("save msg-2: %v", err)
	}
	if err := ms.RecordMessageMentions(ctx, MentionRecordInput{
		RoomID: grp.ID, MessageID: "msg-2", SenderID: alice.ID,
		IncludeAll: true, CreatedAt: t2,
	}); err != nil {
		t.Fatalf("RecordMessageMentions msg-2: %v", err)
	}

	// Outsider bergabung belakangan — tidak boleh mewarisi @all lama!
	if err := gs.AddGroupMembers(grp.ID, alice.ID, []string{outsider.ID}); err != nil {
		t.Fatalf("AddGroupMembers outsider: %v", err)
	}

	// Pesan 3: dihapus setelah dicatat -> tidak boleh dihitung sebagai unread mention hantu
	if err := ms.Save(StoredMessage{
		ID: "msg-3", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
		Content: "Pesan akan dihapus @bob_m1", Mentions: `["` + bob.ID + `"]`, Timestamp: t3,
	}); err != nil {
		t.Fatalf("save msg-3: %v", err)
	}
	if err := ms.RecordMessageMentions(ctx, MentionRecordInput{
		RoomID: grp.ID, MessageID: "msg-3", SenderID: alice.ID,
		DirectUserIDs: []string{bob.ID}, CreatedAt: t3,
	}); err != nil {
		t.Fatalf("RecordMessageMentions msg-3: %v", err)
	}
	if _, err := ms.DeleteMessage("msg-3", alice.ID, true); err != nil {
		t.Fatalf("DeleteMessage msg-3: %v", err)
	}

	// Cek counts untuk Alice (0), Bob (2), Charlie (1), Outsider (0)
	aliceCounts, _ := ms.GetUnreadMentionCounts(ctx, alice.ID)
	if aliceCounts[grp.ID] != 0 {
		t.Fatalf("alice expected 0 unread mentions, got %d", aliceCounts[grp.ID])
	}
	bobCounts, _ := ms.GetUnreadMentionCounts(ctx, bob.ID)
	if bobCounts[grp.ID] != 2 {
		t.Fatalf("bob expected 2 unread mentions (msg-1 & msg-2, msg-3 deleted), got %d", bobCounts[grp.ID])
	}
	charlieCounts, _ := ms.GetUnreadMentionCounts(ctx, charlie.ID)
	if charlieCounts[grp.ID] != 1 {
		t.Fatalf("charlie expected 1 unread mention (msg-2), got %d", charlieCounts[grp.ID])
	}
	outsiderCounts, _ := ms.GetUnreadMentionCounts(ctx, outsider.ID)
	if outsiderCounts[grp.ID] != 0 {
		t.Fatalf("outsider who joined later expected 0 unread mentions, got %d", outsiderCounts[grp.ID])
	}

	// Cek urutan kronologis ASC unread IDs untuk Bob
	bobIDs, err := ms.GetUnreadMentionMessageIDs(ctx, grp.ID, bob.ID, 50)
	if err != nil {
		t.Fatalf("GetUnreadMentionMessageIDs bob: %v", err)
	}
	if len(bobIDs) != 2 || bobIDs[0] != "msg-1" || bobIDs[1] != "msg-2" {
		t.Fatalf("expected [msg-1 msg-2], got %v", bobIDs)
	}

	// Cek GetUserConversations membawa unread_mention_count = 2 untuk Bob
	convs, err := us.GetUserConversations(bob.ID)
	if err != nil {
		t.Fatalf("GetUserConversations bob: %v", err)
	}
	found := false
	for _, c := range convs {
		if c.ID == grp.ID {
			found = true
			if c.UnreadMentionCount != 2 {
				t.Fatalf("ConversationItem.UnreadMentionCount expected 2, got %d", c.UnreadMentionCount)
			}
		}
	}
	if !found {
		t.Fatalf("group %s not found in bob conversations", grp.ID)
	}

	// Mark read parsial: Bob membaca msg-1 -> tersisa 1 (msg-2)
	remaining, err := ms.MarkMentionsRead(ctx, grp.ID, bob.ID, []string{"msg-1"})
	if err != nil {
		t.Fatalf("MarkMentionsRead: %v", err)
	}
	if remaining != 1 {
		t.Fatalf("expected remaining 1, got %d", remaining)
	}
	bobIDsAfter, _ := ms.GetUnreadMentionMessageIDs(ctx, grp.ID, bob.ID, 50)
	if len(bobIDsAfter) != 1 || bobIDsAfter[0] != "msg-2" {
		t.Fatalf("expected [msg-2] after partial mark-read, got %v", bobIDsAfter)
	}
}

func TestNotifyMuteStore_IsolatedFromAdminModeration(t *testing.T) {
	ms, us, gs := setupMentionMuteTestStores(t)
	ctx := context.Background()

	alice, _ := us.Register("alice_nm", "Alice", "password123")
	bob, _ := us.Register("bob_nm", "Bob", "password123")
	stranger, _ := us.Register("stranger_nm", "Stranger", "password123")

	grp, err := gs.CreateGroup("Grup Mute Notif", "", "", alice.ID, "", false, []string{bob.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Bukan anggota harus ditolak
	if err := us.SetConversationNotifyMuted(ctx, grp.ID, stranger.ID, true); !errors.Is(err, ErrNotConversationMember) {
		t.Fatalf("expected ErrNotConversationMember for stranger, got %v", err)
	}

	// Bob mute notifikasi grup
	if err := us.SetConversationNotifyMuted(ctx, grp.ID, bob.ID, true); err != nil {
		t.Fatalf("SetConversationNotifyMuted true: %v", err)
	}

	// Pastikan GetNotifyMutedUserIDs hanya berisi bob
	mutedMap, err := us.GetNotifyMutedUserIDs(ctx, grp.ID, []string{alice.ID, bob.ID})
	if err != nil {
		t.Fatalf("GetNotifyMutedUserIDs: %v", err)
	}
	if mutedMap[alice.ID] || !mutedMap[bob.ID] {
		t.Fatalf("unexpected mutedMap: %+v", mutedMap)
	}

	// Pastikan kolom moderasi admin muted_until TIDAK berubah (masih NULL / tidak ter-mute moderasi)
	ps := NewGroupPermissionStore(ms.DB(), ms.DriverName())
	modStatus, err := ps.GetMemberMuteStatus(ctx, grp.ID, bob.ID)
	if err != nil {
		t.Fatalf("GetMemberMuteStatus: %v", err)
	}
	if modStatus.IsMuted {
		t.Fatalf("notify_muted MUST NOT set admin moderation mute")
	}

	// Pastikan GetUserConversations melaporkan IsNotifyMuted = true untuk Bob, false untuk Alice
	bobConvs, _ := us.GetUserConversations(bob.ID)
	if len(bobConvs) != 1 || !bobConvs[0].IsNotifyMuted {
		t.Fatalf("expected bob IsNotifyMuted=true, got %+v", bobConvs)
	}
	aliceConvs, _ := us.GetUserConversations(alice.ID)
	if len(aliceConvs) != 1 || aliceConvs[0].IsNotifyMuted {
		t.Fatalf("expected alice IsNotifyMuted=false, got %+v", aliceConvs)
	}

	// Unmute kembali
	if err := us.SetConversationNotifyMuted(ctx, grp.ID, bob.ID, false); err != nil {
		t.Fatalf("SetConversationNotifyMuted false: %v", err)
	}
	bobConvsAfter, _ := us.GetUserConversations(bob.ID)
	if len(bobConvsAfter) != 1 || bobConvsAfter[0].IsNotifyMuted {
		t.Fatalf("expected bob IsNotifyMuted=false after unmute, got %+v", bobConvsAfter)
	}
}

func TestRoomMessageContext_GroupAndAccessControl(t *testing.T) {
	ms, us, gs := setupMentionMuteTestStores(t)
	ctx := context.Background()

	alice, _ := us.Register("alice_rc", "Alice", "password123")
	bob, _ := us.Register("bob_rc", "Bob", "password123")
	stranger, _ := us.Register("stranger_rc", "Stranger", "password123")

	grp, _ := gs.CreateGroup("Grup Context", "", "", alice.ID, "", false, []string{bob.ID})
	base := time.Now().UTC().Add(-time.Hour)
	for i := 1; i <= 5; i++ {
		id := "m-" + string(rune('0'+i))
		_ = ms.Save(StoredMessage{
			ID: id, RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
			Content: "Pesan " + id, Timestamp: base.Add(time.Duration(i) * time.Minute),
		})
	}

	// Stranger ditolak
	if _, err := ms.GetRoomMessageContext(ctx, grp.ID, stranger.ID, "m-3"); !errors.Is(err, ErrNotConversationMember) {
		t.Fatalf("expected ErrNotConversationMember for stranger, got %v", err)
	}

	// Bob berhasil ambil jendela pesan di sekitar m-3
	window, err := ms.GetRoomMessageContext(ctx, grp.ID, bob.ID, "m-3")
	if err != nil {
		t.Fatalf("GetRoomMessageContext bob: %v", err)
	}
	if len(window) != 5 || window[2].ID != "m-3" {
		t.Fatalf("unexpected context window: len=%d", len(window))
	}
}
