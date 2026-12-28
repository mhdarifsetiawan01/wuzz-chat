package voice

import (
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const (
	EventVoiceStarted             = "voice_room_started"
	EventVoiceEnded               = "voice_room_ended"
	EventVoiceExtended            = "voice_room_extended"
	EventVoiceParticipantsUpdated = "voice_room_participants_updated"
	EventVoiceHandUpdated         = "voice_room_hand_updated"
	EventVoiceKicked              = "voice_room_kicked"
	EventVoiceMediaWake           = "voice_media_wake"
	EventVoiceMediaSleep          = "voice_media_sleep"
	EventVoiceIdleWarning         = "voice_idle_warning"
	EventVoiceUpgradedPro         = "voice_room_upgraded_pro"
)

// ServiceEvent disiarkan ke layer WebSocket/grup setiap kali status ruang obrolan suara berubah.
type ServiceEvent struct {
	Type          string           `json:"type"`
	Room          *store.VoiceRoom `json:"room"`
	GroupID       string           `json:"group_id"`
	TargetUserID  string           `json:"target_user_id,omitempty"`
	TargetUserIDs []string         `json:"target_user_ids,omitempty"`
	HostHandle    string           `json:"host_handle,omitempty"`
	Reason        string           `json:"reason,omitempty"`
	Payload       map[string]any   `json:"payload,omitempty"`
}

// PublicConfig adalah payload konfigurasi dinamis Obrolan Suara untuk klien mobile.
type PublicConfig struct {
	VoiceEnabled                 bool   `json:"voice_enabled"`
	PaidVoiceEnabled             bool   `json:"paid_voice_enabled"`
	VoiceExtendEnabled           bool   `json:"voice_extend_enabled"`
	VoiceExtendAllowParticipants bool   `json:"voice_extend_allow_participants"`
	FreeBaseDurationMinutes      int    `json:"voice_free_base_duration_minutes"`
	ProBaseDurationMinutes       int    `json:"voice_pro_base_duration_minutes"`
	FreeDailyQuotaMinutes        int    `json:"voice_free_daily_quota_minutes"`
	FreeGroupDailyLimitEnabled   bool   `json:"voice_free_group_daily_limit_enabled"`
	FreeMaxParticipants          int    `json:"voice_free_max_participants"`
	ProMaxParticipants           int    `json:"voice_pro_max_participants"`
	FreeMeetingMaxParticipants   int    `json:"voice_free_meeting_max_participants"`
	ProMeetingMaxParticipants    int    `json:"voice_pro_meeting_max_participants"`
	FreePodcastMaxParticipants   int    `json:"voice_free_podcast_max_participants"`
	ProPodcastMaxParticipants    int    `json:"voice_pro_podcast_max_participants"`
	FreePodcastMaxSpeakers       int    `json:"voice_free_podcast_max_speakers"`
	ProPodcastMaxSpeakers        int    `json:"voice_pro_podcast_max_speakers"`
	ProEmptyPersistent           bool   `json:"voice_pro_empty_persistent"`
	EmptyRoomGraceSeconds        int    `json:"voice_empty_room_grace_seconds"`
	PaidEmptyGraceSeconds        int    `json:"voice_paid_empty_grace_seconds"`
	StandbySleepGraceSeconds     int    `json:"voice_standby_sleep_grace_seconds"`
	AntiZombieSilenceMinutes     int    `json:"voice_anti_zombie_silence_minutes"`
	MemberStartCooldownSeconds   int    `json:"voice_member_start_cooldown_seconds"`
	ExtendStepMinutes            int    `json:"voice_extend_step_minutes"`
	ExtendPriceStars             int    `json:"voice_extend_price_stars"`
	MaxTotalDurationMinutes      int    `json:"voice_max_total_duration_minutes"`
	TicketPriceMin               int    `json:"ticket_price_min"`
	TicketPriceMax               int    `json:"ticket_price_max"`
	FreeDailyRemainingSeconds    *int   `json:"free_daily_remaining_seconds,omitempty"`
	UserPlan                     string `json:"user_plan,omitempty"`
	VoiceProviderMode            string `json:"voice_provider_mode,omitempty"`
}

type VoiceQuota struct {
	PlanTier            string `json:"plan_tier"`
	BaseDurationMinutes int    `json:"base_duration_minutes"`
	MaxParticipants     int    `json:"max_participants"`
	MaxSpeakers         int    `json:"max_speakers"`
}

type StartVoiceInput struct {
	TenantID         string
	GroupID          string
	ActorID          string
	Title            string
	Mode             string
	IsPaid           bool
	TicketPriceStars int
	SupportsStandby  bool
}

type StartVoiceResult struct {
	Room       *store.VoiceRoom  `json:"room"`
	MediaState string            `json:"media_state"`
	Token      *live.TokenResult `json:"token"`
	CanPublish bool              `json:"can_publish"`
}

type JoinVoiceResult struct {
	Room         *store.VoiceRoom         `json:"room"`
	MediaState   string                   `json:"media_state"`
	Token        *live.TokenResult        `json:"token"`
	CanPublish   bool                     `json:"can_publish"`
	Participants []store.VoiceParticipant `json:"participants"`
}

type ActiveVoiceInfo struct {
	Room         *store.VoiceRoom         `json:"room"`
	HasTicket    bool                     `json:"has_ticket"`
	CanManage    bool                     `json:"can_manage"`
	Participants []store.VoiceParticipant `json:"participants,omitempty"`
}
