package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// StarItemVerifiedBadge adalah item_type pada star_escrows dan star_ledger untuk verifikasi akun.
	StarItemVerifiedBadge = "verified_badge"

	verificationTenantDefault  = "default"
	verificationSettingsRowID  = 1
	verificationConfigCacheTTL = 30 * time.Second

	// Status verifikasi pada tabel account_verifications.
	VerifStatusNone            = "none"
	VerifStatusActive          = "active"
	VerifStatusPendingReReview = "pending_rereview"
	VerifStatusExpired         = "expired"
	VerifStatusRevoked         = "revoked"

	// Sumber verifikasi (source-agnostic agar siap diperluas tanpa ubah users.is_verified).
	VerifSourcePaidStar    = "paid_star"
	VerifSourceFreeManual  = "free_manual"
	VerifSourceFreeApp     = "free_application"
	VerifSourcePaidPlaySub = "paid_play_sub"

	// Jenis pengajuan pada tabel verification_applications.
	VerifAppPaidInitial     = "paid_initial"
	VerifAppProfileReReview = "profile_rereview"
	VerifAppFreeInitial     = "free_initial"

	// Jalur pengajuan.
	VerifTrackPaidStar    = "paid_star"
	VerifTrackFree        = "free"
	VerifTrackPaidPlaySub = "paid_play_sub"

	// Status pengajuan pada tabel verification_applications.
	VerifAppStatusPending   = "pending_review"
	VerifAppStatusApproved  = "approved"
	VerifAppStatusRejected  = "rejected"
	VerifAppStatusCancelled = "cancelled"
	VerifAppStatusExpired   = "expired"

	// Kategori akun terverifikasi yang valid.
	VerifCategoryIndividual   = "individual"
	VerifCategoryBusiness     = "business"
	VerifCategoryCommunity    = "community"
	VerifCategoryPublicFigure = "public_figure"

	// Aksi audit log verifikasi (append-only).
	VerifAuditSubmit                = "submit"
	VerifAuditCancel                = "cancel"
	VerifAuditApprove               = "approve"
	VerifAuditReject                = "reject"
	VerifAuditExpireApp             = "expire_app"
	VerifAuditRenewInstant          = "renew_instant"
	VerifAuditReReviewTriggered     = "rereview_triggered"
	VerifAuditReReviewApproved      = "rereview_approved"
	VerifAuditReReviewRejected      = "rereview_rejected"
	VerifAuditManualGrant           = "manual_grant"
	VerifAuditManualGrantAuthFailed = "manual_grant_auth_failed"
	VerifAuditRevoke                = "revoke"
	VerifAuditExpired               = "expired"
	VerifAuditVoidedRevoke          = "voided_revoke"
	VerifAuditSettingsUpdated       = "settings_updated"
	VerifAuditReviewerGranted       = "reviewer_granted"
	VerifAuditReviewerRevoked       = "reviewer_revoked"
)

var (
	ErrVerificationInvalidSettings          = errors.New("pengaturan verifikasi tidak valid")
	ErrVerificationTenant                   = errors.New("verifikasi akun hanya tersedia untuk tenant default")
	ErrVerificationInvalidCategory          = errors.New("kategori verifikasi tidak valid")
	ErrVerificationInvalidLink              = errors.New("tautan referensi tidak valid")
	ErrVerificationNoteTooLong              = errors.New("catatan pengajuan melebihi batas karakter")
	ErrVerificationReasonRequired           = errors.New("alasan wajib diisi")
	ErrVerificationClosed                   = errors.New("pendaftaran verifikasi berbayar sedang ditutup")
	ErrVerificationNotEligible              = errors.New("akun belum memenuhi syarat verifikasi")
	ErrVerificationCooldownActive           = errors.New("akun masih dalam masa tunggu setelah penolakan")
	ErrVerificationAccountSuspended         = errors.New("akun sedang ditangguhkan")
	ErrVerificationAlreadyVerified          = errors.New("akun sudah terverifikasi")
	ErrVerificationAppAlreadyPending        = errors.New("masih ada pengajuan verifikasi yang sedang ditinjau")
	ErrVerificationAppNotFound              = errors.New("pengajuan verifikasi tidak ditemukan")
	ErrVerificationAppAlreadyResolved       = errors.New("pengajuan verifikasi sudah diproses")
	ErrVerificationRenewalNotAllowed        = errors.New("perpanjangan instan tidak tersedia untuk status saat ini")
	ErrSelfReviewForbidden                  = errors.New("peninjau tidak dapat memproses pengajuan miliknya sendiri")
	ErrVerificationTargetNotFound           = errors.New("akun target tidak ditemukan")
	ErrVerificationTargetSuspendedOrDeleted = errors.New("akun target sedang ditangguhkan atau sudah dihapus")
	ErrVerificationNotActive                = errors.New("akun tidak memiliki lencana verifikasi aktif")
)

// IsValidVerificationCategory memeriksa apakah kategori verifikasi termasuk daftar yang diizinkan.
func IsValidVerificationCategory(cat string) bool {
	switch cat {
	case VerifCategoryIndividual, VerifCategoryBusiness, VerifCategoryCommunity, VerifCategoryPublicFigure:
		return true
	default:
		return false
	}
}

// VerificationPublicConfig adalah subset pengaturan verifikasi yang diekspos ke GET /api/config.
type VerificationPublicConfig struct {
	PaidRegistrationEnabled bool `json:"paid_registration_enabled"`
	ShowFreeComingSoon      bool `json:"show_free_coming_soon"`
	ShowEntryInSettings     bool `json:"show_entry_in_settings"`
	ShowEntryInProfile      bool `json:"show_entry_in_profile"`
}

// VerificationSettings menyimpan seluruh konfigurasi verifikasi akun (singleton id = 1).
type VerificationSettings struct {
	PaidRegistrationEnabled   bool      `json:"paid_registration_enabled"`
	ShowFreeComingSoon        bool      `json:"show_free_coming_soon"`
	ShowEntryInSettings       bool      `json:"show_entry_in_settings"`
	ShowEntryInProfile        bool      `json:"show_entry_in_profile"`
	RequireAdminReview        bool      `json:"require_admin_review"`
	RenewalInstantIfUnchanged bool      `json:"renewal_instant_if_unchanged"`
	RequireGoogleLinked       bool      `json:"require_google_linked"`
	MinAccountAgeDays         int       `json:"min_account_age_days"`
	RejectCooldownHours       int       `json:"reject_cooldown_hours"`
	ReviewExpiryDays          int       `json:"review_expiry_days"`
	PaidPriceStars            int       `json:"paid_price_stars"`
	PaidDurationDays          int       `json:"paid_duration_days"`
	VerifiedPlayProductID     string    `json:"verified_play_product_id"`
	VerifiedPlayProductStars  int       `json:"verified_play_product_stars"`
	UpdatedBy                 string    `json:"updated_by,omitempty"`
	UpdatedAt                 time.Time `json:"updated_at,omitempty"`
}

