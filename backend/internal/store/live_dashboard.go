package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// LiveDashboardFilter menyaring daftar sesi & laporan pada Dashboard Manajemen Streaming.
type LiveDashboardFilter struct {
	Status     string
	GroupID    string
	HostUserID string
	Limit      int
}

// LivePausedSlotQuota menampilkan status kuota slot sesi terjeda milik Creator.
type LivePausedSlotQuota struct {
	UsedPausedSlots     int  `json:"used_paused_slots"`
	FreeSlotLimit       int  `json:"free_slot_limit"`
	ExtraSlots          int  `json:"extra_slots"`
	TotalSlotLimit      int  `json:"total_slot_limit"`
	RemainingSlots      int  `json:"remaining_slots"`
	ExtraSlotPriceStars int  `json:"extra_slot_price_stars"`
	PurchaseEnabled     bool `json:"purchase_enabled"`
}

// LiveDashboardSummary merangkum metrik agregat seluruh sesi pada scope dashboard.
type LiveDashboardSummary struct {
	ActiveCount                int `json:"active_count"`
	PausedCount                int `json:"paused_count"`
	EndedCount                 int `json:"ended_count"`
	TotalSessions              int `json:"total_sessions"`
	TotalActiveDurationSeconds int `json:"total_active_duration_seconds"`
	TotalTicketsSold           int `json:"total_tickets_sold"`
	TotalTicketStars           int `json:"total_ticket_stars"`
	TotalGiftStars             int `json:"total_gift_stars"`
	TotalStars                 int `json:"total_stars"`
}

// LiveDashboardSession memperkaya LiveSession dengan judul grup & identitas Host untuk UI dashboard/admin.
type LiveDashboardSession struct {
	LiveSession
	GroupTitle      string `json:"group_title"`
	HostUsername    string `json:"host_username"`
	HostDisplayName string `json:"host_display_name"`
}

// LiveHostBreakdownItem adalah agregasi performa & pendapatan Star terpisah per Host/Admin (DEC-LIVE-03).
type LiveHostBreakdownItem struct {
	HostUserID           string `json:"host_user_id"`
	HostUsername         string `json:"host_username"`
	HostDisplayName      string `json:"host_display_name"`
	SessionCount         int    `json:"session_count"`
	LiveCount            int    `json:"live_count"`
	PausedCount          int    `json:"paused_count"`
	EndedCount           int    `json:"ended_count"`
	TotalDurationSeconds int    `json:"total_duration_seconds"`
	PeakViewers          int    `json:"peak_viewers"`
	TotalTicketsSold     int    `json:"total_tickets_sold"`
	TotalTicketStars     int    `json:"total_ticket_stars"`
	TotalGiftStars       int    `json:"total_gift_stars"`
	TotalStars           int    `json:"total_stars"`
}

// LiveDashboardData adalah payload utuh untuk GET /api/lives/dashboard.
type LiveDashboardData struct {
	SlotQuota     LivePausedSlotQuota     `json:"slot_quota"`
	Summary       LiveDashboardSummary    `json:"summary"`
	Sessions      []LiveDashboardSession  `json:"sessions"`
	HostBreakdown []LiveHostBreakdownItem `json:"host_breakdown"`
}

// LiveAdminSessionsData adalah payload pemantauan global untuk GET /api/admin/live/sessions.
type LiveAdminSessionsData struct {
	Summary  LiveDashboardSummary   `json:"summary"`
	Sessions []LiveDashboardSession `json:"sessions"`
}

