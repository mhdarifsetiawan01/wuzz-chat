package live_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/bms-del112/wuzz-chat/internal/live"
)

func TestLiveKitProvider_IssueTokenAndGrants(t *testing.T) {
	p := live.NewLiveKitProvider("wss://demo.livekit.cloud", "APIKey123", "SuperSecretKeyForLiveKitTesting123456")
	if !p.Configured() {
		t.Fatalf("provider harus terkonfigurasi")
	}

	res, err := p.IssueToken(context.Background(), live.TokenRequest{
		RoomName:     "wuzz_live_abc",
		Identity:     "usr_viewer_1",
		DisplayName:  "Budi",
		CanPublish:   false,
		CanSubscribe: true,
		TTL:          15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if res.WSURL != "wss://demo.livekit.cloud" || res.AccessToken == "" {
		t.Fatalf("hasil token tidak valid: %+v", res)
	}

	// Verifikasi JWT claims sesuai spesifikasi LiveKit
	parsed, err := jwt.Parse(res.AccessToken, func(tok *jwt.Token) (any, error) {
		return []byte("SuperSecretKeyForLiveKitTesting123456"), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("token JWT tidak valid: %v", err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("claims bukan MapClaims")
	}
	if claims["iss"] != "APIKey123" || claims["sub"] != "usr_viewer_1" || claims["name"] != "Budi" {
		t.Fatalf("claims dasar salah: %+v", claims)
	}
	vid, ok := claims["video"].(map[string]any)
	if !ok {
		t.Fatalf("claim video hilang: %+v", claims)
	}
	if vid["room"] != "wuzz_live_abc" || vid["roomJoin"] != true || vid["canPublish"] != false || vid["canSubscribe"] != true {
		t.Fatalf("video grant salah: %+v", vid)
	}
}

func TestLiveKitProvider_TwirpRoomLifecycle(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		calls = append(calls, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	p := live.NewLiveKitProvider(wsURL, "APIKey123", "SuperSecretKeyForLiveKitTesting123456")

	ctx := context.Background()
	if err := p.EnsureRoom(ctx, "room_1", live.RoomOptions{MaxParticipants: 25, EmptyTimeoutSeconds: 120}); err != nil {
		t.Fatalf("EnsureRoom: %v", err)
	}
	if err := p.UpdateParticipantPermissions(ctx, "room_1", "usr_guest", true); err != nil {
		t.Fatalf("UpdateParticipantPermissions: %v", err)
	}
	if err := p.RemoveParticipant(ctx, "room_1", "usr_bad"); err != nil {
		t.Fatalf("RemoveParticipant: %v", err)
	}
	if err := p.DeleteRoom(ctx, "room_1"); err != nil {
		t.Fatalf("DeleteRoom: %v", err)
	}

	want := []string{
		"/twirp/livekit.RoomService/CreateRoom",
		"/twirp/livekit.RoomService/UpdateParticipant",
		"/twirp/livekit.RoomService/RemoveParticipant",
		"/twirp/livekit.RoomService/DeleteRoom",
	}
	if len(calls) != len(want) {
		t.Fatalf("jumlah panggilan Twirp = %d, want %d (%v)", len(calls), len(want), calls)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call[%d] = %s, want %s", i, calls[i], want[i])
		}
	}
}

func TestLiveKitProvider_VerifyWebhookValidAndTampered(t *testing.T) {
	const key = "APIKeyWebhook"
	const secret = "WebhookSecretTesting1234567890"
	p := live.NewLiveKitProvider("wss://demo.livekit.cloud", key, secret)

	body, _ := json.Marshal(map[string]any{
		"event":       "participant_left",
		"room":        map[string]any{"name": "wuzz_live_9", "num_participants": 3},
		"participant": map[string]any{"identity": "usr_host"},
	})
	sum := sha256.Sum256(body)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":    key,
		"nbf":    time.Now().Add(-time.Minute).Unix(),
		"exp":    time.Now().Add(5 * time.Minute).Unix(),
		"sha256": base64.StdEncoding.EncodeToString(sum[:]),
	})
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign webhook token: %v", err)
	}

	ev, err := p.VerifyWebhook("Bearer "+signed, body)
	if err != nil {
		t.Fatalf("VerifyWebhook valid gagal: %v", err)
	}
	if ev.Event != "participant_left" || ev.RoomName != "wuzz_live_9" || ev.ParticipantIdentity != "usr_host" || ev.NumParticipants != 3 {
		t.Fatalf("event webhook tidak sesuai: %+v", ev)
	}

	// Body diubah -> harus ditolak!
	tampered := append([]byte{}, body...)
	tampered = append(tampered, ' ')
	if _, err := p.VerifyWebhook("Bearer "+signed, tampered); err == nil {
		t.Fatalf("webhook dengan body yang dimodifikasi harus ditolak")
	}

	// Signature salah -> harus ditolak!
	if _, err := p.VerifyWebhook("Bearer invalid.token.here", body); err == nil {
		t.Fatalf("webhook dengan token palsu harus ditolak")
	}
}

func TestLiveKitProvider_VerifyWebhookCamelCaseProtoJSON(t *testing.T) {
	const key = "APIKeyWebhookCamel"
	const secret = "WebhookSecretCamelTesting1234567890"
	p := live.NewLiveKitProvider("wss://demo.livekit.cloud", key, secret)

	// LiveKit Cloud mengirim webhook ProtoJSON dengan field camelCase ("numParticipants").
	body, _ := json.Marshal(map[string]any{
		"event":       "participant_joined",
		"room":        map[string]any{"name": "wuzz_live_camel", "numParticipants": 4},
		"participant": map[string]any{"identity": "usr_viewer_2"},
	})
	sum := sha256.Sum256(body)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":    key,
		"nbf":    time.Now().Add(-time.Minute).Unix(),
		"exp":    time.Now().Add(5 * time.Minute).Unix(),
		"sha256": base64.StdEncoding.EncodeToString(sum[:]),
	})
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign webhook token: %v", err)
	}

	ev, err := p.VerifyWebhook("Bearer "+signed, body)
	if err != nil {
		t.Fatalf("VerifyWebhook camelCase gagal: %v", err)
	}
	if ev.Event != "participant_joined" || ev.RoomName != "wuzz_live_camel" || ev.ParticipantIdentity != "usr_viewer_2" || ev.NumParticipants != 4 {
		t.Fatalf("event webhook camelCase tidak sesuai: %+v (want NumParticipants=4)", ev)
	}
}

