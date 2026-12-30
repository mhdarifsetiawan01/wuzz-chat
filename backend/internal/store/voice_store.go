package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	VoiceTenantDefault = "default"

	VoiceModeMeeting = "meeting"
	VoiceModePodcast = "podcast"

	VoiceStatusActive = "active"
	VoiceStatusPaused = "paused"
	VoiceStatusEnded  = "ended"

	VoiceRoleHost     = "host"
	VoiceRoleCoHost   = "co_host"
	VoiceRoleSpeaker  = "speaker"
	VoiceRoleListener = "listener"

	VoicePlanFree = "free"
	VoicePlanPro  = "pro"

	VoiceEndHost          = "host_ended"
	VoiceEndDurationLimit = "duration_limit"
	VoiceEndEmptyRoom     = "empty_room"
	VoiceEndAdminForce    = "admin_force_ended"

	VoiceMediaStandby = "standby"
	VoiceMediaLive    = "live"
)

var (
	ErrVoiceDisabled         = errors.New("fitur obrolan suara belum diaktifkan")
	ErrVoiceTenant           = errors.New("fitur obrolan suara hanya tersedia untuk tenant default")
	ErrVoiceNotFound         = errors.New("ruang obrolan suara tidak ditemukan")
	ErrVoiceAlreadyEnded     = errors.New("ruang obrolan suara sudah berakhir")
	ErrVoiceGroupBusy        = errors.New("grup masih memiliki ruang obrolan suara aktif")
	ErrVoiceUserBusy         = errors.New("anda masih berada di obrolan suara aktif di grup lain")
	ErrVoiceLiveConflict     = errors.New("grup sedang menjalankan siaran langsung video")
	ErrVoiceFull             = errors.New("kapasitas peserta ruang obrolan suara sudah penuh")
	ErrVoiceForbidden        = errors.New("tidak memiliki izin untuk mengelola ruang obrolan suara ini")
	ErrVoiceTicketRequired   = errors.New("tiket diperlukan untuk masuk ke ruang obrolan suara berbayar ini")
	ErrVoiceKicked           = errors.New("anda telah dikeluarkan dari ruang obrolan suara ini")
	ErrVoiceExtendCapReached = errors.New("batas maksimal durasi sesi obrolan suara telah tercapai")
	ErrVoiceSettingsInvalid  = errors.New("pengaturan obrolan suara tidak valid")
	ErrVoiceRateLimited        = errors.New("terlalu banyak aksi obrolan suara dalam waktu singkat")
	ErrVoiceGlobalLimit        = errors.New("kapasitas ruang obrolan suara server sedang penuh")
	ErrVoiceDailyQuotaExceeded = errors.New("kuota harian obrolan suara gratis anda hari ini telah habis")
	ErrVoiceSpeakerCapReached  = errors.New("batas maksimal pembicara podcast telah tercapai")
)

// VoiceSettings menyimpan seluruh sakelar & batas dinamis Group Voice Room pada tabel voice_room_settings.
type VoiceSettings struct {
	VoiceEnabled                 bool `json:"voice_enabled"`
	PaidVoiceEnabled             bool `json:"paid_voice_enabled"`
	DefaultMemberStartVoiceRoom  bool `json:"voice_default_member_start_voice_room"`
	DefaultAdminStartVoiceRoom   bool `json:"voice_default_admin_start_voice_room"`
	VoiceExtendEnabled           bool `json:"voice_extend_enabled"`
	VoiceExtendAllowParticipants bool `json:"voice_extend_allow_participants"`
	FreeBaseDurationMinutes      int  `json:"voice_free_base_duration_minutes"`
	ProBaseDurationMinutes       int  `json:"voice_pro_base_duration_minutes"`
	FreeDailyQuotaMinutes        int  `json:"voice_free_daily_quota_minutes"`
	FreeGroupDailyLimitEnabled   bool `json:"voice_free_group_daily_limit_enabled"`
	FreeMaxParticipants          int  `json:"voice_free_max_participants"`
	ProMaxParticipants           int  `json:"voice_pro_max_participants"`
	FreeMeetingMaxParticipants   int  `json:"voice_free_meeting_max_participants"`
	ProMeetingMaxParticipants    int  `json:"voice_pro_meeting_max_participants"`
	FreePodcastMaxParticipants   int  `json:"voice_free_podcast_max_participants"`
	ProPodcastMaxParticipants    int  `json:"voice_pro_podcast_max_participants"`
	FreePodcastMaxSpeakers       int  `json:"voice_free_podcast_max_speakers"`
	ProPodcastMaxSpeakers        int  `json:"voice_pro_podcast_max_speakers"`
	ProEmptyPersistent           bool `json:"voice_pro_empty_persistent"`
	ExtendStepMinutes            int  `json:"voice_extend_step_minutes"`
	ExtendPriceStars             int  `json:"voice_extend_price_stars"`
	MaxTotalDurationMinutes      int  `json:"voice_max_total_duration_minutes"`
	EmptyRoomGraceSeconds        int  `json:"voice_empty_room_grace_seconds"`
	PaidEmptyGraceSeconds        int  `json:"voice_paid_empty_grace_seconds"`
	StandbySleepGraceSeconds     int  `json:"voice_standby_sleep_grace_seconds"`
	AntiZombieSilenceMinutes     int  `json:"voice_anti_zombie_silence_minutes"`
	MemberStartCooldownSeconds   int  `json:"voice_member_start_cooldown_seconds"`
	TicketPriceMin               int  `json:"ticket_price_min"`
	TicketPriceMax               int  `json:"ticket_price_max"`
	NonKYCTicketPriceMax         int  `json:"non_kyc_ticket_price_max"`
	MaxConcurrentRoomsGlobal     int  `json:"max_concurrent_rooms_global"`
}

