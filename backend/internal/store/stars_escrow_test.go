package store_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func setupOpenPaidFixture(t *testing.T, name string) (*starFixture, *store.GroupPermissionStore, string) {
	t.Helper()
	f, _ := setupStars(t, name)
	ctx := t.Context()
	perms := store.NewGroupPermissionStore(f.ms.DB(), f.ms.DriverName())

	st := store.DefaultStarSettings()
	st.OpenCreatorsEnabled = true
	st.PublicPaidGroupsEnabled = true
	st.CreatorMinAccountDays = 7
	st.UnverifiedPriceMax = 100
	st.EscrowExpireDays = 7
	st.AutoKickOnVoid = true
	if err := f.stars.UpdateSettings(ctx, "staf", st); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	// Buat grup publik milik creator.
	pub, err := f.gs.CreateGroup("Grup Publik Berbayar", "desc", "", f.creator, "pubpaid1", true, nil)
	if err != nil {
		t.Fatalf("create pub group: %v", err)
	}
	// Beri creator kredensial Google & umur akun 10 hari agar lolos pagar otomatis.
	oldTime := f.clock.Add(-10 * 24 * time.Hour)
	_, err = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `UPDATE users SET created_at = ? WHERE id = ?`), oldTime, f.creator)
	if err != nil {
		t.Fatalf("age creator: %v", err)
	}
	_, err = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, name, created_at, updated_at) VALUES (?, ?, 'oauth', ?, '{}', 'Google', ?, ?)`),
		"cred_"+f.creator, f.creator, "google:sub_"+f.creator, oldTime, oldTime)
	if err != nil {
		t.Fatalf("link google: %v", err)
	}
	return f, perms, pub.ID
}

func qFor(driver, query string) string {
	if driver != "postgres" {
		return query
	}
	out := make([]byte, 0, len(query)+16)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			out = append(out, fmt.Sprintf("$%d", n)...)
		} else {
			out = append(out, query[i])
		}
	}
	return string(out)
}

func TestOpenCreators_EligibilityAndKYCCap(t *testing.T) {
	f, _, _ := setupOpenPaidFixture(t, "open_elig")
	ctx := t.Context()
	us := store.NewSQLUserStore(f.ms.DB(), f.ms.DriverName())
	uNew, err := us.Register("newcreator", "New Creator", "password123")
	if err != nil {
		t.Fatal(err)
	}
	grp, err := f.gs.CreateGroup("Grup Baru", "", "", uNew.ID, "newgrp1", true, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Belum tautkan Google -> ditolak ErrCreatorNotEligible
	if _, err := f.stars.SetGroupPaid(ctx, "default", uNew.ID, grp.ID, 50, true); !errors.Is(err, store.ErrCreatorNotEligible) {
		t.Fatalf("tanpa Google harus ErrCreatorNotEligible, got: %v", err)
	}

	// 2. Tautkan Google, tapi umur akun 0 hari (< 7 hari) -> tetap ditolak
	_, _ = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, name, created_at, updated_at) VALUES (?, ?, 'oauth', ?, '{}', 'Google', ?, ?)`),
		"cred_"+uNew.ID, uNew.ID, "google:sub_"+uNew.ID, *f.clock, *f.clock)
	if _, err := f.stars.SetGroupPaid(ctx, "default", uNew.ID, grp.ID, 50, true); !errors.Is(err, store.ErrCreatorNotEligible) {
		t.Fatalf("akun baru <7 hari harus ErrCreatorNotEligible, got: %v", err)
	}

	// 3. Umur akun 8 hari, belum KYC -> 150 Star ditolak (melebihi unverified_price_max=100), 80 Star diterima!
	old := f.clock.Add(-8 * 24 * time.Hour)
	_, _ = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `UPDATE users SET created_at = ? WHERE id = ?`), old, uNew.ID)
	if _, err := f.stars.SetGroupPaid(ctx, "default", uNew.ID, grp.ID, 150, true); !errors.Is(err, store.ErrPaidPriceOutOfRange) {
		t.Fatalf("non-KYC 150 Star harus ErrPaidPriceOutOfRange, got: %v", err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", uNew.ID, grp.ID, 80, true); err != nil {
		t.Fatalf("non-KYC 80 Star harus sukses: %v", err)
	}

	// 4. Setelah KYC diverifikasi -> 500 Star diterima!
	if err := f.stars.SetCreatorKYC(ctx, "default", "staf", uNew.ID, true, "ktp ok"); err != nil {
		t.Fatalf("set kyc: %v", err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", uNew.ID, grp.ID, 500, true); err != nil {
		t.Fatalf("KYC 500 Star harus sukses: %v", err)
	}
}

func TestPublicPaidGroup_InstantAndEscrowLifecycle(t *testing.T) {
	f, perms, pubID := setupOpenPaidFixture(t, "pub_escrow")
	ctx := t.Context()

	// Aktifkan grup publik berbayar 80 Star (require_approval default false -> instan).
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, pubID, 80, true); err != nil {
		t.Fatalf("set pub paid: %v", err)
	}
	prices, err := f.stars.ActivePaidPrices(ctx, []string{pubID, f.groupID})
	if err != nil || prices[pubID] != 80 || prices[f.groupID] != 100 {
		t.Fatalf("ActivePaidPrices salah: %+v err=%v", prices, err)
	}

	// 1. Bayar instan di grup publik berbayar (require_approval=false).
	f.grant(t, f.guest, 300, "g1")
	res, err := f.stars.PurchasePublicGroup(ctx, pubID, f.guest, 80, "k_instan")
	if err != nil || res.Status != store.InviteStatusMember || res.Balance != 220 {
		t.Fatalf("purchase instan gagal: %+v err=%v", res, err)
	}
	f.assertInvariant(t, f.guest)

	// 2. Nyalakan require_approval=true pada grup publik -> pendaftar baru masuk Escrow!
	tr := true
	if _, err := perms.Update(ctx, pubID, f.creator, store.GroupPermissionsPatch{RequireApproval: &tr}); err != nil {
		t.Fatalf("enable require_approval: %v", err)
	}
	// Jalur gratis JoinPublicGroup harus menolak ErrApprovalRequired.
	if err := f.gs.JoinPublicGroup(pubID, f.member); !errors.Is(err, store.ErrApprovalRequired) {
		t.Fatalf("JoinPublicGroup harus ErrApprovalRequired, got: %v", err)
	}

	us := store.NewSQLUserStore(f.ms.DB(), f.ms.DriverName())
	b1, _ := us.Register("buyer_approve", "B1", "password123")
	b2, _ := us.Register("buyer_reject", "B2", "password123")
	b3, _ := us.Register("buyer_cancel", "B3", "password123")
	b4, _ := us.Register("buyer_expire", "B4", "password123")
	for i, u := range []*store.User{b1, b2, b3, b4} {
		f.grant(t, u.ID, 200, fmt.Sprintf("gb_%d", i))
	}

	// Hold escrow untuk 4 pembeli
	r1, err := f.stars.PurchasePublicGroup(ctx, pubID, b1.ID, 80, "esc_1")
	if err != nil || r1.Status != store.InviteStatusPending || r1.Balance != 120 || r1.EscrowID == "" {
		t.Fatalf("escrow hold b1 gagal: %+v err=%v", r1, err)
	}
	// Replay idempoten & klik ulang berbeda key tidak potong ganda
	r1Dup, err := f.stars.PurchasePublicGroup(ctx, pubID, b1.ID, 80, "esc_1_other")
	if err != nil || !r1Dup.AlreadyPaid || r1Dup.Balance != 120 {
		t.Fatalf("double escrow harus idempoten tanpa potong ganda: %+v err=%v", r1Dup, err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, b2.ID, 80, "esc_2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, b3.ID, 80, "esc_3"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, b4.ID, 80, "esc_4"); err != nil {
		t.Fatal(err)
	}

	// Cek dompet menampilkan HeldStars=80 dan ListPending menampilkan EscrowStars=80
	w1, _ := f.stars.Wallet(ctx, "default", b1.ID)
	if w1.HeldStars != 80 || len(w1.Escrows) != 1 {
		t.Fatalf("Wallet.HeldStars salah: %+v", w1)
	}
	pending, err := f.inv.ListPending(ctx, pubID, f.creator)
	if err != nil || len(pending) != 4 || pending[0].EscrowStars != 80 || pending[0].EscrowExpiresAt == nil {
		t.Fatalf("ListPending escrow salah: len=%d err=%v", len(pending), err)
	}
	reqByUser := map[string]string{}
	for _, p := range pending {
		reqByUser[p.UserID] = p.ID
	}

	// 2a. Approve b1 -> capture ke creator_earnings + masuk anggota
	if _, err := f.inv.Respond(ctx, pubID, reqByUser[b1.ID], f.creator, true); err != nil {
		t.Fatalf("approve b1: %v", err)
	}
	if role, _ := f.gs.GetUserRoleInGroup(pubID, b1.ID); role != "member" {
		t.Fatalf("b1 harus jadi member, got %q", role)
	}
	if bal := f.assertInvariant(t, b1.ID); bal != 120 {
		t.Fatalf("saldo b1 setelah approve harus 120, got %d", bal)
	}

	// 2b. Reject b2 -> release & refund Star balik jadi 200
	if _, err := f.inv.Respond(ctx, pubID, reqByUser[b2.ID], f.creator, false); err != nil {
		t.Fatalf("reject b2: %v", err)
	}
	if bal := f.assertInvariant(t, b2.ID); bal != 200 {
		t.Fatalf("saldo b2 setelah reject harus 200, got %d", bal)
	}

	// 2c. Cancel mandiri b3 -> release & refund Star balik jadi 200
	if err := f.inv.CancelPublicRequest(ctx, pubID, b3.ID); err != nil {
		t.Fatalf("cancel b3: %v", err)
	}
	if bal := f.assertInvariant(t, b3.ID); bal != 200 {
		t.Fatalf("saldo b3 setelah cancel harus 200, got %d", bal)
	}

	// 2d. Majukan jam 8 hari -> ExpireEscrowsBatch mengembalikan Star b4!
	*f.clock = f.clock.Add(8 * 24 * time.Hour)
	notices, err := f.stars.ExpireEscrowsBatch(ctx, 20)
	if err != nil || len(notices) != 1 || notices[0].BuyerID != b4.ID || notices[0].Stars != 80 {
		t.Fatalf("ExpireEscrowsBatch salah: %+v err=%v", notices, err)
	}
	if bal := f.assertInvariant(t, b4.ID); bal != 200 {
		t.Fatalf("saldo b4 setelah expire harus 200, got %d", bal)
	}
}

func TestAntiFraud_VoidPlay_EscrowCancel_Dispute_AutoKick_And_BlockCreator(t *testing.T) {
	f, perms, pubID := setupOpenPaidFixture(t, "antifraud")
	ctx := t.Context()

	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, pubID, 100, true); err != nil {
		t.Fatal(err)
	}

	// Skenario 1: Self-dealing / Friendly Fraud -> beli 100 Star via Play, masuk grup, lalu Play voided!
	us := store.NewSQLUserStore(f.ms.DB(), f.ms.DriverName())
	fraudster, _ := us.Register("fraud_buyer", "Fraud", "password123")
	if _, err := f.stars.CreditPlayPurchase(ctx, store.PlayCreditInput{
		TokenHash: "th_fraud_1", PurchaseToken: "pt_1", OrderID: "GPA.1", ProductID: "star_100",
		UserID: fraudster.ID, Stars: 100,
	}); err != nil {
		t.Fatalf("credit play: %v", err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, fraudster.ID, 100, "fk1"); err != nil {
		t.Fatalf("join paid: %v", err)
	}
	vRes, err := f.stars.VoidPlayPurchaseDetailed(ctx, "th_fraud_1", 1)
	if err != nil || !vRes.Voided || vRes.DisputedEarnings != 1 || len(vRes.Kicked) != 1 || vRes.Kicked[0].GroupID != pubID {
		t.Fatalf("VoidPlayPurchaseDetailed 4-lapis gagal: %+v err=%v", vRes, err)
	}
	// Pembeli otomatis keluar dari grup + kena utang 100 Star!
	if role, _ := f.gs.GetUserRoleInGroup(pubID, fraudster.ID); role != "" {
		t.Fatalf("pembeli voided harus auto-kick, masih role=%q", role)
	}
	wf, _ := f.stars.Wallet(ctx, "default", fraudster.ID)
	if wf.Debt != 100 || wf.Balance != 0 {
		t.Fatalf("fraudster harus debt=100 bal=0, got %+v", wf)
	}
	// Creator earnings berstatus disputed (bukan available walaupun masa tahan lewat!)
	*f.clock = f.clock.Add(20 * 24 * time.Hour)
	recv, _ := f.stars.StarsReceived(ctx, "default", f.creator)
	if len(recv) != 1 || recv[0].DisputedStars != 100 || recv[0].AvailableStars != 0 {
		t.Fatalf("disputed earnings tidak boleh jadi available: %+v", recv)
	}
	disputes, err := f.stars.ListDisputedEarnings(ctx, "default", 10)
	if err != nil || len(disputes) != 1 {
		t.Fatalf("ListDisputedEarnings gagal: %+v err=%v", disputes, err)
	}
	if err := f.stars.ResolveDisputedEarning(ctx, "default", "staf", disputes[0].ID, "reverse", "terbukti chargeback"); err != nil {
		t.Fatalf("resolve reverse: %v", err)
	}

	// Skenario 2: Sembunyikan 100 Star di Escrow -> Play voided -> Escrow langsung dibatalkan otomatis menutup reversal!
	tr := true
	if _, err := perms.Update(ctx, pubID, f.creator, store.GroupPermissionsPatch{RequireApproval: &tr}); err != nil {
		t.Fatal(err)
	}
	hider, _ := us.Register("escrow_hider", "Hider", "password123")
	if _, err := f.stars.CreditPlayPurchase(ctx, store.PlayCreditInput{
		TokenHash: "th_hide_1", PurchaseToken: "pt_2", OrderID: "GPA.2", ProductID: "star_100",
		UserID: hider.ID, Stars: 100,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, hider.ID, 100, "hk1"); err != nil {
		t.Fatal(err)
	}
	vHide, err := f.stars.VoidPlayPurchaseDetailed(ctx, "th_hide_1", 1)
	if err != nil || !vHide.Voided || vHide.CancelledEscrows != 1 {
		t.Fatalf("escrow-hide voided harus auto-cancel escrow: %+v err=%v", vHide, err)
	}
	wh, _ := f.stars.Wallet(ctx, "default", hider.ID)
	if wh.Balance != 0 || wh.Debt != 0 || wh.HeldStars != 0 {
		t.Fatalf("hider harus bal=0 debt=0 held=0, got %+v", wh)
	}
	f.assertInvariant(t, hider.ID)

	// Skenario 3: Rem darurat SetCreatorBlocked -> matikan paid_groups + auto-refund escrow held!
	innocent, _ := us.Register("innocent_buyer", "Innocent", "password123")
	f.grant(t, innocent.ID, 150, "gi1")
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, innocent.ID, 100, "ik1"); err != nil {
		t.Fatal(err)
	}
	refunded, err := f.stars.SetCreatorBlocked(ctx, "default", "staf", f.creator, true, "terbukti scam")
	if err != nil || refunded != 1 {
		t.Fatalf("SetCreatorBlocked harus auto-refund 1 escrow, got %d err=%v", refunded, err)
	}
	if bal := f.assertInvariant(t, innocent.ID); bal != 150 {
		t.Fatalf("innocent harus dapat balik 150 Star, got %d", bal)
	}
	if pg, _ := f.stars.ActivePaidGroup(ctx, pubID); pg != nil {
		t.Fatalf("grup kreator terblokir tidak boleh aktif berbayar lagi")
	}
}

func TestEscrow_ConcurrentDoubleHoldAndRaceCancelVsApprove(t *testing.T) {
	f, perms, pubID := setupOpenPaidFixture(t, "escrow_race")
	ctx := t.Context()
	tr := true
	if _, err := perms.Update(ctx, pubID, f.creator, store.GroupPermissionsPatch{RequireApproval: &tr}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, pubID, 50, true); err != nil {
		t.Fatal(err)
	}
	f.grant(t, f.guest, 500, "gr1")

	// 1. 6 goroutine paralel mencoba hold escrow untuk user & grup sama dengan key berbeda
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = f.stars.PurchasePublicGroup(ctx, pubID, f.guest, 50, fmt.Sprintf("par_%d", i))
		}(i)
	}
	wg.Wait()
	if bal := f.assertInvariant(t, f.guest); bal != 450 {
		t.Fatalf("double escrow paralel harus potong 50 saja (saldo 450), got %d", bal)
	}

	// 2. Race: user Cancel bersamaan dengan admin Approve -> tepat 1 yang menang, saldo & membership konsisten!
	pend, err := f.inv.ListPending(ctx, pubID, f.creator)
	if err != nil || len(pend) != 1 {
		t.Fatalf("harus ada 1 pending, got %d err=%v", len(pend), err)
	}
	reqID := pend[0].ID
	var approveErr, cancelErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, approveErr = f.inv.Respond(ctx, pubID, reqID, f.creator, true)
	}()
	go func() {
		defer wg.Done()
		cancelErr = f.inv.CancelPublicRequest(ctx, pubID, f.guest)
	}()
	wg.Wait()
	if (approveErr == nil) == (cancelErr == nil) {
		t.Fatalf("harus tepat satu menang (approveErr=%v, cancelErr=%v)", approveErr, cancelErr)
	}
	bal := f.assertInvariant(t, f.guest)
	role, _ := f.gs.GetUserRoleInGroup(pubID, f.guest)
	if approveErr == nil && (bal != 450 || role != "member") {
		t.Fatalf("jika approve menang: bal=450 role=member, got bal=%d role=%q", bal, role)
	}
	if cancelErr == nil && (bal != 500 || role != "") {
		t.Fatalf("jika cancel menang: bal=500 role='', got bal=%d role=%q", bal, role)
	}
}

