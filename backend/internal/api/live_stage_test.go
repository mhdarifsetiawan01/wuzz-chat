package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestLiveStageModerationAndMonetizationHTTP(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "live_stage.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	ss := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	prov := live.NewMockMediaProvider()
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)

	ls.SetClock(func() time.Time { return now })
	ss.SetClock(func() time.Time { return now })
	svc := live.NewService(ls, gs, ps, us, prov)
	svc.SetClock(func() time.Time { return now })
	var events []live.ServiceEvent
	svc.SetEventHook(func(ev live.ServiceEvent) {
		events = append(events, ev)
	})
	h := api.NewLiveHandler(svc)

	mk := func(u string) *store.User {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr
	}
	creator := mk("st_creator")
	v1 := mk("st_v1")
	v2 := mk("st_v2")
	v3 := mk("st_v3")
	v4 := mk("st_v4")

	grp, err := gs.CreateGroup("Grup Stage Live", "", "", creator.ID, "", false, []string{v1.ID, v2.ID, v3.ID, v4.ID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}

	// Aktifkan seluruh sakelar Live & monetisasi untuk pengujian Fase 2
	cfg, _ := ls.GetSettings(ctx)
	cfg.LiveEnabled = true
	cfg.PaidLiveEnabled = true
	cfg.LiveGiftsEnabled = true
	cfg.PausedSlotPurchaseEnabled = true
	cfg.MaxStageGuests = 3
	_, _ = ls.UpdateSettings(ctx, "admin_1", cfg)

	// Beri saldo Star ke penonton & creator
	for i, u := range []*store.User{creator, v1, v2, v3, v4} {
		_, err := ss.TestGrant(ctx, "default", "admin_1", u.ID, 500, "uji", "grant_"+u.ID+string(rune('0'+i)))
		if err != nil {
			t.Fatalf("TestGrant: %v", err)
		}
	}

	callAuth := func(fn http.HandlerFunc, method, path, body string, u *store.User, idem string) *httptest.ResponseRecorder {
		tok, err := auth.GenerateToken(u.ID, u.Username, u.DisplayName)
		if err != nil {
			t.Fatalf("GenerateToken: %v", err)
		}
		var reqBody *bytes.Buffer
		if body != "" {
			reqBody = bytes.NewBufferString(body)
		} else {
			reqBody = bytes.NewBuffer(nil)
		}
		req := httptest.NewRequest(method, path, reqBody)
		req.Header.Set("Authorization", "Bearer "+tok)
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		rec := httptest.NewRecorder()
		auth.RequireJWT()(http.HandlerFunc(fn)).ServeHTTP(rec, req)
		return rec
	}

	// 1. Creator mulai Live Berbayar 25 Star
	rec := callAuth(h.HandleGroupLives, http.MethodPost, "/api/groups/"+grp.ID+"/lives", `{"title":"Sesi Panggung & Gift","is_paid":true,"ticket_price_stars":25}`, creator, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start paid live = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var started live.StartLiveResult
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	liveID := started.Session.ID

	// 2. Penonton tanpa tiket ditolak 402 saat join
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/join", "", v1, "")
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("join tanpa tiket = %d, want 402", rec.Code)
	}

	// 3. Beli tiket tanpa Idempotency-Key ditolak 400; dengan key -> 200
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/ticket", "", v1, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ticket tanpa key = %d, want 400", rec.Code)
	}
	for _, u := range []*store.User{v1, v2, v3, v4} {
		rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/ticket", "", u, "tk_"+u.ID)
		if rec.Code != http.StatusOK {
			t.Fatalf("ticket %s = %d (%s), want 200", u.Username, rec.Code, rec.Body.String())
		}
	}

	// 4. Kirim Gift Star -> 200 dan memicu event live_gift_sent
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/gifts", `{"gift_code":"rocket","quantity":1}`, v1, "gf_v1_1")
	if rec.Code != http.StatusOK {
		t.Fatalf("send gift = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	foundGiftEv := false
	for _, ev := range events {
		if ev.Type == live.EventLiveGiftSent && ev.Payload != nil && ev.Payload["gift_code"] == "rocket" {
			foundGiftEv = true
		}
	}
	if !foundGiftEv {
		t.Fatalf("event live_gift_sent tidak terpancar")
	}

	// 5. Beli slot paused tambahan via HTTP -> 200
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/slots/purchase", `{"quantity":1}`, creator, "slot_http_1")
	if rec.Code != http.StatusOK {
		t.Fatalf("purchase slot = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 6. Penonton v1..v4 mengajukan naik panggung; pengajuan kedua dalam 15 detik terkena cooldown 429
	for _, u := range []*store.User{v1, v2, v3, v4} {
		rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/request", "", u, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("stage/request %s = %d (%s), want 200", u.Username, rec.Code, rec.Body.String())
		}
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/request", "", v1, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("stage/request cooldown harus 429, got %d", rec.Code)
	}

	// Non-Host tidak boleh approve panggung (403)
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+v2.ID, `{"action":"approve"}`, v1, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-host approve harus 403, got %d", rec.Code)
	}

	// Host menyetujui v1, v2, v3 (batas max_stage_guests = 3) -> 200
	for _, u := range []*store.User{v1, v2, v3} {
		rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+u.ID, `{"action":"approve"}`, creator, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("approve %s = %d (%s), want 200", u.Username, rec.Code, rec.Body.String())
		}
	}

	// Tamu ke-4 (v4) melebihi max_stage_guests=3 -> ditolak 409 live_stage_full
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+v4.ID, `{"action":"approve"}`, creator, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("tamu ke-4 harus ditolak 409, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Tamu on_stage (v1) saat join/refresh token mendapat can_publish=true
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/join", "", v1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("join v1 on_stage = %d", rec.Code)
	}
	var joinV1 live.StartLiveResult
	_ = json.Unmarshal(rec.Body.Bytes(), &joinV1)
	if !joinV1.CanPublish {
		t.Fatalf("tamu on_stage harus mendapat can_publish=true")
	}

	// Host mute & remove v1 -> v4 kini bisa masuk panggung
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+v1.ID, `{"action":"mute"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("mute v1 = %d", rec.Code)
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+v1.ID, `{"action":"remove"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove v1 = %d", rec.Code)
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/stage/"+v4.ID, `{"action":"approve"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("approve v4 setelah slot kosong = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 7. Moderasi Host: non-host ditolak 403; mute_chat memblokir ValidateLiveChatMessage; unmute mengizinkan kembali
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/moderate/"+v2.ID, `{"action":"mute_chat"}`, v1, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-host moderate harus 403, got %d", rec.Code)
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/moderate/"+v2.ID, `{"action":"mute_chat"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("mute_chat = %d", rec.Code)
	}
	if _, err := svc.ValidateLiveChatMessage(ctx, liveID, v2.ID, "default", "halo"); !errors.Is(err, store.ErrLiveChatMuted) {
		t.Fatalf("penonton di-mute harus ErrLiveChatMuted, got: %v", err)
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/moderate/"+v2.ID, `{"action":"unmute_chat"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unmute_chat = %d", rec.Code)
	}

	// Rate limit live chat: 5 pesan dalam 10 detik lolos, pesan ke-6 terkena ErrLiveRateLimited; panjang > 300 dipotong
	longText := strings.Repeat("a", 350)
	resChat, err := svc.ValidateLiveChatMessage(ctx, liveID, v2.ID, "default", longText)
	if err != nil || len([]rune(resChat.Content)) != 300 {
		t.Fatalf("live chat potong 300 rune gagal: len=%d err=%v", len([]rune(resChat.Content)), err)
	}
	for i := 0; i < 4; i++ {
		if _, err := svc.ValidateLiveChatMessage(ctx, liveID, v2.ID, "default", "msg"); err != nil {
			t.Fatalf("pesan ke-%d seharusnya lolos: %v", i+2, err)
		}
	}
	if _, err := svc.ValidateLiveChatMessage(ctx, liveID, v2.ID, "default", "msg6"); !errors.Is(err, live.ErrLiveRateLimited) {
		t.Fatalf("pesan ke-6 dalam 10 detik harus ErrLiveRateLimited, got: %v", err)
	}

	// 8. Kick v2 -> menolak rejoin (403 live_banned) dan memancarkan live_kicked
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/moderate/"+v2.ID, `{"action":"kick"}`, creator, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("kick v2 = %d", rec.Code)
	}
	rec = callAuth(h.HandleLiveAction, http.MethodPost, "/api/lives/"+liveID+"/join", "", v2, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("penonton di-kick harus 403 saat rejoin, got %d", rec.Code)
	}
	foundKickEv := false
	for _, ev := range events {
		if ev.Type == live.EventLiveKicked && ev.Payload != nil && ev.Payload["target_user_id"] == v2.ID {
			foundKickEv = true
		}
	}
	if !foundKickEv {
		t.Fatalf("event live_kicked tidak terpancar")
	}

	// 9. Proteksi anti-DoS pra-DB: spam liveID palsu > 15x dalam 10 detik ditahan oleh ErrLiveRateLimited
	for i := 0; i < 15; i++ {
		_, err := svc.ValidateLiveChatMessage(ctx, "live_palsu_"+string(rune('a'+i)), v3.ID, "default", "spam")
		if !errors.Is(err, store.ErrLiveNotFound) {
			t.Fatalf("percobaan palsu #%d seharusnya ErrLiveNotFound, got: %v", i+1, err)
		}
	}
	if _, err := svc.ValidateLiveChatMessage(ctx, "live_palsu_burst", v3.ID, "default", "spam"); !errors.Is(err, live.ErrLiveRateLimited) {
		t.Fatalf("spam liveID palsu ke-16 harus ditahan pra-DB dengan ErrLiveRateLimited, got: %v", err)
	}
}
