package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (fx *verifTestFixture) enablePaidVerification(t *testing.T, requireReview bool) {
	t.Helper()
	st := DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	st.RequireAdminReview = requireReview
	if err := fx.verifStore.UpdateSettings(context.Background(), "admin1", st); err != nil {
		t.Fatalf("enablePaidVerification: %v", err)
	}
}

func (fx *verifTestFixture) grantStars(t *testing.T, userID string, amount int, key string) {
	t.Helper()
	if _, err := fx.starStore.TestGrant(context.Background(), "default", "admin1", userID, amount, "seed test", key); err != nil {
		t.Fatalf("TestGrant %s: %v", userID, err)
	}
}

func TestVerificationSubmitRejectCooldownAndRefund(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()
	fx.enablePaidVerification(t, true)

	fx.seedUser(t, "u1", "arif", "Arif Setiawan", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 30, avatarURL: "https://cdn.example.com/a.jpg", googleSub: "sub_1"})
	fx.seedUser(t, "rev1", "peninjau", "Peninjau", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 60})
	fx.grantStars(t, "u1", 200, "g1")

	// Validasi tautan berbahaya ditolak
	if _, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryIndividual, ReferenceLinks: []string{"javascript:alert(1)"}, IdempotencyKey: "k_bad",
	}); !errors.Is(err, ErrVerificationInvalidLink) {
		t.Fatalf("expected ErrVerificationInvalidLink for javascript:, got %v", err)
	}
	if _, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryIndividual, ReferenceLinks: []string{"http://127.0.0.1/admin"}, IdempotencyKey: "k_ssrf",
	}); !errors.Is(err, ErrVerificationInvalidLink) {
		t.Fatalf("expected ErrVerificationInvalidLink for loopback IP, got %v", err)
	}

	// Submit sukses -> 150 Star ditahan di escrow (sisa 50)
	res, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID:         "u1",
		Category:       VerifCategoryIndividual,
		ReferenceLinks: []string{"https://instagram.com/arif"},
		Note:           "Akun pribadi resmi",
		IdempotencyKey: "apply_1",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication: %v", err)
	}
	if res.Instant || res.StarsCharged != 150 || res.Balance != 50 || res.Application == nil {
		t.Fatalf("unexpected submit result: %+v", res)
	}

	// Idempotent replay tidak memotong ganda
	replay, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryIndividual, IdempotencyKey: "apply_1",
	})
	if err != nil || !replay.AlreadyDone || replay.Balance != 50 {
		t.Fatalf("expected idempotent replay with balance 50, got %+v err=%v", replay, err)
	}

	// Self-review ditolak
	if _, err := fx.verifStore.RejectApplication(ctx, fx.starStore, "u1", res.Application.ID, "coba tolak sendiri"); !errors.Is(err, ErrSelfReviewForbidden) {
		t.Fatalf("expected ErrSelfReviewForbidden, got %v", err)
	}

	// ListApplications single-query memuat data lengkap
	apps, err := fx.verifStore.ListApplications(ctx, VerifAppStatusPending, "", "arif", 25)
	if err != nil || len(apps) != 1 || apps[0].Username != "arif" || !apps[0].GoogleLinked || apps[0].EscrowStatus != EscrowStatusHeld {
		t.Fatalf("ListApplications unexpected: %+v err=%v", apps, err)
	}

	// Reject oleh peninjau -> 150 Star dikembalikan utuh (saldo kembali 200) + cooldown 24 jam
	rejRes, err := fx.verifStore.RejectApplication(ctx, fx.starStore, "rev1", res.Application.ID, "tautan tidak cocok")
	if err != nil || rejRes == nil || rejRes.RefundedStars != 150 || rejRes.TargetUserID != "u1" || rejRes.AppKind != VerifAppPaidInitial {
		t.Fatalf("RejectApplication: res=%+v err=%v", rejRes, err)
	}
	w, err := fx.starStore.Wallet(ctx, "default", "u1")
	if err != nil || w.Balance != 200 {
		t.Fatalf("expected wallet balance 200 after reject, got %+v err=%v", w, err)
	}

	// Ajukan ulang sebelum 24 jam -> ErrVerificationCooldownActive
	if _, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryIndividual, IdempotencyKey: "apply_2",
	}); !errors.Is(err, ErrVerificationCooldownActive) {
		t.Fatalf("expected ErrVerificationCooldownActive, got %v", err)
	}

	// Majukan waktu 25 jam -> bisa ajukan lagi dan batalkan sendiri -> refund utuh
	fx.now = fx.now.Add(25 * time.Hour)
	res2, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryIndividual, IdempotencyKey: "apply_3",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication after cooldown: %v", err)
	}
	cancelledStars, err := fx.verifStore.CancelPendingApplication(ctx, fx.starStore, "u1", res2.Application.ID)
	if err != nil || cancelledStars != 150 {
		t.Fatalf("CancelPendingApplication: refunded=%d err=%v", cancelledStars, err)
	}
	w2, _ := fx.starStore.Wallet(ctx, "default", "u1")
	if w2.Balance != 200 {
		t.Fatalf("expected balance 200 after cancel, got %d", w2.Balance)
	}
}

