package push

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func generateTestRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	return key
}

func TestB4_FCM_InvalidArgumentPayloadDoesNotDeleteToken_AndTTLOnCall(t *testing.T) {
	var capturedBody map[string]any
	var respStatus int
	var respBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)
		w.WriteHeader(respStatus)
		_, _ = w.Write([]byte(respBody))
	}))
	defer srv.Close()

	p := &FCMv1PushProvider{
		projectID:      "mock-proj",
		fcmEndpointURL: srv.URL,
		httpClient:     srv.Client(),
		accessToken:    "fake-token",
		tokenExpiry:    time.Now().Add(time.Hour),
		parsedKey:      nil, // diuji di bawah dengan helper atau fake key
	}
	// Buat kunci RSA minimal agar tidak masuk jalur simulasi
	p.parsedKey = generateTestRSAKey(t)

	sub := store.PushSubscription{UserID: "u1", Platform: "android", Endpoint: "valid-token-123"}

	// 1. Call push -> wajib menyertakan android.ttl = "60s"
	respStatus = http.StatusOK
	respBody = `{"name":"projects/mock-proj/messages/1"}`
	callPayload, _ := json.Marshal(NotificationPayload{
		Title:     "Panggilan Masuk",
		Body:      "Alice memanggil",
		Data:      map[string]any{"type": "call_incoming", "room_id": "dm_1", "sdp": "v=0..."},
		Timestamp: time.Now().UnixMilli(),
	})
	if err := p.Send(context.Background(), sub, callPayload); err != nil {
		t.Fatalf("expected success for call push, got %v", err)
	}
	msgMap := capturedBody["message"].(map[string]any)
	androidMap := msgMap["android"].(map[string]any)
	if androidMap["ttl"] != "60s" {
		t.Fatalf("expected android.ttl = 60s for call_incoming, got %v", androidMap["ttl"])
	}

	// 2. INVALID_ARGUMENT karena payload size -> TIDAK boleh return ErrSubscriptionExpired!
	respStatus = http.StatusBadRequest
	respBody = `{"error":{"code":400,"message":"Payload size exceeds 4096 bytes","status":"INVALID_ARGUMENT"}}`
	err := p.Send(context.Background(), sub, callPayload)
	if err == nil {
		t.Fatalf("expected error for 400 payload size")
	}
	if errors.Is(err, ErrSubscriptionExpired) {
		t.Fatalf("CRITICAL BUG: payload-size INVALID_ARGUMENT must NOT return ErrSubscriptionExpired!")
	}

	// 3. INVALID_ARGUMENT karena token invalid -> HARUS return ErrSubscriptionExpired
	respStatus = http.StatusBadRequest
	respBody = `{"error":{"code":400,"message":"The registration token is not a valid FCM registration token","status":"INVALID_ARGUMENT"}}`
	err = p.Send(context.Background(), sub, callPayload)
	if !errors.Is(err, ErrSubscriptionExpired) {
		t.Fatalf("expected ErrSubscriptionExpired for invalid registration token, got %v", err)
	}

	// 4. buildFCMData memotong sdp / encrypted_content bila total data > 3500 byte
	hugeSDP := NotificationPayload{
		Title: "Call",
		Data:  map[string]any{"type": "call_incoming", "sdp": strings.Repeat("a", 3900)},
	}
	built := buildFCMData(hugeSDP)
	if built["sdp"] != "" {
		t.Fatalf("expected oversized sdp to be stripped in buildFCMData")
	}
	hugeMsg := NotificationPayload{
		Title: "Alice",
		Data:  map[string]any{"encrypted_content": strings.Repeat("b", 4000), "sender_public_key": "pub"},
	}
	builtMsg := buildFCMData(hugeMsg)
	if builtMsg["encrypted_content"] != "" || builtMsg["sender_public_key"] != "" {
		t.Fatalf("expected oversized encrypted_content & sender_public_key to be stripped in buildFCMData")
	}
}
