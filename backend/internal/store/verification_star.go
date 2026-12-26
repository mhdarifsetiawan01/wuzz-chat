package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// VerificationEligibility merangkum seluruh syarat otomatis pengajuan verifikasi berbayar.
type VerificationEligibility struct {
	Eligible             bool       `json:"eligible"`
	GoogleLinked         bool       `json:"google_linked"`
	AccountAgeDays       int        `json:"account_age_days"`
	MinAccountAgeDays    int        `json:"min_account_age_days"`
	ProfileComplete      bool       `json:"profile_complete"`
	MissingProfileFields []string   `json:"missing_profile_fields"`
	NotSuspended         bool       `json:"not_suspended"`
	NoStarDebt           bool       `json:"no_star_debt"`
	NotInCooldown        bool       `json:"not_in_cooldown"`
	CooldownUntil        *time.Time `json:"-"`
	RegistrationEnabled  bool       `json:"-"`
}

// SubmitVerificationInput adalah payload pengajuan verifikasi berbayar (Form A).
type SubmitVerificationInput struct {
	UserID         string
	Category       string
	ReferenceLinks []string
	Note           string
	IdempotencyKey string
}

// SubmitVerificationResult merangkum hasil pengajuan verifikasi (escrow review atau instan).
type SubmitVerificationResult struct {
	Application  *VerificationApplication `json:"application,omitempty"`
	Verification *AccountVerification     `json:"verification,omitempty"`
	StarsCharged int                      `json:"stars_charged"`
	Balance      int                      `json:"balance"`
	Instant      bool                     `json:"instant"`
	AlreadyDone  bool                     `json:"already_done,omitempty"`
}

var cgnatNet = func() *net.IPNet {
	_, n, _ := net.ParseCIDR("100.64.0.0/10")
	return n
}()