// DefaultVoiceSettings mengembalikan bawaan aman V2 (fail-closed untuk sakelar fitur utama).
func DefaultVoiceSettings() VoiceSettings {
	return VoiceSettings{
		VoiceEnabled:                 false,
		PaidVoiceEnabled:             false,
		DefaultMemberStartVoiceRoom:  true,
		DefaultAdminStartVoiceRoom:   true,
		VoiceExtendEnabled:           false,
		VoiceExtendAllowParticipants: false,
		FreeBaseDurationMinutes:      60,
		ProBaseDurationMinutes:       1440,
		FreeDailyQuotaMinutes:        60,
		FreeGroupDailyLimitEnabled:   false,
		FreeMaxParticipants:          15,
		ProMaxParticipants:           50,
		FreeMeetingMaxParticipants:   8,
		ProMeetingMaxParticipants:    25,
		FreePodcastMaxParticipants:   15,
		ProPodcastMaxParticipants:    50,
		FreePodcastMaxSpeakers:       3,
		ProPodcastMaxSpeakers:        8,
		ProEmptyPersistent:           true,
		ExtendStepMinutes:            10,
		ExtendPriceStars:             10,
		MaxTotalDurationMinutes:      1440,
		EmptyRoomGraceSeconds:        180,
		PaidEmptyGraceSeconds:        1200,
		StandbySleepGraceSeconds:     45,
		AntiZombieSilenceMinutes:     25,
		MemberStartCooldownSeconds:   60,
		TicketPriceMin:               5,
		TicketPriceMax:               5000,
		NonKYCTicketPriceMax:         100,
		MaxConcurrentRoomsGlobal:     100,
	}
}

// ValidateVoiceSettings memastikan seluruh angka konfigurasi berada dalam rentang aman.
func ValidateVoiceSettings(cfg VoiceSettings) error {
	if cfg.FreeBaseDurationMinutes < 5 || cfg.FreeBaseDurationMinutes > 720 {
		return fmt.Errorf("%w: voice_free_base_duration_minutes harus 5-720", ErrVoiceSettingsInvalid)
	}
	if cfg.ProBaseDurationMinutes < 5 || cfg.ProBaseDurationMinutes > 1440 {
		return fmt.Errorf("%w: voice_pro_base_duration_minutes harus 5-1440", ErrVoiceSettingsInvalid)
	}
	if cfg.FreeDailyQuotaMinutes < 5 || cfg.FreeDailyQuotaMinutes > 720 {
		return fmt.Errorf("%w: voice_free_daily_quota_minutes harus 5-720", ErrVoiceSettingsInvalid)
	}
	if cfg.FreeMaxParticipants < 2 || cfg.FreeMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_free_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.ProMaxParticipants < 2 || cfg.ProMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_pro_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.FreeMeetingMaxParticipants < 2 || cfg.FreeMeetingMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_free_meeting_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.ProMeetingMaxParticipants < 2 || cfg.ProMeetingMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_pro_meeting_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.FreePodcastMaxParticipants < 2 || cfg.FreePodcastMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_free_podcast_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.ProPodcastMaxParticipants < 2 || cfg.ProPodcastMaxParticipants > 200 {
		return fmt.Errorf("%w: voice_pro_podcast_max_participants harus 2-200", ErrVoiceSettingsInvalid)
	}
	if cfg.FreePodcastMaxSpeakers < 1 || cfg.FreePodcastMaxSpeakers > 20 {
		return fmt.Errorf("%w: voice_free_podcast_max_speakers harus 1-20", ErrVoiceSettingsInvalid)
	}
	if cfg.ProPodcastMaxSpeakers < 1 || cfg.ProPodcastMaxSpeakers > 20 {
		return fmt.Errorf("%w: voice_pro_podcast_max_speakers harus 1-20", ErrVoiceSettingsInvalid)
	}
	if cfg.ExtendStepMinutes < 1 || cfg.ExtendStepMinutes > 120 {
		return fmt.Errorf("%w: voice_extend_step_minutes harus 1-120", ErrVoiceSettingsInvalid)
	}
	if cfg.ExtendPriceStars < 1 || cfg.ExtendPriceStars > 10000 {
		return fmt.Errorf("%w: voice_extend_price_stars harus 1-10000", ErrVoiceSettingsInvalid)
	}
	if cfg.MaxTotalDurationMinutes < cfg.FreeBaseDurationMinutes || cfg.MaxTotalDurationMinutes < cfg.ProBaseDurationMinutes || cfg.MaxTotalDurationMinutes > 1440 {
		return fmt.Errorf("%w: voice_max_total_duration_minutes tidak valid", ErrVoiceSettingsInvalid)
	}
	if cfg.EmptyRoomGraceSeconds < 15 || cfg.EmptyRoomGraceSeconds > 3600 {
		return fmt.Errorf("%w: voice_empty_room_grace_seconds harus 15-3600", ErrVoiceSettingsInvalid)
	}
	if cfg.PaidEmptyGraceSeconds < 60 || cfg.PaidEmptyGraceSeconds > 7200 {
		return fmt.Errorf("%w: voice_paid_empty_grace_seconds harus 60-7200", ErrVoiceSettingsInvalid)
	}
	if cfg.StandbySleepGraceSeconds < 15 || cfg.StandbySleepGraceSeconds > 300 {
		return fmt.Errorf("%w: voice_standby_sleep_grace_seconds harus 15-300", ErrVoiceSettingsInvalid)
	}
	if cfg.AntiZombieSilenceMinutes < 0 || cfg.AntiZombieSilenceMinutes > 180 {
		return fmt.Errorf("%w: voice_anti_zombie_silence_minutes harus 0-180", ErrVoiceSettingsInvalid)
	}
	if cfg.MemberStartCooldownSeconds < 0 || cfg.MemberStartCooldownSeconds > 600 {
		return fmt.Errorf("%w: voice_member_start_cooldown_seconds harus 0-600", ErrVoiceSettingsInvalid)
	}
	if cfg.TicketPriceMin < 1 || cfg.TicketPriceMax < cfg.TicketPriceMin || cfg.TicketPriceMax > 100000 {
		return fmt.Errorf("%w: rentang harga tiket tidak valid", ErrVoiceSettingsInvalid)
	}
	if cfg.NonKYCTicketPriceMax < cfg.TicketPriceMin || cfg.NonKYCTicketPriceMax > cfg.TicketPriceMax {
		return fmt.Errorf("%w: non_kyc_ticket_price_max tidak valid", ErrVoiceSettingsInvalid)
	}
	if cfg.MaxConcurrentRoomsGlobal < 1 || cfg.MaxConcurrentRoomsGlobal > 10000 {
		return fmt.Errorf("%w: max_concurrent_rooms_global harus 1-10000", ErrVoiceSettingsInvalid)
	}
	return nil
}

