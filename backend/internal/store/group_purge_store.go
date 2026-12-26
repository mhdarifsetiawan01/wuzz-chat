package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PurgedGroupResult memuat ringkasan hasil pembersihan permanen satu grup pasca masa pemulihan 7 hari.
type PurgedGroupResult struct {
	GroupID        string
	SubGroupsCount int
	MediaURLs      []string
}

// ListGroupsDueForPurge mengembalikan hingga `limit` ID grup induk yang berstatus 'pending_deletion'
// dan telah melewati jadwal purge_after.
func (s *SQLGroupStore) ListGroupsDueForPurge(ctx context.Context, now time.Time, limit int) ([]string, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if ctx == nil {
		ctx = context.Background()
	}
	qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rows, err := s.db.QueryContext(qCtx, s.rebind(
		`SELECT id FROM conversations
		 WHERE id LIKE 'grp_%' AND COALESCE(parent_id, '') = ''
		   AND status = 'pending_deletion' AND purge_after IS NOT NULL AND purge_after <= ?
		 ORDER BY purge_after ASC LIMIT ?`,
	), now.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca grup jatuh tempo purge: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// PurgeDeletedGroup mengeksekusi penghapusan permanen satu grup induk yang sudah melewati masa pemulihan 7 hari.
// Melakukan re-check atomik di dalam transaksi (FOR UPDATE di Postgres) agar aman terhadap pemulihan serentak.
// Seluruh catatan keuangan Star (star_ledger, star_wallets, star_debts, star_escrows, play_purchases,
// creator_earnings, paid_group_access), riwayat live_sessions, dan group_ownership_audit DIPERTAHANKAN 100%.
func (s *SQLGroupStore) PurgeDeletedGroup(ctx context.Context, groupID string, now time.Time) (*PurgedGroupResult, error) {
	groupID = strings.TrimSpace(groupID)
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	txCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(txCtx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi purge grup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tenantID, _, convType, status, parentID, purgeAfter, err := s.lockConversationForUpdateTx(txCtx, tx, groupID)
	if errors.Is(err, ErrGroupNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if convType != "group" || parentID != "" || status != "pending_deletion" {
		return nil, nil
	}
	nowUTC := now.UTC()
	if purgeAfter == nil || nowUTC.Before(*purgeAfter) {
		return nil, nil
	}

	// Re-check pengaman tambahan: jangan purge bila ternyata ada live aktif atau escrow held.
	hasLive, err := s.hasActiveLiveSessionTx(txCtx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if hasLive {
		return nil, nil
	}
	var heldEscrows int
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT COUNT(*) FROM star_escrows WHERE group_id = ? AND status = ?`,
	), groupID, EscrowStatusHeld).Scan(&heldEscrows); err != nil {
		return nil, err
	}
	if heldEscrows > 0 {
		return nil, nil
	}

	// Kumpulkan seluruh sub-forum anak (sub_).
	subRows, err := tx.QueryContext(txCtx, s.rebind(
		`SELECT id, COALESCE(avatar_url, '') FROM conversations WHERE parent_id = ?`,
	), groupID)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca sub-forum untuk purge: %w", err)
	}
	var subIDs []string
	mediaSeen := make(map[string]struct{})
	addMedia := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || strings.HasPrefix(u, "emoji:") {
			return
		}
		mediaSeen[u] = struct{}{}
	}
	for subRows.Next() {
		var sid, av string
		if serr := subRows.Scan(&sid, &av); serr != nil {
			_ = subRows.Close()
			return nil, serr
		}
		subIDs = append(subIDs, sid)
		addMedia(av)
	}
	_ = subRows.Close()
	if err := subRows.Err(); err != nil {
		return nil, err
	}

	// Kumpulkan avatar grup induk.
	var grpAvatar string
	if err := tx.QueryRowContext(txCtx, s.rebind(
		`SELECT COALESCE(avatar_url, '') FROM conversations WHERE id = ?`,
	), groupID).Scan(&grpAvatar); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	addMedia(grpAvatar)

	allRoomIDs := append([]string{groupID}, subIDs...)
	for _, rid := range allRoomIDs {
		mRows, merr := tx.QueryContext(txCtx, s.rebind(
			`SELECT COALESCE(media_url, '') FROM messages
			 WHERE room_id = ? AND COALESCE(media_url, '') <> '' AND COALESCE(media_status, 'active') <> 'expired'`,
		), rid)
		if merr != nil {
			return nil, fmt.Errorf("gagal mengumpulkan media pesan untuk purge: %w", merr)
		}
		for mRows.Next() {
			var u string
			if serr := mRows.Scan(&u); serr != nil {
				_ = mRows.Close()
				return nil, serr
			}
			addMedia(u)
		}
		_ = mRows.Close()
		if err := mRows.Err(); err != nil {
			return nil, err
		}
	}

	execTx := func(q string, args ...any) error {
		if _, eerr := tx.ExecContext(txCtx, s.rebind(q), args...); eerr != nil {
			return eerr
		}
		return nil
	}

	// Bersihkan tabel non-keuangan untuk seluruh sub-forum anak lalu grup induk.
	for _, rid := range allRoomIDs {
		if err := execTx(`DELETE FROM pinned_messages WHERE conversation_id = ?`, rid); err != nil {
			return nil, err
		}
		if err := execTx(`DELETE FROM messages WHERE room_id = ?`, rid); err != nil {
			return nil, err
		}
		if err := execTx(`DELETE FROM conversation_join_requests WHERE conversation_id = ?`, rid); err != nil {
			return nil, err
		}
		if err := execTx(`DELETE FROM conversation_members WHERE conversation_id = ?`, rid); err != nil {
			return nil, err
		}
	}

	// Bersihkan memori AI & pengaturan grup non-keuangan.
	if err := execTx(`DELETE FROM forum_memory_jobs WHERE group_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM memory_drafts WHERE group_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM approved_memories WHERE group_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM group_invite_links WHERE conversation_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM group_permissions WHERE group_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM paid_groups WHERE group_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM conversations WHERE parent_id = ?`, groupID); err != nil {
		return nil, err
	}
	if err := execTx(`DELETE FROM conversations WHERE id = ?`, groupID); err != nil {
		return nil, err
	}

	mediaURLs := make([]string, 0, len(mediaSeen))
	for u := range mediaSeen {
		mediaURLs = append(mediaURLs, u)
	}

	if err := s.insertOwnershipAuditTx(txCtx, tx, tenantID, groupID, "purge_group", "system", "", map[string]any{
		"subgroups_purged": len(subIDs),
		"media_queued":     len(mediaURLs),
	}, nowUTC); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan purge permanen grup: %w", err)
	}

	return &PurgedGroupResult{
		GroupID:        groupID,
		SubGroupsCount: len(subIDs),
		MediaURLs:      mediaURLs,
	}, nil
}