func TestVerificationApproveAndInstantRenewPreservesRemainingDays(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()
	fx.enablePaidVerification(t, true)

	fx.seedUser(t, "u1", "budi", "Budi Santoso", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 40, avatarURL: "https://cdn.example.com/b.jpg", googleSub: "sub_budi"})
	fx.seedUser(t, "rev1", "mod1", "Mod Satu", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 90})
	fx.grantStars(t, "u1", 400, "g_budi")

	sub, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u1", Category: VerifCategoryBusiness, IdempotencyKey: "budi_1",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication: %v", err)
	}

	// Approve capture escrow & aktifkan 30 hari
	av, err := fx.verifStore.ApproveApplication(ctx, fx.starStore, "rev1", sub.Application.ID, "identitas terverifikasi")
	if err != nil {
		t.Fatalf("ApproveApplication: %v", err)
	}
	if !av.IsVerified || av.Status != VerifStatusActive || av.VerifiedUntil == nil {
		t.Fatalf("ApproveApplication result unexpected: %+v", av)
	}
	origUntil := *av.VerifiedUntil

	// Double-approve harus gagal
	if _, err := fx.verifStore.ApproveApplication(ctx, fx.starStore, "rev1", sub.Application.ID, "ulang"); !errors.Is(err, ErrVerificationAppAlreadyResolved) {
		t.Fatalf("expected ErrVerificationAppAlreadyResolved on double approve, got %v", err)
	}

	// Majukan 27 hari (sisa 3 hari / H-3), lalu perpanjang instan -> sisa 3 hari TIDAK hangus!
	fx.now = fx.now.Add(27 * 24 * time.Hour)
	renewed, err := fx.verifStore.RenewPaidVerification(ctx, fx.starStore, "u1", "renew_1")
	if err != nil {
		t.Fatalf("RenewPaidVerification: %v", err)
	}
	expectedUntil := origUntil.Add(30 * 24 * time.Hour)
	if renewed.VerifiedUntil == nil || !renewed.VerifiedUntil.Equal(expectedUntil) {
		t.Fatalf("expected verified_until %v (remaining 3d preserved), got %v", expectedUntil, renewed.VerifiedUntil)
	}
	w, _ := fx.starStore.Wallet(ctx, "default", "u1")
	if w.Balance != 100 { // 400 - 150 - 150
		t.Fatalf("expected balance 100 after apply+renew, got %d", w.Balance)
	}

	// ManualGrant pada user yang punya escrow pending otomatis melepas escrow
	fx.seedUser(t, "u2", "citra", "Citra", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 40, avatarURL: "https://cdn.example.com/c.jpg", googleSub: "sub_citra"})
	fx.grantStars(t, "u2", 150, "g_citra")
	if _, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u2", Category: VerifCategoryIndividual, IdempotencyKey: "citra_1",
	}); err != nil {
		t.Fatalf("SubmitPaidApplication u2: %v", err)
	}
	if _, err := fx.verifStore.ManualGrant(ctx, fx.starStore, "rev1", "u2", VerifCategoryPublicFigure, 0, "bypass tokoh publik", `{}`); err != nil {
		t.Fatalf("ManualGrant u2: %v", err)
	}
	wCitra, _ := fx.starStore.Wallet(ctx, "default", "u2")
	if wCitra.Balance != 150 {
		t.Fatalf("expected escrow refunded to 150 after ManualGrant, got %d", wCitra.Balance)
	}
}

