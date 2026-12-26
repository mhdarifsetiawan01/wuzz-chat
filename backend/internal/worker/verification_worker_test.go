package worker

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestVerificationWorkerExpireBadgesAppsAndH3ReminderOnce(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "verif_worker.db")
	sqlStore, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	t.Cleanup(func() { _ = sqlStore.Close() })

	if _, err := store.NewSQLReportStore(sqlStore.DB(), sqlStore.DriverName()); err != nil {
		t.Fatalf("NewSQLReportStore: %v", err)
	}
	if _, err := store.NewSQLModerationStore(sqlStore.DB(), sqlStore.DriverName()); err != nil {
		t.Fatalf("NewSQLModerationStore: %v", err)
	}

	inviteStore := store.NewInviteLinkStore(sqlStore.DB(), sqlStore.DriverName())
	starStore := store.NewStarStore(sqlStore.DB(), sqlStore.DriverName(), inviteStore)
	verifStore := store.NewVerificationStore(sqlStore.DB(), sqlStore.DriverName())

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	starStore.SetClock(func() time.Time { return now })
	verifStore.SetClock(func() time.Time { return now })

	st := store.DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	st.ReviewExpiryDays = 7
	st.PaidDurationDays = 30
	if err := verifStore.UpdateSettings(ctx, "admin1", st); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	seedUser := func(id, username, display string, isVerified bool) {
		created := now.Add(-45 * 24 * time.Hour)
		if _, err := sqlStore.DB().Exec(`INSERT INTO users (id, tenant_id, username, display_name, password_hash, avatar_url, is_verified, system_role, created_at)
			VALUES (?, 'default', ?, ?, 'hash', 'https://cdn.example.com/u.jpg', ?, 'user', ?)`,
			id, username, display, isVerified, created); err != nil {
			t.Fatalf("seedUser %s: %v", id, err)
		}
		if _, err := sqlStore.DB().Exec(`INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, name, created_at, updated_at)
			VALUES (?, ?, 'oauth', ?, 'sec', 'Google', ?, ?)`,
			"cred_"+id, id, "google:sub_"+id, created, created); err != nil {
			t.Fatalf("seedCred %s: %v", id, err)
		}
	}

	seedUser("u_rev", "reviewer", "Reviewer", false)
	seedUser("u_legacy", "legacy", "Legacy Permanen", true)
	seedUser("u_exp_app", "exp_app", "Aplikasi Expired", false)
	seedUser("u_paid", "paid_user", "User Berbayar", false)

	// 1. User u_exp_app ajukan verifikasi (escrow 150 Star, expires_at = +7 hari)
	if _, err := starStore.TestGrant(ctx, "default", "admin1", "u_exp_app", 150, "seed", "g_exp_app"); err != nil {
		t.Fatalf("TestGrant u_exp_app: %v", err)
	}
	if _, err := verifStore.SubmitPaidApplication(ctx, starStore, store.SubmitVerificationInput{
		UserID: "u_exp_app", Category: store.VerifCategoryIndividual, IdempotencyKey: "k_exp_app",
	}); err != nil {
		t.Fatalf("SubmitPaidApplication u_exp_app: %v", err)
	}

	// 2. User u_paid ajukan lalu disetujui (aktif 30 hari)
	if _, err := starStore.TestGrant(ctx, "default", "admin1", "u_paid", 150, "seed", "g_paid"); err != nil {
		t.Fatalf("TestGrant u_paid: %v", err)
	}
	subPaid, err := verifStore.SubmitPaidApplication(ctx, starStore, store.SubmitVerificationInput{
		UserID: "u_paid", Category: store.VerifCategoryIndividual, IdempotencyKey: "k_paid",
	})
	if err != nil {
		t.Fatalf("SubmitPaidApplication u_paid: %v", err)
	}
	if _, err := verifStore.ApproveApplication(ctx, starStore, "u_rev", subPaid.Application.ID, "ok"); err != nil {
		t.Fatalf("ApproveApplication u_paid: %v", err)
	}

	var expiredUserIDs []string
	var expiredAppNotices []store.ExpiredVerifAppNotice
	var remindedUsers []string

	w := NewVerificationWorker(verifStore, starStore, time.Minute, VerificationWorkerHooks{
		OnVerificationExpired: func(_ context.Context, userID string) {
			expiredUserIDs = append(expiredUserIDs, userID)
		},
		OnApplicationExpired: func(_ context.Context, notice store.ExpiredVerifAppNotice) {
			expiredAppNotices = append(expiredAppNotices, notice)
		},
		OnH3Reminder: func(_ context.Context, target store.VerifReminderTarget) error {
			remindedUsers = append(remindedUsers, target.UserID)
			return nil
		},
	})

	// Hari ke-8: aplikasi u_exp_app kedaluwarsa & escrow 150 Star kembali; u_paid belum H-3.
	now = now.Add(8 * 24 * time.Hour)
	s1 := w.RunOnce(ctx)
	if s1.ExpiredApplications != 1 || s1.ExpiredVerifications != 0 || s1.RemindersSent != 0 {
		t.Fatalf("day 8 summary unexpected: %+v", s1)
	}
	if len(expiredAppNotices) != 1 || expiredAppNotices[0].UserID != "u_exp_app" || expiredAppNotices[0].Stars != 150 {
		t.Fatalf("unexpected expiredAppNotices: %+v", expiredAppNotices)
	}
	walletExpApp, _ := starStore.Wallet(ctx, "default", "u_exp_app")
	if walletExpApp.Balance != 150 {
		t.Fatalf("expected u_exp_app wallet refunded to 150, got %d", walletExpApp.Balance)
	}

	// Hari ke-28 (sisa 2 hari <= 72 jam): pengingat H-3 terkirim TEPAT 1 KALI
	now = now.Add(20 * 24 * time.Hour)
	s2 := w.RunOnce(ctx)
	if s2.RemindersSent != 1 || len(remindedUsers) != 1 || remindedUsers[0] != "u_paid" {
		t.Fatalf("day 28 H-3 reminder unexpected: summary=%+v reminded=%v", s2, remindedUsers)
	}
	// Jalankan ulang di hari yang sama -> tidak boleh kirim ulang (reminder_h3_sent_at sudah terisi)
	s2Repeat := w.RunOnce(ctx)
	if s2Repeat.RemindersSent != 0 || len(remindedUsers) != 1 {
		t.Fatalf("expected 0 repeat H-3 reminders, got summary=%+v reminded=%v", s2Repeat, remindedUsers)
	}

	// Hari ke-31 (melewati verified_until): u_paid kedaluwarsa & is_verified=false; u_legacy tetap aktif!
	now = now.Add(3 * 24 * time.Hour)
	s3 := w.RunOnce(ctx)
	if s3.ExpiredVerifications != 1 || len(expiredUserIDs) != 1 || expiredUserIDs[0] != "u_paid" {
		t.Fatalf("day 31 expiry unexpected: summary=%+v expired=%v", s3, expiredUserIDs)
	}
	effPaid, _ := verifStore.GetEffectiveVerification(ctx, "u_paid")
	if effPaid.IsVerified || effPaid.Status != store.VerifStatusExpired {
		t.Fatalf("expected u_paid expired & unverified, got %+v", effPaid)
	}
	effLegacy, _ := verifStore.GetEffectiveVerification(ctx, "u_legacy")
	if !effLegacy.IsVerified || effLegacy.Status != store.VerifStatusActive || !effLegacy.IsPermanent {
		t.Fatalf("legacy user must remain permanently verified, got %+v", effLegacy)
	}
}
