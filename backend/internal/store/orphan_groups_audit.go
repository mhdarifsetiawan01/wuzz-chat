package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const orphanGroupsAuditLimit = 500

// OrphanHeirCandidate adalah kandidat pewaris teratas (hanya info baca untuk tinjauan admin):
// diprioritaskan admin terlama, lalu anggota terlama.
type OrphanHeirCandidate struct {
	UserID      string    `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
}

// OrphanGroupItem merepresentasikan satu grup induk (grp_) yang tidak memiliki anggota berperan creator.
type OrphanGroupItem struct {
	ID                 string               `json:"id"`
	TenantID           string               `json:"tenant_id"`
	Title              string               `json:"title"`
	IsPublic           bool                 `json:"is_public"`
	Status             string               `json:"status"`
	CreatedBy          string               `json:"created_by"`
	CreatedAt          time.Time            `json:"created_at"`
	UpdatedAt          time.Time            `json:"updated_at"`
	MemberCount        int                  `json:"member_count"`
	AdminCount         int                  `json:"admin_count"`
	MessageCount       int                  `json:"message_count"`
	MediaCount         int                  `json:"media_count"`
	SubGroupCount      int                  `json:"subgroup_count"`
	ActiveInviteLinks  int                  `json:"active_invite_links"`
	PaidGroupEnabled   bool                 `json:"paid_group_enabled"`
	HeldEscrowCount    int                  `json:"held_escrow_count"`
	StarTxnRefs        int                  `json:"star_txn_refs"`
	ActiveLiveSessions int                  `json:"active_live_sessions"`
	SuggestedHeir      *OrphanHeirCandidate `json:"suggested_heir,omitempty"`
}

// OrphanGroupsSummary merangkum jumlah kandidat grup yatim per kategori.
type OrphanGroupsSummary struct {
	EmptyCount  int `json:"empty_count"`
	MemberCount int `json:"member_count"`
	TotalCount  int `json:"total_count"`
}

// OrphanGroupsReport adalah keluaran audit baca-saja grup induk tanpa pemilik.
type OrphanGroupsReport struct {
	GeneratedAt  time.Time           `json:"generated_at"`
	Truncated    bool                `json:"truncated"`
	Summary      OrphanGroupsSummary `json:"summary"`
	EmptyGroups  []OrphanGroupItem   `json:"empty_groups"`
	MemberGroups []OrphanGroupItem   `json:"member_groups"`
}

// AuditOrphanGroups memindai grup induk (grp_) yang tidak memiliki anggota berperan 'creator'
// secara 100% baca-saja dalam dua fase terindeks (0 N+1 dan 0 full-table scan pada tabel messages/star).
func (s *SQLGroupStore) AuditOrphanGroups(ctx context.Context) (*OrphanGroupsReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	auditCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var txOpts *sql.TxOptions
	if s.driverName == "postgres" {
		txOpts = &sql.TxOptions{ReadOnly: true}
	}
	tx, err := s.db.BeginTx(auditCtx, txOpts)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi audit grup yatim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	report := &OrphanGroupsReport{
		GeneratedAt:  time.Now().UTC(),
		EmptyGroups:  []OrphanGroupItem{},
		MemberGroups: []OrphanGroupItem{},
	}

	// Fase 1: Ambil hanya ID & metadata dasar grup induk tanpa creator (memakai idx_conv_members_role).
	// Limit +1 untuk mendeteksi truncated tanpa query COUNT tambahan.
	baseQuery := fmt.Sprintf(`
SELECT
	c.id,
	COALESCE(c.tenant_id, 'default'),
	COALESCE(c.title, ''),
	COALESCE(c.is_public, FALSE),
	COALESCE(c.status, 'active'),
	COALESCE(c.created_by, ''),
	c.created_at,
	c.updated_at
FROM conversations c
WHERE c.id LIKE 'grp_%%'
  AND COALESCE(c.parent_id, '') = ''
  AND NOT EXISTS (
	SELECT 1
	FROM conversation_members cmc
	WHERE cmc.conversation_id = c.id AND cmc.role = 'creator'
  )
ORDER BY c.created_at DESC
LIMIT %d`, orphanGroupsAuditLimit+1)

	rows, err := tx.QueryContext(auditCtx, baseQuery)
	if err != nil {
		return nil, fmt.Errorf("gagal menjalankan audit grup yatim: %w", err)
	}

	items := make([]OrphanGroupItem, 0, 16)
	byID := make(map[string]int, 16)
	groupIDs := make([]string, 0, 16)

	for rows.Next() {
		if len(items) >= orphanGroupsAuditLimit {
			report.Truncated = true
			break
		}
		var item OrphanGroupItem
		if err := rows.Scan(
			&item.ID,
			&item.TenantID,
			&item.Title,
			&item.IsPublic,
			&item.Status,
			&item.CreatedBy,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("gagal memindai baris audit grup yatim: %w", err)
		}
		byID[item.ID] = len(items)
		items = append(items, item)
		groupIDs = append(groupIDs, item.ID)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan pembacaan audit grup yatim: %w", err)
	}

	// Fast-path: bila 0 grup yatim, jangan menyentuh tabel messages/star/live sama sekali!
	if len(groupIDs) == 0 {
		return report, nil
	}

	// Fase 2: Agregasi batch terindeks khusus untuk daftar groupIDs yatim (O(orphans), bukan O(total_db)).
	inClause, args := s.buildInClause(groupIDs)

	if err := s.fillMemberCountsTx(auditCtx, tx, inClause, args, items, byID); err != nil {
		return nil, err
	}
	if err := s.fillMessageCountsTx(auditCtx, tx, inClause, args, items, byID); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT parent_id, COUNT(*) FROM conversations WHERE parent_id IN (`+inClause+`) GROUP BY parent_id`,
		args, func(id string, n int) { items[byID[id]].SubGroupCount = n }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT conversation_id, COUNT(*) FROM group_invite_links WHERE conversation_id IN (`+inClause+`) AND revoked_at IS NULL GROUP BY conversation_id`,
		args, func(id string, n int) { items[byID[id]].ActiveInviteLinks = n }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT group_id, 1 FROM paid_groups WHERE group_id IN (`+inClause+`) AND enabled = TRUE`,
		args, func(id string, n int) { items[byID[id]].PaidGroupEnabled = n > 0 }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT group_id, COUNT(*) FROM star_escrows WHERE group_id IN (`+inClause+`) AND status = 'held' GROUP BY group_id`,
		args, func(id string, n int) { items[byID[id]].HeldEscrowCount = n }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT group_id, COUNT(*) FROM creator_earnings WHERE group_id IN (`+inClause+`) GROUP BY group_id`,
		args, func(id string, n int) { items[byID[id]].StarTxnRefs += n }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT group_id, COUNT(*) FROM paid_group_access WHERE group_id IN (`+inClause+`) GROUP BY group_id`,
		args, func(id string, n int) { items[byID[id]].StarTxnRefs += n }); err != nil {
		return nil, err
	}
	if err := s.fillSimpleCountTx(auditCtx, tx,
		`SELECT group_id, COUNT(*) FROM live_sessions WHERE group_id IN (`+inClause+`) AND status IN ('live', 'paused') AND ended_at IS NULL GROUP BY group_id`,
		args, func(id string, n int) { items[byID[id]].ActiveLiveSessions = n }); err != nil {
		return nil, err
	}

	var memberGroupIDs []string
	for _, item := range items {
		if item.MemberCount == 0 {
			report.EmptyGroups = append(report.EmptyGroups, item)
		} else {
			report.MemberGroups = append(report.MemberGroups, item)
			memberGroupIDs = append(memberGroupIDs, item.ID)
		}
	}

	if len(memberGroupIDs) > 0 {
		heirs, err := s.loadSuggestedHeirsTx(auditCtx, tx, memberGroupIDs)
		if err != nil {
			return nil, err
		}
		for i := range report.MemberGroups {
			if cand, ok := heirs[report.MemberGroups[i].ID]; ok {
				c := cand
				report.MemberGroups[i].SuggestedHeir = &c
			}
		}
	}

	report.Summary = OrphanGroupsSummary{
		EmptyCount:  len(report.EmptyGroups),
		MemberCount: len(report.MemberGroups),
		TotalCount:  len(report.EmptyGroups) + len(report.MemberGroups),
	}
	return report, nil
}

func (s *SQLGroupStore) buildInClause(ids []string) (string, []any) {
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		if s.driverName == "postgres" {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
		} else {
			placeholders[i] = "?"
		}
		args[i] = id
	}
	return strings.Join(placeholders, ","), args
}

func (s *SQLGroupStore) fillMemberCountsTx(ctx context.Context, tx *sql.Tx, inClause string, args []any, items []OrphanGroupItem, byID map[string]int) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT conversation_id, COUNT(*), SUM(CASE WHEN role = 'admin' THEN 1 ELSE 0 END)
		 FROM conversation_members WHERE conversation_id IN (`+inClause+`) GROUP BY conversation_id`,
		args...)
	if err != nil {
		return fmt.Errorf("gagal menghitung anggota grup yatim: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var cnt, admins int
		if err := rows.Scan(&id, &cnt, &admins); err != nil {
			return err
		}
		if idx, ok := byID[id]; ok {
			items[idx].MemberCount = cnt
			items[idx].AdminCount = admins
		}
	}
	return rows.Err()
}

