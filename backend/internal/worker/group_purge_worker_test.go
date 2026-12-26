package worker

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type recordingMediaReleaser struct {
	urls []string
}

func (r *recordingMediaReleaser) Release(_ context.Context, urls ...string) {
	r.urls = append(r.urls, urls...)
}

func TestGroupPurgeWorker_PurgesExpiredSoftDeletedGroupAndPreservesFinancials(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "purge_worker.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())

	owner, _ := us.Register("pw_owner", "Owner", "password123")
	grp, err := gs.CreateGroup("Grup Akan Dihapus", "", "https://media.wuzzhub.id/grp-avatar.jpg", owner.ID, "", false, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	sub, err := gs.CreateSubGroup(grp.ID, "Topik Anak", "", owner.ID, "7d", true)
	if err != nil {
		t.Fatalf("CreateSubGroup: %v", err)
	}
	now := time.Now().UTC()
	if _, err := ms.DB().Exec(
		`INSERT INTO messages (id, room_id, from_id, from_nickname, to_id, content, media_url, media_status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)`,
		"msg_pw_1", sub.ID, owner.ID, "Owner", sub.ID, "lampiran", "https://media.wuzzhub.id/sub-file.jpg", now,
	); err != nil {
		t.Fatalf("insert sub msg: %v", err)
	}
	// Simulasikan catatan keuangan Star yang sudah selesai (available) -> wajib dipertahankan pasca purge!
	if _, err := ms.DB().Exec(
		`INSERT INTO creator_earnings (id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars, gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, dispute_reason, available_at, created_at)
		 VALUES ('ce_keep_1', 'default', ?, ?, 'group_access', ?, ?, 'led_ce_keep_1', 100, 10000, 6500, 'IDR', 100, 15, 20, 'available', '', ?, ?)`,
		owner.ID, grp.ID, grp.ID, owner.ID, now.Add(-24*time.Hour), now.Add(-15*24*time.Hour),
	); err != nil {
		t.Fatalf("insert creator_earnings: %v", err)
	}

	// Soft-delete dengan retention 7 hari.
	if _, err := gs.SoftDeleteGroup(context.Background(), grp.ID, owner.ID, "Grup Akan Dihapus", 7*24*time.Hour); err != nil {
		t.Fatalf("SoftDeleteGroup: %v", err)
	}

	rel := &recordingMediaReleaser{}
	w := NewGroupPurgeWorker(gs, rel, time.Hour)

	// 1. Sebelum 7 hari berakhir -> tidak boleh di-purge.
	w.now = func() time.Time { return now.Add(3 * 24 * time.Hour) }
	if count := w.PurgeOnce(context.Background()); count != 0 {
		t.Fatalf("grup belum jatuh tempo tidak boleh di-purge, dapat %d", count)
	}

	// 2. Setelah lewat 7 hari -> wajib dibersihkan permanen beserta sub-forum & media dilepas.
	w.now = func() time.Time { return now.Add(8 * 24 * time.Hour) }
	if count := w.PurgeOnce(context.Background()); count != 1 {
		t.Fatalf("ekspektasi 1 grup di-purge, dapat %d", count)
	}

	// Verifikasi grup induk & sub-forum hilang, media dilepas, tetapi creator_earnings & group_ownership_audit UTUH.
	var convCnt int
	_ = ms.DB().QueryRow(`SELECT COUNT(*) FROM conversations WHERE id IN (?, ?)`, grp.ID, sub.ID).Scan(&convCnt)
	if convCnt != 0 {
		t.Fatalf("grup dan sub-forum seharusnya sudah terhapus, tersisa %d", convCnt)
	}
	if len(rel.urls) != 2 {
		t.Fatalf("ekspektasi 2 URL media dilepas (avatar grup + media sub-forum), dapat %v", rel.urls)
	}
	var earnCnt int
	_ = ms.DB().QueryRow(`SELECT COUNT(*) FROM creator_earnings WHERE id = 'ce_keep_1'`).Scan(&earnCnt)
	if earnCnt != 1 {
		t.Fatalf("catatan keuangan creator_earnings wajib dipertahankan 10 tahun, dapat %d", earnCnt)
	}
	var auditCnt int
	_ = ms.DB().QueryRow(`SELECT COUNT(*) FROM group_ownership_audit WHERE group_id = ? AND action = 'purge_group'`, grp.ID).Scan(&auditCnt)
	if auditCnt != 1 {
		t.Fatalf("audit log purge_group harus tercatat, dapat %d", auditCnt)
	}
}