// DefaultVerificationSettings mengembalikan konfigurasi bawaan yang aman saat rilis awal.
func DefaultVerificationSettings() VerificationSettings {
	return VerificationSettings{
		PaidRegistrationEnabled:   false,
		ShowFreeComingSoon:        true,
		ShowEntryInSettings:       true,
		ShowEntryInProfile:        true,
		RequireAdminReview:        true,
		RenewalInstantIfUnchanged: true,
		RequireGoogleLinked:       true,
		MinAccountAgeDays:         7,
		RejectCooldownHours:       24,
		ReviewExpiryDays:          7,
		PaidPriceStars:            150,
		PaidDurationDays:          30,
		VerifiedPlayProductID:     "star_verified_30d",
		VerifiedPlayProductStars:  150,
	}
}

// Validate memeriksa seluruh rentang aman konfigurasi verifikasi.
func (s VerificationSettings) Validate() error {
	if s.PaidPriceStars < 1 || s.PaidPriceStars > 100000 {
		return fmt.Errorf("%w: paid_price_stars harus antara 1 dan 100000", ErrVerificationInvalidSettings)
	}
	if s.PaidDurationDays < 1 || s.PaidDurationDays > 365 {
		return fmt.Errorf("%w: paid_duration_days harus antara 1 dan 365", ErrVerificationInvalidSettings)
	}
	if s.MinAccountAgeDays < 0 || s.MinAccountAgeDays > 365 {
		return fmt.Errorf("%w: min_account_age_days harus antara 0 dan 365", ErrVerificationInvalidSettings)
	}
	if s.RejectCooldownHours < 0 || s.RejectCooldownHours > 720 {
		return fmt.Errorf("%w: reject_cooldown_hours harus antara 0 dan 720", ErrVerificationInvalidSettings)
	}
	if s.ReviewExpiryDays < 1 || s.ReviewExpiryDays > 30 {
		return fmt.Errorf("%w: review_expiry_days harus antara 1 dan 30", ErrVerificationInvalidSettings)
	}
	if s.VerifiedPlayProductStars < 0 || s.VerifiedPlayProductStars > 100000 {
		return fmt.Errorf("%w: verified_play_product_stars harus antara 0 dan 100000", ErrVerificationInvalidSettings)
	}
	pid := strings.TrimSpace(s.VerifiedPlayProductID)
	if len(pid) > 64 {
		return fmt.Errorf("%w: verified_play_product_id terlalu panjang", ErrVerificationInvalidSettings)
	}
	for _, r := range pid {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-') {
			return fmt.Errorf("%w: verified_play_product_id mengandung karakter tidak valid", ErrVerificationInvalidSettings)
		}
	}
	if pid != "" && s.VerifiedPlayProductStars <= 0 {
		return fmt.Errorf("%w: verified_play_product_stars wajib > 0 jika product_id diisi", ErrVerificationInvalidSettings)
	}
	return nil
}

// PublicConfig mengonversi pengaturan penuh menjadi subset publik untuk /api/config.
func (s VerificationSettings) PublicConfig() VerificationPublicConfig {
	return VerificationPublicConfig{
		PaidRegistrationEnabled: s.PaidRegistrationEnabled,
		ShowFreeComingSoon:      s.ShowFreeComingSoon,
		ShowEntryInSettings:     s.ShowEntryInSettings,
		ShowEntryInProfile:      s.ShowEntryInProfile,
	}
}

// VerificationEvidence adalah struktur bukti generik dalam evidence_json (extensible untuk government_id masa depan).
type VerificationEvidence struct {
	Type  string `json:"type"`
	Label string `json:"label,omitempty"`
	URL   string `json:"url,omitempty"`
	Value string `json:"value,omitempty"`
}

// AccountVerification menyimpan status verifikasi efektif atau terakhir milik satu user.
type AccountVerification struct {
	UserID              string     `json:"user_id"`
	TenantID            string     `json:"tenant_id,omitempty"`
	Status              string     `json:"status"`
	Source              string     `json:"source"`
	Category            string     `json:"category"`
	IsVerified          bool       `json:"is_verified"`
	IsPermanent         bool       `json:"is_permanent"`
	VerifiedAt          *time.Time `json:"verified_at"`
	VerifiedUntil       *time.Time `json:"verified_until"`
	ApprovedDisplayName string     `json:"approved_display_name,omitempty"`
	ApprovedUsername    string     `json:"approved_username,omitempty"`
	LastApplicationID   string     `json:"last_application_id,omitempty"`
	LastSpendLedgerID   string     `json:"last_spend_ledger_id,omitempty"`
	ExternalSubID       string     `json:"external_sub_id,omitempty"`
	RevokeReason        string     `json:"revoke_reason,omitempty"`
	RevokedBy           string     `json:"revoked_by,omitempty"`
	RevokedAt           *time.Time `json:"revoked_at,omitempty"`
	ReminderH3SentAt    *time.Time `json:"reminder_h3_sent_at,omitempty"`
	CooldownUntil       *time.Time `json:"cooldown_until"`
	CreatedAt           time.Time  `json:"created_at,omitempty"`
	UpdatedAt           time.Time  `json:"updated_at,omitempty"`
}

// VerificationApplication merepresentasikan satu pengajuan baru atau tinjau ulang profil.
type VerificationApplication struct {
	ID                 string                 `json:"id"`
	TenantID           string                 `json:"tenant_id,omitempty"`
	UserID             string                 `json:"user_id"`
	Kind               string                 `json:"kind"`
	Track              string                 `json:"track"`
	Status             string                 `json:"status"`
	Category           string                 `json:"category"`
	Evidence           []VerificationEvidence `json:"evidence"`
	EvidenceJSON       string                 `json:"-"`
	ApplicantNote      string                 `json:"applicant_note"`
	StarsAmount        int                    `json:"stars_amount"`
	DurationDays       int                    `json:"duration_days"`
	EscrowID           string                 `json:"escrow_id,omitempty"`
	PrevDisplayName    string                 `json:"prev_display_name,omitempty"`
	NewDisplayName     string                 `json:"new_display_name,omitempty"`
	PrevUsername       string                 `json:"prev_username,omitempty"`
	NewUsername        string                 `json:"new_username,omitempty"`
	ReviewedBy         string                 `json:"reviewed_by,omitempty"`
	ReviewedByUsername string                 `json:"reviewed_by_username,omitempty"`
	ReviewNote         string                 `json:"review_note,omitempty"`
	ReviewedAt         *time.Time             `json:"reviewed_at,omitempty"`
	ExpiresAt          *time.Time             `json:"expires_at,omitempty"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`

	// Informasi tambahan untuk tampilan antrean Admin/Delegasi (dimuat dalam 1 query SQL tunggal).
	Username         string `json:"username,omitempty"`
	DisplayName      string `json:"display_name,omitempty"`
	AvatarURL        string `json:"avatar_url,omitempty"`
	AccountAgeDays   int    `json:"account_age_days,omitempty"`
	GoogleLinked     bool   `json:"google_linked,omitempty"`
	FollowersCount   int    `json:"followers_count,omitempty"`
	OpenReportsCount int    `json:"open_reports_count,omitempty"`
	EscrowStatus     string `json:"escrow_status,omitempty"`
}

