package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type verifTestFixture struct {
	sqlStore   *SQLMessageStore
	userStore  *SQLUserStore
	starStore  *StarStore
	verifStore *VerificationStore
	modStore   *SQLModerationStore
	repStore   *SQLReportStore
	now        time.Time
}

func newVerifTestFixture(t *testing.T) *verifTestFixture {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "verif.db")
	sqlStore, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	t.Cleanup(func() { _ = sqlStore.Close() })

	repStore, err := NewSQLReportStore(sqlStore.DB(), sqlStore.DriverName())
	if err != nil {
		t.Fatalf("NewSQLReportStore: %v", err)
	}
	modStore, err := NewSQLModerationStore(sqlStore.DB(), sqlStore.DriverName())
	if err != nil {
		t.Fatalf("NewSQLModerationStore: %v", err)
	}

	userStore := NewSQLUserStore(sqlStore.DB(), sqlStore.DriverName())
	inviteStore := NewInviteLinkStore(sqlStore.DB(), sqlStore.DriverName())
	starStore := NewStarStore(sqlStore.DB(), sqlStore.DriverName(), inviteStore)
	verifStore := NewVerificationStore(sqlStore.DB(), sqlStore.DriverName())

	fx := &verifTestFixture{
		sqlStore:   sqlStore,
		userStore:  userStore,
		starStore:  starStore,
		verifStore: verifStore,
		modStore:   modStore,
		repStore:   repStore,
		now:        time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC),
	}
	starStore.SetClock(func() time.Time { return fx.now })
	verifStore.SetClock(func() time.Time { return fx.now })
	return fx
}

func (fx *verifTestFixture) seedUser(t *testing.T, id, username, displayName string, opts struct {
	tenantID    string
	isVerified  bool
	systemRole  string
	avatarURL   string
	ageDays     int
	googleSub   string
	suspendedAt *time.Time
}) {
	t.Helper()
	if opts.tenantID == "" {
		opts.tenantID = "default"
	}
	if opts.systemRole == "" {
		opts.systemRole = "user"
	}
	createdAt := fx.now.Add(-time.Duration(opts.ageDays) * 24 * time.Hour)
	_, err := fx.sqlStore.DB().Exec(`INSERT INTO users (id, tenant_id, username, display_name, password_hash, avatar_url, is_verified, system_role, suspended_at, created_at)
		VALUES (?, ?, ?, ?, 'hash', ?, ?, ?, ?, ?)`,
		id, opts.tenantID, username, displayName, opts.avatarURL, opts.isVerified, opts.systemRole, opts.suspendedAt, createdAt)
	if err != nil {
		t.Fatalf("seedUser %s: %v", id, err)
	}
	if opts.googleSub != "" {
		_, err := fx.sqlStore.DB().Exec(`INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, name, created_at, updated_at)
			VALUES (?, ?, 'oauth', ?, 'secret', 'Google', ?, ?)`,
			"cred_"+id, id, "google:"+opts.googleSub, createdAt, createdAt)
		if err != nil {
			t.Fatalf("seedGoogleCred %s: %v", id, err)
		}
	}
}