// VoiceRoom merepresentasikan 1 sesi ruang obrolan suara di grup induk (grp_*).
type VoiceRoom struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenant_id"`
	GroupID             string     `json:"group_id"`
	CreatorID           string     `json:"creator_id"`
	HostUserID          string     `json:"host_user_id"`
	Title               string     `json:"title"`
	Mode                string     `json:"mode"`
	Status              string     `json:"status"`
	IsPaid              bool       `json:"is_paid"`
	TicketPriceStars    int        `json:"ticket_price_stars"`
	PlanTier            string     `json:"plan_tier"`
	BaseDurationMinutes int        `json:"base_duration_minutes"`
	ExtendedMinutes     int        `json:"extended_minutes"`
	MaxParticipants     int        `json:"max_participants"`
	CurrentParticipants int        `json:"current_participants"`
	PeakParticipants    int        `json:"peak_participants"`
	LiveKitRoomName     string     `json:"livekit_room_name"`
	CardMessageID       string     `json:"card_message_id,omitempty"`
	StartedAt           time.Time  `json:"started_at"`
	ScheduledEndAt      time.Time  `json:"scheduled_end_at"`
	EmptySince          *time.Time `json:"empty_since,omitempty"`
	EndedAt             *time.Time `json:"ended_at,omitempty"`
	EndReason           string     `json:"end_reason,omitempty"`
	MediaState          string     `json:"media_state"`
	MediaSleepAt        *time.Time `json:"media_sleep_at,omitempty"`
	LastAudioActivityAt *time.Time `json:"last_audio_activity_at,omitempty"`
}

// VoiceParticipant merepresentasikan peserta ruang obrolan suara.
type VoiceParticipant struct {
	RoomID        string     `json:"room_id"`
	UserID        string     `json:"user_id"`
	DisplayName   string     `json:"display_name,omitempty"`
	Username      string     `json:"username,omitempty"`
	AvatarURL     string     `json:"avatar_url,omitempty"`
	Role          string     `json:"role"`
	CanSpeak      bool       `json:"can_speak"`
	IsMutedByHost bool       `json:"is_muted_by_host"`
	HandRaised    bool       `json:"hand_raised"`
	HandRaisedAt  *time.Time `json:"hand_raised_at,omitempty"`
	IsKicked      bool       `json:"is_kicked"`
	IsConnected   bool       `json:"is_connected"`
	JoinedAt      time.Time  `json:"joined_at"`
	LeftAt        *time.Time `json:"left_at,omitempty"`
}

// VoiceExtension merepresentasikan log perpanjangan durasi dengan Star (100% platform).
type VoiceExtension struct {
	ID             string    `json:"id"`
	RoomID         string    `json:"room_id"`
	PayerUserID    string    `json:"payer_user_id"`
	AddedMinutes   int       `json:"added_minutes"`
	StarsSpent     int       `json:"stars_spent"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
}

// VoiceStore mengelola tabel voice_* secara kompatibel antara PostgreSQL dan SQLite.
type VoiceStore struct {
	db         *sql.DB
	driverName string
	starStore  *StarStore
	now        func() time.Time

	settingsMu       sync.RWMutex
	cachedSettings   *VoiceSettings
	cachedSettingsAt time.Time
}

const voiceSettingsCacheTTL = 15 * time.Second

func NewVoiceStore(db *sql.DB, driverName string, starStore *StarStore) *VoiceStore {
	return &VoiceStore{
		db:         db,
		driverName: driverName,
		starStore:  starStore,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *VoiceStore) SetClock(fn func() time.Time) {
	if fn != nil {
		s.settingsMu.Lock()
		s.now = fn
		s.cachedSettings = nil
		s.cachedSettingsAt = time.Time{}
		s.settingsMu.Unlock()
	}
}

func (s *VoiceStore) q(query string) string { return rebindQuery(s.driverName, query) }

func (s *VoiceStore) starHelper() *StarStore {
	if s.starStore != nil {
		return s.starStore
	}
	ss := NewStarStore(s.db, s.driverName, nil)
	ss.SetClock(s.now)
	return ss
}

func (s *VoiceStore) GetSettings(ctx context.Context) (VoiceSettings, error) {
	s.settingsMu.RLock()
	if s.cachedSettings != nil && s.now().Sub(s.cachedSettingsAt) < voiceSettingsCacheTTL {
		out := *s.cachedSettings
		s.settingsMu.RUnlock()
		return out, nil
	}
	s.settingsMu.RUnlock()

	cfg := DefaultVoiceSettings()
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT key, value FROM voice_room_settings`))
	if err != nil {
		return cfg, err
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return cfg, err
		}
		applyVoiceSettingKV(&cfg, k, v)
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}

	s.settingsMu.Lock()
	s.cachedSettings = &cfg
	s.cachedSettingsAt = s.now()
	s.settingsMu.Unlock()
	return cfg, nil
}