// ActiveVerificationItem adalah ringkasan akun terverifikasi / pending_rereview untuk dashboard admin.
type ActiveVerificationItem struct {
	UserID            string     `json:"user_id"`
	Username          string     `json:"username"`
	DisplayName       string     `json:"display_name"`
	AvatarURL         string     `json:"avatar_url"`
	IsVerified        bool       `json:"is_verified"`
	Status            string     `json:"status"`
	Source            string     `json:"source"`
	Category          string     `json:"category"`
	IsPermanent       bool       `json:"is_permanent"`
	VerifiedAt        *time.Time `json:"verified_at"`
	VerifiedUntil     *time.Time `json:"verified_until"`
	LastSpendLedgerID string     `json:"last_spend_ledger_id,omitempty"`
	IsLegacy          bool       `json:"is_legacy"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// VerificationLookupTarget adalah hasil pencarian eksak @username untuk pratinjau 2-langkah sebelum bypass manual.
type VerificationLookupTarget struct {
	UserID                string     `json:"user_id"`
	Username              string     `json:"username"`
	DisplayName           string     `json:"display_name"`
	AvatarURL             string     `json:"avatar_url"`
	IsVerified            bool       `json:"is_verified"`
	VerificationStatus    string     `json:"verification_status"`
	VerificationSource    string     `json:"verification_source"`
	VerifiedUntil         *time.Time `json:"verified_until"`
	HasPendingApplication bool       `json:"has_pending_application"`
	PendingApplicationID  string     `json:"pending_application_id,omitempty"`
	PendingStarsHeld      int        `json:"pending_stars_held,omitempty"`
	Suspended             bool       `json:"suspended"`
	Deleted               bool       `json:"deleted"`
}

// VerificationReviewer merepresentasikan akun yang diberi hak delegasi tinjau oleh wuzz_admin.
type VerificationReviewer struct {
	UserID            string    `json:"user_id"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"display_name"`
	SystemRole        string    `json:"system_role"`
	Active            bool      `json:"active"`
	GrantedBy         string    `json:"granted_by"`
	GrantedByUsername string    `json:"granted_by_username,omitempty"`
	Note              string    `json:"note"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// VerificationAuditLog adalah satu catatan immutabel pada verification_audit_logs.
type VerificationAuditLog struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id,omitempty"`
	TargetUserID   string    `json:"target_user_id"`
	TargetUsername string    `json:"target_username,omitempty"`
	ActorUserID    string    `json:"actor_user_id"`
	ActorUsername  string    `json:"actor_username,omitempty"`
	Action         string    `json:"action"`
	ApplicationID  string    `json:"application_id,omitempty"`
	Reason         string    `json:"reason,omitempty"`
	MetaJSON       string    `json:"meta_json"`
	CreatedAt      time.Time `json:"created_at"`
}

// VerificationStore mengelola seluruh data verifikasi akun, pengaturan, delegasi, dan audit log.
type VerificationStore struct {
	db         *sql.DB
	driverName string
	now        func() time.Time

	cfgMu        sync.RWMutex
	cfgCached    *VerificationPublicConfig
	cfgExpiresAt time.Time
}