// GetGiftByID memuat satu katalog Gift berdasarkan ID atau code.
func (s *LiveStore) GetGiftByID(ctx context.Context, id string) (*LiveGift, error) {
	var g LiveGift
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at
		FROM live_gifts WHERE tenant_id = ? AND id = ?`), LiveTenantDefault, id).Scan(
		&g.ID, &g.Code, &g.Name, &g.IconKey, &g.AssetURL, &g.AnimationTier, &g.PriceStars, &g.SortOrder, &g.IsActive, &g.RulesJSON, &g.CreatedAt, &g.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveGiftNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// SoftDisableGift menonaktifkan item Gift tanpa menghapus riwayat live_session_gifts lama.
func (s *LiveStore) SoftDisableGift(ctx context.Context, giftID string) (*LiveGift, error) {
	g, err := s.GetGiftByID(ctx, giftID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if _, err := s.db.ExecContext(ctx, s.q(`
		UPDATE live_gifts SET is_active = FALSE, updated_at = ?
		WHERE tenant_id = ? AND id = ?`), now, LiveTenantDefault, g.ID); err != nil {
		return nil, err
	}
	g.IsActive = false
	g.UpdatedAt = now
	return g, nil
}

// GetCreatorDashboard mengembalikan daftar sesi, kuota slot paused, ringkasan, serta breakdown terpisah per Host/Admin.
func (s *LiveStore) GetCreatorDashboard(ctx context.Context, actorID string, filter LiveDashboardFilter) (*LiveDashboardData, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	usedPaused, err := s.CountPausedByCreator(ctx, actorID)
	if err != nil {
		return nil, err
	}
	extraSlots, err := s.GetCreatorExtraPausedSlots(ctx, actorID)
	if err != nil {
		return nil, err
	}
	totalLimit := cfg.FreePausedSlotLimit + extraSlots
	remaining := totalLimit - usedPaused
	if remaining < 0 {
		remaining = 0
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	// 1. Daftar sesi terfilter (join conversations & users untuk 0 N+1 query).
	whereParts := []string{"ls.tenant_id = ?", "(ls.creator_id = ? OR ls.host_user_id = ?)"}
	args := []any{LiveTenantDefault, actorID, actorID}
	if st := strings.TrimSpace(filter.Status); st != "" {
		whereParts = append(whereParts, "ls.status = ?")
		args = append(args, st)
	}
	if gid := strings.TrimSpace(filter.GroupID); gid != "" {
		whereParts = append(whereParts, "ls.group_id = ?")
		args = append(args, gid)
	}
	if hid := strings.TrimSpace(filter.HostUserID); hid != "" {
		whereParts = append(whereParts, "ls.host_user_id = ?")
		args = append(args, hid)
	}

	whereSQL := strings.Join(whereParts, " AND ")
	listArgs := append(append([]any{}, args...), limit)
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT
			ls.id, ls.tenant_id, ls.group_id, ls.creator_id, ls.host_user_id, ls.title, ls.status,
			ls.is_paid, ls.ticket_price_stars, ls.max_stage_guests, ls.max_duration_seconds, ls.max_viewers,
			ls.media_provider, ls.media_room_name, ls.started_at, ls.resumed_at, ls.paused_at, ls.ended_at, ls.end_reason,
			ls.active_duration_seconds, ls.peak_viewers, ls.current_viewers,
			ls.total_tickets_sold, ls.total_ticket_stars, ls.total_gift_stars, ls.metadata_json,
			COALESCE(c.title, ''), COALESCE(u.username, ''), COALESCE(u.display_name, '')
		FROM live_sessions ls
		LEFT JOIN conversations c ON c.id = ls.group_id
		LEFT JOIN users u ON u.id = ls.host_user_id
		WHERE `+whereSQL+`
		ORDER BY CASE WHEN ls.status = 'live' THEN 0 WHEN ls.status = 'paused' THEN 1 ELSE 2 END, ls.started_at DESC
		LIMIT ?`), listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]LiveDashboardSession, 0)
	now := s.now()
	for rows.Next() {
		item, err := scanDashboardSession(rows, now)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 2. Agregasi ringkasan + breakdown per Host/Admin pada seluruh sesi sesuai scope filter (tanpa limit).
	bdRows, err := s.db.QueryContext(ctx, s.q(`
		SELECT
			ls.host_user_id,
			COALESCE(u.username, ''),
			COALESCE(u.display_name, ''),
			COUNT(*),
			SUM(CASE WHEN ls.status = 'live' THEN 1 ELSE 0 END),
			SUM(CASE WHEN ls.status = 'paused' THEN 1 ELSE 0 END),
			SUM(CASE WHEN ls.status = 'ended' THEN 1 ELSE 0 END),
			COALESCE(SUM(ls.active_duration_seconds), 0),
			COALESCE(MAX(ls.peak_viewers), 0),
			COALESCE(SUM(ls.total_tickets_sold), 0),
			COALESCE(SUM(ls.total_ticket_stars), 0),
			COALESCE(SUM(ls.total_gift_stars), 0)
		FROM live_sessions ls
		LEFT JOIN users u ON u.id = ls.host_user_id
		WHERE `+whereSQL+`
		GROUP BY ls.host_user_id, u.username, u.display_name
		ORDER BY (COALESCE(SUM(ls.total_ticket_stars), 0) + COALESCE(SUM(ls.total_gift_stars), 0)) DESC, COUNT(*) DESC`), args...)
	if err != nil {
		return nil, err
	}
	defer bdRows.Close()

	breakdown := make([]LiveHostBreakdownItem, 0)
	var summary LiveDashboardSummary
	for bdRows.Next() {
		var b LiveHostBreakdownItem
		if err := bdRows.Scan(
			&b.HostUserID, &b.HostUsername, &b.HostDisplayName,
			&b.SessionCount, &b.LiveCount, &b.PausedCount, &b.EndedCount,
			&b.TotalDurationSeconds, &b.PeakViewers,
			&b.TotalTicketsSold, &b.TotalTicketStars, &b.TotalGiftStars,
		); err != nil {
			return nil, err
		}
		b.TotalStars = b.TotalTicketStars + b.TotalGiftStars
		breakdown = append(breakdown, b)

		summary.ActiveCount += b.LiveCount
		summary.PausedCount += b.PausedCount
		summary.EndedCount += b.EndedCount
		summary.TotalSessions += b.SessionCount
		summary.TotalActiveDurationSeconds += b.TotalDurationSeconds
		summary.TotalTicketsSold += b.TotalTicketsSold
		summary.TotalTicketStars += b.TotalTicketStars
		summary.TotalGiftStars += b.TotalGiftStars
		summary.TotalStars += b.TotalStars
	}
	if err := bdRows.Err(); err != nil {
		return nil, err
	}

	return &LiveDashboardData{
		SlotQuota: LivePausedSlotQuota{
			UsedPausedSlots:     usedPaused,
			FreeSlotLimit:       cfg.FreePausedSlotLimit,
			ExtraSlots:          extraSlots,
			TotalSlotLimit:      totalLimit,
			RemainingSlots:      remaining,
			ExtraSlotPriceStars: cfg.ExtraPausedSlotPriceStars,
			PurchaseEnabled:     cfg.LiveEnabled && cfg.PausedSlotPurchaseEnabled,
		},
		Summary:       summary,
		Sessions:      sessions,
		HostBreakdown: breakdown,
	}, nil
}

