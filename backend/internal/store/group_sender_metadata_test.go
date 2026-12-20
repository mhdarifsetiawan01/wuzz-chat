package store

import (
	"testing"
	"time"
)

func TestSQLMessageStore_GroupSenderMetadataEnrichment(t *testing.T) {
	msgStore, err := NewSQLMessageStore("sqlite", "file:sender_meta_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("gagal inisialisasi SQLMessageStore: %v", err)
	}
	defer msgStore.Close()

	userStore := NewSQLUserStore(msgStore.DB(), msgStore.DriverName())
	groupStore := NewSQLGroupStore(msgStore.DB(), msgStore.DriverName())

	creator, err := userStore.Register("arif_creator", "Arif Setiawan", "Secret123!")
	if err != nil {
		t.Fatalf("register creator: %v", err)
	}
	admin, err := userStore.Register("budi_admin", "Budi Santoso", "Secret123!")
	if err != nil {
		t.Fatalf("register admin: %v", err)
	}
	member, err := userStore.Register("nadia_member", "Nadia Putri", "Secret123!")
	if err != nil {
		t.Fatalf("register member: %v", err)
	}
	customRoleUser, err := userStore.Register("rina_mod", "Rina Moderator", "Secret123!")
	if err != nil {
		t.Fatalf("register custom role user: %v", err)
	}

	// Set avatar & verified flags
	_, _ = msgStore.DB().Exec(`UPDATE users SET avatar_url = ?, is_verified = ? WHERE id = ?`, "https://media.wuzzhub.id/arif.jpg", true, creator.ID)
	_, _ = msgStore.DB().Exec(`UPDATE users SET avatar_url = ?, is_verified = ? WHERE id = ?`, "https://media.wuzzhub.id/budi.jpg", false, admin.ID)
	_, _ = msgStore.DB().Exec(`UPDATE users SET avatar_url = ?, is_verified = ? WHERE id = ?`, "emoji:🌸", true, member.ID)
	_, _ = msgStore.DB().Exec(`UPDATE users SET avatar_url = ?, is_verified = ? WHERE id = ?`, "https://media.wuzzhub.id/rina.jpg", false, customRoleUser.ID)

	grp, err := groupStore.CreateGroup("Komunitas Dev", "Desc", "", creator.ID, "", false, []string{admin.ID, member.ID, customRoleUser.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	// Promote budi -> admin, rina -> custom role "moderator"
	_, _ = msgStore.DB().Exec(`UPDATE conversation_members SET role = 'admin' WHERE conversation_id = ? AND user_id = ?`, grp.ID, admin.ID)
	_, _ = msgStore.DB().Exec(`UPDATE conversation_members SET role = 'moderator' WHERE conversation_id = ? AND user_id = ?`, grp.ID, customRoleUser.ID)

	// Buat sub-grup di bawah grp, dimana creator hanya terdaftar sebagai 'member' di sub-grup (uji pewarisan role grup induk)
	subID := "sub_topic_meta_1"
	now := time.Now().UTC()
	_, err = msgStore.DB().Exec(`INSERT INTO conversations (id, tenant_id, type, title, parent_id, created_by, created_at, updated_at) VALUES (?, 'default', 'group', 'Topik UI', ?, ?, ?, ?)`,
		subID, grp.ID, member.ID, now, now)
	if err != nil {
		t.Fatalf("insert sub-group: %v", err)
	}
	_, _ = msgStore.DB().Exec(`INSERT INTO conversation_members (conversation_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`, subID, creator.ID, now)
	_, _ = msgStore.DB().Exec(`INSERT INTO conversation_members (conversation_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`, subID, member.ID, now)

	// Buat DM antara creator & member
	dmID, err := userStore.GetOrCreateDirectConversation(creator.ID, member.ID)
	if err != nil {
		t.Fatalf("GetOrCreateDirectConversation: %v", err)
	}

	t0 := now.Add(-10 * time.Minute)
	msgs := []StoredMessage{
		{ID: "m1", RoomID: grp.ID, FromID: creator.ID, Nickname: "Arif Setiawan", Content: "Halo dari creator", Timestamp: t0},
		{ID: "m2", RoomID: grp.ID, FromID: admin.ID, Nickname: "Budi Santoso", Content: "Halo dari admin", Timestamp: t0.Add(time.Minute)},
		{ID: "m3", RoomID: grp.ID, FromID: member.ID, Nickname: "Nadia Putri", Content: "Halo dari member", Timestamp: t0.Add(2 * time.Minute)},
		{ID: "m4", RoomID: grp.ID, FromID: customRoleUser.ID, Nickname: "Rina Moderator", Content: "Halo dari mod", Timestamp: t0.Add(3 * time.Minute)},
		{ID: "ms1", RoomID: subID, FromID: creator.ID, Nickname: "Arif Setiawan", Content: "Halo di subgrup", Timestamp: t0.Add(4 * time.Minute)},
		{ID: "md1", RoomID: dmID, FromID: creator.ID, Nickname: "Arif Setiawan", Content: "e2ee:v1:cipher", Timestamp: t0.Add(5 * time.Minute)},
	}
	for _, m := range msgs {
		if err := msgStore.Save(m); err != nil {
			t.Fatalf("Save %s: %v", m.ID, err)
		}
	}

	// 1. Uji GetRoomHistoryForUser pada grup
	hist, err := msgStore.GetRoomHistoryForUser(grp.ID, member.ID, 50)
	if err != nil {
		t.Fatalf("GetRoomHistoryForUser: %v", err)
	}
	if len(hist) != 4 {
		t.Fatalf("expected 4 group messages, got %d", len(hist))
	}
	if hist[0].AvatarURL != "https://media.wuzzhub.id/arif.jpg" || !hist[0].IsVerified || hist[0].SenderUsername != "arif_creator" || hist[0].SenderRole != "creator" {
		t.Errorf("m1 metadata mismatch: %+v", hist[0])
	}
	if hist[1].AvatarURL != "https://media.wuzzhub.id/budi.jpg" || hist[1].IsVerified || hist[1].SenderRole != "admin" {
		t.Errorf("m2 metadata mismatch: %+v", hist[1])
	}
	if hist[2].AvatarURL != "emoji:🌸" || !hist[2].IsVerified || hist[2].SenderRole != "member" {
		t.Errorf("m3 metadata mismatch: %+v", hist[2])
	}
	if hist[3].SenderRole != "moderator" {
		t.Errorf("m4 custom role mismatch, got %q", hist[3].SenderRole)
	}

	// 2. Uji GetRoomHistorySince & GetRoomHistoryBefore
	sinceHist, err := msgStore.GetRoomHistorySince(grp.ID, member.ID, t0.Add(30*time.Second), 50)
	if err != nil || len(sinceHist) != 3 || sinceHist[0].AvatarURL != "https://media.wuzzhub.id/budi.jpg" || sinceHist[2].SenderRole != "moderator" {
		t.Errorf("GetRoomHistorySince metadata mismatch: err=%v hist=%+v", err, sinceHist)
	}
	beforeHist, err := msgStore.GetRoomHistoryBefore(grp.ID, member.ID, t0.Add(90*time.Second), 50)
	if err != nil || len(beforeHist) != 2 || beforeHist[0].SenderRole != "creator" || beforeHist[1].SenderRole != "admin" {
		t.Errorf("GetRoomHistoryBefore metadata mismatch: err=%v hist=%+v", err, beforeHist)
	}

	// 3. Uji pewarisan role grup induk di sub-grup
	subHist, err := msgStore.GetRoomHistoryForUser(subID, member.ID, 50)
	if err != nil || len(subHist) != 1 || subHist[0].SenderRole != "creator" || subHist[0].AvatarURL != "https://media.wuzzhub.id/arif.jpg" {
		t.Errorf("sub-group inherited role mismatch: err=%v hist=%+v", err, subHist)
	}

	// 4. Uji DM: sender_role wajib kosong, avatar & verified tetap terisi
	dmHist, err := msgStore.GetRoomHistoryForUser(dmID, member.ID, 50)
	if err != nil || len(dmHist) != 1 || dmHist[0].SenderRole != "" || dmHist[0].AvatarURL != "https://media.wuzzhub.id/arif.jpg" {
		t.Errorf("DM metadata mismatch: err=%v hist=%+v", err, dmHist)
	}

	// 5. Uji eks-anggota: tetap bawa avatar & verified, sender_role menjadi ""
	_, _ = msgStore.DB().Exec(`DELETE FROM conversation_members WHERE conversation_id = ? AND user_id = ?`, grp.ID, admin.ID)
	histAfterLeave, err := msgStore.GetRoomHistoryForUser(grp.ID, member.ID, 50)
	if err != nil || len(histAfterLeave) != 4 || histAfterLeave[1].AvatarURL != "https://media.wuzzhub.id/budi.jpg" || histAfterLeave[1].SenderRole != "" {
		t.Errorf("ex-member metadata mismatch: err=%v m2=%+v", err, histAfterLeave[1])
	}

	// 6. Uji GetSenderEffectiveRole
	roleSub, err := msgStore.GetSenderEffectiveRole(subID, creator.ID)
	if err != nil || roleSub != "creator" {
		t.Errorf("GetSenderEffectiveRole sub-group expected 'creator', got %q (err=%v)", roleSub, err)
	}
	roleCustom, err := msgStore.GetSenderEffectiveRole(grp.ID, customRoleUser.ID)
	if err != nil || roleCustom != "moderator" {
		t.Errorf("GetSenderEffectiveRole custom expected 'moderator', got %q (err=%v)", roleCustom, err)
	}
	roleDM, err := msgStore.GetSenderEffectiveRole(dmID, creator.ID)
	if err != nil || roleDM != "" {
		t.Errorf("GetSenderEffectiveRole DM expected '', got %q (err=%v)", roleDM, err)
	}
}
