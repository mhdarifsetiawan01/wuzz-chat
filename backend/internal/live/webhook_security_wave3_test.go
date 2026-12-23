package live

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestWave3_LiveKitWebhookRequiresExpAndDedupesReplay(t *testing.T) {
	p := NewLiveKitProvider("wss://live.example.com", "key123", "secret1234567890")
	body := []byte(`{"id":"evt_1","event":"participant_joined","room":{"name":"wuzz_live_1","numParticipants":2},"participant":{"identity":"u1"}}`)
	sum := sha256.Sum256(body)
	hash := base64.StdEncoding.EncodeToString(sum[:])

	// 1. Token tanpa exp wajib ditolak.
	tokNoExp, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":    "key123",
		"sha256": hash,
	}).SignedString([]byte("secret1234567890"))
	if err != nil {
		t.Fatalf("sign tokNoExp: %v", err)
	}
	if _, err := p.VerifyWebhook("Bearer "+tokNoExp, body); err == nil {
		t.Fatalf("webhook JWT tanpa exp wajib ditolak")
	}

	// 2. Token dengan exp valid diterima & EventID terekstrak.
	tokValid, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":    "key123",
		"sha256": hash,
		"exp":    time.Now().Add(time.Minute).Unix(),
	}).SignedString([]byte("secret1234567890"))
	if err != nil {
		t.Fatalf("sign tokValid: %v", err)
	}
	ev, err := p.VerifyWebhook("Bearer "+tokValid, body)
	if err != nil || ev == nil || ev.EventID != "evt_1" {
		t.Fatalf("webhook JWT valid harus lolos dengan EventID=evt_1, got ev=%+v err=%v", ev, err)
	}

	// 3. Anti-replay pada Service.
	svc := NewService(nil, nil, nil, nil, p)
	if svc.isDuplicateWebhookEvent("evt_1") {
		t.Fatalf("event pertama tidak boleh dianggap duplikat")
	}
	if !svc.isDuplicateWebhookEvent("evt_1") {
		t.Fatalf("event ulang evt_1 wajib terdeteksi duplikat (anti-replay)")
	}
}
