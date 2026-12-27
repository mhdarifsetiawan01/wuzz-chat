package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	LiveTenantDefault = "default"

	LiveStatusLive   = "live"
	LiveStatusPaused = "paused"
	LiveStatusEnded  = "ended"

	LiveEndHost          = "host_ended"
	LiveEndDurationLimit = "duration_limit"
	LiveEndPausedExpired = "paused_expired"
	LiveEndAdminForce    = "admin_force_ended"

	LiveGiftTierMini       = "mini"
	LiveGiftTierBanner     = "banner"
	LiveGiftTierFloating   = "floating"
	LiveGiftTierFullscreen = "fullscreen"

	LiveBanKick     = "kick"
	LiveBanMuteChat = "mute_chat"

	liveGiftSeedMarkerKey = "_migration_live_gifts_seed_v1"
)

var (
	ErrLiveDisabled         = errors.New("fitur live streaming belum diaktifkan")
	ErrLiveTenant           = errors.New("fitur live streaming hanya tersedia untuk tenant default")
	ErrLiveNotFound         = errors.New("sesi live streaming tidak ditemukan")
	ErrLiveAlreadyEnded     = errors.New("sesi live streaming sudah berakhir")
	ErrLiveNotPaused        = errors.New("sesi live streaming tidak sedang dijeda")
	ErrLiveNotActive        = errors.New("sesi live streaming sedang tidak aktif")
	ErrLiveGroupBusy        = errors.New("grup masih memiliki sesi live streaming aktif")
	ErrLiveGlobalLimit      = errors.New("kapasitas live streaming server sedang penuh")
	ErrLiveViewerLimit      = errors.New("kapasitas penonton sesi live ini sudah penuh")
	ErrLivePausedSlotLimit  = errors.New("kuota slot sesi live terjeda sudah penuh")
	ErrLiveSettingsInvalid  = errors.New("pengaturan live streaming tidak valid")
	ErrLiveGiftInvalid      = errors.New("data gift live tidak valid")
	ErrLiveGiftNotFound     = errors.New("gift live tidak ditemukan")
	ErrLiveSelfGift         = errors.New("pembuat grup atau host tidak dapat mengirim gift ke sesi live miliknya sendiri")
	ErrLiveForbidden        = errors.New("tidak memiliki izin untuk mengelola sesi live ini")
	ErrLiveTicketRequired   = errors.New("tiket diperlukan untuk menonton sesi live berbayar ini")
	ErrLiveBanned           = errors.New("anda telah dikeluarkan dari sesi live ini")
	ErrLiveChatMuted        = errors.New("chat anda sedang dibisukan pada sesi live ini")
	ErrLiveStageFull        = errors.New("slot tamu naik panggung sudah penuh")
	ErrLiveStageDisabled    = errors.New("fitur naik panggung sedang dinonaktifkan")
	ErrLiveRateLimited      = errors.New("terlalu banyak aksi live dalam waktu singkat, coba lagi sebentar")
)

// LiveSettings menyimpan seluruh sakelar & batas dinamis Exclusive Group Live Streaming
// pada tabel live_settings (key-value) agar setiap perubahan di Web Admin berlaku tanpa restart VPS.
type LiveSettings struct {
	LiveEnabled                bool           `json:"live_enabled"`
	PaidLiveEnabled            bool           `json:"paid_live_enabled"`
	LiveGiftsEnabled           bool           `json:"live_gifts_enabled"`
	StageGuestEnabled          bool           `json:"stage_guest_enabled"`
	PausedSlotPurchaseEnabled  bool           `json:"paused_slot_purchase_enabled"`
	MaxDurationMinutes         int            `json:"max_duration_minutes"`
	MaxViewersPerLive          int            `json:"max_viewers_per_live"`
	MaxVideoResolution         string         `json:"max_video_resolution"`
	MaxVideoBitrateKbps        int            `json:"max_video_bitrate_kbps"`
	MaxVideoFPS                int            `json:"max_video_fps"`
	MaxStageGuests             int            `json:"max_stage_guests"`
	FreePausedSlotLimit        int            `json:"free_paused_slot_limit"`
	ExtraPausedSlotPriceStars  int            `json:"extra_paused_slot_price_stars"`
	PausedRetentionHours       int            `json:"paused_retention_hours"`
	ReconnectGraceSeconds      int            `json:"reconnect_grace_seconds"`
	TicketPriceMin             int            `json:"ticket_price_min"`
	TicketPriceMax             int            `json:"ticket_price_max"`
	NonKYCTicketPriceMax       int            `json:"non_kyc_ticket_price_max"`
	MaxConcurrentLivesGlobal   int            `json:"max_concurrent_lives_global"`
	MaxConcurrentLivesPerGroup int            `json:"max_concurrent_lives_per_group"`
	ExtraConfig                map[string]any `json:"extra_config,omitempty"`
}

