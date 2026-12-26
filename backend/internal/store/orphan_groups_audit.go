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
// secara 100% baca-saja dalam 1 query CTE terindeks (meminimalkan round-trip VPS <-> Postgres,
// 0 full-table scan pada tabel messages/star, dan 0 N+1 query).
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

	// Satu query CTE statis (tanpa interpolasi input pengguna):
	// 1) orphan_groups menyaring hanya grup induk (grp_) tanpa creator (LIMIT 501).
	// 2) Subquery skalar berkorelasi hanya dievaluasi untuk baris orphan_groups memakai indeks masing-masing
	//    (idx_conv_members_conv, idx_conv_members_role, idx_messages_room_time, idx_conv_parent, PK paid_groups).
	query := fmt.Sprintf(`
WITH orphan_groups AS (
	SELECT
		c.id,
		COALESCE(c.tenant_id, 'default') AS tenant_id,
		COALESCE(c.title, '') AS title,
		COALESCE(c.is_public, FALSE) AS is_public,
		COALESCE(c.status, 'active') AS status,
		COALESCE(c.created_by, '') AS created_by,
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
	LIMIT %d
)
SELECT
	og.id,
	og.tenant_id,
	og.title,
	og.is_public,
	og.status,
	og.created_by,
	og.created_at,
	og.updated_at,
	(SELECT COUNT(*) FROM conversation_members cm WHERE cm.conversation_id = og.id) AS member_count,
	(SELECT COUNT(*) FROM conversation_members cm WHERE cm.conversation_id = og.id AND cm.role = 'admin') AS admin_count,
	(SELECT COUNT(*) FROM messages m WHERE m.room_id = og.id) AS message_count,
	(SELECT COUNT(*) FROM messages m WHERE m.room_id = og.id AND COALESCE(m.media_url, '') <> '' AND COALESCE(m.media_status, 'active') <> 'expired') AS media_count,
	(SELECT COUNT(*) FROM conversations sg WHERE sg.parent_id = og.id) AS subgroup_count,
	(SELECT COUNT(*) FROM group_invite_links il WHERE il.conversation_id = og.id AND il.revoked_at IS NULL) AS active_invite_links,
	EXISTS(SELECT 1 FROM paid_groups pg WHERE pg.group_id = og.id AND pg.enabled = TRUE) AS paid_group_enabled,
	(SELECT COUNT(*) FROM star_escrows se WHERE se.group_id = og.id AND se.status = 'held') AS held_escrow_count,
	(SELECT COUNT(*) FROM creator_earnings ce WHERE ce.group_id = og.id)
		+ (SELECT COUNT(*) FROM paid_group_access pga WHERE pga.group_id = og.id) AS star_txn_refs,
	(SELECT COUNT(*) FROM live_sessions ls WHERE ls.group_id = og.id AND ls.status IN ('live', 'paused') AND ls.ended_at IS NULL) AS active_live_sessions
FROM orphan_groups og
ORDER BY og.created_at DESC`, orphanGroupsAuditLimit+1)

	rows, err := tx.QueryContext(auditCtx, query)
	if err != nil {
		return nil, fmt.Errorf("gagal menjalankan audit grup yatim: %w", err)
	}

	var memberGroupIDs []string
	totalSeen := 0

	for rows.Next() {
		totalSeen++
		if totalSeen > orphanGroupsAuditLimit {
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
			&item.MemberCount,
			&item.AdminCount,
			&item.MessageCount,
			&item.MediaCount,
			&item.SubGroupCount,
			&item.ActiveInviteLinks,
			&item.PaidGroupEnabled,
			&item.HeldEscrowCount,
			&item.StarTxnRefs,
			&item.ActiveLiveSessions,
		); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("gagal memindai baris audit grup yatim: %w", err)
		}
		if item.MemberCount == 0 {
			report.EmptyGroups = append(report.EmptyGroups, item)
		} else {
			report.MemberGroups = append(report.MemberGroups, item)
			memberGroupIDs = append(memberGroupIDs, item.ID)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan pembacaan audit grup yatim: %w", err)
	}

	// Hanya dijalankan bila ada Kategori 2 (grup beranggota tanpa creator).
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
