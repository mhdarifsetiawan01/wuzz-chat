package live

import (
	"context"
	"errors"
	"time"
)

var (
	ErrProviderNotConfigured = errors.New("media provider live streaming belum dikonfigurasi")
	ErrWebhookUnauthorized   = errors.New("tanda tangan webhook media tidak valid")
)

// RoomOptions adalah opsi pembuatan room pada penyedia media SFU.
type RoomOptions struct {
	MaxParticipants     int
	EmptyTimeoutSeconds int
}

// TokenRequest mendefinisikan hak akses peserta yang diterbitkan oleh backend secara fail-closed.
type TokenRequest struct {
	RoomName          string
	Identity          string
	DisplayName       string
	CanPublish        bool
	CanSubscribe      bool
	CanPublishSources []string
	TTL               time.Duration
}

// TokenResult adalah kredensial dinamis yang dikirim ke klien mobile (tidak ada URL/Key hardcoded di APK).
type TokenResult struct {
	Provider    string    `json:"provider"`
	WSURL       string    `json:"ws_url"`
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// VideoProfile dikirim dinamis dari live_settings ke klien saat mulai/gabung Live.
type VideoProfile struct {
	MaxResolution  string `json:"max_resolution"`
	MaxBitrateKbps int    `json:"max_bitrate_kbps"`
	MaxFPS         int    `json:"max_fps"`
}

// MediaWebhookEvent adalah representasi netral vendor dari event webhook SFU.
type MediaWebhookEvent struct {
	EventID             string
	Event               string
	RoomName            string
	ParticipantIdentity string
	NumParticipants     int
}

// LiveMediaProvider memisahkan Control Plane WuzzChat dari Media Plane (LiveKit Cloud / Self-Hosted VPS / Mock).
type LiveMediaProvider interface {
	Name() string
	Configured() bool
	EnsureRoom(ctx context.Context, roomName string, opts RoomOptions) error
	DeleteRoom(ctx context.Context, roomName string) error
	IssueToken(ctx context.Context, req TokenRequest) (TokenResult, error)
	UpdateParticipantPermissions(ctx context.Context, roomName, identity string, canPublish bool) error
	RemoveParticipant(ctx context.Context, roomName, identity string) error
	VerifyWebhook(authHeader string, body []byte) (*MediaWebhookEvent, error)
}

// AudioPermissionProvider adalah ekstensi opsional untuk membatasi sumber publikasi media (mis. audio-only ["microphone"]).
type AudioPermissionProvider interface {
	UpdateParticipantPermissionsWithSources(ctx context.Context, roomName, identity string, canPublish bool, sources []string) error
}