// DefaultLiveSettings mengembalikan bawaan aman V1 (fail-closed untuk seluruh sakelar monetisasi & fitur).
func DefaultLiveSettings() LiveSettings {
	return LiveSettings{
		LiveEnabled:                false,
		PaidLiveEnabled:            false,
		LiveGiftsEnabled:           false,
		StageGuestEnabled:          true,
		PausedSlotPurchaseEnabled:  false,
		MaxDurationMinutes:         30,
		MaxViewersPerLive:          20,
		MaxVideoResolution:         "480p",
		MaxVideoBitrateKbps:        800,
		MaxVideoFPS:                24,
		MaxStageGuests:             3,
		FreePausedSlotLimit:        3,
		ExtraPausedSlotPriceStars:  50,
		PausedRetentionHours:       168,
		ReconnectGraceSeconds:      30,
		TicketPriceMin:             10,
		TicketPriceMax:             1000,
		NonKYCTicketPriceMax:       100,
		MaxConcurrentLivesGlobal:   10,
		MaxConcurrentLivesPerGroup: 1,
		ExtraConfig:                map[string]any{},
	}
}

// LiveGift merepresentasikan satu item katalog Gift dinamis di tabel live_gifts.
type LiveGift struct {
	ID            string    `json:"id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	IconKey       string    `json:"icon_key"`
	AssetURL      string    `json:"asset_url,omitempty"`
	AnimationTier string    `json:"animation_tier"`
	PriceStars    int       `json:"price_stars"`
	SortOrder     int       `json:"sort_order"`
	IsActive      bool      `json:"is_active"`
	RulesJSON     string    `json:"rules_json"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// DefaultLiveGifts adalah katalog 7 Gift awal (1-500 Star) yang di-seed sekali saat migrasi pertama.
func DefaultLiveGifts() []LiveGift {
	return []LiveGift{
		{ID: "gift_fire", Code: "fire", Name: "Semangat", IconKey: "fire", AnimationTier: LiveGiftTierMini, PriceStars: 1, SortOrder: 10, IsActive: true, RulesJSON: `{"combo_window_sec":4}`},
		{ID: "gift_coffee", Code: "coffee", Name: "Kopi", IconKey: "coffee", AnimationTier: LiveGiftTierBanner, PriceStars: 5, SortOrder: 20, IsActive: true, RulesJSON: `{"combo_window_sec":5}`},
		{ID: "gift_rose", Code: "rose", Name: "Mawar", IconKey: "rose", AnimationTier: LiveGiftTierBanner, PriceStars: 10, SortOrder: 30, IsActive: true, RulesJSON: `{"combo_window_sec":5}`},
		{ID: "gift_star", Code: "star", Name: "Bintang", IconKey: "star", AnimationTier: LiveGiftTierBanner, PriceStars: 25, SortOrder: 40, IsActive: true, RulesJSON: `{"combo_window_sec":6}`},
		{ID: "gift_rocket", Code: "rocket", Name: "Roket", IconKey: "rocket", AnimationTier: LiveGiftTierFloating, PriceStars: 50, SortOrder: 50, IsActive: true, RulesJSON: `{"combo_window_sec":6}`},
		{ID: "gift_crown", Code: "crown", Name: "Mahkota", IconKey: "crown", AnimationTier: LiveGiftTierFloating, PriceStars: 100, SortOrder: 60, IsActive: true, RulesJSON: `{"combo_window_sec":8}`},
		{ID: "gift_meteor", Code: "meteor", Name: "Meteor Wuzz", IconKey: "meteor", AnimationTier: LiveGiftTierFullscreen, PriceStars: 500, SortOrder: 70, IsActive: true, RulesJSON: `{"combo_window_sec":10}`},
	}
}

// LiveSession merepresentasikan 1 sesi Live Streaming dalam sebuah grup induk (grp_*).
type LiveSession struct {
	ID                    string     `json:"id"`
	TenantID              string     `json:"tenant_id"`
	GroupID               string     `json:"group_id"`
	CreatorID             string     `json:"creator_id"`
	HostUserID            string     `json:"host_user_id"`
	Title                 string     `json:"title"`
	Status                string     `json:"status"`
	IsPaid                bool       `json:"is_paid"`
	TicketPriceStars      int        `json:"ticket_price_stars"`
	MaxStageGuests        int        `json:"max_stage_guests"`
	MaxDurationSeconds    int        `json:"max_duration_seconds"`
	MaxViewers            int        `json:"max_viewers"`
	MediaProvider         string     `json:"media_provider"`
	MediaRoomName         string     `json:"media_room_name"`
	StartedAt             time.Time  `json:"started_at"`
	ResumedAt             *time.Time `json:"resumed_at,omitempty"`
	PausedAt              *time.Time `json:"paused_at,omitempty"`
	EndedAt               *time.Time `json:"ended_at,omitempty"`
	EndReason             string     `json:"end_reason,omitempty"`
	ActiveDurationSeconds int        `json:"active_duration_seconds"`
	PeakViewers           int        `json:"peak_viewers"`
	CurrentViewers        int        `json:"current_viewers"`
	TotalTicketsSold      int        `json:"total_tickets_sold"`
	TotalTicketStars      int        `json:"total_ticket_stars"`
	TotalGiftStars        int        `json:"total_gift_stars"`
	MetadataJSON          string     `json:"metadata_json,omitempty"`
}

// EffectiveActiveSeconds menghitung durasi aktif kumulatif termasuk segmen 'live' yang sedang berjalan.
func (s *LiveSession) EffectiveActiveSeconds(now time.Time) int {
	total := s.ActiveDurationSeconds
	if s.Status == LiveStatusLive {
		anchor := s.StartedAt
		if s.ResumedAt != nil && !s.ResumedAt.IsZero() {
			anchor = *s.ResumedAt
		}
		if d := int(now.Sub(anchor).Seconds()); d > 0 {
			total += d
		}
	}
	return total
}

// LiveStore mengelola tabel live_* secara kompatibel antara PostgreSQL dan SQLite.
type LiveStore struct {
	db         *sql.DB
	driverName string
	now        func() time.Time

	settingsMu       sync.RWMutex
	cachedSettings   *LiveSettings
	cachedSettingsAt time.Time
}

const liveSettingsCacheTTL = 15 * time.Second

func cloneLiveSettings(in LiveSettings) LiveSettings {
	out := in
	if in.ExtraConfig != nil {
		cp := make(map[string]any, len(in.ExtraConfig))
		for k, v := range in.ExtraConfig {
			cp[k] = v
		}
		out.ExtraConfig = cp
	}
	return out
}

func NewLiveStore(db *sql.DB, driverName string) *LiveStore {
	return &LiveStore{
		db:         db,
		driverName: driverName,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *LiveStore) SetClock(fn func() time.Time) {
	if fn != nil {
		s.settingsMu.Lock()
		s.now = fn
		s.cachedSettings = nil
		s.cachedSettingsAt = time.Time{}
		s.settingsMu.Unlock()
	}
}

func (s *LiveStore) starHelper() *StarStore {
	ss := NewStarStore(s.db, s.driverName, nil)
	ss.SetClock(s.now)
	return ss
}

func (s *LiveStore) q(query string) string { return rebindQuery(s.driverName, query) }

func (s *SQLMessageStore) seedDefaultLiveGiftsOnce() error {
	var existing string
	qCheck := rebindQuery(s.driverName, `SELECT setting_value FROM live_settings WHERE tenant_id = ? AND setting_key = ?`)
	if err := s.db.QueryRow(qCheck, LiveTenantDefault, liveGiftSeedMarkerKey).Scan(&existing); err == nil && existing != "" {
		return nil
	}
	now := time.Now().UTC()
	for _, g := range DefaultLiveGifts() {
		_, err := s.db.Exec(rebindQuery(s.driverName, `
			INSERT INTO live_gifts (id, tenant_id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO NOTHING`),
			g.ID, LiveTenantDefault, g.Code, g.Name, g.IconKey, g.AssetURL, g.AnimationTier, g.PriceStars, g.SortOrder, g.IsActive, g.RulesJSON, now, now)
		if err != nil {
			return err
		}
	}
	_, err := s.db.Exec(rebindQuery(s.driverName, `
		INSERT INTO live_settings (tenant_id, setting_key, setting_value, updated_by, updated_at)
		VALUES (?, ?, '1', 'system', ?)
		ON CONFLICT (tenant_id, setting_key) DO NOTHING`),
		LiveTenantDefault, liveGiftSeedMarkerKey, now)
	return err
}

func ValidateLiveSettings(cfg LiveSettings) error {
	if cfg.MaxDurationMinutes < 1 || cfg.MaxDurationMinutes > 1440 {
		return fmt.Errorf("%w: max_duration_minutes harus 1..1440", ErrLiveSettingsInvalid)
	}
	if cfg.MaxViewersPerLive < 1 || cfg.MaxViewersPerLive > 100000 {
		return fmt.Errorf("%w: max_viewers_per_live harus 1..100000", ErrLiveSettingsInvalid)
	}
	switch cfg.MaxVideoResolution {
	case "360p", "480p", "540p", "720p", "1080p":
	default:
		return fmt.Errorf("%w: resolusi %q tidak didukung", ErrLiveSettingsInvalid, cfg.MaxVideoResolution)
	}
	if cfg.MaxVideoBitrateKbps < 150 || cfg.MaxVideoBitrateKbps > 8000 {
		return fmt.Errorf("%w: max_video_bitrate_kbps harus 150..8000", ErrLiveSettingsInvalid)
	}
	if cfg.MaxVideoFPS < 10 || cfg.MaxVideoFPS > 60 {
		return fmt.Errorf("%w: max_video_fps harus 10..60", ErrLiveSettingsInvalid)
	}
	if cfg.MaxStageGuests < 0 || cfg.MaxStageGuests > 12 {
		return fmt.Errorf("%w: max_stage_guests harus 0..12", ErrLiveSettingsInvalid)
	}
	if cfg.FreePausedSlotLimit < 0 || cfg.FreePausedSlotLimit > 100 {
		return fmt.Errorf("%w: free_paused_slot_limit harus 0..100", ErrLiveSettingsInvalid)
	}
	if cfg.ExtraPausedSlotPriceStars < 1 || cfg.ExtraPausedSlotPriceStars > 10000 {
		return fmt.Errorf("%w: extra_paused_slot_price_stars harus 1..10000", ErrLiveSettingsInvalid)
	}
	if cfg.PausedRetentionHours < 1 || cfg.PausedRetentionHours > 24*365 {
		return fmt.Errorf("%w: paused_retention_hours harus 1..8760", ErrLiveSettingsInvalid)
	}
	if cfg.ReconnectGraceSeconds < 5 || cfg.ReconnectGraceSeconds > 600 {
		return fmt.Errorf("%w: reconnect_grace_seconds harus 5..600", ErrLiveSettingsInvalid)
	}
	if cfg.TicketPriceMin < 1 || cfg.TicketPriceMax < cfg.TicketPriceMin || cfg.TicketPriceMax > 100000 {
		return fmt.Errorf("%w: rentang ticket_price tidak valid", ErrLiveSettingsInvalid)
	}
	if cfg.NonKYCTicketPriceMax < cfg.TicketPriceMin || cfg.NonKYCTicketPriceMax > cfg.TicketPriceMax {
		return fmt.Errorf("%w: non_kyc_ticket_price_max harus dalam rentang harga tiket", ErrLiveSettingsInvalid)
	}
	if cfg.MaxConcurrentLivesGlobal < 1 || cfg.MaxConcurrentLivesGlobal > 10000 {
		return fmt.Errorf("%w: max_concurrent_lives_global harus 1..10000", ErrLiveSettingsInvalid)
	}
	if cfg.MaxConcurrentLivesPerGroup < 1 || cfg.MaxConcurrentLivesPerGroup > 10 {
		return fmt.Errorf("%w: max_concurrent_lives_per_group harus 1..10", ErrLiveSettingsInvalid)
	}
	return nil
}

// GetSettings memuat konfigurasi dinamis Live Streaming dengan cache in-memory singkat (TTL 15 dtk)
// yang otomatis di-invalidasi saat UpdateSettings, untuk menghemat round-trip DB pada server berlatensi tinggi.
func (s *LiveStore) GetSettings(ctx context.Context) (LiveSettings, error) {
	now := s.now()
	s.settingsMu.RLock()
	if s.cachedSettings != nil && now.Sub(s.cachedSettingsAt) >= 0 && now.Sub(s.cachedSettingsAt) < liveSettingsCacheTTL {
		hit := cloneLiveSettings(*s.cachedSettings)
		s.settingsMu.RUnlock()
		return hit, nil
	}
	s.settingsMu.RUnlock()

	cfg := DefaultLiveSettings()
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT setting_key, setting_value FROM live_settings WHERE tenant_id = ?`), LiveTenantDefault)
	if err != nil {
		return cfg, err
	}
	defer rows.Close()

	parseBool := func(v string, fallback bool) bool {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
		return fallback
	}
	parseInt := func(v string, fallback int) int {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
		return fallback
	}

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return cfg, err
		}
		switch k {
		case "live_enabled":
			cfg.LiveEnabled = parseBool(v, cfg.LiveEnabled)
		case "paid_live_enabled":
			cfg.PaidLiveEnabled = parseBool(v, cfg.PaidLiveEnabled)
		case "live_gifts_enabled":
			cfg.LiveGiftsEnabled = parseBool(v, cfg.LiveGiftsEnabled)
		case "stage_guest_enabled":
			cfg.StageGuestEnabled = parseBool(v, cfg.StageGuestEnabled)
		case "paused_slot_purchase_enabled":
			cfg.PausedSlotPurchaseEnabled = parseBool(v, cfg.PausedSlotPurchaseEnabled)
		case "max_duration_minutes":
			cfg.MaxDurationMinutes = parseInt(v, cfg.MaxDurationMinutes)
		case "max_viewers_per_live":
			cfg.MaxViewersPerLive = parseInt(v, cfg.MaxViewersPerLive)
		case "max_video_resolution":
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				cfg.MaxVideoResolution = trimmed
			}
		case "max_video_bitrate_kbps":
			cfg.MaxVideoBitrateKbps = parseInt(v, cfg.MaxVideoBitrateKbps)
		case "max_video_fps":
			cfg.MaxVideoFPS = parseInt(v, cfg.MaxVideoFPS)
		case "max_stage_guests":
			cfg.MaxStageGuests = parseInt(v, cfg.MaxStageGuests)
		case "free_paused_slot_limit":
			cfg.FreePausedSlotLimit = parseInt(v, cfg.FreePausedSlotLimit)
		case "extra_paused_slot_price_stars":
			cfg.ExtraPausedSlotPriceStars = parseInt(v, cfg.ExtraPausedSlotPriceStars)
		case "paused_retention_hours":
			cfg.PausedRetentionHours = parseInt(v, cfg.PausedRetentionHours)
		case "reconnect_grace_seconds":
			cfg.ReconnectGraceSeconds = parseInt(v, cfg.ReconnectGraceSeconds)
		case "ticket_price_min":
			cfg.TicketPriceMin = parseInt(v, cfg.TicketPriceMin)
		case "ticket_price_max":
			cfg.TicketPriceMax = parseInt(v, cfg.TicketPriceMax)
		case "non_kyc_ticket_price_max":
			cfg.NonKYCTicketPriceMax = parseInt(v, cfg.NonKYCTicketPriceMax)
		case "max_concurrent_lives_global":
			cfg.MaxConcurrentLivesGlobal = parseInt(v, cfg.MaxConcurrentLivesGlobal)
		case "max_concurrent_lives_per_group":
			cfg.MaxConcurrentLivesPerGroup = parseInt(v, cfg.MaxConcurrentLivesPerGroup)
		case "extra_config_json":
			var m map[string]any
			if err := json.Unmarshal([]byte(v), &m); err == nil && m != nil {
				cfg.ExtraConfig = m
			}
		}
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}
	s.settingsMu.Lock()
	cached := cloneLiveSettings(cfg)
	s.cachedSettings = &cached
	s.cachedSettingsAt = s.now()
	s.settingsMu.Unlock()
	return cfg, nil
}

// UpdateSettings memvalidasi dan menyimpan seluruh pengaturan dinamis secara atomik dalam 1 transaksi.
func (s *LiveStore) UpdateSettings(ctx context.Context, actorID string, next LiveSettings) (LiveSettings, error) {
	if err := ValidateLiveSettings(next); err != nil {
		return LiveSettings{}, err
	}
	extraRaw := "{}"
	if next.ExtraConfig != nil {
		b, err := json.Marshal(next.ExtraConfig)
		if err != nil {
			return LiveSettings{}, fmt.Errorf("%w: extra_config tidak valid", ErrLiveSettingsInvalid)
		}
		extraRaw = string(b)
	} else {
		next.ExtraConfig = map[string]any{}
	}

	pairs := map[string]string{
		"live_enabled":                   strconv.FormatBool(next.LiveEnabled),
		"paid_live_enabled":              strconv.FormatBool(next.PaidLiveEnabled),
		"live_gifts_enabled":             strconv.FormatBool(next.LiveGiftsEnabled),
		"stage_guest_enabled":            strconv.FormatBool(next.StageGuestEnabled),
		"paused_slot_purchase_enabled":   strconv.FormatBool(next.PausedSlotPurchaseEnabled),
		"max_duration_minutes":           strconv.Itoa(next.MaxDurationMinutes),
		"max_viewers_per_live":           strconv.Itoa(next.MaxViewersPerLive),
		"max_video_resolution":           next.MaxVideoResolution,
		"max_video_bitrate_kbps":         strconv.Itoa(next.MaxVideoBitrateKbps),
		"max_video_fps":                  strconv.Itoa(next.MaxVideoFPS),
		"max_stage_guests":               strconv.Itoa(next.MaxStageGuests),
		"free_paused_slot_limit":         strconv.Itoa(next.FreePausedSlotLimit),
		"extra_paused_slot_price_stars":  strconv.Itoa(next.ExtraPausedSlotPriceStars),
		"paused_retention_hours":         strconv.Itoa(next.PausedRetentionHours),
		"reconnect_grace_seconds":        strconv.Itoa(next.ReconnectGraceSeconds),
		"ticket_price_min":               strconv.Itoa(next.TicketPriceMin),
		"ticket_price_max":               strconv.Itoa(next.TicketPriceMax),
		"non_kyc_ticket_price_max":       strconv.Itoa(next.NonKYCTicketPriceMax),
		"max_concurrent_lives_global":    strconv.Itoa(next.MaxConcurrentLivesGlobal),
		"max_concurrent_lives_per_group": strconv.Itoa(next.MaxConcurrentLivesPerGroup),
		"extra_config_json":              extraRaw,
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LiveSettings{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now()
	stmt := s.q(`
		INSERT INTO live_settings (tenant_id, setting_key, setting_value, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, setting_key) DO UPDATE SET
			setting_value = excluded.setting_value,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at`)
	for k, v := range pairs {
		if _, err := tx.ExecContext(ctx, stmt, LiveTenantDefault, k, v, actorID, now); err != nil {
			return LiveSettings{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return LiveSettings{}, err
	}
	s.settingsMu.Lock()
	cached := cloneLiveSettings(next)
	s.cachedSettings = &cached
	s.cachedSettingsAt = s.now()
	s.settingsMu.Unlock()
	return next, nil
}

// ListGifts mengembalikan katalog Gift berurutan berdasarkan sort_order, price_stars.
func (s *LiveStore) ListGifts(ctx context.Context, activeOnly bool) ([]LiveGift, error) {
	query := `SELECT id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at
		FROM live_gifts WHERE tenant_id = ?`
	if activeOnly {
		query += ` AND is_active = TRUE`
	}
	query += ` ORDER BY sort_order ASC, price_stars ASC, code ASC`
	rows, err := s.db.QueryContext(ctx, s.q(query), LiveTenantDefault)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]LiveGift, 0, 8)
	for rows.Next() {
		var g LiveGift
		if err := rows.Scan(&g.ID, &g.Code, &g.Name, &g.IconKey, &g.AssetURL, &g.AnimationTier, &g.PriceStars, &g.SortOrder, &g.IsActive, &g.RulesJSON, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetGiftByCode mengambil satu Gift berdasarkan kode uniknya.
func (s *LiveStore) GetGiftByCode(ctx context.Context, code string) (*LiveGift, error) {
	var g LiveGift
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at
		FROM live_gifts WHERE tenant_id = ? AND code = ?`), LiveTenantDefault, strings.TrimSpace(code)).
		Scan(&g.ID, &g.Code, &g.Name, &g.IconKey, &g.AssetURL, &g.AnimationTier, &g.PriceStars, &g.SortOrder, &g.IsActive, &g.RulesJSON, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveGiftNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// UpsertGift menambah atau memperbarui item Gift dinamis di katalog.
func (s *LiveStore) UpsertGift(ctx context.Context, g LiveGift) (*LiveGift, error) {
	g.Code = strings.ToLower(strings.TrimSpace(g.Code))
	g.Name = strings.TrimSpace(g.Name)
	g.IconKey = strings.TrimSpace(g.IconKey)
	g.AssetURL = strings.TrimSpace(g.AssetURL)
	if g.Code == "" || len(g.Code) > 32 || g.Name == "" || len(g.Name) > 64 || g.IconKey == "" || g.PriceStars <= 0 || g.PriceStars > 100_000 {
		return nil, ErrLiveGiftInvalid
	}
	if g.AssetURL != "" {
		if len(g.AssetURL) > 512 || !strings.HasPrefix(strings.ToLower(g.AssetURL), "https://") {
			return nil, fmt.Errorf("%w: asset_url harus kosong atau URL https:// yang valid", ErrLiveGiftInvalid)
		}
	}
	switch g.AnimationTier {
	case LiveGiftTierMini, LiveGiftTierBanner, LiveGiftTierFloating, LiveGiftTierFullscreen:
	default:
		return nil, fmt.Errorf("%w: animation_tier tidak dikenal", ErrLiveGiftInvalid)
	}
	if strings.TrimSpace(g.RulesJSON) == "" {
		g.RulesJSON = "{}"
	} else {
		var tmp map[string]any
		if err := json.Unmarshal([]byte(g.RulesJSON), &tmp); err != nil {
			return nil, fmt.Errorf("%w: rules_json harus objek JSON valid", ErrLiveGiftInvalid)
		}
	}
	if g.ID == "" {
		g.ID = "gift_" + uuid.NewString()[:12]
	}
	now := s.now()
	if g.CreatedAt.IsZero() {
		g.CreatedAt = now
	}
	g.UpdatedAt = now

	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO live_gifts (id, tenant_id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			code = excluded.code,
			name = excluded.name,
			icon_key = excluded.icon_key,
			asset_url = excluded.asset_url,
			animation_tier = excluded.animation_tier,
			price_stars = excluded.price_stars,
			sort_order = excluded.sort_order,
			is_active = excluded.is_active,
			rules_json = excluded.rules_json,
			updated_at = excluded.updated_at`),
		g.ID, LiveTenantDefault, g.Code, g.Name, g.IconKey, g.AssetURL, g.AnimationTier, g.PriceStars, g.SortOrder, g.IsActive, g.RulesJSON, g.CreatedAt, g.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: kode gift '%s' sudah digunakan", ErrLiveGiftInvalid, g.Code)
		}
		return nil, err
	}
	return &g, nil
}

// CreateSession menyimpan sesi Live Streaming baru berstatus 'live' (ended_at = NULL).
func (s *LiveStore) CreateSession(ctx context.Context, sess LiveSession) (*LiveSession, error) {
	if sess.GroupID != "" {
		var grpStatus string
		if err := s.db.QueryRowContext(ctx, s.q(`SELECT COALESCE(status, 'active') FROM conversations WHERE id = ?`), sess.GroupID).Scan(&grpStatus); err == nil && grpStatus == "pending_deletion" {
			return nil, ErrGroupPendingDeletion
		}
		var voiceCnt int
		if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM voice_rooms WHERE group_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL`), sess.GroupID).Scan(&voiceCnt); err == nil && voiceCnt > 0 {
			return nil, ErrLiveGroupBusy
		}
	}
	if sess.ID == "" {
		sess.ID = "live_" + uuid.NewString()
	}
	if sess.TenantID == "" {
		sess.TenantID = LiveTenantDefault
	}
	if sess.Status == "" {
		sess.Status = LiveStatusLive
	}
	if sess.StartedAt.IsZero() {
		sess.StartedAt = s.now()
	}
	if sess.ResumedAt == nil {
		t := sess.StartedAt
		sess.ResumedAt = &t
	}
	if strings.TrimSpace(sess.MetadataJSON) == "" {
		sess.MetadataJSON = "{}"
	}
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO live_sessions (
			id, tenant_id, group_id, creator_id, host_user_id, title, status,
			is_paid, ticket_price_stars, max_stage_guests, max_duration_seconds, max_viewers,
			media_provider, media_room_name, started_at, resumed_at, paused_at, ended_at, end_reason,
			active_duration_seconds, peak_viewers, current_viewers,
			total_tickets_sold, total_ticket_stars, total_gift_stars, metadata_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		sess.ID, sess.TenantID, sess.GroupID, sess.CreatorID, sess.HostUserID, sess.Title, sess.Status,
		sess.IsPaid, sess.TicketPriceStars, sess.MaxStageGuests, sess.MaxDurationSeconds, sess.MaxViewers,
		sess.MediaProvider, sess.MediaRoomName, sess.StartedAt, sess.ResumedAt, sess.PausedAt, sess.EndedAt, sess.EndReason,
		sess.ActiveDurationSeconds, sess.PeakViewers, sess.CurrentViewers,
		sess.TotalTicketsSold, sess.TotalTicketStars, sess.TotalGiftStars, sess.MetadataJSON,
	)
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

const liveSessionSelectCols = `
	id, tenant_id, group_id, creator_id, host_user_id, title, status,
	is_paid, ticket_price_stars, max_stage_guests, max_duration_seconds, max_viewers,
	media_provider, media_room_name, started_at, resumed_at, paused_at, ended_at, end_reason,
	active_duration_seconds, peak_viewers, current_viewers,
	total_tickets_sold, total_ticket_stars, total_gift_stars, metadata_json`

func scanLiveSession(row interface{ Scan(dest ...any) error }) (*LiveSession, error) {
	var sess LiveSession
	var resumedAt, pausedAt, endedAt sql.NullTime
	err := row.Scan(
		&sess.ID, &sess.TenantID, &sess.GroupID, &sess.CreatorID, &sess.HostUserID, &sess.Title, &sess.Status,
		&sess.IsPaid, &sess.TicketPriceStars, &sess.MaxStageGuests, &sess.MaxDurationSeconds, &sess.MaxViewers,
		&sess.MediaProvider, &sess.MediaRoomName, &sess.StartedAt, &resumedAt, &pausedAt, &endedAt, &sess.EndReason,
		&sess.ActiveDurationSeconds, &sess.PeakViewers, &sess.CurrentViewers,
		&sess.TotalTicketsSold, &sess.TotalTicketStars, &sess.TotalGiftStars, &sess.MetadataJSON,
	)
	if err != nil {
		return nil, err
	}
	if resumedAt.Valid {
		t := resumedAt.Time
		sess.ResumedAt = &t
	}
	if pausedAt.Valid {
		t := pausedAt.Time
		sess.PausedAt = &t
	}
	if endedAt.Valid {
		t := endedAt.Time
		sess.EndedAt = &t
	}
	return &sess, nil
}

func (s *LiveStore) GetSession(ctx context.Context, liveID string) (*LiveSession, error) {
	row := s.db.QueryRowContext(ctx, s.q(`SELECT `+liveSessionSelectCols+` FROM live_sessions WHERE id = ?`), liveID)
	sess, err := scanLiveSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	return sess, err
}

func (s *LiveStore) GetSessionByRoomName(ctx context.Context, roomName string) (*LiveSession, error) {
	row := s.db.QueryRowContext(ctx, s.q(`SELECT `+liveSessionSelectCols+` FROM live_sessions WHERE media_room_name = ? ORDER BY started_at DESC LIMIT 1`), roomName)
	sess, err := scanLiveSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	return sess, err
}

func (s *LiveStore) GetActiveOrPausedByGroup(ctx context.Context, groupID string) (*LiveSession, error) {
	row := s.db.QueryRowContext(ctx, s.q(`
		SELECT `+liveSessionSelectCols+`
		FROM live_sessions
		WHERE group_id = ? AND status IN ('live', 'paused') AND ended_at IS NULL
		ORDER BY CASE WHEN status = 'live' THEN 0 ELSE 1 END, started_at DESC
		LIMIT 1`), groupID)
	sess, err := scanLiveSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return sess, err
}

func (s *LiveStore) CountActiveByGroup(ctx context.Context, groupID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM live_sessions WHERE group_id = ? AND status = 'live' AND ended_at IS NULL`), groupID).Scan(&n)
	return n, err
}

func (s *LiveStore) CountActiveGlobal(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM live_sessions WHERE tenant_id = ? AND status = 'live' AND ended_at IS NULL`), LiveTenantDefault).Scan(&n)
	return n, err
}

