package store

import (
	"context"
	"testing"
	"time"
)

func TestAuditOrphanGroups_SeparatesEmptyAndMemberCategories(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("aud_owner", "Owner", "password123")
	admin, _ := us.Register("aud_admin", "Admin Lama", "password123")
	member, _ := us.Register("aud_member", "Member Lama", "password123")

	// 1. Grup sehat (masih punya creator) -> tidak boleh muncul di laporan audit.
	healthy, err := gs.CreateGroup("Grup Sehat", "", "", owner.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("create healthy: %v", err)
	}

	// 2. Grup yatim kosong (0 anggota) dengan 1 pesan media + 1 sub-forum + 1 invite link aktif.
	emptyGrp, err := gs.CreateGroup("Grup Yatim Kosong", "", "", owner.ID, "", false, nil)
	if err != nil {
		t.Fatalf("create empty orphan: %v", err)
	}
	if _, err := gs.CreateSubGroup(emptyGrp.ID, "Topik Lama", "", owner.ID, "7d", true); err != nil {
		t.Fatalf("create sub: %v", err)
	}
	now := time.Now().UTC()
	if _, err := gs.db.Exec(
		`INSERT INTO messages (id, room_id, from_id, from_nickname, to_id, content, media_url, media_status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)`,
		"msg_orphan_1", emptyGrp.ID, owner.ID, "Owner", emptyGrp.ID, "foto", "https://media.wuzzhub.id/a.jpg", now,
	); err != nil {
		t.Fatalf("insert msg: %v", err)
	}
	if _, err := gs.db.Exec(
		`INSERT INTO group_invite_links (id, conversation_id, token, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		"inv_orphan_1", emptyGrp.ID, "AbCdEfGh23456789", owner.ID, now,
	); err != nil {
		t.Fatalf("insert invite: %v", err)
	}
	// Simulasikan data historis bug lama (creator hilang langsung di DB).
	if _, err := gs.db.Exec(`DELETE FROM conversation_members WHERE conversation_id = ?`, emptyGrp.ID); err != nil {
		t.Fatalf("delete empty members: %v", err)
	}

	// 3. Grup yatim beranggota (tanpa creator, ada member lebih tua dan admin lebih muda -> admin tetap diprioritaskan).
	memberGrp, err := gs.CreateGroup("Grup Yatim Beranggota", "", "", owner.ID, "", true, []string{member.ID, admin.ID})
	if err != nil {
		t.Fatalf("create member orphan: %v", err)
	}
	if err := gs.UpdateMemberRole(memberGrp.ID, owner.ID, admin.ID, "admin"); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	if _, err := gs.db.Exec(`DELETE FROM conversation_members WHERE conversation_id = ? AND user_id = ?`, memberGrp.ID, owner.ID); err != nil {
		t.Fatalf("delete creator from memberGrp: %v", err)
	}

	report, err := gs.AuditOrphanGroups(context.Background())
	if err != nil {
		t.Fatalf("AuditOrphanGroups gagal: %v", err)
	}

	if report.Summary.EmptyCount != 1 || report.Summary.MemberCount != 1 || report.Summary.TotalCount != 2 {
		t.Fatalf("ringkasan salah: %+v", report.Summary)
	}

	// Pastikan grup sehat tidak ikut terdeteksi.
	for _, g := range append(append([]OrphanGroupItem{}, report.EmptyGroups...), report.MemberGroups...) {
		if g.ID == healthy.ID {
			t.Fatalf("grup sehat %s tidak boleh masuk laporan grup yatim", healthy.ID)
		}
	}

	gotEmpty := report.EmptyGroups[0]
	if gotEmpty.ID != emptyGrp.ID || gotEmpty.MemberCount != 0 || gotEmpty.MessageCount != 1 || gotEmpty.MediaCount != 1 || gotEmpty.SubGroupCount != 1 || gotEmpty.ActiveInviteLinks != 1 {
		t.Fatalf("detail grup kosong tidak cocok: %+v", gotEmpty)
	}
	if gotEmpty.SuggestedHeir != nil {
		t.Fatalf("grup kosong tidak boleh memiliki suggested_heir")
	}

	gotMember := report.MemberGroups[0]
	if gotMember.ID != memberGrp.ID || gotMember.MemberCount != 2 || gotMember.AdminCount != 1 {
		t.Fatalf("detail grup beranggota tidak cocok: %+v", gotMember)
	}
	if gotMember.SuggestedHeir == nil || gotMember.SuggestedHeir.UserID != admin.ID || gotMember.SuggestedHeir.Role != "admin" {
		t.Fatalf("ekspektasi suggested_heir adalah admin (%s), dapat: %+v", admin.ID, gotMember.SuggestedHeir)
	}
}
