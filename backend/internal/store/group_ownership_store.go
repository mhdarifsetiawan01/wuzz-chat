package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const DefaultGroupSoftDeleteRetention = 7 * 24 * time.Hour

func (s *SQLGroupStore) rebind(q string) string {
	if s.driverName != "postgres" {
		return q
	}
	return rebindQuery(s.driverName, q)
}

func (s *SQLGroupStore) conversationStatus(ctx context.Context, conversationID string) (string, error) {
	var status, parentStatus string
	q := `SELECT COALESCE(c.status, 'active'), COALESCE(p.status, 'active')
		FROM conversations c LEFT JOIN conversations p ON p.id = c.parent_id
		WHERE c.id = ?`
	if err := s.db.QueryRowContext(ctx, s.rebind(q), conversationID).Scan(&status, &parentStatus); err != nil {
		return "", err
	}
	if status == "pending_deletion" || parentStatus == "pending_deletion" {
		return "pending_deletion", nil
	}
	return status, nil
}

func (s *SQLGroupStore) lockConversationForUpdateTx(ctx context.Context, tx *sql.Tx, groupID string) (tenantID, title, convType, status, parentID string, purgeAfter *time.Time, err error) {
	q := `SELECT COALESCE(tenant_id, 'default'), COALESCE(title, ''), COALESCE(type, ''),
		COALESCE(status, 'active'), COALESCE(parent_id, ''), purge_after
		FROM conversations WHERE id = ?`
	if s.driverName == "postgres" {
		q += ` FOR UPDATE`
	}
	var pa sql.NullTime
	err = tx.QueryRowContext(ctx, s.rebind(q), groupID).Scan(&tenantID, &title, &convType, &status, &parentID, &pa)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", "", "", nil, ErrGroupNotFound
	}
	if err != nil {
		return "", "", "", "", "", nil, fmt.Errorf("gagal mengunci data grup: %w", err)
	}
	if pa.Valid {
		t := pa.Time.UTC()
		purgeAfter = &t
	}
	return tenantID, title, convType, status, parentID, purgeAfter, nil
}

func (s *SQLGroupStore) hasActiveLiveSessionTx(ctx context.Context, tx *sql.Tx, groupID string) (bool, error) {
	var cnt int
	err := tx.QueryRowContext(ctx, s.rebind(
		`SELECT COUNT(*) FROM live_sessions WHERE group_id = ? AND status IN ('live', 'paused') AND ended_at IS NULL`,
	), groupID).Scan(&cnt)
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa sesi siaran langsung aktif: %w", err)
	}
	if cnt > 0 {
		return true, nil
	}
	var voiceCnt int
	err = tx.QueryRowContext(ctx, s.rebind(
		`SELECT COUNT(*) FROM voice_rooms WHERE group_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL`,
	), groupID).Scan(&voiceCnt)
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa sesi obrolan suara aktif: %w", err)
	}
	return voiceCnt > 0, nil
}