func TestVerificationPlaySKUAndVoidedAntiFraud(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()
	fx.enablePaidVerification(t, true)

	// Uji PlayProductStarsWithExtras mengenali SKU star_verified_30d
	starSt := DefaultStarSettings()
	if _, ok := starSt.PlayProductStars("star_verified_30d"); ok {
		t.Fatalf("base PlayProductStars should not accept star_verified_30d")
	}
	stars, ok := starSt.PlayProductStarsWithExtras("star_verified_30d", map[string]int{"star_verified_30d": 150})
	if !ok || stars != 150 {
		t.Fatalf("PlayProductStarsWithExtras failed: stars=%d ok=%v", stars, ok)
	}

	fx.seedUser(t, "u_layer1", "fraud1", "Fraud Lapis 1", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 20, avatarURL: "https://cdn.example.com/1.jpg", googleSub: "sub_f1"})
	fx.seedUser(t, "u_layer4", "fraud4", "Fraud Lapis 4", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 20, avatarURL: "https://cdn.example.com/4.jpg", googleSub: "sub_f4"})
	fx.seedUser(t, "rev1", "reviewer", "Reviewer", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 90})

	// Skenario Lapis 1: beli SKU verified 150 Star -> ajukan (escrow held) -> pembelian di-void -> escrow & aplikasi batal!
	if _, err := fx.starStore.CreditPlayPurchase(ctx, PlayCreditInput{
		UserID: "u_layer1", TokenHash: "tok_hash_l1", PurchaseToken: "tok_l1",
		OrderID: "ord_1", ProductID: "star_verified_30d", Stars: 150, PurchaseTime: fx.now,
	}); err != nil {
		t.Fatalf("CreditPlayPurchase l1: %v", err)
	}
	sub1, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u_layer1", Category: VerifCategoryIndividual, IdempotencyKey: "f1_apply",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication l1: %v", err)
	}
	vres1, err := fx.starStore.VoidPlayPurchaseDetailed(ctx, "tok_hash_l1", 1)
	if err != nil || !vres1.Voided || vres1.CancelledEscrows != 1 {
		t.Fatalf("VoidPlayPurchaseDetailed l1 unexpected: %+v err=%v", vres1, err)
	}
	app1After, err := fx.verifStore.getApplicationByID(ctx, sub1.Application.ID)
	if err != nil || app1After.Status != VerifAppStatusCancelled || app1After.ReviewNote != "buyer_play_voided" {
		t.Fatalf("expected app cancelled with buyer_play_voided, got %+v err=%v", app1After, err)
	}

	// Skenario Lapis 4: beli 150 Star -> ajukan -> admin approve (aktif) -> pembelian di-void (short = 150) -> lencana dicabut!
	if _, err := fx.starStore.CreditPlayPurchase(ctx, PlayCreditInput{
		UserID: "u_layer4", TokenHash: "tok_hash_l4", PurchaseToken: "tok_l4",
		OrderID: "ord_4", ProductID: "star_verified_30d", Stars: 150, PurchaseTime: fx.now,
	}); err != nil {
		t.Fatalf("CreditPlayPurchase l4: %v", err)
	}
	sub4, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u_layer4", Category: VerifCategoryIndividual, IdempotencyKey: "f4_apply",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication l4: %v", err)
	}
	if _, err := fx.verifStore.ApproveApplication(ctx, fx.starStore, "rev1", sub4.Application.ID, "ok"); err != nil {
		t.Fatalf("ApproveApplication l4: %v", err)
	}
	vres4, err := fx.starStore.VoidPlayPurchaseDetailed(ctx, "tok_hash_l4", 1)
	if err != nil || !vres4.Voided || vres4.RevokedVerificationUserID != "u_layer4" {
		t.Fatalf("VoidPlayPurchaseDetailed l4 unexpected: %+v err=%v", vres4, err)
	}
	eff4, err := fx.verifStore.GetEffectiveVerification(ctx, "u_layer4")
	if err != nil || eff4.IsVerified || eff4.Status != VerifStatusRevoked || eff4.RevokeReason != "buyer_play_voided" {
		t.Fatalf("expected u_layer4 revoked with buyer_play_voided, got %+v err=%v", eff4, err)
	}
	debt4, err := fx.starStore.Debt(ctx, "u_layer4")
	if err != nil || debt4 != 150 {
		t.Fatalf("expected star_debts = 150 for u_layer4, got %d err=%v", debt4, err)
	}
	auditLogs, err := fx.verifStore.ListAuditLogs(ctx, VerifAuditVoidedRevoke, "fraud4", 10)
	if err != nil || len(auditLogs) != 1 {
		t.Fatalf("expected 1 voided_revoke audit log, got %+v err=%v", auditLogs, err)
	}
}

