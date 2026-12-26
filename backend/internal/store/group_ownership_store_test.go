package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTransferGroupOwnership_AtomicPaidAndLiveGuards(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("tr_owner", "Owner", "password123")
	member, _ := us.Register("tr_member", "Member", "password123")
	buyer, _ := us.Register("tr_buyer", "Buyer", "password123")
	outsider, _ := us.Register("tr_out", "Outsider", "password123")

	grp, err := gs.CreateGroup("Grup Transfer", "", "", owner.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Non-creator tidak boleh transfer.
	if _, err := gs.TransferGroupOwnership(context.Background(), grp.ID, member.ID, owner.ID); !errors.Is(err, ErrUnauthorizedGroup) {
		t.Fatalf("non-creator harus ditolak ErrUnauthorizedGroup, dapat: %v", err)
	}
	// Outsider tidak boleh jadi target.
	if _, err := gs.TransferGroupOwnership(context.Background(), grp.ID, owner.ID, outsider.ID); !errors.Is(err, ErrInvalidTransferTarget) {
		t.Fatalf("outsider harus ditolak ErrInvalidTransferTarget, dapat: %v", err)
	}

	// Aktifkan Live session -> blokir transfer.
	now := time.Now().UTC()
	liveStore := NewLiveStore(gs.db, gs.driverName)
	sess, err := liveStore.CreateSession(context.Background(), LiveSession{
		GroupID:       grp.ID,
		CreatorID:     owner.ID,
		HostUserID:    owner.ID,
		Title:         "Live Aktif",
		MediaProvider: "mock",
		MediaRoomName: "room_tr_1",
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := gs.TransferGroupOwnership(context.Background(), grp.ID, owner.ID, member.ID); !errors.Is(err, ErrActiveLiveSession) {
		t.Fatalf("saat ada Live aktif harus ErrActiveLiveSession, dapat: %v", err)
	}
	// Akhiri Live.
	if _, err := gs.db.Exec(`UPDATE live_sessions SET status = 'ended', ended_at = ? WHERE id = ?`, now, sess.ID); err != nil {
		t.Fatalf("end live: %v", err)
	}

	// Aktifkan paid_groups + 1 escrow held milik buyer.
	if _, err := gs.db.Exec(`INSERT INTO paid_groups (group_id, creator_id, price_stars, enabled, updated_by, created_at, updated_at) VALUES (?, ?, 50, 1, ?, ?, ?)`, grp.ID, owner.ID, owner.ID, now, now); err != nil {
		t.Fatalf("insert paid_groups: %v", err)
	}
	if _, err := gs.db.Exec(`INSERT INTO star_wallets (tenant_id, user_id, balance, updated_at) VALUES ('default', ?, 0, ?)`, buyer.ID, now); err != nil {
		t.Fatalf("insert star_wallets: %v", err)
	}
	if _, err := gs.db.Exec(
		`INSERT INTO star_escrows (id, tenant_id, item_type, item_id, group_id, creator_id, buyer_id, join_request_id, stars, hold_ledger_id, status, star_value_minor, store_fee_pct, platform_pct, currency, expires_at, created_at)
		 VALUES ('esc_tr_1', 'default', 'group_access', ?, ?, ?, ?, '', 50, 'led_hold_1', 'held', 100, 15, 20, 'IDR', ?, ?)`,
		grp.ID, grp.ID, owner.ID, buyer.ID, now.Add(7*24*time.Hour), now,
	); err != nil {
		t.Fatalf("insert star_escrows: %v", err)
	}

	res, err := gs.TransferGroupOwnership(context.Background(), grp.ID, owner.ID, member.ID)
	if err != nil {
		t.Fatalf("TransferGroupOwnership gagal: %v", err)
	}
	if res.NewCreatorID != member.ID || res.PreviousCreatorRole != "admin" || !res.PaidDisabled || res.EscrowsRefunded != 1 {
		t.Fatalf("hasil transfer tidak sesuai: %+v", res)
	}

	// Verifikasi role & created_by & refund saldo buyer & audit log.
	roleNew, _ := gs.GetUserRoleInGroup(grp.ID, member.ID)
	roleOld, _ := gs.GetUserRoleInGroup(grp.ID, owner.ID)
	if roleNew != "creator" || roleOld != "admin" {
		t.Fatalf("role setelah transfer salah: new=%q old=%q", roleNew, roleOld)
	}
	// Pemilik lama yang sekarang jadi admin boleh langsung keluar.
	if err := gs.RemoveGroupMember(grp.ID, owner.ID, owner.ID); err != nil {
		t.Fatalf("mantan creator (sekarang admin) harus boleh keluar: %v", err)
	}
	var buyerBal int
	_ = gs.db.QueryRow(`SELECT balance FROM star_wallets WHERE user_id = ?`, buyer.ID).Scan(&buyerBal)
	if buyerBal != 50 {
		t.Fatalf("escrow buyer harus dikembalikan 50 Star, dapat %d", buyerBal)
	}
	var auditCnt int
	_ = gs.db.QueryRow(`SELECT COUNT(*) FROM group_ownership_audit WHERE group_id = ? AND action = 'transfer_ownership'`, grp.ID).Scan(&auditCnt)
	if auditCnt != 1 {
		t.Fatalf("audit transfer_ownership harus tercatat, dapat %d", auditCnt)
	}
}

func TestSoftDeleteRestoreAndPendingDeletionGuards(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("sd_owner", "Owner", "password123")
	member, _ := us.Register("sd_member", "Member", "password123")
	outsider, _ := us.Register("sd_outsider", "Outsider", "password123")

	grp, err := gs.CreateGroup("Komunitas Rahasia", "", "", owner.ID, "komunitas_rahasia", true, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	sub, err := gs.CreateSubGroup(grp.ID, "Forum 1", "", owner.ID, "7d", true)
	if err != nil {
		t.Fatalf("CreateSubGroup: %v", err)
	}

	// 1. Salah konfirmasi judul -> ErrConfirmTitleMismatch.
	if _, err := gs.SoftDeleteGroup(context.Background(), grp.ID, owner.ID, "Nama Salah", 0); !errors.Is(err, ErrConfirmTitleMismatch) {
		t.Fatalf("ekspektasi ErrConfirmTitleMismatch, dapat: %v", err)
	}

	// 2. Ada creator_earnings pending (14 hari) -> ErrPendingCreatorEarnings dengan EarliestClearAt.
	now := time.Now().UTC()
	availAt := now.Add(10 * 24 * time.Hour).Truncate(time.Second)
	if _, err := gs.db.Exec(
		`INSERT INTO creator_earnings (id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars, gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, dispute_reason, available_at, created_at)
		 VALUES ('ce_pend_1', 'default', ?, ?, 'group_access', ?, ?, 'led_ce_pend_1', 100, 10000, 6500, 'IDR', 100, 15, 20, 'pending', '', ?, ?)`,
		owner.ID, grp.ID, grp.ID, member.ID, availAt, now,
	); err != nil {
		t.Fatalf("insert creator_earnings: %v", err)
	}
	_, err = gs.SoftDeleteGroup(context.Background(), grp.ID, owner.ID, "Komunitas Rahasia", 0)
	if !errors.Is(err, ErrPendingCreatorEarnings) {
		t.Fatalf("ekspektasi ErrPendingCreatorEarnings saat ada earnings pending, dapat: %v", err)
	}
	var pErr *PendingCreatorEarningsError
	if !errors.As(err, &pErr) || pErr.PendingCount != 1 {
		t.Fatalf("ekspektasi PendingCreatorEarningsError detail, dapat: %v", err)
	}

	// Ubah status earnings menjadi available -> kini boleh soft-delete.
	if _, err := gs.db.Exec(`UPDATE creator_earnings SET status = 'available' WHERE id = 'ce_pend_1'`); err != nil {
		t.Fatalf("update creator_earnings: %v", err)
	}

	res, err := gs.SoftDeleteGroup(context.Background(), grp.ID, owner.ID, "komunitas rahasia", 7*24*time.Hour)
	if err != nil {
		t.Fatalf("SoftDeleteGroup gagal: %v", err)
	}
	if res.Status != "pending_deletion" || !res.PurgeAfter.After(res.DeletedAt) {
		t.Fatalf("hasil soft-delete tidak sesuai: %+v", res)
	}

	// 3. Verifikasi seluruh guard ruang pending_deletion:
	if !us.IsConversationExpired(grp.ID) {
		t.Fatalf("IsConversationExpired(grp) harus true saat pending_deletion")
	}
	if !us.IsConversationExpired(sub.ID) {
		t.Fatalf("IsConversationExpired(sub) harus true saat grup induk pending_deletion")
	}
	found, _ := gs.SearchPublicGroups("Komunitas Rahasia", 10)
	if len(found) != 0 {
		t.Fatalf("grup pending_deletion tidak boleh muncul di SearchPublicGroups")
	}
	if err := gs.JoinPublicGroup(grp.ID, outsider.ID); !errors.Is(err, ErrGroupPendingDeletion) {
		t.Fatalf("JoinPublicGroup harus ErrGroupPendingDeletion, dapat: %v", err)
	}
	if err := gs.AddGroupMembers(grp.ID, owner.ID, []string{outsider.ID}); !errors.Is(err, ErrGroupPendingDeletion) {
		t.Fatalf("AddGroupMembers harus ErrGroupPendingDeletion, dapat: %v", err)
	}
	if err := gs.UpdateGroupInfo(grp.ID, owner.ID, "Baru", "", "", nil, nil); !errors.Is(err, ErrGroupPendingDeletion) {
		t.Fatalf("UpdateGroupInfo harus ErrGroupPendingDeletion, dapat: %v", err)
	}
	if _, err := gs.CreateSubGroup(grp.ID, "Forum Baru", "", owner.ID, "7d", true); !errors.Is(err, ErrGroupPendingDeletion) {
		t.Fatalf("CreateSubGroup harus ErrGroupPendingDeletion, dapat: %v", err)
	}
	liveStore := NewLiveStore(gs.db, gs.driverName)
	if _, err := liveStore.CreateSession(context.Background(), LiveSession{GroupID: grp.ID, CreatorID: owner.ID, HostUserID: owner.ID, Title: "Live"}); !errors.Is(err, ErrGroupPendingDeletion) {
		t.Fatalf("LiveStore.CreateSession harus ErrGroupPendingDeletion, dapat: %v", err)
	}
	// Anggota biasa tetap boleh keluar saat pending_deletion.
	if err := gs.RemoveGroupMember(grp.ID, member.ID, member.ID); err != nil {
		t.Fatalf("member biasa tetap boleh keluar saat pending_deletion: %v", err)
	}

	// 4. Restore oleh pemilik dalam masa 7 hari -> kembali active!
	if err := gs.RestoreGroup(context.Background(), grp.ID, owner.ID); err != nil {
		t.Fatalf("RestoreGroup gagal: %v", err)
	}
	if us.IsConversationExpired(grp.ID) || us.IsConversationExpired(sub.ID) {
		t.Fatalf("setelah restore, grup & sub-forum tidak boleh terkunci lagi")
	}
	foundAfter, _ := gs.SearchPublicGroups("Komunitas Rahasia", 10)
	if len(foundAfter) != 1 {
		t.Fatalf("setelah restore, grup publik harus muncul kembali di pencarian")
	}
}