// NewVerificationStore membuat instance baru VerificationStore.
func NewVerificationStore(db *sql.DB, driverName string) *VerificationStore {
	return &VerificationStore{
		db:         db,
		driverName: driverName,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// SetClock mengganti sumber waktu (digunakan untuk pengujian deterministik).
func (s *VerificationStore) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func (s *VerificationStore) q(query string) string {
	return rebindQuery(s.driverName, query)
}

func (s *VerificationStore) invalidatePublicConfigCache() {
	s.cfgMu.Lock()
	s.cfgCached = nil
	s.cfgExpiresAt = time.Time{}
	s.cfgMu.Unlock()
}

func parseFlexTimestamp(raw any) (time.Time, bool) {
	switch v := raw.(type) {
	case nil:
		return time.Time{}, false
	case time.Time:
		if v.IsZero() {
			return time.Time{}, false
		}
		return v.UTC(), true
	case []byte:
		return parseFlexTimestamp(string(v))
	case string:
		str := strings.TrimSpace(v)
		if str == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05-07:00",
			"2006-01-02 15:04:05",
		} {
			if t, err := time.Parse(layout, str); err == nil {
				return t.UTC(), true
			}
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}

func parseFlexTimePtr(raw any) *time.Time {
	t, ok := parseFlexTimestamp(raw)
	if !ok {
		return nil
	}
	return &t
}

func normalizeVerificationLimit(limit int) int {
	if limit <= 0 {
		return 25
	}
	if limit > 100 {
		return 100
	}
	return limit
}

// GetSettings membaca pengaturan verifikasi terkini dari DB (mengembalikan default bila baris belum ada).
func (s *VerificationStore) GetSettings(ctx context.Context) (VerificationSettings, error) {
	if s == nil || s.db == nil {
		return DefaultVerificationSettings(), nil
	}
	var (
		st     VerificationSettings
		updRaw any
	)
	err := s.db.QueryRowContext(ctx, s.q(`SELECT
		paid_registration_enabled, show_free_coming_soon, show_entry_in_settings, show_entry_in_profile,
		require_admin_review, renewal_instant_if_unchanged, require_google_linked,
		min_account_age_days, reject_cooldown_hours, review_expiry_days,
		paid_price_stars, paid_duration_days, verified_play_product_id, verified_play_product_stars,
		COALESCE(updated_by, ''), updated_at
		FROM verification_settings WHERE id = ?`), verificationSettingsRowID).Scan(
		&st.PaidRegistrationEnabled, &st.ShowFreeComingSoon, &st.ShowEntryInSettings, &st.ShowEntryInProfile,
		&st.RequireAdminReview, &st.RenewalInstantIfUnchanged, &st.RequireGoogleLinked,
		&st.MinAccountAgeDays, &st.RejectCooldownHours, &st.ReviewExpiryDays,
		&st.PaidPriceStars, &st.PaidDurationDays, &st.VerifiedPlayProductID, &st.VerifiedPlayProductStars,
		&st.UpdatedBy, &updRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultVerificationSettings(), nil
	}
	if err != nil {
		return VerificationSettings{}, fmt.Errorf("gagal membaca verification_settings: %w", err)
	}
	if t, ok := parseFlexTimestamp(updRaw); ok {
		st.UpdatedAt = t
	}
	return st, nil
}

// GetPublicConfig membaca subset publik untuk GET /api/config melalui RAM cache TTL 30 detik (0 DB query steady-state).
func (s *VerificationStore) GetPublicConfig(ctx context.Context) (VerificationPublicConfig, error) {
	if s == nil || s.db == nil {
		return DefaultVerificationSettings().PublicConfig(), nil
	}
	now := s.now()
	s.cfgMu.RLock()
	if s.cfgCached != nil && now.Before(s.cfgExpiresAt) {
		out := *s.cfgCached
		s.cfgMu.RUnlock()
		return out, nil
	}
	s.cfgMu.RUnlock()

	st, err := s.GetSettings(ctx)
	if err != nil {
		return VerificationPublicConfig{}, err
	}
	pub := st.PublicConfig()
	s.cfgMu.Lock()
	cp := pub
	s.cfgCached = &cp
	s.cfgExpiresAt = now.Add(verificationConfigCacheTTL)
	s.cfgMu.Unlock()
	return pub, nil
}

// UpdateSettings memvalidasi, menyimpan pengaturan baru, mencatat audit log, dan mengosongkan RAM cache.
func (s *VerificationStore) UpdateSettings(ctx context.Context, actorID string, st VerificationSettings) error {
	st.VerifiedPlayProductID = strings.TrimSpace(st.VerifiedPlayProductID)
	if err := st.Validate(); err != nil {
		return err
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_settings (
		id, paid_registration_enabled, show_free_coming_soon, show_entry_in_settings, show_entry_in_profile,
		require_admin_review, renewal_instant_if_unchanged, require_google_linked,
		min_account_age_days, reject_cooldown_hours, review_expiry_days,
		paid_price_stars, paid_duration_days, verified_play_product_id, verified_play_product_stars,
		updated_by, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		paid_registration_enabled = excluded.paid_registration_enabled,
		show_free_coming_soon = excluded.show_free_coming_soon,
		show_entry_in_settings = excluded.show_entry_in_settings,
		show_entry_in_profile = excluded.show_entry_in_profile,
		require_admin_review = excluded.require_admin_review,
		renewal_instant_if_unchanged = excluded.renewal_instant_if_unchanged,
		require_google_linked = excluded.require_google_linked,
		min_account_age_days = excluded.min_account_age_days,
		reject_cooldown_hours = excluded.reject_cooldown_hours,
		review_expiry_days = excluded.review_expiry_days,
		paid_price_stars = excluded.paid_price_stars,
		paid_duration_days = excluded.paid_duration_days,
		verified_play_product_id = excluded.verified_play_product_id,
		verified_play_product_stars = excluded.verified_play_product_stars,
		updated_by = excluded.updated_by,
		updated_at = excluded.updated_at`),
		verificationSettingsRowID,
		st.PaidRegistrationEnabled, st.ShowFreeComingSoon, st.ShowEntryInSettings, st.ShowEntryInProfile,
		st.RequireAdminReview, st.RenewalInstantIfUnchanged, st.RequireGoogleLinked,
		st.MinAccountAgeDays, st.RejectCooldownHours, st.ReviewExpiryDays,
		st.PaidPriceStars, st.PaidDurationDays, st.VerifiedPlayProductID, st.VerifiedPlayProductStars,
		actorID, now,
	); err != nil {
		return fmt.Errorf("gagal menyimpan verification_settings: %w", err)
	}

	metaBytes, _ := json.Marshal(st)
	if err := s.insertAuditTx(ctx, tx, "system", actorID, VerifAuditSettingsUpdated, "", "pengaturan verifikasi diperbarui", string(metaBytes), now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.invalidatePublicConfigCache()
	return nil
}

// GetEffectiveVerification membaca status verifikasi efektif user.
// LEGACY GUARD: jika users.is_verified = true tanpa baris account_verifications, dikembalikan sebagai
// status = "active", source = "free_manual", verified_until = nil, is_permanent = true.
func (s *VerificationStore) GetEffectiveVerification(ctx context.Context, userID string) (*AccountVerification, error) {
	var (
		tenantID     string
		username     string
		displayName  string
		userVerified bool
	)
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), username, display_name, COALESCE(is_verified, FALSE)
		FROM users WHERE id = ?`), userID).Scan(&tenantID, &username, &displayName, &userVerified)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationTargetNotFound
	}
	if err != nil {
		return nil, err
	}

	var (
		av                  AccountVerification
		vAtRaw, vUntilRaw   any
		revAtRaw, remH3Raw  any
		cdUntilRaw          any
		createdRaw, updRaw  any
	)
	err = s.db.QueryRowContext(ctx, s.q(`SELECT
		user_id, tenant_id, status, source, category,
		verified_at, verified_until, approved_display_name, approved_username,
		last_application_id, last_spend_ledger_id, external_sub_id,
		revoke_reason, revoked_by, revoked_at, reminder_h3_sent_at, cooldown_until,
		created_at, updated_at
		FROM account_verifications WHERE user_id = ?`), userID).Scan(
		&av.UserID, &av.TenantID, &av.Status, &av.Source, &av.Category,
		&vAtRaw, &vUntilRaw, &av.ApprovedDisplayName, &av.ApprovedUsername,
		&av.LastApplicationID, &av.LastSpendLedgerID, &av.ExternalSubID,
		&av.RevokeReason, &av.RevokedBy, &revAtRaw, &remH3Raw, &cdUntilRaw,
		&createdRaw, &updRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		if userVerified {
			return &AccountVerification{
				UserID:              userID,
				TenantID:            tenantID,
				Status:              VerifStatusActive,
				Source:              VerifSourceFreeManual,
				Category:            VerifCategoryIndividual,
				IsVerified:          true,
				IsPermanent:         true,
				ApprovedDisplayName: displayName,
				ApprovedUsername:    username,
			}, nil
		}
		return &AccountVerification{
			UserID:     userID,
			TenantID:   tenantID,
			Status:     VerifStatusNone,
			IsVerified: false,
		}, nil
	}
	if err != nil {
		return nil, err
	}

	av.VerifiedAt = parseFlexTimePtr(vAtRaw)
	av.VerifiedUntil = parseFlexTimePtr(vUntilRaw)
	av.RevokedAt = parseFlexTimePtr(revAtRaw)
	av.ReminderH3SentAt = parseFlexTimePtr(remH3Raw)
	av.CooldownUntil = parseFlexTimePtr(cdUntilRaw)
	if t, ok := parseFlexTimestamp(createdRaw); ok {
		av.CreatedAt = t
	}
	if t, ok := parseFlexTimestamp(updRaw); ok {
		av.UpdatedAt = t
	}
	av.IsVerified = userVerified
	if userVerified && av.Status == VerifStatusNone {
		av.Status = VerifStatusActive
		if av.Source == "" {
			av.Source = VerifSourceFreeManual
		}
	}
	av.IsPermanent = av.Status == VerifStatusActive && av.VerifiedUntil == nil
	return &av, nil
}

// IsReviewer memeriksa apakah userID memiliki delegasi peninjau aktif di DB.
func (s *VerificationStore) IsReviewer(ctx context.Context, userID string) (bool, error) {
	if strings.TrimSpace(userID) == "" {
		return false, nil
	}
	var active bool
	err := s.db.QueryRowContext(ctx, s.q(`SELECT active FROM verification_reviewers WHERE user_id = ?`), userID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return active, nil
}

// GrantReviewer memberikan delegasi peninjau kepada targetUserID dan mencatat audit log.
func (s *VerificationStore) GrantReviewer(ctx context.Context, actorID, targetUserID, note string) error {
	targetUserID = strings.TrimSpace(targetUserID)
	note = strings.TrimSpace(note)
	if len(note) > 250 {
		note = note[:250]
	}
	if targetUserID == "" {
		return ErrVerificationTargetNotFound
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var tenantID, username string
	var suspendedAt sql.NullTime
	err = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), username, suspended_at FROM users WHERE id = ?`), targetUserID).
		Scan(&tenantID, &username, &suspendedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrVerificationTargetNotFound
	}
	if err != nil {
		return err
	}
	if tenantID != verificationTenantDefault {
		return ErrVerificationTenant
	}
	if suspendedAt.Valid || strings.HasPrefix(username, tombstonePrefix) {
		return ErrVerificationTargetSuspendedOrDeleted
	}

	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_reviewers (user_id, active, granted_by, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			active = excluded.active,
			granted_by = excluded.granted_by,
			note = excluded.note,
			updated_at = excluded.updated_at`),
		targetUserID, true, actorID, note, now, now); err != nil {
		return err
	}

	if err := s.insertAuditTx(ctx, tx, targetUserID, actorID, VerifAuditReviewerGranted, "", note, "{}", now); err != nil {
		return err
	}
	return tx.Commit()
}

// RevokeReviewer mencabut delegasi peninjau dari targetUserID dan mencatat audit log.
func (s *VerificationStore) RevokeReviewer(ctx context.Context, actorID, targetUserID string) error {
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" {
		return ErrVerificationTargetNotFound
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_reviewers SET active = ?, updated_at = ? WHERE user_id = ? AND active = ?`),
		false, now, targetUserID, true)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVerificationTargetNotFound
	}
	if err := s.insertAuditTx(ctx, tx, targetUserID, actorID, VerifAuditReviewerRevoked, "", "delegasi peninjau dicabut", "{}", now); err != nil {
		return err
	}
	return tx.Commit()
}

// ListReviewers mengembalikan daftar delegasi peninjau aktif dalam 1 query SQL tunggal.
func (s *VerificationStore) ListReviewers(ctx context.Context) ([]VerificationReviewer, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT
		vr.user_id, u.username, u.display_name, COALESCE(u.system_role, 'user'),
		vr.active, vr.granted_by, COALESCE(g.username, ''), COALESCE(vr.note, ''),
		vr.created_at, vr.updated_at
		FROM verification_reviewers vr
		JOIN users u ON u.id = vr.user_id
		LEFT JOIN users g ON g.id = vr.granted_by
		WHERE vr.active = ?
		ORDER BY vr.updated_at DESC`), true)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []VerificationReviewer{}
	for rows.Next() {
		var (
			r                  VerificationReviewer
			createdRaw, updRaw any
		)
		if err := rows.Scan(
			&r.UserID, &r.Username, &r.DisplayName, &r.SystemRole,
			&r.Active, &r.GrantedBy, &r.GrantedByUsername, &r.Note,
			&createdRaw, &updRaw,
		); err != nil {
			return nil, err
		}
		if t, ok := parseFlexTimestamp(createdRaw); ok {
			r.CreatedAt = t
		}
		if t, ok := parseFlexTimestamp(updRaw); ok {
			r.UpdatedAt = t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LookupTargetByUsername mencari target secara eksak LOWER(username) = LOWER(?) pada tenant default
// untuk pratinjau 2-langkah sebelum aktivasi manual bypass.
func (s *VerificationStore) LookupTargetByUsername(ctx context.Context, username string) (*VerificationLookupTarget, error) {
	clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	if clean == "" {
		return nil, ErrVerificationTargetNotFound
	}
	var (
		t            VerificationLookupTarget
		vStatus      sql.NullString
		vSource      sql.NullString
		vUntilRaw    any
		pendingAppID sql.NullString
		pendingStars sql.NullInt64
		suspendedAt  sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, s.q(`SELECT
		u.id, u.username, u.display_name, COALESCE(u.avatar_url, ''), COALESCE(u.is_verified, FALSE),
		u.suspended_at,
		av.status, av.source, av.verified_until,
		va.id, va.stars_amount
		FROM users u
		LEFT JOIN account_verifications av ON av.user_id = u.id
		LEFT JOIN verification_applications va ON va.user_id = u.id AND va.status = ?
		WHERE COALESCE(u.tenant_id, 'default') = ? AND LOWER(u.username) = LOWER(?)
		LIMIT 1`), VerifAppStatusPending, verificationTenantDefault, clean).Scan(
		&t.UserID, &t.Username, &t.DisplayName, &t.AvatarURL, &t.IsVerified,
		&suspendedAt,
		&vStatus, &vSource, &vUntilRaw,
		&pendingAppID, &pendingStars,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	t.Suspended = suspendedAt.Valid
	t.Deleted = strings.HasPrefix(t.Username, tombstonePrefix)
	if vStatus.Valid && vStatus.String != "" {
		t.VerificationStatus = vStatus.String
	} else if t.IsVerified {
		t.VerificationStatus = VerifStatusActive
	} else {
		t.VerificationStatus = VerifStatusNone
	}
	if vSource.Valid && vSource.String != "" {
		t.VerificationSource = vSource.String
	} else if t.IsVerified {
		t.VerificationSource = VerifSourceFreeManual
	}
	t.VerifiedUntil = parseFlexTimePtr(vUntilRaw)
	if pendingAppID.Valid && pendingAppID.String != "" {
		t.HasPendingApplication = true
		t.PendingApplicationID = pendingAppID.String
		if pendingStars.Valid {
			t.PendingStarsHeld = int(pendingStars.Int64)
		}
	}
	return &t, nil
}

// ManualGrant mengaktifkan centang biru langsung (bypass oleh wuzz_admin) secara transaksional:
// menolak target suspended/terhapus/non-default, otomatis melepas escrow Star pending target bila ada,
// menyimpan snapshot approved_display_name & approved_username (Profile Lock tetap aktif),
// menyinkronkan users.is_verified = TRUE, dan mencatat verification_audit_logs (manual_grant).
func (s *VerificationStore) ManualGrant(ctx context.Context, starStore *StarStore, actorID, targetUserID, category string, durationDays int, reason, metaJSON string) (*AccountVerification, error) {
	targetUserID = strings.TrimSpace(targetUserID)
	reason = strings.TrimSpace(reason)
	if targetUserID == "" {
		return nil, ErrVerificationTargetNotFound
	}
	if !IsValidVerificationCategory(category) {
		return nil, ErrVerificationInvalidCategory
	}
	if durationDays < 0 || durationDays > 3650 {
		return nil, fmt.Errorf("%w: duration_days harus antara 0 dan 3650", ErrVerificationInvalidSettings)
	}
	if len(reason) < 5 || len(reason) > 300 {
		return nil, ErrVerificationReasonRequired
	}
	if strings.TrimSpace(metaJSON) == "" {
		metaJSON = "{}"
	}

	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Baca metadata target (tanpa lock FOR UPDATE agar tidak mendahului urutan lock star_escrows -> users).
	var tenantID, username, displayName string
	var suspendedAt sql.NullTime
	err = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), username, display_name, suspended_at FROM users WHERE id = ?`), targetUserID).
		Scan(&tenantID, &username, &displayName, &suspendedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	if tenantID != verificationTenantDefault {
		return nil, ErrVerificationTenant
	}
	if suspendedAt.Valid || strings.HasPrefix(username, tombstonePrefix) {
		return nil, ErrVerificationTargetSuspendedOrDeleted
	}

	// Urutan lock deterministik: 1. star_escrows (+ star_wallets & star_debts via releaseEscrowRowTx)
	if starStore != nil {
		type escRow struct {
			id, groupID, itemType, itemID string
			stars                         int
		}
		lockClause := ""
		if s.driverName == "postgres" {
			lockClause = " FOR UPDATE"
		}
		rows, qerr := tx.QueryContext(ctx, s.q(`SELECT id, group_id, COALESCE(item_type, ''), COALESCE(item_id, ''), stars
			FROM star_escrows WHERE tenant_id = ? AND buyer_id = ? AND item_type = ? AND status = ?`+lockClause),
			verificationTenantDefault, targetUserID, StarItemVerifiedBadge, EscrowStatusHeld)
		if qerr != nil {
			return nil, qerr
		}
		var held []escRow
		for rows.Next() {
			var r escRow
			if serr := rows.Scan(&r.id, &r.groupID, &r.itemType, &r.itemID, &r.stars); serr != nil {
				_ = rows.Close()
				return nil, serr
			}
			held = append(held, r)
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, r := range held {
			if _, rerr := starStore.releaseEscrowRowTx(ctx, tx, r.id, r.groupID, targetUserID, r.itemType, r.itemID, r.stars,
				EscrowStatusReleased, actorID, "escrow dilepas otomatis karena akun diberi verifikasi manual", now); rerr != nil && !errors.Is(rerr, ErrEscrowAlreadyResolved) {
				return nil, rerr
			}
		}
	}

	// 2. verification_applications: batalkan pengajuan pending_review milik target bila ada.
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
		WHERE user_id = ? AND status = ?`),
		VerifAppStatusCancelled, actorID, "superseded_by_manual_grant", now, now, targetUserID, VerifAppStatusPending); err != nil {
		return nil, err
	}

	// 3. account_verifications: aktifkan lencana manual (permanen jika durationDays == 0).
	var verifiedUntil any
	var verifiedUntilPtr *time.Time
	if durationDays > 0 {
		t := now.Add(time.Duration(durationDays) * 24 * time.Hour)
		verifiedUntil = t
		verifiedUntilPtr = &t
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
		user_id, tenant_id, status, source, category,
		verified_at, verified_until, approved_display_name, approved_username,
		revoke_reason, revoked_by, revoked_at, reminder_h3_sent_at, cooldown_until,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', NULL, NULL, NULL, ?, ?)
	ON CONFLICT(user_id) DO UPDATE SET
		status = excluded.status,
		source = excluded.source,
		category = excluded.category,
		verified_at = excluded.verified_at,
		verified_until = excluded.verified_until,
		approved_display_name = excluded.approved_display_name,
		approved_username = excluded.approved_username,
		revoke_reason = '',
		revoked_by = '',
		revoked_at = NULL,
		reminder_h3_sent_at = NULL,
		cooldown_until = NULL,
		updated_at = excluded.updated_at`),
		targetUserID, verificationTenantDefault, VerifStatusActive, VerifSourceFreeManual, category,
		now, verifiedUntil, displayName, username, now, now); err != nil {
		return nil, err
	}

	// 4. users: sinkronkan is_verified = TRUE (re-check suspended_at IS NULL atomik).
	res, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ? AND COALESCE(tenant_id, 'default') = ? AND suspended_at IS NULL`),
		true, targetUserID, verificationTenantDefault)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrVerificationTargetSuspendedOrDeleted
	}

	// 5. Audit log immutabel.
	if err := s.insertAuditTx(ctx, tx, targetUserID, actorID, VerifAuditManualGrant, "", reason, metaJSON, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &AccountVerification{
		UserID:              targetUserID,
		TenantID:            verificationTenantDefault,
		Status:              VerifStatusActive,
		Source:              VerifSourceFreeManual,
		Category:            category,
		IsVerified:          true,
		IsPermanent:         verifiedUntilPtr == nil,
		VerifiedAt:          &now,
		VerifiedUntil:       verifiedUntilPtr,
		ApprovedDisplayName: displayName,
		ApprovedUsername:    username,
		UpdatedAt:           now,
	}, nil
}