func (s *LiveStore) CountPausedByCreator(ctx context.Context, creatorID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM live_sessions WHERE tenant_id = ? AND creator_id = ? AND status = 'paused' AND ended_at IS NULL`), LiveTenantDefault, creatorID).Scan(&n)
	return n, err
}

func (s *LiveStore) GetCreatorExtraPausedSlots(ctx context.Context, creatorID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT extra_paused_slots FROM live_creator_slots WHERE tenant_id = ? AND creator_id = ?`), LiveTenantDefault, creatorID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// PauseSession mengubah sesi 'live' menjadi 'paused' (ended_at tetap NULL) dan mengakumulasi durasi aktif.
func (s *LiveStore) PauseSession(ctx context.Context, liveID string, now time.Time) (*LiveSession, error) {
	sess, err := s.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if sess.Status == LiveStatusEnded || sess.EndedAt != nil {
		return nil, ErrLiveAlreadyEnded
	}
	if sess.Status == LiveStatusPaused {
		return sess, nil
	}
	accum := sess.EffectiveActiveSeconds(now)
	_, err = s.db.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET status = ?, paused_at = ?, active_duration_seconds = ?, current_viewers = 0
		WHERE id = ? AND status = 'live' AND ended_at IS NULL`),
		LiveStatusPaused, now, accum, liveID)
	if err != nil {
		return nil, err
	}
	return s.GetSession(ctx, liveID)
}

// ResumeSession mengaktifkan kembali sesi berstatus 'paused' (ended_at IS NULL) tanpa mereset durasi aktif atau tiket.
func (s *LiveStore) ResumeSession(ctx context.Context, liveID string, now time.Time) (*LiveSession, error) {
	sess, err := s.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if sess.Status == LiveStatusEnded || sess.EndedAt != nil {
		return nil, ErrLiveAlreadyEnded
	}
	if sess.Status != LiveStatusPaused {
		return nil, ErrLiveNotPaused
	}
	_, err = s.db.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET status = ?, resumed_at = ?, paused_at = NULL
		WHERE id = ? AND status = 'paused' AND ended_at IS NULL`),
		LiveStatusLive, now, liveID)
	if err != nil {
		return nil, err
	}
	return s.GetSession(ctx, liveID)
}

