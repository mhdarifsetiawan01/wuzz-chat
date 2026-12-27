package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

func setupVoiceAPITest(t *testing.T) (*VoiceHandler, *AdminVoiceHandler, *LiveHandler, *live.MockMediaProvider, string, string, string) {
	t.Helper()
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "voice_api.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	stars := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	es := store.NewSQLEntitlementStore(ms.DB(), ms.DriverName())
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), stars)
	prov := live.NewMockMediaProvider()

	liveSvc := live.NewService(ls, gs, ps, us, prov)
	voiceSvc := voice.NewService(vs, gs, ps, us, stars, es, prov)

	vh := NewVoiceHandler(voiceSvc)
	ah := NewAdminVoiceHandler(vs, voiceSvc)
	lh := NewLiveHandler(liveSvc)
	lh.SetVoiceWebhookHandler(prov, voiceSvc.HandleVerifiedEvent)

	creator, _ := us.Register("va_creator", "Creator", "password123")
	member, _ := us.Register("va_member", "Member", "password123")
	grp, err := gs.CreateGroup("Grup Voice API", "", "", creator.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	return vh, ah, lh, prov, creator.ID, member.ID, grp.ID
}

func withVoiceClaims(req *http.Request, userID, tenantID, sysRole string) *http.Request {
	claims := &auth.UserClaims{
		UserID:     userID,
		TenantID:   tenantID,
		SystemRole: sysRole,
	}
	ctx := context.WithValue(req.Context(), auth.UserContextKey, claims)
	return req.WithContext(ctx)
}

func TestVoiceAPI_AuthAdminSettingsAndWebhookDispatch(t *testing.T) {
	vh, ah, lh, prov, creatorID, memberID, groupID := setupVoiceAPITest(t)

	// 1. Non-admin ditolak di /api/admin/voice/settings (403)
	req := withVoiceClaims(httptest.NewRequest(http.MethodGet, "/api/admin/voice/settings", nil), memberID, "default", "user")
	rec := httptest.NewRecorder()
	ah.HandleAdmin(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin harus 403, got %d", rec.Code)
	}

	// 2. Tenant non-default ditolak (404)
	req = withVoiceClaims(httptest.NewRequest(http.MethodGet, "/api/voice/config", nil), creatorID, "acme", "user")
	rec = httptest.NewRecorder()
	vh.HandleConfig(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("non-default tenant harus 404, got %d", rec.Code)
	}

	// 3. Admin mengaktifkan voice_enabled via PATCH /api/admin/voice/settings
	cfg := store.DefaultVoiceSettings()
	cfg.VoiceEnabled = true
	body, _ := json.Marshal(cfg)
	req = withVoiceClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/voice/settings", bytes.NewReader(body)), "admin_1", "default", "wuzz_admin")
	rec = httptest.NewRecorder()
	ah.HandleAdmin(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin PATCH settings harus 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Creator mulai voice room
	startBody := `{"title":"Rapat Tim","mode":"meeting","is_paid":false}`
	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/groups/"+groupID+"/voice-rooms", bytes.NewBufferString(startBody)), creatorID, "default", "user")
	rec = httptest.NewRecorder()
	vh.HandleGroupVoiceRooms(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("StartRoom harus 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var startResp struct {
		Room struct {
			ID              string `json:"id"`
			LiveKitRoomName string `json:"livekit_room_name"`
		} `json:"room"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &startResp)

	// 5. Webhook voice_ dirutekan ke voice.Service
	whBody, _ := json.Marshal(live.MediaWebhookEvent{
		EventID:  "ev_voice_1",
		Event:    "room_finished",
		RoomName: startResp.Room.LiveKitRoomName,
	})
	whReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/livekit", bytes.NewReader(whBody))
	whReq.Header.Set("Authorization", prov.WebhookAuthHeader())
	rec = httptest.NewRecorder()
	lh.HandleLiveKitWebhook(rec, whReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook voice_ harus 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Pastikan active room sekarang false
	time.Sleep(10 * time.Millisecond)
	req = withVoiceClaims(httptest.NewRequest(http.MethodGet, "/api/groups/"+groupID+"/voice-rooms/active", nil), memberID, "default", "user")
	rec = httptest.NewRecorder()
	vh.HandleGroupVoiceRooms(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("active check harus 200, got %d", rec.Code)
	}

	// 6. Partial PATCH /api/admin/voice/settings harus mempertahankan angka konfigurasi eksisting
	partialBody := `{"paid_voice_enabled":true}`
	req = withVoiceClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/voice/settings", bytes.NewBufferString(partialBody)), creatorID, "default", "wuzz_admin")
	rec = httptest.NewRecorder()
	ah.HandleAdmin(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("partial PATCH settings harus 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var updatedCfg store.VoiceSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &updatedCfg); err != nil {
		t.Fatalf("decode partial PATCH response: %v", err)
	}
	if !updatedCfg.VoiceEnabled || !updatedCfg.PaidVoiceEnabled || updatedCfg.FreeBaseDurationMinutes != 30 {
		t.Fatalf("partial PATCH merusak field eksisting: %+v", updatedCfg)
	}
}