func TestLiveKitProvider_UpdateParticipantPermissionsWithSourcesUppercaseTwirp(t *testing.T) {
	var payloads []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode twirp body: %v", err)
		}
		payloads = append(payloads, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	p := live.NewLiveKitProvider(wsURL, "APIKey123", "SuperSecretKeyForLiveKitTesting123456")

	if err := p.UpdateParticipantPermissionsWithSources(context.Background(), "voice_vrm_1", "u1", true, []string{"microphone"}); err != nil {
		t.Fatalf("allow publish: %v", err)
	}
	if err := p.UpdateParticipantPermissionsWithSources(context.Background(), "voice_vrm_1", "u1", false, []string{"microphone"}); err != nil {
		t.Fatalf("revoke publish: %v", err)
	}
	if len(payloads) != 2 {
		t.Fatalf("expected 2 twirp payloads, got %d", len(payloads))
	}
	permAllow := payloads[0]["permission"].(map[string]any)
	srcs, ok := permAllow["can_publish_sources"].([]any)
	if !ok || len(srcs) != 1 || srcs[0] != "MICROPHONE" {
		t.Fatalf("Twirp can_publish_sources harus UPPERCASE [MICROPHONE], got %#v", permAllow["can_publish_sources"])
	}
	permRevoke := payloads[1]["permission"].(map[string]any)
	if _, exists := permRevoke["can_publish_sources"]; exists {
		t.Fatalf("Twirp can_publish_sources tidak boleh dikirim saat can_publish=false, got %#v", permRevoke)
	}
}