// RevokeVerification mencabut lencana verifikasi aktif / pending_rereview / legacy secara transaksional
// dan mengembalikan last_spend_ledger_id (jika ada) untuk opsi refund admin.
func (s *VerificationStore) RevokeVerification(ctx context.Context, actorID, targetUserID, reason string) (string, error) {
	targetUserID = strings.TrimSpace(targetUserID)
	reason = strings.TrimSpace(reason)
	if targetUserID == "" {
		return "", ErrVerificationTargetNotFound
	}
	if len(reason) < 3 || len(reason) > 300 {
		return "", ErrVerificationReasonRequired
	}

	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var userVerified bool
	var tenantID string
	err = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), COALESCE(is_verified, FALSE) FROM users WHERE id = ?`), targetUserID).
		Scan(&tenantID, &userVerified)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrVerificationTargetNotFound
	}
	if err != nil {
		return "", err
	}
	if tenantID != verificationTenantDefault {
		return "", ErrVerificationTenant
	}

	var existingStatus, lastSpendLedgerID string
	avErr := tx.QueryRowContext(ctx, s.q(`SELECT status, COALESCE(last_spend_ledger_id, '') FROM account_verifications WHERE user_id = ?`), targetUserID).
		Scan(&existingStatus, &lastSpendLedgerID)
	if avErr != nil && !errors.Is(avErr, sql.ErrNoRows) {
		return "", avErr
	}
	if !userVerified && existingStatus != VerifStatusActive && existingStatus != VerifStatusPendingReReview {
		return "", ErrVerificationNotActive
	}

	// Batalkan aplikasi profile_rereview yang masih pending bila ada.
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
		WHERE user_id = ? AND kind = ? AND status = ?`),
		VerifAppStatusCancelled, actorID, "revoked_by_admin", now, now, targetUserID, VerifAppProfileReReview, VerifAppStatusPending); err != nil {
		return "", err
	}

	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
		user_id, tenant_id, status, source, category,
		revoke_reason, revoked_by, revoked_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(user_id) DO UPDATE SET
		status = excluded.status,
		revoke_reason = excluded.revoke_reason,
		revoked_by = excluded.revoked_by,
		revoked_at = excluded.revoked_at,
		updated_at = excluded.updated_at`),
		targetUserID, verificationTenantDefault, VerifStatusRevoked, VerifSourceFreeManual, VerifCategoryIndividual,
		reason, actorID, now, now, now); err != nil {
		return "", err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), false, targetUserID); err != nil {
		return "", err
	}

	if err := s.insertAuditTx(ctx, tx, targetUserID, actorID, VerifAuditRevoke, "", reason, "{}", now); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return lastSpendLedgerID, nil
}

// LogSecurityEvent menulis catatan kejadian keamanan (mis. manual_grant_auth_failed) secara immutabel.
func (s *VerificationStore) LogSecurityEvent(ctx context.Context, targetUserID, actorID, action, reason, metaJSON string) error {
	if strings.TrimSpace(metaJSON) == "" {
		metaJSON = "{}"
	}
	id := "vaud_" + uuid.New().String()
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO verification_audit_logs
		(id, tenant_id, target_user_id, actor_user_id, action, application_id, reason, meta_json, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?, ?)`),
		id, verificationTenantDefault, targetUserID, actorID, action, reason, metaJSON, s.now())
	return err
}