// ListAdminSessions mengembalikan seluruh sesi Live global & statistik untuk Web Admin /admin/live.
func (s *LiveStore) ListAdminSessions(ctx context.Context, status string, limit int) (*LiveAdminSessionsData, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	whereParts := []string{"ls.tenant_id = ?"}
	args := []any{LiveTenantDefault}
	if st := strings.TrimSpace(status); st != "" {
		whereParts = append(whereParts, "ls.status = ?")
		args = append(args, st)
	}
	whereSQL := strings.Join(whereParts, " AND ")

	var summary LiveDashboardSummary
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT
			COALESCE(SUM(CASE WHEN ls.status = 'live' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ls.status = 'paused' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ls.status = 'ended' THEN 1 ELSE 0 END), 0),
			COUNT(*),
			COALESCE(SUM(ls.active_duration_seconds), 0),
			COALESCE(SUM(ls.total_tickets_sold), 0),
			COALESCE(SUM(ls.total_ticket_stars), 0),
			COALESCE(SUM(ls.total_gift_stars), 0)
		FROM live_sessions ls
		WHERE ls.tenant_id = ?`), LiveTenantDefault).Scan(
		&summary.ActiveCount, &summary.PausedCount, &summary.EndedCount, &summary.TotalSessions,
		&summary.TotalActiveDurationSeconds, &summary.TotalTicketsSold, &summary.TotalTicketStars, &summary.TotalGiftStars,
	)
	if err != nil {
		return nil, err
	}
	summary.TotalStars = summary.TotalTicketStars + summary.TotalGiftStars

	listArgs := append(append([]any{}, args...), limit)
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT
			ls.id, ls.tenant_id, ls.group_id, ls.creator_id, ls.host_user_id, ls.title, ls.status,
			ls.is_paid, ls.ticket_price_stars, ls.max_stage_guests, ls.max_duration_seconds, ls.max_viewers,
			ls.media_provider, ls.media_room_name, ls.started_at, ls.resumed_at, ls.paused_at, ls.ended_at, ls.end_reason,
			ls.active_duration_seconds, ls.peak_viewers, ls.current_viewers,
			ls.total_tickets_sold, ls.total_ticket_stars, ls.total_gift_stars, ls.metadata_json,
			COALESCE(c.title, ''), COALESCE(u.username, ''), COALESCE(u.display_name, '')
		FROM live_sessions ls
		LEFT JOIN conversations c ON c.id = ls.group_id
		LEFT JOIN users u ON u.id = ls.host_user_id
		WHERE `+whereSQL+`
		ORDER BY CASE WHEN ls.status = 'live' THEN 0 WHEN ls.status = 'paused' THEN 1 ELSE 2 END, ls.started_at DESC
		LIMIT ?`), listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]LiveDashboardSession, 0)
	now := s.now()
	for rows.Next() {
		item, err := scanDashboardSession(rows, now)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &LiveAdminSessionsData{Summary: summary, Sessions: sessions}, nil
}

