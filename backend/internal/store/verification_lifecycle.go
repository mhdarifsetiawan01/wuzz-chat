package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const verificationWorkerMaxBatch = 50

// ExpiredVerifAppNotice merangkum pengajuan verifikasi yang kedaluwarsa dan escrow Star-nya dikembalikan.
type ExpiredVerifAppNotice struct {
	ApplicationID string
	UserID        string
	EscrowID      string
	Stars         int
}

// VerifReminderTarget adalah akun berbayar aktif yang masa aktifnya tinggal <= 72 jam dan belum dikirimi pengingat H-3.
type VerifReminderTarget struct {
	UserID        string
	VerifiedUntil time.Time
}

// OnProfileIdentityChanged menegakkan Profile Lock (Opsi A): saat user terverifikasi mengubah display_name
// (atau username), users.is_verified langsung dijeda ke false, account_verifications.status menjadi
// 'pending_rereview' (verified_until TIDAK diubah/tidak hangus), dibuat aplikasi 'profile_rereview' (0 Star),
// dan dicatat di verification_audit_logs.
func (s *VerificationStore) OnProfileIdentityChanged(ctx context.Context, userID, prevDisplayName, newDisplayName, prevUsername, newUsername string) (bool, string, error) {
	if prevDisplayName == newDisplayName && prevUsername == newUsername {
		return false, "", nil
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer func() { _ = tx.Rollback() }()

	var tenantID string
	var userVerified bool
	err = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(tenant_id, 'default'), COALESCE(is_verified, FALSE) FROM users WHERE id = ?`), userID).
		Scan(&tenantID, &userVerified)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if tenantID != verificationTenantDefault {
		return false, "", nil
	}

	var avStatus, avSource, avCategory string
	avErr := tx.QueryRowContext(ctx, s.q(`SELECT status, source, category FROM account_verifications WHERE user_id = ?`), userID).
		Scan(&avStatus, &avSource, &avCategory)
	if avErr != nil && !errors.Is(avErr, sql.ErrNoRows) {
		return false, "", avErr
	}
	if !userVerified && avStatus != VerifStatusActive {
		return false, "", nil
	}

	// Buat baris account_verifications untuk akun legacy (users.is_verified = true tanpa baris account_verifications),
	// atau perbarui status ke pending_rereview sambil mempertahankan verified_until asli!
	if errors.Is(avErr, sql.ErrNoRows) {
		avSource = VerifSourceFreeManual
		avCategory = VerifCategoryIndividual
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO account_verifications (
			user_id, tenant_id, status, source, category,
			verified_at, verified_until, approved_display_name, approved_username,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?)`),
			userID, verificationTenantDefault, VerifStatusPendingReReview, avSource, avCategory,
			now, prevDisplayName, prevUsername, now, now); err != nil {
			return false, "", err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
			SET status = ?, updated_at = ?
			WHERE user_id = ?`),
			VerifStatusPendingReReview, now, userID); err != nil {
			return false, "", err
		}
	}

	// Buat pengajuan tinjau ulang profil (0 Star, tanpa escrow).
	appID := "vapp_" + uuid.New().String()
	track := avSource
	if track == "" || track == VerifSourceFreeManual || track == VerifSourceFreeApp {
		track = VerifTrackFree
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_applications (
		id, tenant_id, user_id, kind, track, status, category,
		evidence_json, applicant_note, stars_amount, duration_days, escrow_id,
		prev_display_name, new_display_name, prev_username, new_username,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, '[]', '', 0, 0, '', ?, ?, ?, ?, ?, ?)`),
		appID, verificationTenantDefault, userID, VerifAppProfileReReview, track, VerifAppStatusPending, avCategory,
		prevDisplayName, newDisplayName, prevUsername, newUsername, now, now); err != nil {
		return false, "", err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), false, userID); err != nil {
		return false, "", err
	}

	metaBytes, _ := json.Marshal(map[string]string{
		"prev_display_name": prevDisplayName,
		"new_display_name":  newDisplayName,
		"prev_username":     prevUsername,
		"new_username":      newUsername,
	})
	if err := s.insertAuditTx(ctx, tx, userID, userID, VerifAuditReReviewTriggered, appID, "perubahan identitas profil", string(metaBytes), now); err != nil {
		return false, "", err
	}

	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	return true, appID, nil
}

// ExpireOverdueVerificationsBatch menonaktifkan hingga limit (maks 50) lencana berbatas waktu
// yang telah melewati verified_until. Akun permanen (verified_until IS NULL) & legacy tidak pernah disentuh.
func (s *VerificationStore) ExpireOverdueVerificationsBatch(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 || limit > verificationWorkerMaxBatch {
		limit = verificationWorkerMaxBatch
	}
	now := s.now()
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT user_id FROM account_verifications
		WHERE status = ? AND verified_until IS NOT NULL AND verified_until <= ?
		ORDER BY verified_until ASC LIMIT ?`), VerifStatusActive, now, limit)
	if err != nil {
		return nil, err
	}
	var userIDs []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			_ = rows.Close()
			return nil, err
		}
		userIDs = append(userIDs, uid)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	expired := make([]string, 0, len(userIDs))
	for _, uid := range userIDs {
		ok, err := s.expireSingleVerification(ctx, uid, now)
		if err != nil {
			return expired, err
		}
		if ok {
			expired = append(expired, uid)
		}
	}
	return expired, nil
}

func (s *VerificationStore) expireSingleVerification(ctx context.Context, userID string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
		SET status = ?, updated_at = ?
		WHERE user_id = ? AND status = ? AND verified_until IS NOT NULL AND verified_until <= ?`),
		VerifStatusExpired, now, userID, VerifStatusActive, now)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), false, userID); err != nil {
		return false, err
	}
	if err := s.insertAuditTx(ctx, tx, userID, "system", VerifAuditExpired, "", "masa aktif verifikasi berakhir", "{}", now); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// ExpireOverdueApplicationsBatch memproses hingga limit (maks 50) pengajuan pending_review yang melewati