func TestVerificationSettingsAndCache(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()

	st, err := fx.verifStore.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if st.PaidRegistrationEnabled {
		t.Fatalf("expected PaidRegistrationEnabled default false")
	}
	if st.PaidPriceStars != 150 || st.PaidDurationDays != 30 || st.VerifiedPlayProductID != "star_verified_30d" {
		t.Fatalf("unexpected default settings: %+v", st)
	}

	pub1, err := fx.verifStore.GetPublicConfig(ctx)
	if err != nil {
		t.Fatalf("GetPublicConfig: %v", err)
	}
	if pub1.PaidRegistrationEnabled || !pub1.ShowFreeComingSoon {
		t.Fatalf("unexpected public config: %+v", pub1)
	}

	// Validasi batas ditolak
	bad := st
	bad.PaidPriceStars = 0
	if err := fx.verifStore.UpdateSettings(ctx, "admin1", bad); !errors.Is(err, ErrVerificationInvalidSettings) {
		t.Fatalf("expected ErrVerificationInvalidSettings, got %v", err)
	}

	// Update valid meng-invalidate cache public config + catat audit log
	st.PaidRegistrationEnabled = true
	st.PaidPriceStars = 200
	st.VerifiedPlayProductStars = 200
	if err := fx.verifStore.UpdateSettings(ctx, "admin1", st); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	pub2, err := fx.verifStore.GetPublicConfig(ctx)
	if err != nil {
		t.Fatalf("GetPublicConfig after update: %v", err)
	}
	if !pub2.PaidRegistrationEnabled {
		t.Fatalf("expected cache invalidated and PaidRegistrationEnabled=true")
	}

	logs, err := fx.verifStore.ListAuditLogs(ctx, VerifAuditSettingsUpdated, "", 10)
	if err != nil || len(logs) != 1 || logs[0].ActorUserID != "admin1" {
		t.Fatalf("expected 1 settings_updated audit log, got %+v err=%v", logs, err)
	}
}

func TestVerificationLegacyUserGuardAndActiveList(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()

	fx.seedUser(t, "u_legacy", "legacy_vip", "Legacy VIP", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{isVerified: true, ageDays: 100})

	fx.seedUser(t, "u_normal", "biasa", "User Biasa", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{isVerified: false, ageDays: 30})

	eff, err := fx.verifStore.GetEffectiveVerification(ctx, "u_legacy")
	if err != nil {
		t.Fatalf("GetEffectiveVerification legacy: %v", err)
	}
	if !eff.IsVerified || eff.Status != VerifStatusActive || eff.Source != VerifSourceFreeManual || !eff.IsPermanent || eff.VerifiedUntil != nil {
		t.Fatalf("legacy user guard mismatch: %+v", eff)
	}

	active, err := fx.verifStore.ListActiveVerifications(ctx, "", "legacy", 25)
	if err != nil {
		t.Fatalf("ListActiveVerifications: %v", err)
	}
	if len(active) != 1 || active[0].UserID != "u_legacy" || !active[0].IsLegacy || !active[0].IsPermanent {
		t.Fatalf("expected legacy user in active list, got %+v", active)
	}

	// escapeLike test: pencarian wildcard '%' tidak boleh mencocokkan semua user
	wild, err := fx.verifStore.ListActiveVerifications(ctx, "", "%", 25)
	if err != nil {
		t.Fatalf("ListActiveVerifications wildcard: %v", err)
	}
	if len(wild) != 0 {
		t.Fatalf("expected 0 results for literal '%%', got %d", len(wild))
	}
}