func (s *VerificationStore) insertAuditTx(ctx context.Context, tx *sql.Tx, targetUserID, actorID, action, appID, reason, metaJSON string, now time.Time) error {
	if strings.TrimSpace(metaJSON) == "" {
		metaJSON = "{}"
	}
	id := "vaud_" + uuid.New().String()
	_, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_audit_logs
		(id, tenant_id, target_user_id, actor_user_id, action, application_id, reason, meta_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		id, verificationTenantDefault, targetUserID, actorID, action, appID, reason, metaJSON, now)
	return err
}

// ListApplications memuat antrean pengajuan verifikasi dalam 1 query SQL tunggal (anti N+1).
func (s *VerificationStore) ListApplications(ctx context.Context, status, kind, query string, limit int) ([]VerificationApplication, error) {
	limit = normalizeVerificationLimit(limit)
	where := []string{"va.tenant_id = ?"}
	args := []any{verificationTenantDefault}

	if st := strings.TrimSpace(status); st != "" && st != "all" {
		where = append(where, "va.status = ?")
		args = append(args, st)
	}
	if k := strings.TrimSpace(kind); k != "" && k != "all" {
		where = append(where, "va.kind = ?")
		args = append(args, k)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(LOWER(u.username) LIKE ? ESCAPE '\' OR LOWER(u.display_name) LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	args = append(args, limit)

	sqlStr := `SELECT
		va.id, va.tenant_id, va.user_id, va.kind, va.track, va.status, va.category,
		COALESCE(va.evidence_json, '[]'), COALESCE(va.applicant_note, ''),
		va.stars_amount, va.duration_days, COALESCE(va.escrow_id, ''),
		COALESCE(va.prev_display_name, ''), COALESCE(va.new_display_name, ''),
		COALESCE(va.prev_username, ''), COALESCE(va.new_username, ''),
		COALESCE(va.reviewed_by, ''), COALESCE(rev.username, ''), COALESCE(va.review_note, ''),
		va.reviewed_at, va.expires_at, va.created_at, va.updated_at,
		u.username, u.display_name, COALESCE(u.avatar_url, ''), u.created_at,
		EXISTS (SELECT 1 FROM user_credentials uc WHERE uc.user_id = u.id AND uc.type = 'oauth' AND uc.identifier LIKE 'google:%'),
		(SELECT COUNT(1) FROM user_follows uf WHERE uf.tenant_id = 'default' AND uf.followee_id = u.id AND uf.status = 'accepted'),
		(SELECT COUNT(1) FROM content_reports cr WHERE cr.tenant_id = 'default' AND cr.target_user_id = u.id AND cr.status = 'open'),
		COALESCE(se.status, '')
		FROM verification_applications va
		JOIN users u ON u.id = va.user_id
		LEFT JOIN users rev ON rev.id = va.reviewed_by
		LEFT JOIN star_escrows se ON se.id = va.escrow_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY va.created_at ASC
		LIMIT ?`

	rows, err := s.db.QueryContext(ctx, s.q(sqlStr), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := s.now()
	out := []VerificationApplication{}
	for rows.Next() {
		var (
			a                          VerificationApplication
			revAtRaw, expAtRaw         any
			createdRaw, updRaw         any
			userCreatedRaw             any
		)
		if err := rows.Scan(
			&a.ID, &a.TenantID, &a.UserID, &a.Kind, &a.Track, &a.Status, &a.Category,
			&a.EvidenceJSON, &a.ApplicantNote,
			&a.StarsAmount, &a.DurationDays, &a.EscrowID,
			&a.PrevDisplayName, &a.NewDisplayName,
			&a.PrevUsername, &a.NewUsername,
			&a.ReviewedBy, &a.ReviewedByUsername, &a.ReviewNote,
			&revAtRaw, &expAtRaw, &createdRaw, &updRaw,
			&a.Username, &a.DisplayName, &a.AvatarURL, &userCreatedRaw,
			&a.GoogleLinked, &a.FollowersCount, &a.OpenReportsCount,
			&a.EscrowStatus,
		); err != nil {
			return nil, err
		}
		a.ReviewedAt = parseFlexTimePtr(revAtRaw)
		a.ExpiresAt = parseFlexTimePtr(expAtRaw)
		if t, ok := parseFlexTimestamp(createdRaw); ok {
			a.CreatedAt = t
		}
		if t, ok := parseFlexTimestamp(updRaw); ok {
			a.UpdatedAt = t
		}
		if uc, ok := parseFlexTimestamp(userCreatedRaw); ok && now.After(uc) {
			a.AccountAgeDays = int(now.Sub(uc) / (24 * time.Hour))
		}
		a.Evidence = parseEvidenceJSON(a.EvidenceJSON)
		out = append(out, a)
	}
	return out, rows.Err()
}

func parseEvidenceJSON(raw string) []VerificationEvidence {
	var list []VerificationEvidence
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &list)
	}
	if list == nil {
		return []VerificationEvidence{}
	}
	return list
}

// ListActiveVerifications memuat seluruh akun terverifikasi aktif atau pending_rereview (termasuk akun legacy
// users.is_verified = true tanpa baris account_verifications) dalam 1 query SQL tunggal.
func (s *VerificationStore) ListActiveVerifications(ctx context.Context, source, query string, limit int) ([]ActiveVerificationItem, error) {
	limit = normalizeVerificationLimit(limit)
	where := []string{
		"COALESCE(u.tenant_id, 'default') = ?",
		"(COALESCE(u.is_verified, FALSE) = TRUE OR av.status IN (?, ?))",
	}
	args := []any{verificationTenantDefault, VerifStatusActive, VerifStatusPendingReReview}

	if src := strings.TrimSpace(source); src != "" && src != "all" {
		where = append(where, "COALESCE(av.source, ?) = ?")
		args = append(args, VerifSourceFreeManual, src)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(LOWER(u.username) LIKE ? ESCAPE '\' OR LOWER(u.display_name) LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	args = append(args, limit)

	sqlStr := `SELECT
		u.id, u.username, u.display_name, COALESCE(u.avatar_url, ''), COALESCE(u.is_verified, FALSE),
		COALESCE(av.status, ?), COALESCE(av.source, ?), COALESCE(av.category, ?),
		av.verified_at, av.verified_until, COALESCE(av.last_spend_ledger_id, ''),
		(av.user_id IS NULL), COALESCE(av.updated_at, u.created_at)
		FROM users u
		LEFT JOIN account_verifications av ON av.user_id = u.id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY COALESCE(av.updated_at, u.created_at) DESC
		LIMIT ?`

	finalArgs := make([]any, 0, len(args)+3)
	finalArgs = append(finalArgs, VerifStatusActive, VerifSourceFreeManual, VerifCategoryIndividual)
	finalArgs = append(finalArgs, args...)

	rows, err := s.db.QueryContext(ctx, s.q(sqlStr), finalArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ActiveVerificationItem{}
	for rows.Next() {
		var (
			it                 ActiveVerificationItem
			vAtRaw, vUntilRaw  any
			updRaw             any
		)
		if err := rows.Scan(
			&it.UserID, &it.Username, &it.DisplayName, &it.AvatarURL, &it.IsVerified,
			&it.Status, &it.Source, &it.Category,
			&vAtRaw, &vUntilRaw, &it.LastSpendLedgerID,
			&it.IsLegacy, &updRaw,
		); err != nil {
			return nil, err
		}
		it.VerifiedAt = parseFlexTimePtr(vAtRaw)
		it.VerifiedUntil = parseFlexTimePtr(vUntilRaw)
		if t, ok := parseFlexTimestamp(updRaw); ok {
			it.UpdatedAt = t
		}
		it.IsPermanent = it.Status == VerifStatusActive && it.VerifiedUntil == nil
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListAuditLogs memuat riwayat audit verifikasi dalam 1 query SQL tunggal dengan filter aksi dan pencarian aman.
func (s *VerificationStore) ListAuditLogs(ctx context.Context, action, query string, limit int) ([]VerificationAuditLog, error) {
	limit = normalizeVerificationLimit(limit)
	where := []string{"l.tenant_id = ?"}
	args := []any{verificationTenantDefault}

	if act := strings.TrimSpace(action); act != "" && act != "all" {
		where = append(where, "l.action = ?")
		args = append(args, act)
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(LOWER(COALESCE(tu.username, '')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE(au.username, '')) LIKE ? ESCAPE '\'
			OR LOWER(l.reason) LIKE ? ESCAPE '\'
			OR LOWER(l.target_user_id) LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	args = append(args, limit)

	sqlStr := `SELECT
		l.id, l.tenant_id, l.target_user_id, COALESCE(tu.username, ''),
		l.actor_user_id, COALESCE(au.username, ''), l.action,
		COALESCE(l.application_id, ''), COALESCE(l.reason, ''), COALESCE(l.meta_json, '{}'),
		l.created_at
		FROM verification_audit_logs l
		LEFT JOIN users tu ON tu.id = l.target_user_id
		LEFT JOIN users au ON au.id = l.actor_user_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY l.created_at DESC
		LIMIT ?`

	rows, err := s.db.QueryContext(ctx, s.q(sqlStr), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []VerificationAuditLog{}
	for rows.Next() {
		var (
			it         VerificationAuditLog
			createdRaw any
		)
		if err := rows.Scan(
			&it.ID, &it.TenantID, &it.TargetUserID, &it.TargetUsername,
			&it.ActorUserID, &it.ActorUsername, &it.Action,
			&it.ApplicationID, &it.Reason, &it.MetaJSON,
			&createdRaw,
		); err != nil {
			return nil, err
		}
		if t, ok := parseFlexTimestamp(createdRaw); ok {
			it.CreatedAt = t
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