// ValidateReferenceLinks memvalidasi maksimal 2 tautan referensi http/https publik (anti-XSS/anti-SSRF).
func ValidateReferenceLinks(links []string) ([]VerificationEvidence, error) {
	cleaned := make([]string, 0, len(links))
	for _, raw := range links {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		cleaned = append(cleaned, s)
	}
	if len(cleaned) > 2 {
		return nil, ErrVerificationInvalidLink
	}
	out := make([]VerificationEvidence, 0, len(cleaned))
	for _, raw := range cleaned {
		if len(raw) > 300 {
			return nil, ErrVerificationInvalidLink
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.User != nil {
			return nil, ErrVerificationInvalidLink
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "https" && scheme != "http" {
			return nil, ErrVerificationInvalidLink
		}
		host := strings.ToLower(u.Hostname())
		if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
			strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return nil, ErrVerificationInvalidLink
		}
		if ip := net.ParseIP(host); ip != nil {
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
				ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
				(cgnatNet != nil && cgnatNet.Contains(ip)) {
				return nil, ErrVerificationInvalidLink
			}
		}
		out = append(out, VerificationEvidence{
			Type: "social_url",
			URL:  raw,
		})
	}
	return out, nil
}

// EvaluateEligibility mengevaluasi kelayakan otomatis pengajuan verifikasi berbayar untuk userID dalam 1 query SQL.
func (s *VerificationStore) EvaluateEligibility(ctx context.Context, userID string) (*VerificationEligibility, error) {
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	var (
		tenantID     string
		username     string
		displayName  string
		avatarURL    string
		createdRaw   any
		suspendedAt  sql.NullTime
		googleLinked bool
		debtAmount   int
		cdUntilRaw   any
	)
	err = s.db.QueryRowContext(ctx, s.q(`SELECT
		COALESCE(u.tenant_id, 'default'), u.username, COALESCE(u.display_name, ''), COALESCE(u.avatar_url, ''),
		u.created_at, u.suspended_at,
		EXISTS (SELECT 1 FROM user_credentials uc WHERE uc.user_id = u.id AND uc.type = 'oauth' AND uc.identifier LIKE 'google:%'),
		COALESCE(sd.amount, 0),
		av.cooldown_until
		FROM users u
		LEFT JOIN star_debts sd ON sd.tenant_id = 'default' AND sd.user_id = u.id
		LEFT JOIN account_verifications av ON av.user_id = u.id
		WHERE u.id = ?`), userID).Scan(
		&tenantID, &username, &displayName, &avatarURL,
		&createdRaw, &suspendedAt,
		&googleLinked, &debtAmount, &cdUntilRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	if tenantID != verificationTenantDefault {
		return nil, ErrVerificationTenant
	}
	if strings.HasPrefix(username, tombstonePrefix) {
		return nil, ErrVerificationAccountSuspended
	}

	now := s.now()
	ageDays := 0
	if createdAt, ok := parseFlexTimestamp(createdRaw); ok && now.After(createdAt) {
		ageDays = int(now.Sub(createdAt) / (24 * time.Hour))
	}
	missing := []string{}
	if strings.TrimSpace(displayName) == "" {
		missing = append(missing, "display_name")
	}
	if strings.TrimSpace(avatarURL) == "" {
		missing = append(missing, "avatar_url")
	}
	cdUntil := parseFlexTimePtr(cdUntilRaw)
	notInCooldown := cdUntil == nil || !now.Before(*cdUntil)
	notSuspended := !suspendedAt.Valid
	noDebt := debtAmount == 0
	profileComplete := len(missing) == 0

	eligible := st.PaidRegistrationEnabled &&
		notSuspended &&
		noDebt &&
		profileComplete &&
		notInCooldown &&
		ageDays >= st.MinAccountAgeDays &&
		(!st.RequireGoogleLinked || googleLinked)

	return &VerificationEligibility{
		Eligible:             eligible,
		GoogleLinked:         googleLinked,
		AccountAgeDays:       ageDays,
		MinAccountAgeDays:    st.MinAccountAgeDays,
		ProfileComplete:      profileComplete,
		MissingProfileFields: missing,
		NotSuspended:         notSuspended,
		NoStarDebt:           noDebt,
		NotInCooldown:        notInCooldown,
		CooldownUntil:        cdUntil,
		RegistrationEnabled:  st.PaidRegistrationEnabled,
	}, nil
}

// GetLatestUserApplications mengembalikan pengajuan aktif (pending_review) dan pengajuan terakhir milik userID.
func (s *VerificationStore) GetLatestUserApplications(ctx context.Context, userID string) (active *VerificationApplication, last *VerificationApplication, err error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT
		id, tenant_id, user_id, kind, track, status, category,
		COALESCE(evidence_json, '[]'), COALESCE(applicant_note, ''),
		stars_amount, duration_days, COALESCE(escrow_id, ''),
		COALESCE(prev_display_name, ''), COALESCE(new_display_name, ''),
		COALESCE(prev_username, ''), COALESCE(new_username, ''),
		COALESCE(reviewed_by, ''), COALESCE(review_note, ''),
		reviewed_at, expires_at, created_at, updated_at
		FROM verification_applications
		WHERE tenant_id = ? AND user_id = ?
		ORDER BY created_at DESC LIMIT 5`), verificationTenantDefault, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			a                  VerificationApplication
			revAtRaw, expAtRaw any
			createdRaw, updRaw any
		)
		if err := rows.Scan(
			&a.ID, &a.TenantID, &a.UserID, &a.Kind, &a.Track, &a.Status, &a.Category,
			&a.EvidenceJSON, &a.ApplicantNote,
			&a.StarsAmount, &a.DurationDays, &a.EscrowID,
			&a.PrevDisplayName, &a.NewDisplayName,
			&a.PrevUsername, &a.NewUsername,
			&a.ReviewedBy, &a.ReviewNote,
			&revAtRaw, &expAtRaw, &createdRaw, &updRaw,
		); err != nil {
			return nil, nil, err
		}
		a.ReviewedAt = parseFlexTimePtr(revAtRaw)
		a.ExpiresAt = parseFlexTimePtr(expAtRaw)
		if t, ok := parseFlexTimestamp(createdRaw); ok {
			a.CreatedAt = t
		}
		if t, ok := parseFlexTimestamp(updRaw); ok {
			a.UpdatedAt = t
		}
		a.Evidence = parseEvidenceJSON(a.EvidenceJSON)
		cp := a
		if last == nil {
			last = &cp
		}
		if active == nil && cp.Status == VerifAppStatusPending {
			active = &cp
		}
	}
	return active, last, rows.Err()
}

func (s *VerificationStore) getApplicationByID(ctx context.Context, appID string) (*VerificationApplication, error) {
	var (
		a                  VerificationApplication
		revAtRaw, expAtRaw any
		createdRaw, updRaw any
	)
	err := s.db.QueryRowContext(ctx, s.q(`SELECT
		id, tenant_id, user_id, kind, track, status, category,
		COALESCE(evidence_json, '[]'), COALESCE(applicant_note, ''),
		stars_amount, duration_days, COALESCE(escrow_id, ''),
		COALESCE(prev_display_name, ''), COALESCE(new_display_name, ''),
		COALESCE(prev_username, ''), COALESCE(new_username, ''),
		COALESCE(reviewed_by, ''), COALESCE(review_note, ''),
		reviewed_at, expires_at, created_at, updated_at
		FROM verification_applications WHERE id = ?`), appID).Scan(
		&a.ID, &a.TenantID, &a.UserID, &a.Kind, &a.Track, &a.Status, &a.Category,
		&a.EvidenceJSON, &a.ApplicantNote,
		&a.StarsAmount, &a.DurationDays, &a.EscrowID,
		&a.PrevDisplayName, &a.NewDisplayName,
		&a.PrevUsername, &a.NewUsername,
		&a.ReviewedBy, &a.ReviewNote,
		&revAtRaw, &expAtRaw, &createdRaw, &updRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationAppNotFound
	}
	if err != nil {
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
	a.Evidence = parseEvidenceJSON(a.EvidenceJSON)
	return &a, nil
}

func (s *VerificationStore) replayVerificationSubmit(ctx context.Context, starStore *StarStore, userID, idemKey string) (*SubmitVerificationResult, bool) {
	for _, key := range []string{"verif_hold:" + userID + ":" + idemKey, "verif_spend:" + userID + ":" + idemKey} {
		var lUserID, itemType, itemID, kind string
		var delta int
		err := s.db.QueryRowContext(ctx, s.q(`SELECT user_id, COALESCE(item_type, ''), COALESCE(item_id, ''), kind, delta
			FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&lUserID, &itemType, &itemID, &kind, &delta)
		if err != nil || lUserID != userID || itemType != StarItemVerifiedBadge {
			continue
		}
		app, _ := s.getApplicationByID(ctx, itemID)
		bal := 0
		if starStore != nil {
			bal, _ = starStore.balance(ctx, s.db, starTenantDefault, userID)
		}
		var verif *AccountVerification
		if kind == StarKindSpend {
			verif, _ = s.GetEffectiveVerification(ctx, userID)
		}
		return &SubmitVerificationResult{
			Application:  app,
			Verification: verif,
			StarsCharged: -delta,
			Balance:      bal,
			Instant:      kind == StarKindSpend,
			AlreadyDone:  true,
		}, true
	}
	return nil, false
}

