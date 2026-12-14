package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestLiveDashboardBreakdownAndAdminAPI(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "live_admin.db")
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
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)

	ls.SetClock(func() time.Time { return now })
	ss.SetClock(func() time.Time { return now })
	svc := live.NewService(ls, gs, ps, us, prov)
	svc.SetClock(func() time.Time { return now })
	h := api.NewLiveHandler(svc)

	mk := func(u string) *store.User {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr
	}
	sysAdmin := mk("lv_sysadmin")
	modUser := mk("lv_mod")
	creator := mk("lv_dash_creator")
	grpAdmin := mk("lv_dash_admin")
	viewer := mk("lv_dash_viewer")

	// Set system_role di DB
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_admin' WHERE id = ?`, sysAdmin.ID)
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_moderator' WHERE id = ?`, modUser.ID)

	grp, err := gs.CreateGroup("Grup Laporan Live", "", "", creator.ID, "", false, []string{grpAdmin.ID, viewer.ID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	_ = gs.UpdateMemberRole(grp.ID, creator.ID, grpAdmin.ID, "admin")
	allow := store.DefaultAdminPermissions()
	allow.StartLive = true
	_ = ps.SetAdminOverride(ctx, grp.ID, creator.ID, grpAdmin.ID, &allow)

	callRole := func(fn http.HandlerFunc, method, path, body string, u *store.User, tenant, role string) *httptest.ResponseRecorder {
		tok, _, err := auth.GenerateTokenDetailedWithTenantAndRole(u.ID, u.Username, u.DisplayName, tenant, role)
		if err != nil {
			t.Fatalf("GenerateTokenDetailedWithTenantAndRole: %v", err)
		}
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		auth.RequireJWT()(http.HandlerFunc(fn)).ServeHTTP(rec, req)
		return rec
	}

	// 1. Admin RBAC: user biasa & wuzz_moderator ditolak 403; tenant lain ditolak 404
	if rec := callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/settings", "", viewer, "default", "user"); rec.Code != http.StatusForbidden {
		t.Fatalf("user biasa harus 403 di /api/admin/live/settings, got %d", rec.Code)
	}
	if rec := callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/settings", "", modUser, "default", "wuzz_moderator"); rec.Code != http.StatusForbidden {
		t.Fatalf("moderator harus 403 di /api/admin/live/settings, got %d", rec.Code)
	}
	if rec := callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/settings", "", sysAdmin, "acme", "wuzz_admin"); rec.Code != http.StatusNotFound {
		t.Fatalf("tenant lain harus 404 di /api/admin/live/settings, got %d", rec.Code)
	}

	// 2. Admin GET & PUT settings (nyalakan semua sakelar dinamis)
	rec := callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/settings", "", sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET admin settings = %d", rec.Code)
	}
	var setWrap live.AdminSettingsPayload
	_ = json.Unmarshal(rec.Body.Bytes(), &setWrap)
	nextCfg := setWrap.Settings
	nextCfg.LiveEnabled = true
	nextCfg.PaidLiveEnabled = true
	nextCfg.LiveGiftsEnabled = true
	nextCfg.PausedSlotPurchaseEnabled = true
	bodyBytes, _ := json.Marshal(nextCfg)
	rec = callRole(h.HandleAdmin, http.MethodPut, "/api/admin/live/settings", string(bodyBytes), sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT admin settings = %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Admin CRUD Katalog Gift (POST -> PUT -> DELETE soft-disable -> GET)
	rec = callRole(h.HandleAdmin, http.MethodPost, "/api/admin/live/gifts", `{"code":"diamond","name":"Berlian","icon_key":"diamond","animation_tier":"fullscreen","price_stars":250,"sort_order":65,"is_active":true}`, sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST admin gift = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var createdGift struct {
		Gift store.LiveGift `json:"gift"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createdGift)
	rec = callRole(h.HandleAdmin, http.MethodPut, "/api/admin/live/gifts/"+createdGift.Gift.ID, `{"code":"diamond","name":"Berlian VIP","icon_key":"diamond","animation_tier":"fullscreen","price_stars":300,"sort_order":65,"is_active":true}`, sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT admin gift = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = callRole(h.HandleAdmin, http.MethodDelete, "/api/admin/live/gifts/"+createdGift.Gift.ID, "", sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE admin gift = %d (%s)", rec.Code, rec.Body.String())
	}
	// Verifikasi soft-disable (tetap ada di GET admin gifts dengan is_active=false)
	rec = callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/gifts", "", sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET admin gifts = %d", rec.Code)
	}
	var listGifts struct {
		Gifts []store.LiveGift `json:"gifts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listGifts)
	foundDisabled := false
	for _, g := range listGifts.Gifts {
		if g.ID == createdGift.Gift.ID && !g.IsActive && g.PriceStars == 300 {
			foundDisabled = true
		}
	}
	if !foundDisabled {
		t.Fatalf("gift hasil soft-disable tidak ditemukan atau tidak sesuai")
	}

	// 4. Buat sesi oleh Creator & oleh Admin (untuk uji breakdown per Host di Dashboard)
	_, _ = ss.TestGrant(ctx, "default", "staf", viewer.ID, 1000, "uji", "g_v")
	_, _ = ss.TestGrant(ctx, "default", "staf", creator.ID, 200, "uji", "g_c")

	// Creator beli +1 extra paused slot
	if _, err := svc.PurchasePausedSlot(ctx, creator.ID, "default", 1, "slot_dash"); err != nil {
		t.Fatalf("PurchasePausedSlot: %v", err)
	}

	// Sesi 1: Host = Creator (tiket 20 Star + gift fire 1 Star, lalu ended)
	s1, err := svc.StartLive(ctx, live.StartLiveInput{TenantID: "default", GroupID: grp.ID, ActorID: creator.ID, Title: "Live Creator", IsPaid: true, TicketPriceStars: 20})
	if err != nil {
		t.Fatalf("StartLive creator: %v", err)
	}
	_ = ls.UpdateViewerCount(ctx, s1.Session.ID, 12)
	_, _ = svc.BuyTicket(ctx, s1.Session.ID, viewer.ID, "default", "tk_s1")
	_, _ = svc.SendGift(ctx, s1.Session.ID, viewer.ID, "default", "fire", 1, "gf_s1")
	now = now.Add(5 * time.Minute)
	_, _ = svc.EndLive(ctx, s1.Session.ID, creator.ID, false)

	// Sesi 2: Host = Admin grup (tiket 30 Star + gift rose 10 Star x2 = 20 Star, lalu paused)
	s2, err := svc.StartLive(ctx, live.StartLiveInput{TenantID: "default", GroupID: grp.ID, ActorID: grpAdmin.ID, Title: "Live Admin 1", IsPaid: true, TicketPriceStars: 30})
	if err != nil {
		t.Fatalf("StartLive admin: %v", err)
	}
	_ = ls.UpdateViewerCount(ctx, s2.Session.ID, 18)
	_, _ = svc.BuyTicket(ctx, s2.Session.ID, viewer.ID, "default", "tk_s2")
	_, _ = svc.SendGift(ctx, s2.Session.ID, viewer.ID, "default", "rose", 2, "gf_s2")
	now = now.Add(10 * time.Minute)
	_, _ = svc.PauseLive(ctx, s2.Session.ID, grpAdmin.ID)

	// Sesi 3: Host = Admin grup masih 'live' -> nanti di-force-end oleh wuzz_admin
	s3, err := svc.StartLive(ctx, live.StartLiveInput{TenantID: "default", GroupID: grp.ID, ActorID: grpAdmin.ID, Title: "Live Admin 2"})
	if err != nil {
		t.Fatalf("StartLive admin 2: %v", err)
	}

	// 5. Creator memanggil GET /api/lives/dashboard -> melihat breakdown terpisah Creator vs Admin!
	rec = callRole(h.HandleLiveAction, http.MethodGet, "/api/lives/dashboard", "", creator, "default", "user")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dashboard creator = %d (%s)", rec.Code, rec.Body.String())
	}
	var dash store.LiveDashboardData
	_ = json.Unmarshal(rec.Body.Bytes(), &dash)
	if dash.SlotQuota.UsedPausedSlots != 1 || dash.SlotQuota.ExtraSlots != 1 || dash.SlotQuota.TotalSlotLimit != 4 || dash.SlotQuota.RemainingSlots != 3 {
		t.Fatalf("slot_quota dashboard salah: %+v", dash.SlotQuota)
	}
	if dash.Summary.TotalSessions != 3 || dash.Summary.TotalTicketStars != 50 || dash.Summary.TotalGiftStars != 21 || dash.Summary.TotalStars != 71 {
		t.Fatalf("summary dashboard salah: %+v", dash.Summary)
	}
	if len(dash.HostBreakdown) != 2 {
		t.Fatalf("harus ada 2 entri host_breakdown (Creator & Admin), got %d", len(dash.HostBreakdown))
	}
	// Entri pertama diurutkan berdasarkan TotalStars DESC -> Admin (50 Star) lalu Creator (21 Star)
	if dash.HostBreakdown[0].HostUserID != grpAdmin.ID || dash.HostBreakdown[0].SessionCount != 2 || dash.HostBreakdown[0].TotalTicketStars != 30 || dash.HostBreakdown[0].TotalGiftStars != 20 || dash.HostBreakdown[0].PeakViewers != 18 {
		t.Fatalf("breakdown admin salah: %+v", dash.HostBreakdown[0])
	}
	if dash.HostBreakdown[1].HostUserID != creator.ID || dash.HostBreakdown[1].SessionCount != 1 || dash.HostBreakdown[1].TotalTicketStars != 20 || dash.HostBreakdown[1].TotalGiftStars != 1 || dash.HostBreakdown[1].PeakViewers != 12 {
		t.Fatalf("breakdown creator salah: %+v", dash.HostBreakdown[1])
	}

	// Admin grup memanggil GET /api/lives/dashboard -> hanya melihat 2 sesi yang ia host sendiri
	rec = callRole(h.HandleLiveAction, http.MethodGet, "/api/lives/dashboard", "", grpAdmin, "default", "user")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dashboard admin = %d", rec.Code)
	}
	var adminDash store.LiveDashboardData
	_ = json.Unmarshal(rec.Body.Bytes(), &adminDash)
	if adminDash.Summary.TotalSessions != 2 || len(adminDash.HostBreakdown) != 1 || adminDash.HostBreakdown[0].HostUserID != grpAdmin.ID {
		t.Fatalf("dashboard scope admin bocor: %+v", adminDash)
	}

	// 6. Admin global monitor & Force End sesi s3
	rec = callRole(h.HandleAdmin, http.MethodGet, "/api/admin/live/sessions?status=live", "", sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET admin sessions = %d", rec.Code)
	}
	var adminSess store.LiveAdminSessionsData
	_ = json.Unmarshal(rec.Body.Bytes(), &adminSess)
	if len(adminSess.Sessions) != 1 || adminSess.Sessions[0].ID != s3.Session.ID {
		t.Fatalf("filter live admin sessions salah: %+v", adminSess)
	}

	rec = callRole(h.HandleAdmin, http.MethodPost, "/api/admin/live/sessions/"+s3.Session.ID+"/force-end", "", sysAdmin, "default", "wuzz_admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST force-end = %d (%s)", rec.Code, rec.Body.String())
	}
	s3After, _ := ls.GetSession(ctx, s3.Session.ID)
	if s3After.Status != store.LiveStatusEnded || s3After.EndReason != store.LiveEndAdminForce {
		t.Fatalf("s3 harus ended admin_force_ended, got %+v", s3After)
	}
	if prov.HasRoom(s3.Session.MediaRoomName) {
		t.Fatalf("room media harus dihapus saat force-end")
	}
}
