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
)

// ServiceEvent disiarkan ke layer WebSocket/grup setiap kali status ruang obrolan suara berubah.
type ServiceEvent struct {
	Type         string           `json:"type"`
	Room         *store.VoiceRoom `json:"room"`
	GroupID      string           `json:"group_id"`
	TargetUserID string           `json:"target_user_id,omitempty"`
	HostHandle   string           `json:"host_handle,omitempty"`
	Reason       string           `json:"reason,omitempty"`
	Payload      map[string]any   `json:"payload,omitempty"`
}

// PublicConfig adalah payload konfigurasi dinamis Obrolan Suara untuk klien mobile.
type PublicConfig struct {
	VoiceEnabled                 bool `json:"voice_enabled"`
	PaidVoiceEnabled             bool `json:"paid_voice_enabled"`
	VoiceExtendEnabled           bool `json:"voice_extend_enabled"`
	VoiceExtendAllowParticipants bool `json:"voice_extend_allow_participants"`
	FreeBaseDurationMinutes      int  `json:"voice_free_base_duration_minutes"`
	ProBaseDurationMinutes       int  `json:"voice_pro_base_duration_minutes"`
	FreeMaxParticipants          int  `json:"voice_free_max_participants"`
	ProMaxParticipants           int  `json:"voice_pro_max_participants"`
	ExtendStepMinutes            int  `json:"voice_extend_step_minutes"`
	ExtendPriceStars             int  `json:"voice_extend_price_stars"`
	MaxTotalDurationMinutes      int  `json:"voice_max_total_duration_minutes"`
	TicketPriceMin               int  `json:"ticket_price_min"`
	TicketPriceMax               int  `json:"ticket_price_max"`
}

type VoiceQuota struct {
	PlanTier            string `json:"plan_tier"`
	BaseDurationMinutes int    `json:"base_duration_minutes"`
	MaxParticipants     int    `json:"max_participants"`
}

type StartVoiceInput struct {
	TenantID         string
	GroupID          string
	ActorID          string
	Title            string
	Mode             string
	IsPaid           bool
	TicketPriceStars int
}

type StartVoiceResult struct {
	Room       *store.VoiceRoom `json:"room"`
	Token      live.TokenResult `json:"token"`
	CanPublish bool             `json:"can_publish"`
}

type JoinVoiceResult struct {
	Room         *store.VoiceRoom         `json:"room"`
	Token        live.TokenResult         `json:"token"`
	CanPublish   bool                     `json:"can_publish"`
	Participants []store.VoiceParticipant `json:"participants"`
}

type ActiveVoiceInfo struct {
	Room         *store.VoiceRoom         `json:"room"`
	HasTicket    bool                     `json:"has_ticket"`
	CanManage    bool                     `json:"can_manage"`
	Participants []store.VoiceParticipant `json:"participants,omitempty"`
}