func applyVoiceSettingKV(cfg *VoiceSettings, k, v string) {
	v = strings.TrimSpace(v)
	switch k {
	case "voice_enabled":
		cfg.VoiceEnabled = v == "true" || v == "1"
	case "paid_voice_enabled":
		cfg.PaidVoiceEnabled = v == "true" || v == "1"
	case "voice_default_member_start_voice_room":
		cfg.DefaultMemberStartVoiceRoom = v == "true" || v == "1"
	case "voice_default_admin_start_voice_room":
		cfg.DefaultAdminStartVoiceRoom = v == "true" || v == "1"
	case "voice_extend_enabled":
		cfg.VoiceExtendEnabled = v == "true" || v == "1"
	case "voice_extend_allow_participants":
		cfg.VoiceExtendAllowParticipants = v == "true" || v == "1"
	case "voice_free_base_duration_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreeBaseDurationMinutes = n
		}
	case "voice_pro_base_duration_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ProBaseDurationMinutes = n
		}
	case "voice_free_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreeMaxParticipants = n
		}
	case "voice_pro_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ProMaxParticipants = n
		}
	case "voice_extend_step_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ExtendStepMinutes = n
		}
	case "voice_extend_price_stars":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ExtendPriceStars = n
		}
	case "voice_max_total_duration_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxTotalDurationMinutes = n
		}
	case "voice_empty_room_grace_seconds":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.EmptyRoomGraceSeconds = n
		}
	case "voice_free_daily_quota_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreeDailyQuotaMinutes = n
		}
	case "voice_free_group_daily_limit_enabled":
		cfg.FreeGroupDailyLimitEnabled = v == "true" || v == "1"
	case "voice_free_meeting_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreeMeetingMaxParticipants = n
		}
	case "voice_pro_meeting_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ProMeetingMaxParticipants = n
		}
	case "voice_free_podcast_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreePodcastMaxParticipants = n
		}
	case "voice_pro_podcast_max_participants":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ProPodcastMaxParticipants = n
		}
	case "voice_free_podcast_max_speakers":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.FreePodcastMaxSpeakers = n
		}
	case "voice_pro_podcast_max_speakers":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.ProPodcastMaxSpeakers = n
		}
	case "voice_pro_empty_persistent":
		cfg.ProEmptyPersistent = v == "true" || v == "1"
	case "voice_paid_empty_grace_seconds":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.PaidEmptyGraceSeconds = n
		}
	case "voice_standby_sleep_grace_seconds":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.StandbySleepGraceSeconds = n
		}
	case "voice_anti_zombie_silence_minutes":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.AntiZombieSilenceMinutes = n
		}
	case "voice_member_start_cooldown_seconds":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MemberStartCooldownSeconds = n
		}
	case "ticket_price_min":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.TicketPriceMin = n
		}
	case "ticket_price_max":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.TicketPriceMax = n
		}
	case "non_kyc_ticket_price_max":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.NonKYCTicketPriceMax = n
		}
	case "max_concurrent_rooms_global":
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxConcurrentRoomsGlobal = n
		}
	}
}