func (s *SQLGroupStore) refundGroupHeldEscrowsTx(ctx context.Context, tx *sql.Tx, groupID, actorID, reason string, now time.Time) (int, error) {
	type escRow struct {
		id, buyerID, joinReqID, itemType, itemID string
		stars                                    int
	}
	rows, err := tx.QueryContext(ctx, s.rebind(
		`SELECT id, buyer_id, COALESCE(join_request_id, ''), stars, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		 FROM star_escrows WHERE group_id = ? AND status = ? ORDER BY created_at ASC`,
	), groupID, EscrowStatusHeld)
	if err != nil {
		return 0, fmt.Errorf("gagal membaca escrow Star tertahan: %w", err)
	}
	var list []escRow
	for rows.Next() {
		var r escRow
		if serr := rows.Scan(&r.id, &r.buyerID, &r.joinReqID, &r.stars, &r.itemType, &r.itemID); serr != nil {
			_ = rows.Close()
			return 0, serr
		}
		list = append(list, r)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(list) == 0 {
		return 0, nil
	}

	starHelper := NewStarStore(s.db, s.driverName, nil)
	refunded := 0
	for _, r := range list {
		if _, err := starHelper.releaseEscrowRowTx(ctx, tx, r.id, groupID, r.buyerID, r.itemType, r.itemID, r.stars, EscrowStatusReleased, actorID, reason, now); err != nil {
			if errors.Is(err, ErrEscrowAlreadyResolved) {
				continue
			}
			return refunded, fmt.Errorf("gagal mengembalikan escrow %s: %w", r.id, err)
		}
		if r.joinReqID != "" {
			if _, err := tx.ExecContext(ctx, s.rebind(
				`UPDATE conversation_join_requests SET status = 'cancelled', updated_at = ? WHERE id = ? AND status = 'pending'`,
			), now, r.joinReqID); err != nil {
				return refunded, fmt.Errorf("gagal membatalkan pengajuan gabung escrow: %w", err)
			}
		}
		refunded++
	}
	return refunded, nil
}

func (s *SQLGroupStore) disablePaidGroupTx(ctx context.Context, tx *sql.Tx, groupID, actorID string, now time.Time) (bool, error) {
	res, err := tx.ExecContext(ctx, s.rebind(
		`UPDATE paid_groups SET enabled = ?, updated_by = ?, updated_at = ? WHERE group_id = ? AND enabled = ?`,
	), false, actorID, now, groupID, true)
	if err != nil {
		return false, fmt.Errorf("gagal menonaktifkan pengaturan grup berbayar: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

func (s *SQLGroupStore) insertOwnershipAuditTx(ctx context.Context, tx *sql.Tx, tenantID, groupID, action, actorID, targetID string, meta map[string]any, now time.Time) error {
	if tenantID == "" {
		tenantID = "default"
	}
	metaJSON := "{}"
	if len(meta) > 0 {
		if raw, err := json.Marshal(meta); err == nil {
			metaJSON = string(raw)
		}
	}
	_, err := tx.ExecContext(ctx, s.rebind(
		`INSERT INTO group_ownership_audit (id, tenant_id, group_id, action, actor_user_id, target_user_id, metadata, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
	), "goa_"+uuid.NewString(), tenantID, groupID, action, actorID, targetID, metaJSON, now)
	if err != nil {
		return fmt.Errorf("gagal mencatat audit kepemilikan grup: %w", err)
	}
	return nil
}

// TransferGroupOwnership mengalihkan peran creator grup induk (grp_) ke anggota aktif lain secara atomik.
// Pemilik lama otomatis turun menjadi admin. Bila grup berbayar aktif, fitur berbayar dimatikan dan
// seluruh Star Escrow berstatus held dikembalikan otomatis ke pembeli.
func (s *SQLGroupStore) TransferGroupOwnership(ctx context.Context, groupID, actorUserID, targetUserID string) (*TransferOwnershipResult, error) {
	groupID = strings.TrimSpace(groupID)
	actorUserID = strings.TrimSpace(actorUserID)
	targetUserID = strings.TrimSpace(targetUserID)
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, ErrGroupNotFound
	}
	if targetUserID == "" || targetUserID == actorUserID {
		return nil, ErrInvalidTransferTarget
	}
	if ctx == nil {
		ctx = context.Background()
	}
	txCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(txCtx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi transfer kepemilikan: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tenantID, _, convType, status, parentID, _, err := s.lockConversationForUpdateTx(txCtx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if convType != "group" || parentID != "" {
		return nil, ErrGroupNotFound
	}
	if status == "pending_deletion" {
		return nil, ErrGroupPendingDeletion
	}

	var actorRole string
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`,
	), groupID, actorUserID).Scan(&actorRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnauthorizedGroup
		}
		return nil, fmt.Errorf("gagal memeriksa peran pemanggil: %w", err)
	}
	if actorRole != "creator" {
		return nil, ErrUnauthorizedGroup
	}

	var targetRole string
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`,
	), groupID, targetUserID).Scan(&targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidTransferTarget
		}
		return nil, fmt.Errorf("gagal memeriksa keanggotaan penerima: %w", err)
	}

	hasLive, err := s.hasActiveLiveSessionTx(txCtx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if hasLive {
		return nil, ErrActiveLiveSession
	}

	now := time.Now().UTC()
	refunded, err := s.refundGroupHeldEscrowsTx(txCtx, tx, groupID, actorUserID, "kepemilikan grup dialihkan", now)
	if err != nil {
		return nil, err
	}
	paidDisabled, err := s.disablePaidGroupTx(txCtx, tx, groupID, actorUserID, now)
	if err != nil {
		return nil, err
	}

	// Ubah peran atomik: penerima -> creator (hapus mute/override), pemilik lama -> admin.
	resTarget, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversation_members
		 SET role = 'creator', admin_permissions = NULL, muted_until = NULL, muted_by = NULL, mute_reason = NULL
		 WHERE conversation_id = ? AND user_id = ?`,
	), groupID, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("gagal mengangkat pemilik baru: %w", err)
	}
	if n, _ := resTarget.RowsAffected(); n != 1 {
		return nil, ErrInvalidTransferTarget
	}

	resActor, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversation_members
		 SET role = 'admin', admin_permissions = NULL
		 WHERE conversation_id = ? AND user_id = ? AND role = 'creator'`,
	), groupID, actorUserID)
	if err != nil {
		return nil, fmt.Errorf("gagal mengubah peran pemilik lama menjadi admin: %w", err)
	}
	if n, _ := resActor.RowsAffected(); n != 1 {
		return nil, ErrUnauthorizedGroup
	}

	if _, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversations SET created_by = ?, updated_at = ? WHERE id = ?`,
	), targetUserID, now, groupID); err != nil {
		return nil, fmt.Errorf("gagal memperbarui pemilik grup: %w", err)
	}

	if err := s.insertOwnershipAuditTx(txCtx, tx, tenantID, groupID, "transfer_ownership", actorUserID, targetUserID, map[string]any{
		"previous_creator_role": "admin",
		"paid_disabled":         paidDisabled,
		"escrows_refunded":      refunded,
	}, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan transfer kepemilikan: %w", err)
	}

	return &TransferOwnershipResult{
		GroupID:             groupID,
		NewCreatorID:        targetUserID,
		PreviousCreatorRole: "admin",
		PaidDisabled:        paidDisabled,
		EscrowsRefunded:     refunded,
	}, nil
}

