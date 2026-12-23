package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type stubTransferStore struct {
	sessions map[string]string
}

func (s *stubTransferStore) CreateTransferSession(userID, token, bundle string, ttl time.Duration) error {
	s.sessions[token] = userID
	return nil
}
func (s *stubTransferStore) ConsumeTransferSession(token, userID, deviceID string) (string, error) {
	owner, ok := s.sessions[token]
	if !ok {
		return "", store.ErrTransferNotFound
	}
	if owner != userID {
		return "", store.ErrTransferUnauthorized
	}
	return "bundle-ok", nil
}
func (s *stubTransferStore) CleanupExpiredSessions() (int64, error) { return 0, nil }

func TestTransferHandler_SecurityHardening(t *testing.T) {
	ts := &stubTransferStore{sessions: map[string]string{"valid-token-0123456789": "owner-1"}}
	h := NewTransferHandler(ts)

	makeReq := func(method, body, userID, devID string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/users/transfer", bytes.NewBufferString(body))
		r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:   userID,
			DeviceID: devID,
		}))
		w := httptest.NewRecorder()
		if body == "" || bytes.Contains([]byte(body), []byte("encrypted_bundle")) {
			h.CreateSession(w, r)
		} else {
			h.ConsumeSession(w, r)
		}
		return w
	}

	// 1. Uniform 404 for both missing token and unauthorized owner
	wMissing := makeReq(http.MethodPost, `{"session_token":"nonexistent-token-123456"}`, "attacker", "dev-a")
	wOther := makeReq(http.MethodPost, `{"session_token":"valid-token-0123456789"}`, "attacker", "dev-a")
	if wMissing.Code != http.StatusNotFound || wOther.Code != http.StatusNotFound {
		t.Fatalf("expected uniform 404, got missing=%d other=%d", wMissing.Code, wOther.Code)
	}
	if wMissing.Body.String() != wOther.Body.String() {
		t.Fatalf("expected identical body to avoid oracle: %q vs %q", wMissing.Body.String(), wOther.Body.String())
	}

	// 2. Device mismatch rejected 403
	wDev := makeReq(http.MethodPost, `{"session_token":"valid-token-0123456789","device_id":"dev-evil"}`, "owner-1", "dev-real")
	if wDev.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on device_id mismatch, got %d", wDev.Code)
	}

	// 3. Invalid token charset rejected 400
	wBad := makeReq(http.MethodPost, `{"session_token":"bad token with spaces!!","encrypted_bundle":"abc"}`, "owner-1", "dev-real")
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid token charset, got %d", wBad.Code)
	}

	// 4. Empty session_token generated server-side
	wGen := makeReq(http.MethodPost, `{"encrypted_bundle":"abc"}`, "owner-1", "dev-real")
	if wGen.Code != http.StatusCreated {
		t.Fatalf("expected 201 on server-generated token, got %d %s", wGen.Code, wGen.Body.String())
	}
}