func (s *VoiceStore) UpdateSettings(ctx context.Context, cfg VoiceSettings) error {
	if err := ValidateVoiceSettings(cfg); err != nil {
		return err
	}
	pairs := map[string]string{
		"voice_enabled":                         strconv.FormatBool(cfg.VoiceEnabled),
		"paid_voice_enabled":                    strconv.FormatBool(cfg.PaidVoiceEnabled),
		"voice_default_member_start_voice_room": strconv.FormatBool(cfg.DefaultMemberStartVoiceRoom),
		"voice_default_admin_start_voice_room":  strconv.FormatBool(cfg.DefaultAdminStartVoiceRoom),
		"voice_extend_enabled":                  strconv.FormatBool(cfg.VoiceExtendEnabled),
		"voice_extend_allow_participants":  strconv.FormatBool(cfg.VoiceExtendAllowParticipants),
		"voice_free_base_duration_minutes":     strconv.Itoa(cfg.FreeBaseDurationMinutes),
		"voice_pro_base_duration_minutes":      strconv.Itoa(cfg.ProBaseDurationMinutes),
		"voice_free_daily_quota_minutes":       strconv.Itoa(cfg.FreeDailyQuotaMinutes),
		"voice_free_group_daily_limit_enabled": strconv.FormatBool(cfg.FreeGroupDailyLimitEnabled),
		"voice_free_max_participants":          strconv.Itoa(cfg.FreeMaxParticipants),
		"voice_pro_max_participants":           strconv.Itoa(cfg.ProMaxParticipants),
		"voice_free_meeting_max_participants":  strconv.Itoa(cfg.FreeMeetingMaxParticipants),
		"voice_pro_meeting_max_participants":   strconv.Itoa(cfg.ProMeetingMaxParticipants),
		"voice_free_podcast_max_participants":  strconv.Itoa(cfg.FreePodcastMaxParticipants),
		"voice_pro_podcast_max_participants":   strconv.Itoa(cfg.ProPodcastMaxParticipants),
		"voice_free_podcast_max_speakers":      strconv.Itoa(cfg.FreePodcastMaxSpeakers),
		"voice_pro_podcast_max_speakers":       strconv.Itoa(cfg.ProPodcastMaxSpeakers),
		"voice_pro_empty_persistent":           strconv.FormatBool(cfg.ProEmptyPersistent),
		"voice_extend_step_minutes":            strconv.Itoa(cfg.ExtendStepMinutes),
		"voice_extend_price_stars":             strconv.Itoa(cfg.ExtendPriceStars),
		"voice_max_total_duration_minutes":     strconv.Itoa(cfg.MaxTotalDurationMinutes),
		"voice_empty_room_grace_seconds":       strconv.Itoa(cfg.EmptyRoomGraceSeconds),
		"voice_paid_empty_grace_seconds":       strconv.Itoa(cfg.PaidEmptyGraceSeconds),
		"voice_standby_sleep_grace_seconds":    strconv.Itoa(cfg.StandbySleepGraceSeconds),
		"voice_anti_zombie_silence_minutes":    strconv.Itoa(cfg.AntiZombieSilenceMinutes),
		"voice_member_start_cooldown_seconds":  strconv.Itoa(cfg.MemberStartCooldownSeconds),
		"ticket_price_min":                 strconv.Itoa(cfg.TicketPriceMin),
		"ticket_price_max":                 strconv.Itoa(cfg.TicketPriceMax),
		"non_kyc_ticket_price_max":         strconv.Itoa(cfg.NonKYCTicketPriceMax),
		"max_concurrent_rooms_global":      strconv.Itoa(cfg.MaxConcurrentRoomsGlobal),
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	for k, v := range pairs {
		if _, err := tx.ExecContext(ctx, s.q(`
			INSERT INTO voice_room_settings (key, value, updated_at)
			VALUES (?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
			k, v, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.settingsMu.Lock()
	s.cachedSettings = &cfg
	s.cachedSettingsAt = now
	s.settingsMu.Unlock()
	return nil
}

const voiceRoomSelectCols = `id, tenant_id, group_id, creator_id, host_user_id, title, mode, status,
	is_paid, ticket_price_stars, plan_tier, base_duration_minutes, extended_minutes,
	max_participants, current_participants, peak_participants, livekit_room_name, card_message_id,
	started_at, scheduled_end_at, empty_since, ended_at, end_reason,
	COALESCE(media_state, 'standby'), media_sleep_at, last_audio_activity_at`

func scanVoiceRoom(scanner interface{ Scan(dest ...any) error }) (*VoiceRoom, error) {
	var r VoiceRoom
	var emptySince, endedAt, mediaSleepAt, lastActivityAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.TenantID, &r.GroupID, &r.CreatorID, &r.HostUserID, &r.Title, &r.Mode, &r.Status,
		&r.IsPaid, &r.TicketPriceStars, &r.PlanTier, &r.BaseDurationMinutes, &r.ExtendedMinutes,
		&r.MaxParticipants, &r.CurrentParticipants, &r.PeakParticipants, &r.LiveKitRoomName, &r.CardMessageID,
		&r.StartedAt, &r.ScheduledEndAt, &emptySince, &endedAt, &r.EndReason,
		&r.MediaState, &mediaSleepAt, &lastActivityAt,
	)
	if err != nil {
		return nil, err
	}
	if emptySince.Valid {
		t := emptySince.Time.UTC()
		r.EmptySince = &t
	}
	if endedAt.Valid {
		t := endedAt.Time.UTC()
		r.EndedAt = &t
	}
	if mediaSleepAt.Valid {
		t := mediaSleepAt.Time.UTC()
		r.MediaSleepAt = &t
	}
	if lastActivityAt.Valid {
		t := lastActivityAt.Time.UTC()
		r.LastAudioActivityAt = &t
	}
	if r.MediaState == "" {
		r.MediaState = VoiceMediaStandby
	}
	r.StartedAt = r.StartedAt.UTC()
	r.ScheduledEndAt = r.ScheduledEndAt.UTC()
	return &r, nil
}

// CreateRoom membuat ruang obrolan suara baru secara atomik (cek konflik Live Video, single active room, global limit).
func (s *VoiceStore) CreateRoom(ctx context.Context, room VoiceRoom, maxGlobal int) (*VoiceRoom, error) {
	if room.TenantID == "" {
		room.TenantID = VoiceTenantDefault
	}
	if room.Status == "" {
		room.Status = VoiceStatusActive
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if room.GroupID != "" {
		var grpStatus string
		if err := tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(status, 'active') FROM conversations WHERE id = ?`), room.GroupID).Scan(&grpStatus); err == nil && grpStatus == "pending_deletion" {
			return nil, ErrGroupPendingDeletion
		}
	}

	var liveCnt int
	if err := tx.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM live_sessions WHERE group_id = ? AND status IN ('live', 'paused') AND ended_at IS NULL`),
		room.GroupID).Scan(&liveCnt); err != nil {
		return nil, err
	}
	if liveCnt > 0 {
		return nil, ErrVoiceLiveConflict
	}

	var voiceCnt int
	if err := tx.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM voice_rooms WHERE group_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL`),
		room.GroupID).Scan(&voiceCnt); err != nil {
		return nil, err
	}
	if voiceCnt > 0 {
		return nil, ErrVoiceGroupBusy
	}

	var userBusyCnt int
	if err := tx.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*)
		FROM voice_room_participants p
		INNER JOIN voice_rooms r ON r.id = p.room_id
		WHERE p.user_id = ?
		  AND p.is_connected = TRUE
		  AND p.is_kicked = FALSE
		  AND r.group_id != ?
		  AND r.status IN ('active', 'paused')
		  AND r.ended_at IS NULL`),
		room.HostUserID, room.GroupID).Scan(&userBusyCnt); err != nil {
		return nil, err
	}
	if userBusyCnt > 0 {
		return nil, ErrVoiceUserBusy
	}

	if maxGlobal > 0 {
		var globalCnt int
		if err := tx.QueryRowContext(ctx, s.q(`
			SELECT COUNT(*) FROM voice_rooms WHERE status = 'active' AND ended_at IS NULL`)).Scan(&globalCnt); err != nil {
			return nil, err
		}
		if globalCnt >= maxGlobal {
			return nil, ErrVoiceGlobalLimit
		}
	}

	if room.MediaState == "" {
		room.MediaState = VoiceMediaStandby
	}
	if room.LastAudioActivityAt == nil {
		t := room.StartedAt
		room.LastAudioActivityAt = &t
	}

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO voice_rooms (
			id, tenant_id, group_id, creator_id, host_user_id, title, mode, status,
			is_paid, ticket_price_stars, plan_tier, base_duration_minutes, extended_minutes,
			max_participants, current_participants, peak_participants, livekit_room_name, card_message_id,
			started_at, scheduled_end_at, empty_since, ended_at, end_reason,
			media_state, media_sleep_at, last_audio_activity_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		room.ID, room.TenantID, room.GroupID, room.CreatorID, room.HostUserID, room.Title, room.Mode, room.Status,
		room.IsPaid, room.TicketPriceStars, room.PlanTier, room.BaseDurationMinutes, room.ExtendedMinutes,
		room.MaxParticipants, room.CurrentParticipants, room.PeakParticipants, room.LiveKitRoomName, room.CardMessageID,
		room.StartedAt, room.ScheduledEndAt, nil, nil, "",
		room.MediaState, room.MediaSleepAt, room.LastAudioActivityAt,
	); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrVoiceGroupBusy
		}
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO voice_room_participants (
			room_id, user_id, role, can_speak, is_muted_by_host, hand_raised, hand_raised_at,
			is_kicked, is_connected, joined_at, left_at
		) VALUES (?, ?, ?, TRUE, FALSE, FALSE, NULL, FALSE, TRUE, ?, NULL)`),
		room.ID, room.HostUserID, VoiceRoleHost, room.StartedAt,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	cp := room
	return &cp, nil
}