// SubmitPaidApplication memvalidasi kelayakan lalu menahan Star di star_escrows (mode review)
// atau langsung memotong Star dan mengaktifkan verifikasi (mode instan).
func (s *VerificationStore) SubmitPaidApplication(ctx context.Context, starStore *StarStore, in SubmitVerificationInput) (*SubmitVerificationResult, error) {
	if starStore == nil {
		return nil, errors.New("starStore wajib disediakan")
	}
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}
	if !IsValidVerificationCategory(in.Category) {
		return nil, ErrVerificationInvalidCategory
	}
	evidence, err := ValidateReferenceLinks(in.ReferenceLinks)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > 250 {
		return nil, ErrVerificationNoteTooLong
	}

	// Idempotency replay cepat sebelum validasi ulang saldo/status.
	if replay, ok := s.replayVerificationSubmit(ctx, starStore, in.UserID, idemKey); ok {
		return replay, nil
	}

	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !st.PaidRegistrationEnabled {
		return nil, ErrVerificationClosed
	}

	elig, err := s.EvaluateEligibility(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if !elig.NotSuspended {
		return nil, ErrVerificationAccountSuspended
	}
	if !elig.NoStarDebt {
		return nil, ErrStarsDebt
	}
	if !elig.NotInCooldown {
		return nil, ErrVerificationCooldownActive
	}
	if !elig.Eligible {
		return nil, ErrVerificationNotEligible
	}

	eff, err := s.GetEffectiveVerification(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if eff.IsVerified || eff.Status == VerifStatusActive {
		return nil, ErrVerificationAlreadyVerified
	}
	if eff.Status == VerifStatusPendingReReview {
		return nil, ErrVerificationAppAlreadyPending
	}
	if activeApp, _, err := s.GetLatestUserApplications(ctx, in.UserID); err != nil {
		return nil, err
	} else if activeApp != nil {
		return nil, ErrVerificationAppAlreadyPending
	}

	starSt, err := starStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	evidenceBytes, _ := json.Marshal(evidence)
	evidenceJSON := string(evidenceBytes)
	appID := "vapp_" + uuid.New().String()
	now := s.now()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var displayName, username string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT display_name, username FROM users WHERE id = ?`), in.UserID).
		Scan(&displayName, &username); err != nil {
		return nil, err
	}

	if st.RequireAdminReview {
		holdKey := "verif_hold:" + in.UserID + ":" + idemKey
		expiresAt := now.Add(time.Duration(st.ReviewExpiryDays) * 24 * time.Hour)
		escrowID := "esc_" + uuid.New().String()

		// 1. Potong dompet pembeli ke ledger escrow_hold + cek star_debts == 0 secara atomik.
		ledgerID, err := starStore.applySpendNoDebtTx(ctx, tx, ledgerInsert{
			tenantID: starTenantDefault, userID: in.UserID, kind: StarKindEscrowHold,
			idemKey: holdKey, groupID: "", itemType: StarItemVerifiedBadge, itemID: appID,
			reason: "Star ditahan sementara untuk pengajuan verifikasi akun", createdBy: in.UserID, delta: -st.PaidPriceStars,
		}, now)
		if isUniqueViolation(err) {
			_ = tx.Rollback()
			if replay, ok := s.replayVerificationSubmit(ctx, starStore, in.UserID, idemKey); ok {
				return replay, nil
			}
			return nil, ErrIdempotencyKeyMissing
		}
		if err != nil {
			return nil, err
		}

		// 2. Sisipkan baris star_escrows (group_id = '', creator_id = '', item_type = 'verified_badge').
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_escrows
			(id, tenant_id, item_type, item_id, group_id, creator_id, buyer_id, join_request_id, stars, hold_ledger_id,
			status, star_value_minor, store_fee_pct, platform_pct, currency, expires_at, created_at)
			VALUES (?, ?, ?, ?, '', '', ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			escrowID, starTenantDefault, StarItemVerifiedBadge, appID, in.UserID,
			st.PaidPriceStars, ledgerID, EscrowStatusHeld, starSt.StarValueMinor, starSt.StoreFeePct,
			starSt.PlatformPct, starSt.Currency, expiresAt, now); err != nil {
			if isUniqueViolation(err) {
				return nil, ErrVerificationAppAlreadyPending
			}
			return nil, err
		}

		// 3. Sisipkan verification_applications (indeks unik parsial idx_verification_apps_one_pending_per_user).
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_applications
			(id, tenant_id, user_id, kind, track, status, category, evidence_json, applicant_note,
			stars_amount, duration_days, escrow_id, expires_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			appID, verificationTenantDefault, in.UserID, VerifAppPaidInitial, VerifTrackPaidStar, VerifAppStatusPending,
			in.Category, evidenceJSON, note, st.PaidPriceStars, st.PaidDurationDays, escrowID, expiresAt, now, now); err != nil {
			if isUniqueViolation(err) {
				return nil, ErrVerificationAppAlreadyPending
			}
			return nil, err
		}

		if err := s.insertAuditTx(ctx, tx, in.UserID, in.UserID, VerifAuditSubmit, appID, note, "{}", now); err != nil {
			return nil, err
		}

		bal, err := starStore.balance(ctx, tx, starTenantDefault, in.UserID)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return &SubmitVerificationResult{
			Application: &VerificationApplication{
				ID:            appID,
				TenantID:      verificationTenantDefault,
				UserID:        in.UserID,
				Kind:          VerifAppPaidInitial,
				Track:         VerifTrackPaidStar,
				Status:        VerifAppStatusPending,
				Category:      in.Category,
				Evidence:      evidence,
				EvidenceJSON:  evidenceJSON,
				ApplicantNote: note,
				StarsAmount:   st.PaidPriceStars,
				DurationDays:  st.PaidDurationDays,
				EscrowID:      escrowID,
				ExpiresAt:     &expiresAt,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
			StarsCharged: st.PaidPriceStars,
			Balance:      bal,
			Instant:      false,
		}, nil
	}

	// Mode instan (require_admin_review == false): langsung spend tanpa escrow & aktifkan lencana.
	spendKey := "verif_spend:" + in.UserID + ":" + idemKey
	ledgerID, err := starStore.applySpendNoDebtTx(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: in.UserID, kind: StarKindSpend,
		idemKey: spendKey, groupID: "", itemType: StarItemVerifiedBadge, itemID: appID,
		reason: "Aktivasi instan verifikasi akun", createdBy: in.UserID, delta: -st.PaidPriceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		if replay, ok := s.replayVerificationSubmit(ctx, starStore, in.UserID, idemKey); ok {
			return replay, nil
		}
		return nil, ErrIdempotencyKeyMissing
	}
	if err != nil {
		return nil, err
	}

	verifiedUntil := now.Add(time.Duration(st.PaidDurationDays) * 24 * time.Hour)
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_applications
		(id, tenant_id, user_id, kind, track, status, category, evidence_json, applicant_note,
		stars_amount, duration_days, escrow_id, reviewed_by, review_note, reviewed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', 'system', 'instant_approval', ?, ?, ?)`),
		appID, verificationTenantDefault, in.UserID, VerifAppPaidInitial, VerifTrackPaidStar, VerifAppStatusApproved,
		in.Category, evidenceJSON, note, st.PaidPriceStars, st.PaidDurationDays, now, now, now); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
		user_id, tenant_id, status, source, category,
		verified_at, verified_until, approved_display_name, approved_username,
		last_application_id, last_spend_ledger_id,
		revoke_reason, revoked_by, revoked_at, reminder_h3_sent_at, cooldown_until,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', NULL, NULL, NULL, ?, ?)
	ON CONFLICT(user_id) DO UPDATE SET
		status = excluded.status,
		source = excluded.source,
		category = excluded.category,
		verified_at = excluded.verified_at,
		verified_until = excluded.verified_until,
		approved_display_name = excluded.approved_display_name,
		approved_username = excluded.approved_username,
		last_application_id = excluded.last_application_id,
		last_spend_ledger_id = excluded.last_spend_ledger_id,
		revoke_reason = '',
		revoked_by = '',
		revoked_at = NULL,
		reminder_h3_sent_at = NULL,
		cooldown_until = NULL,
		updated_at = excluded.updated_at`),
		in.UserID, verificationTenantDefault, VerifStatusActive, VerifSourcePaidStar, in.Category,
		now, verifiedUntil, displayName, username, appID, ledgerID, now, now); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), true, in.UserID); err != nil {
		return nil, err
	}

	if err := s.insertAuditTx(ctx, tx, in.UserID, "system", VerifAuditApprove, appID, "instant_approval", "{}", now); err != nil {
		return nil, err
	}

	bal, err := starStore.balance(ctx, tx, starTenantDefault, in.UserID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &SubmitVerificationResult{
		Application: &VerificationApplication{
			ID:            appID,
			TenantID:      verificationTenantDefault,
			UserID:        in.UserID,
			Kind:          VerifAppPaidInitial,
			Track:         VerifTrackPaidStar,
			Status:        VerifAppStatusApproved,
			Category:      in.Category,
			Evidence:      evidence,
			EvidenceJSON:  evidenceJSON,
			ApplicantNote: note,
			StarsAmount:   st.PaidPriceStars,
			DurationDays:  st.PaidDurationDays,
			ReviewedBy:    "system",
			ReviewNote:    "instant_approval",
			ReviewedAt:    &now,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		Verification: &AccountVerification{
			UserID:              in.UserID,
			TenantID:            verificationTenantDefault,
			Status:              VerifStatusActive,
			Source:              VerifSourcePaidStar,
			Category:            in.Category,
			IsVerified:          true,
			IsPermanent:         false,
			VerifiedAt:          &now,
			VerifiedUntil:       &verifiedUntil,
			ApprovedDisplayName: displayName,
			ApprovedUsername:    username,
			LastApplicationID:   appID,
			LastSpendLedgerID:   ledgerID,
			UpdatedAt:           now,
		},
		StarsCharged: st.PaidPriceStars,
		Balance:      bal,
		Instant:      true,
	}, nil
}

// CancelPendingApplication membatalkan pengajuan pending_review milik userID dan melepas escrow Star (debt-first).
func (s *VerificationStore) CancelPendingApplication(ctx context.Context, starStore *StarStore, userID, appID string) (int, error) {
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID, kind, status, escrowID string
	var starsAmount int
	err = tx.QueryRowContext(ctx, s.q(`SELECT user_id, kind, status, COALESCE(escrow_id, ''), stars_amount
		FROM verification_applications WHERE id = ?`), appID).Scan(&ownerID, &kind, &status, &escrowID, &starsAmount)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && ownerID != userID) {
		return 0, ErrVerificationAppNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != VerifAppStatusPending || kind == VerifAppProfileReReview {
		return 0, ErrVerificationAppAlreadyResolved
	}

	refunded := 0
	// Urutan lock: 1. star_escrows (+ star_wallets & star_debts) -> 2. verification_applications.
	if escrowID != "" && starStore != nil {
		r, rerr := starStore.releaseEscrowRowTx(ctx, tx, escrowID, "", userID, StarItemVerifiedBadge, appID, starsAmount,
			EscrowStatusReleased, userID, "pengajuan verifikasi dibatalkan pengguna", now)
		if errors.Is(rerr, ErrEscrowAlreadyResolved) {
			return 0, ErrVerificationAppAlreadyResolved
		}
		if rerr != nil {
			return 0, rerr
		}
		refunded = r
	}

	res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
		WHERE id = ? AND user_id = ? AND status = ?`),
		VerifAppStatusCancelled, userID, "cancelled_by_user", now, now, appID, userID, VerifAppStatusPending)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrVerificationAppAlreadyResolved
	}

	if err := s.insertAuditTx(ctx, tx, userID, userID, VerifAuditCancel, appID, "cancelled_by_user", "{}", now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return refunded, nil
}

