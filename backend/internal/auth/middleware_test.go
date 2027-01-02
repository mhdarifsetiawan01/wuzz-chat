package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestJWTGenerationAndValidation(t *testing.T) {
	token, err := GenerateToken("user-123", "alice", "Alice Wonder")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("failed to validate token: %v", err)
	}

	if claims.UserID != "user-123" || claims.Username != "alice" || claims.DisplayName != "Alice Wonder" {
		t.Errorf("claims mismatch: got %+v", claims)
	}
}

func TestRequireJWTMiddleware(t *testing.T) {
	token, _ := GenerateToken("user-456", "bob", "Bob Builder")

	var extractedUser *UserClaims
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := GetUserFromContext(r.Context())
		if ok {
			extractedUser = claims
		}
		w.WriteHeader(http.StatusOK)
	})

	protectedHandler := RequireJWT()(handler)

	// Test 1: Tanpa token -> 401
	reqNoToken := httptest.NewRequest(http.MethodGet, "/api/protected", nil)
	rr1 := httptest.NewRecorder()
	protectedHandler.ServeHTTP(rr1, reqNoToken)
	if rr1.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 without token, got %d", rr1.Code)
	}

	// Test 2: Dengan valid Bearer token -> 200 & user extracted
	reqWithToken := httptest.NewRequest(http.MethodGet, "/api/protected", nil)
	reqWithToken.Header.Set("Authorization", "Bearer "+token)
	rr2 := httptest.NewRecorder()
	protectedHandler.ServeHTTP(rr2, reqWithToken)
	if rr2.Code != http.StatusOK {
		t.Errorf("expected status 200 with valid token, got %d", rr2.Code)
	}
	if extractedUser == nil || extractedUser.Username != "bob" {
		t.Errorf("expected extracted user bob, got %+v", extractedUser)
	}
}

type policyChecker struct {
	revoked bool
	err     error
}

func (c policyChecker) IsTokenRevoked(string) (bool, error)                 { return c.revoked, c.err }
func (c policyChecker) IsUserRevokedBefore(string, time.Time) (bool, error) { return false, nil }

func TestFeedSessionGuard(t *testing.T) {
	prev := GetTokenChecker()
	t.Cleanup(func() { SetTokenChecker(prev) })
	token, err := GenerateToken("local-user", "tester", "tester")
	if err != nil {
		t.Fatal(err)
	}
	handler := RequireJWT()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		checker TokenRevocationChecker
		want    int
	}{
		{nil, 503}, {policyChecker{err: context.DeadlineExceeded}, 503}, {policyChecker{revoked: true}, 401}, {policyChecker{}, 204},
	} {
		SetTokenChecker(tc.checker)
		for _, route := range [][2]string{{"GET", "/api/feed"}, {"GET", "/api/feed/p/media/0"}, {"GET", "/api/users/profile?id=user&social=1"}, {"PATCH", "/api/auth/me/contact-privacy"}, {"POST", "/api/follows/requests/id"}, {"DELETE", "/api/follows/followers/id?follow_id=row"}, {"POST", "/api/connections/block/id"}, {"POST", "/api/media/signed-upload-url?purpose=feed"}, {"POST", "/api/link-preview"}} {
			r := httptest.NewRequest(route[0], route[1], nil)
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Errorf("%v: status %d, want %d", route, w.Code, tc.want)
			}
		}
	}
}