func (s *VoiceStore) GetRoom(ctx context.Context, roomID string) (*VoiceRoom, error) {
	row := s.db.QueryRowContext(ctx, s.q(`SELECT `+voiceRoomSelectCols+` FROM voice_rooms WHERE id = ?`), roomID)
	r, err := scanVoiceRoom(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVoiceNotFound
	}
	return r, err
}

func (s *VoiceStore) GetActiveByGroup(ctx context.Context, groupID string) (*VoiceRoom, error) {
	row := s.db.QueryRowContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE group_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL
		ORDER BY started_at DESC LIMIT 1`), groupID)
	r, err := scanVoiceRoom(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func (s *VoiceStore) ListActiveRooms(ctx context.Context, limit int) ([]VoiceRoom, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE status IN ('active', 'paused') AND ended_at IS NULL
		ORDER BY started_at DESC LIMIT ?`), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRoom
	for rows.Next() {
		r, err := scanVoiceRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *VoiceStore) EndRoom(ctx context.Context, roomID, reason string) (*VoiceRoom, error) {
	now := s.now()
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET status = 'ended', ended_at = ?, end_reason = ?, current_participants = 0
		WHERE id = ? AND ended_at IS NULL`),
		now, reason, roomID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		r, gerr := s.GetRoom(ctx, roomID)
		if gerr != nil {
			return nil, gerr
		}
		if r.EndedAt != nil {
			return r, ErrVoiceAlreadyEnded
		}
	}
	_, _ = s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants SET is_connected = FALSE, left_at = COALESCE(left_at, ?)
		WHERE room_id = ? AND is_connected = TRUE`), now, roomID)
	return s.GetRoom(ctx, roomID)
}

func (s *VoiceStore) SetCardMessageID(ctx context.Context, roomID, msgID string) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE voice_rooms SET card_message_id = ? WHERE id = ?`), msgID, roomID)
	return err
}

func (s *VoiceStore) UpsertParticipant(ctx context.Context, p VoiceParticipant) error {
	now := s.now()
	if p.JoinedAt.IsZero() {
		p.JoinedAt = now
	}
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO voice_room_participants (
			room_id, user_id, role, can_speak, is_muted_by_host, hand_raised, hand_raised_at,
			is_kicked, is_connected, joined_at, left_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT (room_id, user_id) DO UPDATE SET
			role = excluded.role,
			can_speak = excluded.can_speak,
			is_muted_by_host = excluded.is_muted_by_host,
			hand_raised = excluded.hand_raised,
			hand_raised_at = excluded.hand_raised_at,
			is_connected = excluded.is_connected,
			left_at = NULL`),
		p.RoomID, p.UserID, p.Role, p.CanSpeak, p.IsMutedByHost, p.HandRaised, p.HandRaisedAt,
		p.IsKicked, p.IsConnected, p.JoinedAt,
	)
	if err != nil {
		return err
	}
	return s.recomputeConnectedCount(ctx, p.RoomID)
}

func (s *VoiceStore) HasOtherActiveRoomForUser(ctx context.Context, userID, excludeRoomID string) (bool, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*)
		FROM voice_room_participants p
		INNER JOIN voice_rooms r ON r.id = p.room_id
		WHERE p.user_id = ?
		  AND p.is_connected = TRUE
		  AND p.is_kicked = FALSE
		  AND r.id != ?
		  AND r.status IN ('active', 'paused')
		  AND r.ended_at IS NULL`),
		userID, excludeRoomID).Scan(&cnt)
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

func (s *VoiceStore) MarkParticipantLeft(ctx context.Context, roomID, userID string) error {
	now := s.now()
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants
		SET is_connected = FALSE, hand_raised = FALSE, hand_raised_at = NULL, left_at = ?
		WHERE room_id = ? AND user_id = ?`),
		now, roomID, userID)
	if err != nil {
		return err
	}
	return s.recomputeConnectedCount(ctx, roomID)
}

// MarkParticipantConnected menandai peserta tersambung di LiveKit dan memastikan empty_since dibersihkan.
func (s *VoiceStore) MarkParticipantConnected(ctx context.Context, roomID, userID string) error {
	if userID != "" {
		_, _ = s.db.ExecContext(ctx, s.q(`
			UPDATE voice_room_participants
			SET is_connected = TRUE, left_at = NULL
			WHERE room_id = ? AND user_id = ? AND is_kicked = FALSE`),
			roomID, userID)
	}
	var cnt int
	if err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM voice_room_participants WHERE room_id = ? AND is_connected = TRUE AND is_kicked = FALSE`),
		roomID).Scan(&cnt); err != nil {
		return err
	}
	if cnt < 1 {
		cnt = 1
	}
	return s.SyncParticipantCount(ctx, roomID, cnt)
}

func (s *VoiceStore) recomputeConnectedCount(ctx context.Context, roomID string) error {
	var cnt int
	if err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM voice_room_participants WHERE room_id = ? AND is_connected = TRUE AND is_kicked = FALSE`),
		roomID).Scan(&cnt); err != nil {
		return err
	}
	return s.SyncParticipantCount(ctx, roomID, cnt)
}

func (s *VoiceStore) SyncParticipantCount(ctx context.Context, roomID string, count int) error {
	if count < 0 {
		count = 0
	}
	now := s.now()
	if count == 0 {
		_, err := s.db.ExecContext(ctx, s.q(`
			UPDATE voice_rooms
			SET current_participants = 0,
			    empty_since = COALESCE(empty_since, ?)
			WHERE id = ? AND ended_at IS NULL`), now, roomID)
		return err
	}
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET current_participants = ?,
		    peak_participants = CASE WHEN ? > peak_participants THEN ? ELSE peak_participants END,
		    empty_since = NULL
		WHERE id = ? AND ended_at IS NULL`), count, count, count, roomID)
	return err
}

func (s *VoiceStore) SetHandRaised(ctx context.Context, roomID, userID string, raised bool) error {
	var ts any
	if raised {
		ts = s.now()
	}
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants
		SET hand_raised = ?, hand_raised_at = ?
		WHERE room_id = ? AND user_id = ? AND is_connected = TRUE AND is_kicked = FALSE`),
		raised, ts, roomID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVoiceNotFound
	}
	return nil
}