// EndSession mengakhiri sesi secara permanen (mengisi ended_at & end_reason). Idempoten bila sudah berakhir.
func (s *LiveStore) EndSession(ctx context.Context, liveID, reason string, now time.Time) (*LiveSession, error) {
	sess, err := s.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if sess.Status == LiveStatusEnded && sess.EndedAt != nil {
		return sess, nil
	}
	accum := sess.EffectiveActiveSeconds(now)
	_, err = s.db.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET status = ?, ended_at = ?, end_reason = ?, active_duration_seconds = ?, current_viewers = 0
		WHERE id = ? AND ended_at IS NULL`),
		LiveStatusEnded, now, reason, accum, liveID)
	if err != nil {
		return nil, err
	}
	return s.GetSession(ctx, liveID)
}

func (s *LiveStore) UpdateViewerCount(ctx context.Context, liveID string, current int) error {
	if current < 0 {
		current = 0
	}
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET current_viewers = ?, peak_viewers = CASE WHEN ? > peak_viewers THEN ? ELSE peak_viewers END
		WHERE id = ? AND status = 'live'`),
		current, current, current, liveID)
	return err
}

func (s *LiveStore) HasTicket(ctx context.Context, liveID, userID string) (bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id FROM live_session_tickets WHERE live_id = ? AND user_id = ?`), liveID, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *LiveStore) GetBanType(ctx context.Context, liveID, userID string) (string, error) {
	var banType string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT ban_type FROM live_session_bans WHERE live_id = ? AND user_id = ?`), liveID, userID).Scan(&banType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return banType, err
}