func scanDashboardSession(rows *sql.Rows, now time.Time) (LiveDashboardSession, error) {
	var item LiveDashboardSession
	var resumedAt, pausedAt, endedAt sql.NullTime
	err := rows.Scan(
		&item.ID, &item.TenantID, &item.GroupID, &item.CreatorID, &item.HostUserID, &item.Title, &item.Status,
		&item.IsPaid, &item.TicketPriceStars, &item.MaxStageGuests, &item.MaxDurationSeconds, &item.MaxViewers,
		&item.MediaProvider, &item.MediaRoomName, &item.StartedAt, &resumedAt, &pausedAt, &endedAt, &item.EndReason,
		&item.ActiveDurationSeconds, &item.PeakViewers, &item.CurrentViewers,
		&item.TotalTicketsSold, &item.TotalTicketStars, &item.TotalGiftStars, &item.MetadataJSON,
		&item.GroupTitle, &item.HostUsername, &item.HostDisplayName,
	)
	if err != nil {
		return item, err
	}
	if resumedAt.Valid {
		t := resumedAt.Time
		item.ResumedAt = &t
	}
	if pausedAt.Valid {
		t := pausedAt.Time
		item.PausedAt = &t
	}
	if endedAt.Valid {
		t := endedAt.Time
		item.EndedAt = &t
	}
	// Tampilkan durasi aktif real-time bagi sesi yang sedang 'live'
	if item.Status == LiveStatusLive {
		item.ActiveDurationSeconds = item.EffectiveActiveSeconds(now)
	}
	return item, nil
}