func (s *VoiceStore) SetParticipantSpeak(ctx context.Context, roomID, userID, role string, canSpeak, isMutedByHost bool) error {
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants
		SET role = ?, can_speak = ?, is_muted_by_host = ?, hand_raised = FALSE, hand_raised_at = NULL
		WHERE room_id = ? AND user_id = ? AND is_kicked = FALSE`),
		role, canSpeak, isMutedByHost, roomID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVoiceNotFound
	}
	return nil
}

func (s *VoiceStore) MuteAllParticipants(ctx context.Context, roomID string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants
		SET is_muted_by_host = TRUE
		WHERE room_id = ? AND role != 'host' AND is_kicked = FALSE`), roomID)
	return err
}

func (s *VoiceStore) UnmuteAllParticipants(ctx context.Context, roomID string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_room_participants
		SET is_muted_by_host = FALSE, hand_raised = FALSE, hand_raised_at = NULL
		WHERE room_id = ? AND role != 'host' AND is_kicked = FALSE AND is_muted_by_host = TRUE`), roomID)
	return err
}

func (s *VoiceStore) KickParticipant(ctx context.Context, roomID, userID string, allowRejoin ...bool) error {
	now := s.now()
	temporary := len(allowRejoin) > 0 && allowRejoin[0]
	var err error
	if temporary {
		_, err = s.db.ExecContext(ctx, s.q(`
			UPDATE voice_room_participants
			SET is_kicked = FALSE, role = ?, can_speak = FALSE, is_connected = FALSE,
			    hand_raised = FALSE, hand_raised_at = NULL, left_at = ?
			WHERE room_id = ? AND user_id = ?`),
			VoiceRoleListener, now, roomID, userID)
	} else {
		_, err = s.db.ExecContext(ctx, s.q(`
			UPDATE voice_room_participants
			SET is_kicked = TRUE, can_speak = FALSE, is_connected = FALSE,
			    hand_raised = FALSE, hand_raised_at = NULL, left_at = ?
			WHERE room_id = ? AND user_id = ?`),
			now, roomID, userID)
	}
	if err != nil {
		return err
	}
	return s.recomputeConnectedCount(ctx, roomID)
}

func (s *VoiceStore) GetParticipant(ctx context.Context, roomID, userID string) (*VoiceParticipant, error) {
	row := s.db.QueryRowContext(ctx, s.q(`
		SELECT p.room_id, p.user_id, COALESCE(u.display_name, ''), COALESCE(u.username, ''), COALESCE(u.avatar_url, ''),
		       p.role, p.can_speak, p.is_muted_by_host, p.hand_raised, p.hand_raised_at,
		       p.is_kicked, p.is_connected, p.joined_at, p.left_at
		FROM voice_room_participants p
		LEFT JOIN users u ON u.id = p.user_id
		WHERE p.room_id = ? AND p.user_id = ?`), roomID, userID)
	var p VoiceParticipant
	var handAt, leftAt sql.NullTime
	err := row.Scan(
		&p.RoomID, &p.UserID, &p.DisplayName, &p.Username, &p.AvatarURL,
		&p.Role, &p.CanSpeak, &p.IsMutedByHost, &p.HandRaised, &handAt,
		&p.IsKicked, &p.IsConnected, &p.JoinedAt, &leftAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if handAt.Valid {
		t := handAt.Time.UTC()
		p.HandRaisedAt = &t
	}
	if leftAt.Valid {
		t := leftAt.Time.UTC()
		p.LeftAt = &t
	}
	p.JoinedAt = p.JoinedAt.UTC()
	return &p, nil
}

func (s *VoiceStore) ListParticipants(ctx context.Context, roomID string) ([]VoiceParticipant, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT p.room_id, p.user_id, COALESCE(u.display_name, ''), COALESCE(u.username, ''), COALESCE(u.avatar_url, ''),
		       p.role, p.can_speak, p.is_muted_by_host, p.hand_raised, p.hand_raised_at,
		       p.is_kicked, p.is_connected, p.joined_at, p.left_at
		FROM voice_room_participants p
		LEFT JOIN users u ON u.id = p.user_id
		WHERE p.room_id = ? AND p.is_kicked = FALSE AND p.is_connected = TRUE
		ORDER BY CASE p.role WHEN 'host' THEN 0 WHEN 'co_host' THEN 1 WHEN 'speaker' THEN 2 ELSE 3 END, p.joined_at ASC`),
		roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceParticipant
	for rows.Next() {
		var p VoiceParticipant
		var handAt, leftAt sql.NullTime
		if err := rows.Scan(
			&p.RoomID, &p.UserID, &p.DisplayName, &p.Username, &p.AvatarURL,
			&p.Role, &p.CanSpeak, &p.IsMutedByHost, &p.HandRaised, &handAt,
			&p.IsKicked, &p.IsConnected, &p.JoinedAt, &leftAt,
		); err != nil {
			return nil, err
		}
		if handAt.Valid {
			t := handAt.Time.UTC()
			p.HandRaisedAt = &t
		}
		if leftAt.Valid {
			t := leftAt.Time.UTC()
			p.LeftAt = &t
		}
		p.JoinedAt = p.JoinedAt.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *VoiceStore) SetEmptySince(ctx context.Context, roomID string, emptySince *time.Time) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE voice_rooms SET empty_since = ? WHERE id = ? AND ended_at IS NULL`), emptySince, roomID)
	return err
}

// ListExpiredOrEmptyRooms mengembalikan sesi aktif yang melewati scheduled_end_at atau empty_since + grace.
func (s *VoiceStore) ListExpiredOrEmptyRooms(ctx context.Context, now time.Time, emptyGraceSeconds int) ([]VoiceRoom, error) {
	emptyCutoff := now.Add(-time.Duration(emptyGraceSeconds) * time.Second)
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE status = 'active' AND ended_at IS NULL
		  AND (scheduled_end_at <= ? OR (empty_since IS NOT NULL AND empty_since <= ?))`),
		now, emptyCutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRoom
	for rows.Next() {
		r, err := scanVoiceRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SumFreeUsedSecondsToday menghitung total detik sesi obrolan suara gratis yang digunakan hari ini (sejak dayStartUTC)
// oleh host_user_id, dan opsional oleh group_id bila checkGroup = true.
func (s *VoiceStore) SumFreeUsedSecondsToday(ctx context.Context, userID, groupID string, dayStartUTC time.Time, checkGroup bool) (int, int, error) {
	now := s.now()
	sumQuery := func(col, val string) (int, error) {
		rows, err := s.db.QueryContext(ctx, s.q(`
			SELECT started_at, ended_at, scheduled_end_at
			FROM voice_rooms
			WHERE `+col+` = ? AND plan_tier = 'free' AND started_at >= ?`),
			val, dayStartUTC)
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		total := 0
		for rows.Next() {
			var startedAt, scheduledEndAt time.Time
			var endedAt sql.NullTime
			if err := rows.Scan(&startedAt, &endedAt, &scheduledEndAt); err != nil {
				return 0, err
			}
			end := now
			if endedAt.Valid {
				end = endedAt.Time.UTC()
			} else if scheduledEndAt.UTC().Before(end) {
				end = scheduledEndAt.UTC()
			}
			sec := int(end.Sub(startedAt.UTC()).Seconds())
			if sec > 0 {
				total += sec
			}
		}
		return total, rows.Err()
	}

	userSec, err := sumQuery("host_user_id", userID)
	if err != nil {
		return 0, 0, err
	}
	groupSec := 0
	if checkGroup && groupID != "" {
		groupSec, err = sumQuery("group_id", groupID)
		if err != nil {
			return 0, 0, err
		}
	}
	return userSec, groupSec, nil
}

// SetMediaLive mengubah state media dari 'standby' menjadi 'live' secara atomik (CAS),
// membersihkan media_sleep_at, dan memperbarui last_audio_activity_at.
// Mengembalikan true bila pemanggil inilah yang memenangkan transisi standby -> live.
func (s *VoiceStore) SetMediaLive(ctx context.Context, roomID string) (bool, error) {
	now := s.now()
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET media_state = 'live', media_sleep_at = NULL, last_audio_activity_at = ?
		WHERE id = ? AND media_state = 'standby' AND ended_at IS NULL`), now, roomID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SetMediaStandby mengembalikan state media ke 'standby' dan membersihkan media_sleep_at.
func (s *VoiceStore) SetMediaStandby(ctx context.Context, roomID string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET media_state = 'standby', media_sleep_at = NULL
		WHERE id = ? AND ended_at IS NULL`), roomID)
	return err
}