// ApproveApplication menyetujui pengajuan verifikasi baru (capture escrow) atau tinjau ulang profil (pulihkan lencana).
func (s *VerificationStore) ApproveApplication(ctx context.Context, starStore *StarStore, actorID, appID, note string) (*AccountVerification, error) {
	note = strings.TrimSpace(note)
	if len(note) > 300 {
		note = note[:300]
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		applicantID  string
		kind         string
		status       string
		category     string
		durationDays int
		escrowID     string
	)
	err = tx.QueryRowContext(ctx, s.q(`SELECT user_id, kind, status, category, duration_days, COALESCE(escrow_id, '')
		FROM verification_applications WHERE id = ?`), appID).Scan(&applicantID, &kind, &status, &category, &durationDays, &escrowID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationAppNotFound
	}
	if err != nil {
		return nil, err
	}
	if applicantID == actorID {
		return nil, ErrSelfReviewForbidden
	}
	if status != VerifAppStatusPending {
		return nil, ErrVerificationAppAlreadyResolved
	}

	var username, displayName string
	var suspendedAt sql.NullTime
	err = tx.QueryRowContext(ctx, s.q(`SELECT username, display_name, suspended_at FROM users WHERE id = ?`), applicantID).
		Scan(&username, &displayName, &suspendedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	if suspendedAt.Valid || strings.HasPrefix(username, tombstonePrefix) {
		return nil, ErrVerificationTargetSuspendedOrDeleted
	}

	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE"
	}

	if kind == VerifAppProfileReReview {
		// Urutan lock: verification_applications -> account_verifications -> users.
		res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
			SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
			WHERE id = ? AND status = ?`),
			VerifAppStatusApproved, actorID, note, now, now, appID, VerifAppStatusPending)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, ErrVerificationAppAlreadyResolved
		}

		var (
			avSource     string
			avCategory   string
			vAtRaw       any
			vUntilRaw    any
			lastSpendID  string
		)
		err = tx.QueryRowContext(ctx, s.q(`SELECT source, category, verified_at, verified_until, COALESCE(last_spend_ledger_id, '')
			FROM account_verifications WHERE user_id = ?`+lockClause), applicantID).
			Scan(&avSource, &avCategory, &vAtRaw, &vUntilRaw, &lastSpendID)
		if errors.Is(err, sql.ErrNoRows) {
			avSource = VerifSourceFreeManual
			avCategory = VerifCategoryIndividual
		} else if err != nil {
			return nil, err
		}

		verifiedAt := parseFlexTimePtr(vAtRaw)
		verifiedUntil := parseFlexTimePtr(vUntilRaw)
		nextStatus := VerifStatusActive
		nextUserVerified := true
		if verifiedUntil != nil && !verifiedUntil.After(now) {
			nextStatus = VerifStatusExpired
			nextUserVerified = false
		}

		if _, err := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
			SET status = ?, approved_display_name = ?, approved_username = ?, last_application_id = ?, updated_at = ?
			WHERE user_id = ?`),
			nextStatus, displayName, username, appID, now, applicantID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), nextUserVerified, applicantID); err != nil {
			return nil, err
		}
		if err := s.insertAuditTx(ctx, tx, applicantID, actorID, VerifAuditReReviewApproved, appID, note, "{}", now); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &AccountVerification{
			UserID:              applicantID,
			TenantID:            verificationTenantDefault,
			Status:              nextStatus,
			Source:              avSource,
			Category:            avCategory,
			IsVerified:          nextUserVerified,
			IsPermanent:         nextStatus == VerifStatusActive && verifiedUntil == nil,
			VerifiedAt:          verifiedAt,
			VerifiedUntil:       verifiedUntil,
			ApprovedDisplayName: displayName,
			ApprovedUsername:    username,
			LastApplicationID:   appID,
			LastSpendLedgerID:   lastSpendID,
			UpdatedAt:           now,
		}, nil
	}

	// paid_initial (atau free_initial di masa depan): capture escrow (0 creator_earnings), aktifkan lencana.
	var holdLedgerID string
	if escrowID != "" {
		err := tx.QueryRowContext(ctx, s.q(`SELECT hold_ledger_id FROM star_escrows WHERE id = ? AND status = ?`+lockClause),
			escrowID, EscrowStatusHeld).Scan(&holdLedgerID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrVerificationAppAlreadyResolved
		}
		if err != nil {
			return nil, err
		}
		eres, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows
			SET status = ?, resolved_at = ?, resolved_by = ?, resolve_reason = ?
			WHERE id = ? AND status = ?`),
			EscrowStatusCaptured, now, actorID, "pengajuan verifikasi disetujui", escrowID, EscrowStatusHeld)
		if err != nil {
			return nil, err
		}
		if n, _ := eres.RowsAffected(); n != 1 {
			return nil, ErrVerificationAppAlreadyResolved
		}
	}

	res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
		WHERE id = ? AND status = ?`),
		VerifAppStatusApproved, actorID, note, now, now, appID, VerifAppStatusPending)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrVerificationAppAlreadyResolved
	}

	if durationDays <= 0 {
		durationDays = 30
	}
	verifiedUntil := now.Add(time.Duration(durationDays) * 24 * time.Hour)
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
		user_id, tenant_id, status, source, category,
		verified_at, verified_until, approved_display_name, approved_username,
		last_application_id, last_spend_ledger_id,
		revoke_reason, revoked_by, revoked_at, reminder_h3_sent_at, cooldown_until,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', NULL, NULL, NULL, ?, ?)
	ON CONFLICT(user_id) DO UPDATE SET
		status = excluded.status,
		source = excluded.source,
		category = excluded.category,
		verified_at = excluded.verified_at,
		verified_until = excluded.verified_until,
		approved_display_name = excluded.approved_display_name,
		approved_username = excluded.approved_username,
		last_application_id = excluded.last_application_id,
		last_spend_ledger_id = excluded.last_spend_ledger_id,
		revoke_reason = '',
		revoked_by = '',
		revoked_at = NULL,
		reminder_h3_sent_at = NULL,
		cooldown_until = NULL,
		updated_at = excluded.updated_at`),
		applicantID, verificationTenantDefault, VerifStatusActive, VerifSourcePaidStar, category,
		now, verifiedUntil, displayName, username, appID, holdLedgerID, now, now); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), true, applicantID); err != nil {
		return nil, err
	}
	if err := s.insertAuditTx(ctx, tx, applicantID, actorID, VerifAuditApprove, appID, note, "{}", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &AccountVerification{
		UserID:              applicantID,
		TenantID:            verificationTenantDefault,
		Status:              VerifStatusActive,
		Source:              VerifSourcePaidStar,
		Category:            category,
		IsVerified:          true,
		IsPermanent:         false,
		VerifiedAt:          &now,
		VerifiedUntil:       &verifiedUntil,
		ApprovedDisplayName: displayName,
		ApprovedUsername:    username,
		LastApplicationID:   appID,
		LastSpendLedgerID:   holdLedgerID,
		UpdatedAt:           now,
	}, nil
}

// RejectApplicationResult merangkum hasil penolakan pengajuan untuk sinkronisasi Hub WS & push FCM.
type RejectApplicationResult struct {
	TargetUserID  string
	AppKind       string
	RefundedStars int
}

// RejectApplication menolak pengajuan verifikasi baru (lepas escrow penuh + set cooldown)
// atau menolak tinjau ulang profil (cabut lencana tanpa refund otomatis).
func (s *VerificationStore) RejectApplication(ctx context.Context, starStore *StarStore, actorID, appID, reason string) (*RejectApplicationResult, error) {
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 || len(reason) > 300 {
		return nil, ErrVerificationReasonRequired
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var applicantID, kind, status, escrowID string
	var starsAmount int
	err = tx.QueryRowContext(ctx, s.q(`SELECT user_id, kind, status, COALESCE(escrow_id, ''), stars_amount
		FROM verification_applications WHERE id = ?`), appID).Scan(&applicantID, &kind, &status, &escrowID, &starsAmount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationAppNotFound
	}
	if err != nil {
		return nil, err
	}
	if applicantID == actorID {
		return nil, ErrSelfReviewForbidden
	}
	if status != VerifAppStatusPending {
		return nil, ErrVerificationAppAlreadyResolved
	}

	if kind == VerifAppProfileReReview {
		res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
			SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
			WHERE id = ? AND status = ?`),
			VerifAppStatusRejected, actorID, reason, now, now, appID, VerifAppStatusPending)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return nil, ErrVerificationAppAlreadyResolved
		}
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
			SET status = ?, revoke_reason = ?, revoked_by = ?, revoked_at = ?, updated_at = ?
			WHERE user_id = ?`),
			VerifStatusRevoked, reason, actorID, now, now, applicantID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), false, applicantID); err != nil {
			return nil, err
		}
		if err := s.insertAuditTx(ctx, tx, applicantID, actorID, VerifAuditReReviewRejected, appID, reason, "{}", now); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &RejectApplicationResult{
			TargetUserID:  applicantID,
			AppKind:       kind,
			RefundedStars: 0,
		}, nil
	}

	refunded := 0
	// Urutan lock: 1. star_escrows (+ star_wallets & star_debts) -> 2. verification_applications -> 3. account_verifications.
	if escrowID != "" && starStore != nil {
		r, rerr := starStore.releaseEscrowRowTx(ctx, tx, escrowID, "", applicantID, StarItemVerifiedBadge, appID, starsAmount,
			EscrowStatusReleased, actorID, "pengajuan verifikasi ditolak: "+reason, now)
		if errors.Is(rerr, ErrEscrowAlreadyResolved) {
			return nil, ErrVerificationAppAlreadyResolved
		}
		if rerr != nil {
			return nil, rerr
		}
		refunded = r
	}

	res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = ?, review_note = ?, reviewed_at = ?, updated_at = ?
		WHERE id = ? AND status = ?`),
		VerifAppStatusRejected, actorID, reason, now, now, appID, VerifAppStatusPending)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrVerificationAppAlreadyResolved
	}

	var cooldownUntil any
	if st.RejectCooldownHours > 0 {
		cooldownUntil = now.Add(time.Duration(st.RejectCooldownHours) * time.Hour)
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
		user_id, tenant_id, status, source, category, cooldown_until, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(user_id) DO UPDATE SET
		cooldown_until = excluded.cooldown_until,
		updated_at = excluded.updated_at`),
		applicantID, verificationTenantDefault, VerifStatusNone, VerifSourcePaidStar, VerifCategoryIndividual,
		cooldownUntil, now, now); err != nil {
		return nil, err
	}

	if err := s.insertAuditTx(ctx, tx, applicantID, actorID, VerifAuditReject, appID, reason, "{}", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &RejectApplicationResult{
		TargetUserID:  applicantID,
		AppKind:       kind,
		RefundedStars: refunded,
	}, nil
}

// RenewPaidVerification memperpanjang masa aktif verifikasi berbayar secara instan (+duration_days)
// tanpa menghanguskan sisa hari yang belum terpakai.
func (s *VerificationStore) RenewPaidVerification(ctx context.Context, starStore *StarStore, userID, idemKey string) (*AccountVerification, error) {
	if starStore == nil {
		return nil, errors.New("starStore wajib disediakan")
	}
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}

	renewKey := "verif_renew:" + userID + ":" + idemKey
	// Replay idempoten bila kunci sudah dipakai sebelumnya.
	var existingUser, existingItemType string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT user_id, COALESCE(item_type, '') FROM star_ledger WHERE idempotency_key = ?`), renewKey).
		Scan(&existingUser, &existingItemType); err == nil && existingUser == userID && existingItemType == StarItemVerifiedBadge {
		return s.GetEffectiveVerification(ctx, userID)
	}

	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !st.PaidRegistrationEnabled {
		return nil, ErrVerificationClosed
	}
	if !st.RenewalInstantIfUnchanged {
		return nil, ErrVerificationRenewalNotAllowed
	}

	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var tenantID, username, displayName string
	var suspendedAt sql.NullTime
	err = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), username, display_name, suspended_at FROM users WHERE id = ?`), userID).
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
		return nil, ErrVerificationAccountSuspended
	}

	var (
		avStatus, avSource, avCategory string
		vAtRaw, vUntilRaw              any
		approvedDisplay, approvedUser  string
	)
	err = tx.QueryRowContext(ctx, s.q(`SELECT status, source, category, verified_at, verified_until,
		COALESCE(approved_display_name, ''), COALESCE(approved_username, '')
		FROM account_verifications WHERE user_id = ?`), userID).
		Scan(&avStatus, &avSource, &avCategory, &vAtRaw, &vUntilRaw, &approvedDisplay, &approvedUser)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationRenewalNotAllowed
	}
	if err != nil {
		return nil, err
	}
	verifiedUntil := parseFlexTimePtr(vUntilRaw)
	if avStatus != VerifStatusActive || avSource != VerifSourcePaidStar || verifiedUntil == nil {
		return nil, ErrVerificationRenewalNotAllowed
	}
	if displayName != approvedDisplay || username != approvedUser {
		return nil, ErrVerificationRenewalNotAllowed
	}

	// Urutan lock: 1. star_wallets + star_debts -> 2. account_verifications -> 3. users.
	ledgerID, err := starStore.applySpendNoDebtTx(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: userID, kind: StarKindSpend,
		idemKey: renewKey, groupID: "", itemType: StarItemVerifiedBadge, itemID: userID,
		reason: fmt.Sprintf("Perpanjangan instan verifikasi akun (+%d hari)", st.PaidDurationDays),
		createdBy: userID, delta: -st.PaidPriceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.GetEffectiveVerification(ctx, userID)
	}
	if err != nil {
		return nil, err
	}

	base := now
	if verifiedUntil.After(now) {
		base = *verifiedUntil
	}
	newUntil := base.Add(time.Duration(st.PaidDurationDays) * 24 * time.Hour)

	res, err := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
		SET verified_until = ?, last_spend_ledger_id = ?, reminder_h3_sent_at = NULL, updated_at = ?
		WHERE user_id = ? AND status = ? AND source = ?`),
		newUntil, ledgerID, now, userID, VerifStatusActive, VerifSourcePaidStar)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrVerificationRenewalNotAllowed
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), true, userID); err != nil {
		return nil, err
	}
	if err := s.insertAuditTx(ctx, tx, userID, userID, VerifAuditRenewInstant, "", fmt.Sprintf("perpanjangan +%d hari", st.PaidDurationDays), "{}", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &AccountVerification{
		UserID:              userID,
		TenantID:            verificationTenantDefault,
		Status:              VerifStatusActive,
		Source:              VerifSourcePaidStar,
		Category:            avCategory,
		IsVerified:          true,
		IsPermanent:         false,
		VerifiedAt:          parseFlexTimePtr(vAtRaw),
		VerifiedUntil:       &newUntil,
		ApprovedDisplayName: approvedDisplay,
		ApprovedUsername:    approvedUser,
		LastSpendLedgerID:   ledgerID,
		UpdatedAt:           now,
	}, nil
}