func TestVerificationReviewersAndManualGrantRevoke(t *testing.T) {
	fx := newVerifTestFixture(t)
	ctx := context.Background()

	suspTime := fx.now.Add(-time.Hour)
	fx.seedUser(t, "u_admin", "admin_utama", "Admin Utama", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{systemRole: "wuzz_admin", ageDays: 365})

	fx.seedUser(t, "u_rev", "peninjau1", "Peninjau Satu", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 60})

	fx.seedUser(t, "u_target", "tokoh_resmi", "Tokoh Resmi", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 90, avatarURL: "https://cdn.example.com/a.jpg"})

	fx.seedUser(t, "u_susp", "akun_susp", "Akun Susp", struct {
		tenantID    string
		isVerified  bool
		systemRole  string
		avatarURL   string
		ageDays     int
		googleSub   string
		suspendedAt *time.Time
	}{ageDays: 90, suspendedAt: &suspTime})

	// Delegasi peninjau
	if ok, err := fx.verifStore.IsReviewer(ctx, "u_rev"); err != nil || ok {
		t.Fatalf("expected not reviewer initially, ok=%v err=%v", ok, err)
	}
	if err := fx.verifStore.GrantReviewer(ctx, "u_admin", "u_rev", "tim operasional"); err != nil {
		t.Fatalf("GrantReviewer: %v", err)
	}
	if ok, err := fx.verifStore.IsReviewer(ctx, "u_rev"); err != nil || !ok {
		t.Fatalf("expected reviewer active, ok=%v err=%v", ok, err)
	}
	revs, err := fx.verifStore.ListReviewers(ctx)
	if err != nil || len(revs) != 1 || revs[0].Username != "peninjau1" {
		t.Fatalf("ListReviewers unexpected: %+v err=%v", revs, err)
	}
	if err := fx.verifStore.RevokeReviewer(ctx, "u_admin", "u_rev"); err != nil {
		t.Fatalf("RevokeReviewer: %v", err)
	}
	if ok, err := fx.verifStore.IsReviewer(ctx, "u_rev"); err != nil || ok {
		t.Fatalf("expected reviewer revoked, ok=%v err=%v", ok, err)
	}

	// Lookup exact @username
	lk, err := fx.verifStore.LookupTargetByUsername(ctx, "@TOKOH_RESMI")
	if err != nil || lk.UserID != "u_target" || lk.Suspended || lk.Deleted {
		t.Fatalf("LookupTargetByUsername unexpected: %+v err=%v", lk, err)
	}

	// ManualGrant menolak target suspended
	if _, err := fx.verifStore.ManualGrant(ctx, fx.starStore, "u_admin", "u_susp", VerifCategoryPublicFigure, 0, "bypass mitra resmi", `{}`); !errors.Is(err, ErrVerificationTargetSuspendedOrDeleted) {
		t.Fatalf("expected ErrVerificationTargetSuspendedOrDeleted, got %v", err)
	}

	// ManualGrant sukses (permanen)
	granted, err := fx.verifStore.ManualGrant(ctx, fx.starStore, "u_admin", "u_target", VerifCategoryPublicFigure, 0, "mitra resmi WuzzChat", `{"ip":"127.0.0.1"}`)
	if err != nil {
		t.Fatalf("ManualGrant: %v", err)
	}
	if !granted.IsVerified || !granted.IsPermanent || granted.ApprovedDisplayName != "Tokoh Resmi" {
		t.Fatalf("unexpected ManualGrant result: %+v", granted)
	}

	// Verifikasi sinkronisasi ke users.is_verified
	eff, err := fx.verifStore.GetEffectiveVerification(ctx, "u_target")
	if err != nil || !eff.IsVerified || eff.Status != VerifStatusActive {
		t.Fatalf("GetEffectiveVerification after grant: %+v err=%v", eff, err)
	}

	// LogSecurityEvent (manual_grant_auth_failed)
	if err := fx.verifStore.LogSecurityEvent(ctx, "u_target", "u_admin", VerifAuditManualGrantAuthFailed, "invalid_admin_password", `{"ip":"1.2.3.4"}`); err != nil {
		t.Fatalf("LogSecurityEvent: %v", err)
	}

	// RevokeVerification
	if _, err := fx.verifStore.RevokeVerification(ctx, "u_admin", "u_target", "pelanggaran kebijakan identitas"); err != nil {
		t.Fatalf("RevokeVerification: %v", err)
	}
	eff2, err := fx.verifStore.GetEffectiveVerification(ctx, "u_target")
	if err != nil || eff2.IsVerified || eff2.Status != VerifStatusRevoked || eff2.RevokeReason != "pelanggaran kebijakan identitas" {
		t.Fatalf("GetEffectiveVerification after revoke: %+v err=%v", eff2, err)
	}

	// Audit log lengkap
	allLogs, err := fx.verifStore.ListAuditLogs(ctx, "", "", 50)
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	// reviewer_granted, reviewer_revoked, manual_grant, manual_grant_auth_failed, revoke = 5 entries
	if len(allLogs) != 5 {
		t.Fatalf("expected 5 audit logs, got %d: %+v", len(allLogs), allLogs)
	}
}