// SoftDeleteGroup menandai grup induk (grp_) menjadi 'pending_deletion' dengan masa pemulihan 7 hari.
// Ditolak bila ada sesi Live aktif/jeda atau masih ada creator_earnings dalam masa tahan (pending/disputed).
func (s *SQLGroupStore) SoftDeleteGroup(ctx context.Context, groupID, actorUserID, confirmTitle string, retention time.Duration) (*SoftDeleteGroupResult, error) {
	groupID = strings.TrimSpace(groupID)
	actorUserID = strings.TrimSpace(actorUserID)
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, ErrGroupNotFound
	}
	if retention <= 0 {
		retention = DefaultGroupSoftDeleteRetention
	}
	if ctx == nil {
		ctx = context.Background()
	}
	txCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(txCtx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi penghapusan grup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tenantID, title, convType, status, parentID, _, err := s.lockConversationForUpdateTx(txCtx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if convType != "group" || parentID != "" {
		return nil, ErrGroupNotFound
	}
	if status == "pending_deletion" {
		return nil, ErrGroupPendingDeletion
	}

	var actorRole string
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`,
	), groupID, actorUserID).Scan(&actorRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnauthorizedGroup
		}
		return nil, fmt.Errorf("gagal memeriksa peran pemanggil: %w", err)
	}
	if actorRole != "creator" {
		return nil, ErrUnauthorizedGroup
	}

	if !strings.EqualFold(strings.TrimSpace(confirmTitle), strings.TrimSpace(title)) {
		return nil, ErrConfirmTitleMismatch
	}

	hasLive, err := s.hasActiveLiveSessionTx(txCtx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if hasLive {
		return nil, ErrActiveLiveSession
	}

	// Anti-fraud "bayar lalu grup dihapus": blokir hapus selama masih ada creator_earnings pending/disputed.
	var pendingCount int
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT COUNT(*) FROM creator_earnings WHERE group_id = ? AND status IN ('pending', 'disputed')`,
	), groupID).Scan(&pendingCount); err != nil {
		return nil, fmt.Errorf("gagal memeriksa pendapatan Star tertahan: %w", err)
	}
	if pendingCount > 0 {
		var earliest *time.Time
		var maxAvail sql.NullTime
		if err := tx.QueryRowContext(txCtx, s.rebind(
			`SELECT available_at FROM creator_earnings WHERE group_id = ? AND status IN ('pending', 'disputed') ORDER BY available_at DESC LIMIT 1`,
		), groupID).Scan(&maxAvail); err == nil && maxAvail.Valid {
			t := maxAvail.Time.UTC()
			earliest = &t
		}
		return nil, &PendingCreatorEarningsError{
			PendingCount:    pendingCount,
			EarliestClearAt: earliest,
		}
	}

	now := time.Now().UTC()
	purgeAfter := now.Add(retention)

	// Refund seluruh escrow held & nonaktifkan grup berbayar.
	refunded, err := s.refundGroupHeldEscrowsTx(txCtx, tx, groupID, actorUserID, "grup dijadwalkan untuk dihapus", now)
	if err != nil {
		return nil, err
	}
	paidDisabled, err := s.disablePaidGroupTx(txCtx, tx, groupID, actorUserID, now)
	if err != nil {
		return nil, err
	}

	// Batalkan seluruh pengajuan gabung pending (grup induk & sub-forum) dan cabut tautan undangan aktif.
	if _, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversation_join_requests SET status = 'cancelled', updated_at = ?
		 WHERE status = 'pending' AND (conversation_id = ? OR conversation_id IN (SELECT id FROM conversations WHERE parent_id = ?))`,
	), now, groupID, groupID); err != nil {
		return nil, fmt.Errorf("gagal membatalkan pengajuan gabung tertunda: %w", err)
	}
	if _, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE group_invite_links SET revoked_at = ? WHERE conversation_id = ? AND revoked_at IS NULL`,
	), now, groupID); err != nil {
		return nil, fmt.Errorf("gagal mencabut tautan undangan grup: %w", err)
	}

	if _, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversations
		 SET status = 'pending_deletion', deleted_at = ?, deleted_by = ?, purge_after = ?, updated_at = ?
		 WHERE id = ?`,
	), now, actorUserID, purgeAfter, now, groupID); err != nil {
		return nil, fmt.Errorf("gagal menandai grup untuk dihapus: %w", err)
	}

	if err := s.insertOwnershipAuditTx(txCtx, tx, tenantID, groupID, "soft_delete", actorUserID, "", map[string]any{
		"purge_after":      purgeAfter.Format(time.RFC3339),
		"paid_disabled":    paidDisabled,
		"escrows_refunded": refunded,
	}, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan penjadwalan hapus grup: %w", err)
	}

	return &SoftDeleteGroupResult{
		GroupID:         groupID,
		Status:          "pending_deletion",
		DeletedAt:       now,
		PurgeAfter:      purgeAfter,
		PaidDisabled:    paidDisabled,
		EscrowsRefunded: refunded,
	}, nil
}

// RestoreGroup membatalkan jadwal penghapusan grup induk dalam masa pemulihan 7 hari.
// Pengaturan grup berbayar & tautan undangan tetap nonaktif hingga pemilik mengaktifkannya kembali.
func (s *SQLGroupStore) RestoreGroup(ctx context.Context, groupID, actorUserID string) error {
	groupID = strings.TrimSpace(groupID)
	actorUserID = strings.TrimSpace(actorUserID)
	if !strings.HasPrefix(groupID, "grp_") {
		return ErrGroupNotFound
	}
	if ctx == nil {
		ctx = context.Background()
	}
	txCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(txCtx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi pemulihan grup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tenantID, _, convType, status, parentID, purgeAfter, err := s.lockConversationForUpdateTx(txCtx, tx, groupID)
	if err != nil {
		return err
	}
	if convType != "group" || parentID != "" {
		return ErrGroupNotFound
	}

	var actorRole string
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`,
	), groupID, actorUserID).Scan(&actorRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnauthorizedGroup
		}
		return fmt.Errorf("gagal memeriksa peran pemanggil: %w", err)
	}
	if actorRole != "creator" {
		return ErrUnauthorizedGroup
	}

	if status != "pending_deletion" {
		return ErrGroupNotPendingDeletion
	}
	now := time.Now().UTC()
	if purgeAfter != nil && !now.Before(*purgeAfter) {
		return ErrGroupRestoreExpired
	}

	if _, err := tx.ExecContext(txCtx, s.rebind(
		`UPDATE conversations
		 SET status = 'active', deleted_at = NULL, deleted_by = '', purge_after = NULL, updated_at = ?
		 WHERE id = ? AND status = 'pending_deletion'`,
	), now, groupID); err != nil {
		return fmt.Errorf("gagal memulihkan status grup: %w", err)
	}

	if err := s.insertOwnershipAuditTx(txCtx, tx, tenantID, groupID, "restore_group", actorUserID, "", nil, now); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gagal menyelesaikan pemulihan grup: %w", err)
	}
	return nil
}