func TestVerificationProfileLockAndAccountEraser(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()
	fx.enablePaidVerification(t, true)

	fx.seedUser(t, "u_rev", "reviewer", "Reviewer", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 90})
	fx.seedUser(t, "u_lock", "lock_user", "Nama Asli", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 30, avatarURL: "https://cdn.example.com/l.jpg", googleSub: "sub_lock"})
	fx.grantStars(t, "u_lock", 150, "g_lock")

	sub, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u_lock", Category: VerifCategoryIndividual, IdempotencyKey: "k_lock",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication: %v", err)
	}
	approved, err := fx.verifStore.ApproveApplication(ctx, fx.starStore, "u_rev", sub.Application.ID, "ok")
	if err != nil {
		t.Fatalf("ApproveApplication: %v", err)
	}
	origUntil := *approved.VerifiedUntil

	// Ubah bio/avatar saja (display_name & username sama) -> tidak memicu Profile Lock
	pausedSame, _, err := fx.verifStore.OnProfileIdentityChanged(ctx, "u_lock", "Nama Asli", "Nama Asli", "lock_user", "lock_user")
	if err != nil || pausedSame {
		t.Fatalf("expected no pause when identity unchanged, paused=%v err=%v", pausedSame, err)
	}

	// Ubah display_name -> Profile Lock aktif (is_verified=false, status=pending_rereview, verified_until utuh)
	if _, err := fx.sqlStore.DB().Exec(`UPDATE users SET display_name = ? WHERE id = ?`, "Nama Baru", "u_lock"); err != nil {
		t.Fatalf("update display_name: %v", err)
	}
	paused, rrAppID, err := fx.verifStore.OnProfileIdentityChanged(ctx, "u_lock", "Nama Asli", "Nama Baru", "lock_user", "lock_user")
	if err != nil || !paused || rrAppID == "" {
		t.Fatalf("OnProfileIdentityChanged failed: paused=%v appID=%s err=%v", paused, rrAppID, err)
	}
	effPaused, err := fx.verifStore.GetEffectiveVerification(ctx, "u_lock")
	if err != nil || effPaused.IsVerified || effPaused.Status != VerifStatusPendingReReview {
		t.Fatalf("expected pending_rereview & is_verified=false, got %+v err=%v", effPaused, err)
	}
	if effPaused.VerifiedUntil == nil || !effPaused.VerifiedUntil.Equal(origUntil) {
		t.Fatalf("expected verified_until preserved %v, got %v", origUntil, effPaused.VerifiedUntil)
	}

	// Approve re-review -> is_verified=true kembali dengan verified_until tetap sama & approved_display_name terupdate
	restored, err := fx.verifStore.ApproveApplication(ctx, fx.starStore, "u_rev", rrAppID, "nama baru sah")
	if err != nil {
		t.Fatalf("ApproveApplication rereview: %v", err)
	}
	if !restored.IsVerified || restored.Status != VerifStatusActive || restored.ApprovedDisplayName != "Nama Baru" ||
		restored.VerifiedUntil == nil || !restored.VerifiedUntil.Equal(origUntil) {
		t.Fatalf("unexpected restored verification: %+v", restored)
	}

	// AccountEraser pada user dengan pengajuan pending & escrow held -> escrow dilepas, app dibatalkan, audit tetap ada
	fx.seedUser(t, "u_erase", "erase_me", "Erase Me", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 30, avatarURL: "https://cdn.example.com/e.jpg", googleSub: "sub_erase"})
	fx.grantStars(t, "u_erase", 150, "g_erase")
	subErase, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u_erase", Category: VerifCategoryIndividual, IdempotencyKey: "k_erase",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication u_erase: %v", err)
	}
	eraser := NewSQLAccountEraser(fx.sqlStore.DB(), fx.sqlStore.DriverName())
	if err := eraser.EraseUser(ctx, "u_erase"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	appAfterErase, err := fx.verifStore.getApplicationByID(ctx, subErase.Application.ID)
	if err != nil || appAfterErase.Status != VerifAppStatusCancelled || appAfterErase.ReviewNote != "account_deleted" {
		t.Fatalf("expected cancelled app after EraseUser, got %+v err=%v", appAfterErase, err)
	}
	// Escrow sudah dilepas & audit log tetap dipertahankan
	wErase, err := fx.starStore.Wallet(ctx, "default", "u_erase")
	if err != nil || wErase.Balance != 150 {
		t.Fatalf("expected u_erase escrow refunded to 150, got %+v err=%v", wErase, err)
	}
	logsErase, err := fx.verifStore.ListAuditLogs(ctx, "", "u_erase", 10)
	if err != nil || len(logsErase) == 0 {
		t.Fatalf("expected verification_audit_logs preserved after EraseUser, got %+v err=%v", logsErase, err)
	}
}

