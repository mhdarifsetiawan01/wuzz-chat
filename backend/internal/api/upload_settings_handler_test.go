package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestUploadSettingsHandler_RBACAndDynamicUpdate(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", "file:upload_settings_api_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	userStore := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	adminUser, _ := userStore.Register("admin_up_test", "Admin Up", "Secret123!")
	modUser, _ := userStore.Register("mod_up_test", "Mod Up", "Secret123!")
	regUser, _ := userStore.Register("user_up_test", "User Up", "Secret123!")
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_admin' WHERE id = ?`, adminUser.ID)
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_moderator' WHERE id = ?`, modUser.ID)

	modStore, err := store.NewSQLModerationStore(ms.DB(), ms.DriverName())
	if err != nil {
		t.Fatalf("NewSQLModerationStore: %v", err)
	}
	rolePolicy := authz.NewRolePolicy(modStore)
	settingsStore := store.NewUploadSettingsStore(ms.DB(), ms.DriverName())
	tickets := store.NewUploadTicketStore(ms.DB(), ms.DriverName())
	tickets.RecordSized(context.Background(), "https://media.test/a.jpg", "default", regUser.ID, "feed", 5120)

	h := NewUploadSettingsHandler(settingsStore, tickets, rolePolicy)

	withUser := func(req *http.Request, u *store.User, role string) *http.Request {
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:     u.ID,
			Username:   u.Username,
			SystemRole: role,
		})
		return req.WithContext(ctx)
	}

	// Non-admin ditolak 403
	for _, tc := range []struct {
		u    *store.User
		role string
	}{
		{regUser, "user"},
		{modUser, "wuzz_moderator"},
	} {
		rec := httptest.NewRecorder()
		h.Handle(rec, withUser(httptest.NewRequest(http.MethodGet, "/api/admin/upload-settings", nil), tc.u, tc.role))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("role=%s expected 403, got %d", tc.role, rec.Code)
		}
	}

	// Admin GET sukses + usage_24h
	recGet := httptest.NewRecorder()
	h.Handle(recGet, withUser(httptest.NewRequest(http.MethodGet, "/api/admin/upload-settings", nil), adminUser, "wuzz_admin"))
	if recGet.Code != http.StatusOK {
		t.Fatalf("admin GET expected 200, got %d: %s", recGet.Code, recGet.Body.String())
	}
	var payload struct {
		Settings store.UploadSettings `json:"settings"`
		Usage24h struct {
			TotalFiles  int   `json:"total_files"`
			TotalBytes  int64 `json:"total_bytes"`
			ActiveUsers int   `json:"active_users"`
		} `json:"usage_24h"`
	}
	if err := json.Unmarshal(recGet.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if payload.Settings.DailyMaxFiles != 100 || payload.Settings.DailyMaxMB != 250 || !payload.Settings.BlockAPKUploads {
		t.Fatalf("unexpected defaults: %+v", payload.Settings)
	}
	if payload.Usage24h.TotalFiles != 1 || payload.Usage24h.TotalBytes != 5120 || payload.Usage24h.ActiveUsers != 1 {
		t.Fatalf("unexpected usage_24h: %+v", payload.Usage24h)
	}

	// Admin PUT nilai tidak valid -> 400
	badBody, _ := json.Marshal(map[string]any{"daily_quota_enabled": true, "daily_max_files": -5, "daily_max_mb": 100})
	recBad := httptest.NewRecorder()
	h.Handle(recBad, withUser(httptest.NewRequest(http.MethodPut, "/api/admin/upload-settings", bytes.NewReader(badBody)), adminUser, "wuzz_admin"))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative daily_max_files, got %d", recBad.Code)
	}

	// Admin PUT sukses (matikan kuota + izinkan APK)
	okBody, _ := json.Marshal(map[string]any{
		"daily_quota_enabled": false,
		"daily_max_files":     0,
		"daily_max_mb":        0,
		"exempt_admin":        true,
		"block_apk_uploads":   false,
	})
	recPut := httptest.NewRecorder()
	h.Handle(recPut, withUser(httptest.NewRequest(http.MethodPut, "/api/admin/upload-settings", bytes.NewReader(okBody)), adminUser, "wuzz_admin"))
	if recPut.Code != http.StatusOK {
		t.Fatalf("admin PUT expected 200, got %d: %s", recPut.Code, recPut.Body.String())
	}
}