// SetMediaSleepAt menandai waktu mulai countdown standby sleep (atau NULL untuk membatalkan).
func (s *VoiceStore) SetMediaSleepAt(ctx context.Context, roomID string, sleepAt *time.Time) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms SET media_sleep_at = ? WHERE id = ? AND ended_at IS NULL`), sleepAt, roomID)
	return err
}

// TouchAudioActivity memperbarui timestamp aktivitas audio terakhir untuk Anti-Zombie Guard.
func (s *VoiceStore) TouchAudioActivity(ctx context.Context, roomID string) error {
	now := s.now()
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms SET last_audio_activity_at = ? WHERE id = ? AND ended_at IS NULL`), now, roomID)
	return err
}

// ListRoomsForLifecycleTick mengembalikan semua sesi aktif/terjeda untuk dievaluasi oleh worker lifecycle.
func (s *VoiceStore) ListRoomsForLifecycleTick(ctx context.Context) ([]VoiceRoom, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE status IN ('active', 'paused') AND ended_at IS NULL`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRoom
	for rows.Next() {
		r, err := scanVoiceRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ListActiveRoomsByHost mengembalikan daftar ruang obrolan suara aktif milik host tertentu yang masih bertier Free.
func (s *VoiceStore) ListActiveRoomsByHost(ctx context.Context, hostUserID string) ([]VoiceRoom, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE host_user_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL AND plan_tier = 'free'`),
		hostUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRoom
	for rows.Next() {
		r, err := scanVoiceRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ListActiveProRoomsByHost mengembalikan daftar ruang obrolan suara aktif bertier PRO milik host tertentu.
func (s *VoiceStore) ListActiveProRoomsByHost(ctx context.Context, hostUserID string) ([]VoiceRoom, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT `+voiceRoomSelectCols+` FROM voice_rooms
		WHERE host_user_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL AND plan_tier = 'pro'`),
		hostUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VoiceRoom
	for rows.Next() {
		r, err := scanVoiceRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// UpgradeRoomToPro meningkatkan room aktif dari Free ke PRO secara langsung tanpa memutus media.
func (s *VoiceStore) UpgradeRoomToPro(ctx context.Context, roomID string, baseMinutes, maxParticipants int, scheduledEndAt time.Time) (*VoiceRoom, error) {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET plan_tier = 'pro',
		    base_duration_minutes = ?,
		    max_participants = ?,
		    scheduled_end_at = ?
		WHERE id = ? AND ended_at IS NULL AND plan_tier = 'free'`),
		baseMinutes, maxParticipants, scheduledEndAt, roomID)
	if err != nil {
		return nil, err
	}
	return s.GetRoom(ctx, roomID)
}

// CountConnectedSpeakers menghitung jumlah peserta terhubung yang memiliki izin bicara di room.
func (s *VoiceStore) CountConnectedSpeakers(ctx context.Context, roomID, excludeUserID string) (int, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM voice_room_participants
		WHERE room_id = ? AND is_kicked = FALSE AND is_connected = TRUE
		  AND user_id != ?
		  AND (role IN ('host', 'co_host') OR (role = 'speaker' AND can_speak = TRUE))`),
		roomID, excludeUserID).Scan(&cnt)
	return cnt, err
}