// LiveChatAuthSnapshot merangkum seluruh pemeriksaan otorisasi & nama pengirim live chat
// dalam 1 query SQL berindeks PK (memangkas 5 round-trip DB menjadi 1).
type LiveChatAuthSnapshot struct {
	GroupID     string
	TenantID    string
	CreatorID   string
	HostUserID  string
	Status      string
	IsPaid      bool
	HasEnded    bool
	GroupRole   string
	BanType     string
	HasTicket   bool
	DisplayName string
	Username    string
}

func (s *LiveStore) GetLiveChatAuthSnapshot(ctx context.Context, liveID, userID string) (*LiveChatAuthSnapshot, error) {
	var snap LiveChatAuthSnapshot
	var hasEndedInt, hasTicketInt int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT
			ls.group_id,
			ls.tenant_id,
			ls.creator_id,
			ls.host_user_id,
			ls.status,
			ls.is_paid,
			CASE WHEN ls.ended_at IS NOT NULL THEN 1 ELSE 0 END,
			CASE WHEN cm.user_id IS NOT NULL THEN COALESCE(cm.role, 'member') ELSE '' END,
			COALESCE(lb.ban_type, ''),
			CASE WHEN lt.id IS NOT NULL THEN 1 ELSE 0 END,
			COALESCE(u.display_name, ''),
			COALESCE(u.username, '')
		FROM live_sessions ls
		LEFT JOIN conversation_members cm ON cm.conversation_id = ls.group_id AND cm.user_id = ?
		LEFT JOIN live_session_bans lb ON lb.live_id = ls.id AND lb.user_id = ?
		LEFT JOIN live_session_tickets lt ON lt.live_id = ls.id AND lt.user_id = ?
		LEFT JOIN users u ON u.id = ?
		WHERE ls.id = ?`),
		userID, userID, userID, userID, liveID,
	).Scan(
		&snap.GroupID,
		&snap.TenantID,
		&snap.CreatorID,
		&snap.HostUserID,
		&snap.Status,
		&snap.IsPaid,
		&hasEndedInt,
		&snap.GroupRole,
		&snap.BanType,
		&hasTicketInt,
		&snap.DisplayName,
		&snap.Username,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	if err != nil {
		return nil, err
	}
	snap.HasEnded = hasEndedInt != 0
	snap.HasTicket = hasTicketInt != 0
	return &snap, nil
}

func (s *LiveStore) ListLiveSessions(ctx context.Context) ([]*LiveSession, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+liveSessionSelectCols+` FROM live_sessions WHERE status = 'live' AND ended_at IS NULL`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*LiveSession
	for rows.Next() {
		sess, err := scanLiveSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

func (s *LiveStore) ListExpiredPausedSessions(ctx context.Context, cutoff time.Time) ([]*LiveSession, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+liveSessionSelectCols+`
		FROM live_sessions
		WHERE status = 'paused' AND ended_at IS NULL AND paused_at IS NOT NULL AND paused_at <= ?`), cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*LiveSession
	for rows.Next() {
		sess, err := scanLiveSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}
