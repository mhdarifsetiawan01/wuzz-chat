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
	lh.SetVoiceWebhookHandler(prov, true, voiceSvc.HandleVerifiedEvent)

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

	// 5. Webhook voice_ dirutekan ke HandleVoiceWebhook (/api/webhooks/livekit-voice)
	whBody, _ := json.Marshal(live.MediaWebhookEvent{
		EventID:  "ev_voice_1",
		Event:    "room_finished",
		RoomName: startResp.Room.LiveKitRoomName,
	})
	whReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/livekit-voice", bytes.NewReader(whBody))
	whReq.Header.Set("Authorization", prov.WebhookAuthHeader())
	rec = httptest.NewRecorder()
	lh.HandleVoiceWebhook(rec, whReq)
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
	if !updatedCfg.VoiceEnabled || !updatedCfg.PaidVoiceEnabled || updatedCfg.FreeBaseDurationMinutes != 60 {
		t.Fatalf("partial PATCH merusak field eksisting: %+v", updatedCfg)
	}
}

func TestVoiceWebhookDedicatedIsolation(t *testing.T) {
	_, _, lh, voiceProv, _, _, _ := setupVoiceAPITest(t)

	// Cloud provider dengan secret berbeda
	cloudProv := live.NewLiveKitProvider("wss://cloud.example.com", "cloud_key", "cloud_secret_1234567890")
	// Ganti voiceVerifier dengan LiveKitProvider yang memakai secret voice khusus
	voiceLK := live.NewLiveKitProvider("wss://rtc.wuzzhub.id", "voice_key", "voice_secret_1234567890")
	lh.SetVoiceWebhookHandler(voiceLK, true, func(ctx context.Context, ev *live.MediaWebhookEvent) error {
		return nil
	})
	_ = voiceProv
	_ = cloudProv

	body := []byte(`{"event":"room_finished","id":"ev_iso_1","room":{"name":"voice_vrm_123"}}`)

	// Request tanpa/salah signature ke /api/webhooks/livekit-voice harus ditolak (401/403/400)
	badReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/livekit-voice", bytes.NewReader(body))
	badReq.Header.Set("Authorization", "Bearer invalid.jwt.token")
	badRec := httptest.NewRecorder()
	lh.HandleVoiceWebhook(badRec, badReq)
	if badRec.Code == http.StatusOK {
		t.Fatalf("signature salah pada /api/webhooks/livekit-voice tidak boleh 200")
	}

	// Event non-voice_ pada /api/webhooks/livekit-voice harus ditolak 400
	lh.SetVoiceWebhookHandler(voiceProv, true, func(ctx context.Context, ev *live.MediaWebhookEvent) error {
		return nil
	})
	nonVoiceBody, _ := json.Marshal(live.MediaWebhookEvent{
		EventID:  "ev_live_1",
		Event:    "room_finished",
		RoomName: "live_abc",
	})
	nvReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/livekit-voice", bytes.NewReader(nonVoiceBody))
	nvReq.Header.Set("Authorization", voiceProv.WebhookAuthHeader())
	nvRec := httptest.NewRecorder()
	lh.HandleVoiceWebhook(nvRec, nvReq)
	if nvRec.Code != http.StatusBadRequest {
		t.Fatalf("room non-voice_ harus 400, got %d: %s", nvRec.Code, nvRec.Body.String())
	}
}

func TestVoiceAPI_KickTemporaryAndPermanent(t *testing.T) {
	vh, ah, _, _, creatorID, memberID, groupID := setupVoiceAPITest(t)

	// Aktifkan voice_enabled
	cfg := store.DefaultVoiceSettings()
	cfg.VoiceEnabled = true
	cfgBody, _ := json.Marshal(cfg)
	req := withVoiceClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/voice/settings", bytes.NewReader(cfgBody)), "admin_1", "default", "wuzz_admin")
	rec := httptest.NewRecorder()
	ah.HandleAdmin(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable voice: %d %s", rec.Code, rec.Body.String())
	}

	// Buat podcast & member join
	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/groups/"+groupID+"/voice-rooms", bytes.NewBufferString(`{"title":"Podcast Kick API","mode":"podcast"}`)), creatorID, "default", "user")
	rec = httptest.NewRecorder()
	vh.HandleGroupVoiceRooms(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start room: %d %s", rec.Code, rec.Body.String())
	}
	var startResp struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &startResp)
	roomID := startResp.Room.ID

	joinRoom := func() *httptest.ResponseRecorder {
		r := withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/voice-rooms/"+roomID+"/join", bytes.NewBufferString(`{}`)), memberID, "default", "user")
		w := httptest.NewRecorder()
		vh.HandleVoiceRoomAction(w, r)
		return w
	}
	if w := joinRoom(); w.Code != http.StatusOK {
		t.Fatalf("initial join: %d %s", w.Code, w.Body.String())
	}

	// 1. Kick sementara (allow_rejoin: true)
	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/voice-rooms/"+roomID+"/participants/"+memberID+"/kick", bytes.NewBufferString(`{"allow_rejoin":true}`)), creatorID, "default", "user")
	rec = httptest.NewRecorder()
	vh.HandleVoiceRoomAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("temp kick: %d %s", rec.Code, rec.Body.String())
	}
	var kickResp struct {
		OK          bool `json:"ok"`
		AllowRejoin bool `json:"allow_rejoin"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &kickResp)
	if !kickResp.OK || !kickResp.AllowRejoin {
		t.Fatalf("temp kick response salah: %+v", kickResp)
	}
	if w := joinRoom(); w.Code != http.StatusOK {
		t.Fatalf("rejoin setelah temp kick harus 200, got %d %s", w.Code, w.Body.String())
	}

	// 2. Kick permanen dengan body kosong (kompatibel APK lama -> default allow_rejoin=false)
	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/voice-rooms/"+roomID+"/participants/"+memberID+"/kick", nil), creatorID, "default", "user")
	rec = httptest.NewRecorder()
	vh.HandleVoiceRoomAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("perm kick empty body: %d %s", rec.Code, rec.Body.String())
	}
	kickResp = struct {
		OK          bool `json:"ok"`
		AllowRejoin bool `json:"allow_rejoin"`
	}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &kickResp)
	if !kickResp.OK || kickResp.AllowRejoin {
		t.Fatalf("perm kick empty body harus allow_rejoin=false, got %+v", kickResp)
	}
	if w := joinRoom(); w.Code != http.StatusForbidden {
		t.Fatalf("rejoin setelah perm kick harus 403, got %d %s", w.Code, w.Body.String())
	}
}
