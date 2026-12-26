package store

import (
	"errors"
	"sync"
	"testing"
)

func TestGroupOwnershipSchema_Idempotent(t *testing.T) {
	gs, _, cleanup := setupTestGroupStore(t)
	defer cleanup()

	// Verifikasi kolom soft-delete pada conversations dan tabel group_ownership_audit tersedia.
	var colCount int
	if err := gs.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('conversations') WHERE name IN ('deleted_at', 'deleted_by', 'purge_after')`).Scan(&colCount); err != nil {
		t.Fatalf("gagal membaca skema conversations: %v", err)
	}
	if colCount != 3 {
		t.Fatalf("ekspektasi 3 kolom soft-delete pada conversations, dapat %d", colCount)
	}

	var auditTbl string
	if err := gs.db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'group_ownership_audit'`).Scan(&auditTbl); err != nil {
		t.Fatalf("tabel group_ownership_audit belum dibuat: %v", err)
	}
}

func TestGroupOwnershipSchema_LegacyConversationsUpgrade(t *testing.T) {
	// Simulasikan database lama yang sudah memiliki tabel conversations TANPA kolom deleted_at/deleted_by/purge_after.
	dbPath := t.TempDir() + "/legacy_upgrade.db"
	msInit, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	// Buat ulang tabel conversations versi lama (tanpa 3 kolom baru) lalu jalankan autoMigrate lagi.
	_, err = msInit.DB().Exec(`
		DROP INDEX IF EXISTS idx_conversations_pending_purge;
		DROP TABLE conversations;
		CREATE TABLE conversations (
			id VARCHAR(128) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			type VARCHAR(32) NOT NULL,
			title VARCHAR(128) DEFAULT '',
			is_public BOOLEAN NOT NULL DEFAULT false,
			group_username VARCHAR(64) DEFAULT '',
			parent_id VARCHAR(128) DEFAULT NULL,
			expires_at TIMESTAMP DEFAULT NULL,
			created_by VARCHAR(64) DEFAULT '',
			avatar_url TEXT DEFAULT '',
			description TEXT DEFAULT '',
			is_e2ee BOOLEAN DEFAULT false,
			status VARCHAR(32) NOT NULL DEFAULT 'active',
			ai_summary TEXT DEFAULT '',
			extended_days INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
	`)
	if err != nil {
		t.Fatalf("siapkan tabel legacy conversations: %v", err)
	}
	_ = msInit.Close()

	// Re-open memicu autoMigrate: wajib lulus tanpa error "no such column: purge_after".
	msUpgraded, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("upgrade tabel legacy conversations gagal: %v", err)
	}
	defer msUpgraded.Close()
}

func TestOrphanLeave_SoloCreatorCannotLeaveMainGroup(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, err := us.Register("solo_owner", "Solo Owner", "password123")
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}

	grp, err := gs.CreateGroup("Grup Sendiri", "Desc", "", owner.ID, "grup_sendiri", true, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Pemilik tunggal tidak boleh meninggalkan grup kosong tanpa pemilik.
	err = gs.RemoveGroupMember(grp.ID, owner.ID, owner.ID)
	if !errors.Is(err, ErrCreatorMustDelete) {
		t.Fatalf("ekspektasi ErrCreatorMustDelete untuk solo creator, dapat: %v", err)
	}

	// Pastikan keanggotaan creator tetap utuh (tidak menjadi grup yatim 0 anggota).
	role, err := gs.GetUserRoleInGroup(grp.ID, owner.ID)
	if err != nil || role != "creator" {
		t.Fatalf("ekspektasi owner tetap creator, dapat role=%q err=%v", role, err)
	}
}

func TestOrphanLeave_MultiMemberCreatorCannotLeaveMainGroup(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("multi_owner", "Owner", "password123")
	member, _ := us.Register("multi_member", "Member", "password123")

	grp, err := gs.CreateGroup("Grup Ramai", "", "", owner.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = gs.RemoveGroupMember(grp.ID, owner.ID, owner.ID)
	if !errors.Is(err, ErrCreatorMustTransfer) {
		t.Fatalf("ekspektasi ErrCreatorMustTransfer untuk creator dengan anggota lain, dapat: %v", err)
	}

	// Anggota biasa tetap boleh keluar secara mandiri.
	if err := gs.RemoveGroupMember(grp.ID, member.ID, member.ID); err != nil {
		t.Fatalf("member self-leave gagal: %v", err)
	}

	// Setelah member keluar, owner menjadi satu-satunya anggota -> ErrCreatorMustDelete.
	err = gs.RemoveGroupMember(grp.ID, owner.ID, owner.ID)
	if !errors.Is(err, ErrCreatorMustDelete) {
		t.Fatalf("ekspektasi ErrCreatorMustDelete setelah anggota lain keluar, dapat: %v", err)
	}
}

func TestOrphanLeave_ConcurrentJoinAndCreatorLeaveNeverOrphans(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("race_owner", "Race Owner", "password123")
	joiner, _ := us.Register("race_joiner", "Race Joiner", "password123")

	grp, err := gs.CreateGroup("Grup Race", "", "", owner.ID, "grup_race", true, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	var leaveErr error
	go func() {
		defer wg.Done()
		_ = gs.JoinPublicGroup(grp.ID, joiner.ID)
	}()
	go func() {
		defer wg.Done()
		leaveErr = gs.RemoveGroupMember(grp.ID, owner.ID, owner.ID)
	}()
	wg.Wait()

	if !errors.Is(leaveErr, ErrCreatorMustDelete) && !errors.Is(leaveErr, ErrCreatorMustTransfer) {
		t.Fatalf("ekspektasi creator leave selalu ditolak saat race join, dapat: %v", leaveErr)
	}

	var creatorCount int
	if err := gs.db.QueryRow(`SELECT COUNT(*) FROM conversation_members WHERE conversation_id = ? AND role = 'creator'`, grp.ID).Scan(&creatorCount); err != nil {
		t.Fatalf("hitung creator: %v", err)
	}
	if creatorCount != 1 {
		t.Fatalf("grup tidak boleh yatim; ekspektasi 1 creator, dapat %d", creatorCount)
	}
}

func TestOrphanLeave_SubGroupCreatorMayLeaveForum(t *testing.T) {
	gs, us, cleanup := setupTestGroupStore(t)
	defer cleanup()

	owner, _ := us.Register("sub_owner", "Owner", "password123")
	admin, _ := us.Register("sub_admin", "Admin", "password123")

	grp, err := gs.CreateGroup("Grup Induk Forum", "", "", owner.ID, "", false, []string{admin.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := gs.UpdateMemberRole(grp.ID, owner.ID, admin.ID, "admin"); err != nil {
		t.Fatalf("UpdateMemberRole: %v", err)
	}

	sub, err := gs.CreateSubGroup(grp.ID, "Topik Diskusi", "", admin.ID, "7d", true)
	if err != nil {
		t.Fatalf("CreateSubGroup: %v", err)
	}

	// Pembuat forum topik (sub_) tetap boleh keluar dari topik forumnya.
	if err := gs.RemoveGroupMember(sub.ID, admin.ID, admin.ID); err != nil {
		t.Fatalf("creator sub_ seharusnya tetap boleh keluar forum, dapat error: %v", err)
	}
}