func TestVerificationRefundSpendReturnsActualRefundAmount(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()

	st := DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	st.RequireAdminReview = false // mode instan untuk uji spend + refund
	if err := fx.verifStore.UpdateSettings(ctx, "admin1", st); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	fx.seedUser(t, "u_ref", "ref_user", "Ref User", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 30, avatarURL: "https://cdn.example.com/r.jpg", googleSub: "sub_ref"})
	// Saldo awal 500 ★ -> belanja verifikasi 150 ★ (sisa 350 ★) -> refund wajib mengembalikan 150 (BUKAN 500!)
	fx.grantStars(t, "u_ref", 500, "g_ref_500")
	sub, err := fx.verifStore.SubmitPaidApplication(ctx, fx.starStore, SubmitVerificationInput{
		UserID: "u_ref", Category: VerifCategoryIndividual, IdempotencyKey: "k_ref_1",
	})
	if err != nil || sub.Verification == nil || sub.Verification.LastSpendLedgerID == "" {
		t.Fatalf("SubmitPaidApplication: %+v err=%v", sub, err)
	}
	spendID, err := fx.verifStore.RevokeVerification(ctx, "admin1", "u_ref", "kesalahan teknis")
	if err != nil || spendID == "" {
		t.Fatalf("RevokeVerification: spendID=%q err=%v", spendID, err)
	}
	refunded, err := fx.verifStore.RefundVerificationSpend(ctx, fx.starStore, "admin1", spendID, "kesalahan teknis")
	if err != nil {
		t.Fatalf("RefundVerificationSpend: %v", err)
	}
	if refunded != 150 {
		t.Fatalf("expected actual refunded amount 150 (not wallet balance 500), got %d", refunded)
	}
	w, err := fx.starStore.Wallet(ctx, "default", "u_ref")
	if err != nil || w.Balance != 500 {
		t.Fatalf("expected wallet balance restored to 500, got %+v err=%v", w, err)
	}
}