func (s *SQLGroupStore) fillMessageCountsTx(ctx context.Context, tx *sql.Tx, inClause string, args []any, items []OrphanGroupItem, byID map[string]int) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT room_id, COUNT(*),
		        SUM(CASE WHEN COALESCE(media_url, '') <> '' AND COALESCE(media_status, 'active') <> 'expired' THEN 1 ELSE 0 END)
		 FROM messages WHERE room_id IN (`+inClause+`) GROUP BY room_id`,
		args...)
	if err != nil {
		return fmt.Errorf("gagal menghitung pesan/media grup yatim: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var msgs, media int
		if err := rows.Scan(&id, &msgs, &media); err != nil {
			return err
		}
		if idx, ok := byID[id]; ok {
			items[idx].MessageCount = msgs
			items[idx].MediaCount = media
		}
	}
	return rows.Err()
}

func (s *SQLGroupStore) fillSimpleCountTx(ctx context.Context, tx *sql.Tx, q string, args []any, assign func(id string, n int)) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("gagal menghitung sangkutan grup yatim: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		assign(id, n)
	}
	return rows.Err()
}

func (s *SQLGroupStore) loadSuggestedHeirsTx(ctx context.Context, tx *sql.Tx, groupIDs []string) (map[string]OrphanHeirCandidate, error) {
	inClause, args := s.buildInClause(groupIDs)
	q := `
SELECT cm.conversation_id, cm.user_id, COALESCE(u.username, ''), COALESCE(u.display_name, ''), cm.role, cm.joined_at
FROM conversation_members cm
LEFT JOIN users u ON u.id = cm.user_id
WHERE cm.conversation_id IN (` + inClause + `)
ORDER BY cm.conversation_id ASC,
         CASE cm.role WHEN 'admin' THEN 0 ELSE 1 END ASC,
         cm.joined_at ASC,
         cm.user_id ASC`

	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat kandidat pewaris grup yatim: %w", err)
	}
	defer func() { _ = rows.Close() }()

	heirs := make(map[string]OrphanHeirCandidate, len(groupIDs))
	for rows.Next() {
		var convID string
		var cand OrphanHeirCandidate
		if err := rows.Scan(&convID, &cand.UserID, &cand.Username, &cand.DisplayName, &cand.Role, &cand.JoinedAt); err != nil {
			return nil, fmt.Errorf("gagal memindai kandidat pewaris: %w", err)
		}
		if _, exists := heirs[convID]; !exists {
			heirs[convID] = cand
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan pembacaan kandidat pewaris: %w", err)
	}
	return heirs, nil
}