// expires_at, melepas escrow Star penuh (+ debt-first), dan mencatat audit log expire_app.
func (s *VerificationStore) ExpireOverdueApplicationsBatch(ctx context.Context, starStore *StarStore, limit int) ([]ExpiredVerifAppNotice, error) {
	if limit <= 0 || limit > verificationWorkerMaxBatch {
		limit = verificationWorkerMaxBatch
	}
	now := s.now()
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT id FROM verification_applications
		WHERE status = ? AND expires_at IS NOT NULL AND expires_at <= ?
		ORDER BY expires_at ASC LIMIT ?`), VerifAppStatusPending, now, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	notices := make([]ExpiredVerifAppNotice, 0, len(ids))
	for _, id := range ids {
		n, ok, err := s.expireSingleApplication(ctx, starStore, id, now)
		if err != nil {
			return notices, err
		}
		if ok {
			notices = append(notices, n)
		}
	}
	return notices, nil
}

func (s *VerificationStore) expireSingleApplication(ctx context.Context, starStore *StarStore, appID string, now time.Time) (ExpiredVerifAppNotice, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ExpiredVerifAppNotice{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var userID, escrowID string
	var starsAmount int
	err = tx.QueryRowContext(ctx, s.q(`SELECT user_id, COALESCE(escrow_id, ''), stars_amount
		FROM verification_applications
		WHERE id = ? AND status = ? AND expires_at IS NOT NULL AND expires_at <= ?`),
		appID, VerifAppStatusPending, now).Scan(&userID, &escrowID, &starsAmount)
	if errors.Is(err, sql.ErrNoRows) {
		return ExpiredVerifAppNotice{}, false, nil
	}
	if err != nil {
		return ExpiredVerifAppNotice{}, false, err
	}

	// Urutan lock: 1. star_escrows (+ star_wallets & star_debts) -> 2. verification_applications.
	if escrowID != "" && starStore != nil {
		if _, rerr := starStore.releaseEscrowRowTx(ctx, tx, escrowID, "", userID, StarItemVerifiedBadge, appID, starsAmount,
			EscrowStatusExpired, "system", "pengajuan verifikasi kedaluwarsa (melewati batas waktu tinjau)", now); rerr != nil {
			if errors.Is(rerr, ErrEscrowAlreadyResolved) {
				return ExpiredVerifAppNotice{}, false, nil
			}
			return ExpiredVerifAppNotice{}, false, rerr
		}
	}

	res, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
		SET status = ?, reviewed_by = 'system', review_note = 'review_expired', reviewed_at = ?, updated_at = ?
		WHERE id = ? AND status = ?`),
		VerifAppStatusExpired, now, now, appID, VerifAppStatusPending)
	if err != nil {
		return ExpiredVerifAppNotice{}, false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ExpiredVerifAppNotice{}, false, nil
	}

	if err := s.insertAuditTx(ctx, tx, userID, "system", VerifAuditExpireApp, appID, "pengajuan melewati batas waktu tinjau", "{}", now); err != nil {
		return ExpiredVerifAppNotice{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return ExpiredVerifAppNotice{}, false, err
	}

	return ExpiredVerifAppNotice{
		ApplicationID: appID,
		UserID:        userID,
		EscrowID:      escrowID,
		Stars:         starsAmount,
	}, true, nil
}

// FindH3ReminderCandidates mengembalikan hingga limit (maks 50) akun berbayar aktif yang masa aktifnya
// tersisa <= 72 jam (> 0) dan belum pernah dikirimi pengingat H-3 pada periode ini.
func (s *VerificationStore) FindH3ReminderCandidates(ctx context.Context, limit int) ([]VerifReminderTarget, error) {
	if limit <= 0 || limit > verificationWorkerMaxBatch {
		limit = verificationWorkerMaxBatch
	}
	now := s.now()
	horizon := now.Add(72 * time.Hour)
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT user_id, verified_until
		FROM account_verifications
		WHERE status = ? AND source = ? AND reminder_h3_sent_at IS NULL
			AND verified_until IS NOT NULL AND verified_until > ? AND verified_until <= ?
		ORDER BY verified_until ASC LIMIT ?`),
		VerifStatusActive, VerifSourcePaidStar, now, horizon, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []VerifReminderTarget{}
	for rows.Next() {
		var uid string
		var untilRaw any
		if err := rows.Scan(&uid, &untilRaw); err != nil {
			return nil, err
		}
		if until, ok := parseFlexTimestamp(untilRaw); ok {
			out = append(out, VerifReminderTarget{UserID: uid, VerifiedUntil: until})
		}
	}
	return out, rows.Err()
}

// MarkH3ReminderSent menandai pengingat H-3 sudah terkirim agar tidak pernah dikirim ulang pada periode yang sama.
func (s *VerificationStore) MarkH3ReminderSent(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	now := s.now()
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE account_verifications
		SET reminder_h3_sent_at = ?, updated_at = ?
		WHERE user_id = ? AND status = ? AND reminder_h3_sent_at IS NULL`),
		now, now, userID, VerifStatusActive)
	return err
}