func TestEscrow_AccountEraserAndDebtRepayOnRefund(t *testing.T) {
	f, perms, pubID := setupOpenPaidFixture(t, "escrow_erase_debt")
	ctx := t.Context()
	tr := true
	if _, err := perms.Update(ctx, pubID, f.creator, store.GroupPermissionsPatch{RequireApproval: &tr}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, pubID, 100, true); err != nil {
		t.Fatal(err)
	}

	us := store.NewSQLUserStore(f.ms.DB(), f.ms.DriverName())
	buyer1, _ := us.Register("erase_b1", "B1", "password123")
	buyer2, _ := us.Register("erase_b2", "B2", "password123")
	f.grant(t, buyer1.ID, 150, "ge1")
	f.grant(t, buyer2.ID, 150, "ge2")

	// Kedua pembeli menaruh 100 Star di escrow grup milik creator.
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, buyer1.ID, 100, "ek1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchasePublicGroup(ctx, pubID, buyer2.ID, 100, "ek2"); err != nil {
		t.Fatal(err)
	}
	// Simulasikan buyer2 punya star_debts = 40 sebelum escrow dikembalikan.
	_, err := f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `INSERT INTO star_debts (tenant_id, user_id, amount, updated_at) VALUES ('default', ?, 40, ?)`),
		buyer2.ID, *f.clock)
	if err != nil {
		t.Fatal(err)
	}

	// Creator menghapus akun -> grup memiliki anggota/pewaris atau dibubarkan; semua escrow held wajib refund + paid_groups mati!
	eraser := store.NewSQLAccountEraser(f.ms.DB(), f.ms.DriverName())
	if err := eraser.EraseUser(ctx, f.creator); err != nil {
		t.Fatalf("EraseUser creator gagal: %v", err)
	}
	// buyer1 saldo penuh kembali 150
	if bal := f.assertInvariant(t, buyer1.ID); bal != 150 {
		t.Fatalf("buyer1 harus dapat balik penuh 150 Star, got %d", bal)
	}
	// buyer2: 100 Star refund -> 40 melunasi utang (debt_repay), 60 masuk saldo (50 lama + 60 = 110), utang jadi 0!
	w2, err := f.stars.Wallet(ctx, "default", buyer2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if w2.Debt != 0 || w2.Balance != 110 || w2.HeldStars != 0 {
		t.Fatalf("buyer2 setelah escrow refund + debt_repay harus debt=0 bal=110 held=0, got %+v", w2)
	}
	f.assertInvariant(t, buyer2.ID)
}