// RefundVerificationSpend mengembalikan Star dari pembayaran verifikasi (baik spend langsung maupun
// escrow_hold verified_badge yang sudah di-capture) secara idempoten dengan pelunasan utang terlebih dulu.
// Mengembalikan jumlah Star yang benar-benar direfund (-delta), bukan total saldo dompet.
func (s *VerificationStore) RefundVerificationSpend(ctx context.Context, starStore *StarStore, actorID, spendLedgerID, reason string) (int, error) {
	if starStore == nil {
		return 0, errors.New("starStore wajib disediakan")
	}
	spendLedgerID = strings.TrimSpace(spendLedgerID)
	reason = strings.TrimSpace(reason)
	if spendLedgerID == "" {
		return 0, ErrStarLedgerNotFound
	}
	if reason == "" {
		return 0, ErrStarReasonRequired
	}

	var userID, kind, itemType, itemID string
	var delta int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT user_id, kind, delta, COALESCE(item_type, ''), COALESCE(item_id, '')
		FROM star_ledger WHERE id = ? AND tenant_id = ?`), spendLedgerID, starTenantDefault).
		Scan(&userID, &kind, &delta, &itemType, &itemID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && itemType != StarItemVerifiedBadge) {
		return 0, ErrStarLedgerNotFound
	}
	if err != nil {
		return 0, err
	}
	if kind != StarKindSpend && kind != StarKindEscrowHold {
		return 0, ErrStarLedgerNotFound
	}
	if kind == StarKindEscrowHold {
		var escStatus string
		if err := s.db.QueryRowContext(ctx, s.q(`SELECT status FROM star_escrows WHERE hold_ledger_id = ?`), spendLedgerID).Scan(&escStatus); err != nil || escStatus != EscrowStatusCaptured {
			return 0, ErrStarLedgerNotFound
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	if _, err := starStore.applyLedger(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: userID, kind: StarKindRefund,
		idemKey: "refund:" + spendLedgerID, groupID: "", itemType: StarItemVerifiedBadge, itemID: itemID,
		refID: spendLedgerID, reason: reason, createdBy: actorID, delta: -delta,
	}, now); err != nil {
		if isUniqueViolation(err) {
			return 0, ErrStarAlreadyRefunded
		}
		return 0, err
	}
	if err := starStore.repayDebtTx(ctx, tx, userID, -delta, "debt_repay:refund:"+spendLedgerID, spendLedgerID, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return -delta, nil
}
