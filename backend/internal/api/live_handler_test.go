package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestLiveHandler_FullHTTPFlowAndWebhookAuth(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "live_http.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())
	prov := live.NewMockMediaProvider()
	svc := live.NewService(ls, gs, ps, us, prov)
	h := api.NewLiveHandler(svc)

	creator, _ := us.Register("hl_creator", "Creator", "password123")
	member, _ := us.Register("hl_member", "Member", "password123")
	grp, err := gs.CreateGroup("Grup HTTP Live", "", "", creator.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}

	callAuth := func(fn http.HandlerFunc, req *http.Request, u *store.User) *httptest.ResponseRecorder {
		tok, err := auth.GenerateToken(u.ID, u.Username, u.DisplayName)
		if err != nil {
			t.Fatalf("GenerateToken: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		auth.RequireJWT()(http.HandlerFunc(fn)).ServeHTTP(rec, req)
		return rec
	}

	// 1. GET /api/live/config saat mati -> 200 dengan live_enabled=false
	rec := callAuth(h.HandleConfig, httptest.NewRequest(http.MethodGet, "/api/live/config", nil), member)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET config status = %d, want 200", rec.Code)
	}
	var cfgResp live.PublicConfig
	_ = json.Unmarshal(rec.Body.Bytes(), &cfgResp)
	if cfgResp.LiveEnabled || len(cfgResp.Gifts) != 7 {
		t.Fatalf("config awal tidak sesuai: enabled=%v gifts=%d", cfgResp.LiveEnabled, len(cfgResp.Gifts))
	}

	// Nyalakan live_enabled secara dinamis
	sCfg, _ := ls.GetSettings(ctx)
	sCfg.LiveEnabled = true
	_, _ = ls.UpdateSettings(ctx, "admin_1", sCfg)

	// 2. POST /api/groups/{id}/lives -> 201
	rec = callAuth(h.HandleGroupLives, httptest.NewRequest(http.MethodPost, "/api/groups/"+grp.ID+"/lives", bytes.NewBufferString(`{"title":"Sesi Tanya Jawab"}`)), creator)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST start live = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var started live.StartLiveResult
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	if started.Session == nil || started.Session.ID == "" {
		t.Fatalf("session hilang di response start")
	}

	// 3. POST /api/lives/{id}/join oleh member -> 200
	rec = callAuth(h.HandleLiveAction, httptest.NewRequest(http.MethodPost, "/api/lives/"+started.Session.ID+"/join", nil), member)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST join = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 4. POST /api/lives/{id}/pause -> 200
	rec = callAuth(h.HandleLiveAction, httptest.NewRequest(http.MethodPost, "/api/lives/"+started.Session.ID+"/pause", nil), creator)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST pause = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 5. POST /api/lives/{id}/resume -> 200
	rec = callAuth(h.HandleLiveAction, httptest.NewRequest(http.MethodPost, "/api/lives/"+started.Session.ID+"/resume", nil), creator)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST resume = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 6. Webhook tanpa signature valid -> 401
	rec = httptest.NewRecorder()
	badWh := httptest.NewRequest(http.MethodPost, "/api/webhooks/livekit", bytes.NewBufferString(`{"event":"participant_left"}`))
	badWh.Header.Set("Authorization", "Bearer palsu")
	h.HandleLiveKitWebhook(rec, badWh)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("webhook palsu status = %d, want 401", rec.Code)
	}

	// 7. POST /api/lives/{id}/end -> 200
	rec = callAuth(h.HandleLiveAction, httptest.NewRequest(http.MethodPost, "/api/lives/"+started.Session.ID+"/end", nil), creator)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST end = %d (%s), want 200", rec.Code, rec.Body.String())
	}
}