func TestUpgradeExistingPreEscrowSchema_AutoMigrate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_pre_escrow.db")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// Buat tabel lama (sebelum 39d7090) TANPA kolom item_type, item_id, dispute_reason, kyc_verified, admin_permissions.
	legacyDDL := []string{
		`CREATE TABLE star_ledger (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			delta INTEGER NOT NULL,
			kind VARCHAR(16) NOT NULL,
			idempotency_key VARCHAR(200) NOT NULL,
			group_id VARCHAR(128) NOT NULL DEFAULT '',
			ref_id VARCHAR(64) NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE TABLE creator_earnings (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			creator_id VARCHAR(64) NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			buyer_id VARCHAR(64) NOT NULL,
			ledger_id VARCHAR(64) NOT NULL,
			stars INTEGER NOT NULL,
			gross_minor BIGINT NOT NULL,
			amount_minor BIGINT NOT NULL,
			currency VARCHAR(3) NOT NULL,
			star_value_minor BIGINT NOT NULL,
			store_fee_pct INTEGER NOT NULL,
			platform_pct INTEGER NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'pending',
			available_at TIMESTAMP NOT NULL,
			reversed_at TIMESTAMP DEFAULT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE TABLE paid_group_creators (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'active',
			granted_by VARCHAR(64) NOT NULL DEFAULT '',
			revoked_by VARCHAR(64) NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		`CREATE TABLE paid_groups (
			group_id VARCHAR(128) PRIMARY KEY,
			creator_id VARCHAR(64) NOT NULL,
			price_stars INTEGER NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT FALSE,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
	}
	for _, q := range legacyDDL {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("seed legacy ddl: %v", err)
		}
	}
	_ = raw.Close()

	// Jalankan NewSQLMessageStore (auto-migrate penuh di atas tabel lama): tidak boleh gagal pada idx_creator_earnings_item!
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("upgrade auto-migrate di atas skema lama gagal: %v", err)
	}
	defer ms.Close()

	// Pastikan kolom baru dan indeks item_type/item_id kini ada.
	var colCount int
	if err := ms.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('creator_earnings') WHERE name IN ('item_type', 'item_id', 'dispute_reason')`).Scan(&colCount); err != nil {
		t.Fatalf("cek pragma_table_info: %v", err)
	}
	if colCount != 3 {
		t.Fatalf("ekspektasi 3 kolom baru di creator_earnings, got %d", colCount)
	}
	var idxName string
	if err := ms.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name='idx_creator_earnings_item'`).Scan(&idxName); err != nil {
		t.Fatalf("indeks idx_creator_earnings_item tidak terbuat setelah ALTER TABLE: %v", err)
	}
}
