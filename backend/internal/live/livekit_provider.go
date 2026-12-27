package live

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// LiveKitProvider mengimplementasikan LiveMediaProvider menggunakan protokol standar LiveKit
// (JWT HS256 + Twirp RoomService JSON + Webhook SHA-256).
// 100% kompatibel antara LiveKit Cloud (Opsi 1) dan Self-Hosted LiveKit VPS (Opsi 2) cukup lewat ganti env.
type LiveKitProvider struct {
	wsURL      string
	httpBase   string
	apiKey     string
	apiSecret  string
	httpClient *http.Client
	now        func() time.Time
}

func NewLiveKitProvider(wsURL, apiKey, apiSecret string) *LiveKitProvider {
	cleanWS := strings.TrimRight(strings.TrimSpace(wsURL), "/")
	httpBase := cleanWS
	if strings.HasPrefix(httpBase, "wss://") {
		httpBase = "https://" + strings.TrimPrefix(httpBase, "wss://")
	} else if strings.HasPrefix(httpBase, "ws://") {
		httpBase = "http://" + strings.TrimPrefix(httpBase, "ws://")
	}
	return &LiveKitProvider{
		wsURL:      cleanWS,
		httpBase:   httpBase,
		apiKey:     strings.TrimSpace(apiKey),
		apiSecret:  strings.TrimSpace(apiSecret),
		httpClient: &http.Client{Timeout: 10 * time.Second},
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (p *LiveKitProvider) Name() string { return "livekit" }

func (p *LiveKitProvider) Configured() bool {
	return p.wsURL != "" && p.apiKey != "" && p.apiSecret != ""
}

func (p *LiveKitProvider) signServerToken(roomName string) (string, error) {
	now := p.now()
	claims := jwt.MapClaims{
		"iss": p.apiKey,
		"nbf": now.Add(-10 * time.Second).Unix(),
		"exp": now.Add(2 * time.Minute).Unix(),
		"video": map[string]any{
			"roomCreate": true,
			"roomAdmin":  true,
			"room":       roomName,
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(p.apiSecret))
}

func (p *LiveKitProvider) callTwirp(ctx context.Context, method, roomName string, payload any) error {
	if !p.Configured() {
		return ErrProviderNotConfigured
	}
	serverToken, err := p.signServerToken(roomName)
	if err != nil {
		return fmt.Errorf("livekit sign server token: %w", err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := p.httpBase + "/twirp/livekit.RoomService/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+serverToken)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("livekit %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		// Kuras sisa body respons agar koneksi HTTP/2 & Keep-Alive ke LiveKit selalu dipakai ulang.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
		return nil
	}
	// DeleteRoom / RemoveParticipant bersifat idempoten bila room/peserta sudah hilang.
	if resp.StatusCode == http.StatusNotFound && (method == "DeleteRoom" || method == "RemoveParticipant") {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
		return nil
	}
	bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("livekit %s status %d: %s", method, resp.StatusCode, strings.TrimSpace(string(bodySnippet)))
}

func (p *LiveKitProvider) EnsureRoom(ctx context.Context, roomName string, opts RoomOptions) error {
	maxP := opts.MaxParticipants
	if maxP <= 0 {
		maxP = 25
	}
	emptyTimeout := opts.EmptyTimeoutSeconds
	if emptyTimeout <= 0 {
		emptyTimeout = 180
	}
	return p.callTwirp(ctx, "CreateRoom", roomName, map[string]any{
		"name":             roomName,
		"max_participants": maxP,
		"empty_timeout":    emptyTimeout,
	})
}

func (p *LiveKitProvider) DeleteRoom(ctx context.Context, roomName string) error {
	return p.callTwirp(ctx, "DeleteRoom", roomName, map[string]any{
		"room": roomName,
	})
}

func (p *LiveKitProvider) IssueToken(_ context.Context, req TokenRequest) (TokenResult, error) {
	if !p.Configured() {
		return TokenResult{}, ErrProviderNotConfigured
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	now := p.now()
	exp := now.Add(ttl)
	videoClaims := map[string]any{
		"roomJoin":       true,
		"room":           req.RoomName,
		"canPublish":     req.CanPublish,
		"canSubscribe":   req.CanSubscribe,
		"canPublishData": false,
	}
	if len(req.CanPublishSources) > 0 {
		videoClaims["canPublishSources"] = req.CanPublishSources
	}
	claims := jwt.MapClaims{
		"iss":   p.apiKey,
		"sub":   req.Identity,
		"name":  req.DisplayName,
		"nbf":   now.Add(-10 * time.Second).Unix(),
		"exp":   exp.Unix(),
		"video": videoClaims,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(p.apiSecret))
	if err != nil {
		return TokenResult{}, fmt.Errorf("livekit sign client token: %w", err)
	}
	return TokenResult{
		Provider:    p.Name(),
		WSURL:       p.wsURL,
		AccessToken: signed,
		ExpiresAt:   exp,
	}, nil
}

func (p *LiveKitProvider) UpdateParticipantPermissions(ctx context.Context, roomName, identity string, canPublish bool) error {
	return p.callTwirp(ctx, "UpdateParticipant", roomName, map[string]any{
		"room":     roomName,
		"identity": identity,
		"permission": map[string]any{
			"can_subscribe":    true,
			"can_publish":      canPublish,
			"can_publish_data": false,
		},
	})
}

func (p *LiveKitProvider) UpdateParticipantPermissionsWithSources(ctx context.Context, roomName, identity string, canPublish bool, sources []string) error {
	perm := map[string]any{
		"can_subscribe":    true,
		"can_publish":      canPublish,
		"can_publish_data": false,
	}
	if canPublish && len(sources) > 0 {
		// LiveKit Twirp ProtoJSON expects TrackSource enum names in UPPERCASE (e.g. "MICROPHONE"),
		// whereas JWT VideoGrant uses lowercase ("microphone").
		twirpSources := make([]string, 0, len(sources))
		for _, src := range sources {
			s := strings.ToUpper(strings.TrimSpace(src))
			if s != "" {
				twirpSources = append(twirpSources, s)
			}
		}
		if len(twirpSources) > 0 {
			perm["can_publish_sources"] = twirpSources
		}
	}
	return p.callTwirp(ctx, "UpdateParticipant", roomName, map[string]any{
		"room":       roomName,
		"identity":   identity,
		"permission": perm,
	})
}

func (p *LiveKitProvider) RemoveParticipant(ctx context.Context, roomName, identity string) error {
	return p.callTwirp(ctx, "RemoveParticipant", roomName, map[string]any{
		"room":     roomName,
		"identity": identity,
	})
}

func (p *LiveKitProvider) VerifyWebhook(authHeader string, body []byte) (*MediaWebhookEvent, error) {
	if !p.Configured() {
		return nil, ErrProviderNotConfigured
	}
	rawTok := strings.TrimSpace(authHeader)
	if strings.HasPrefix(strings.ToLower(rawTok), "bearer ") {
		rawTok = strings.TrimSpace(rawTok[7:])
	}
	if rawTok == "" {
		return nil, ErrWebhookUnauthorized
	}

	parsed, err := jwt.Parse(rawTok, func(tok *jwt.Token) (any, error) {
		if _, ok := tok.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrWebhookUnauthorized
		}
		return []byte(p.apiSecret), nil
	}, jwt.WithExpirationRequired())
	if err != nil || !parsed.Valid {
		return nil, ErrWebhookUnauthorized
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrWebhookUnauthorized
	}
	iss, _ := claims["iss"].(string)
	if subtle.ConstantTimeCompare([]byte(iss), []byte(p.apiKey)) != 1 {
		return nil, ErrWebhookUnauthorized
	}
	gotHash, _ := claims["sha256"].(string)
	sum := sha256.Sum256(body)
	wantHash := base64.StdEncoding.EncodeToString(sum[:])
	if gotHash == "" || subtle.ConstantTimeCompare([]byte(gotHash), []byte(wantHash)) != 1 {
		return nil, ErrWebhookUnauthorized
	}

	var payload struct {
		ID    string `json:"id"`
		Event string `json:"event"`
		Room  struct {
			Name                 string `json:"name"`
			NumParticipantsCamel int    `json:"numParticipants"`
			NumParticipantsSnake int    `json:"num_participants"`
		} `json:"room"`
		Participant struct {
			Identity string `json:"identity"`
		} `json:"participant"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("webhook payload invalid: %w", err)
	}
	numParticipants := payload.Room.NumParticipantsCamel
	if numParticipants == 0 {
		numParticipants = payload.Room.NumParticipantsSnake
	}
	eventID := strings.TrimSpace(payload.ID)
	if eventID == "" {
		eventID = gotHash
	}
	return &MediaWebhookEvent{
		EventID:             eventID,
		Event:               payload.Event,
		RoomName:            payload.Room.Name,
		ParticipantIdentity: payload.Participant.Identity,
		NumParticipants:     numParticipants,
	}, nil
}
