package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

func TestProAPI_OfferPurchaseMidSessionVoiceUpgradeAndAdmin(t *testing.T) {
	ctx := context.Background()
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "pro_api.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = ms.Close() }()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	stars := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	es := store.NewSQLEntitlementStore(ms.DB(), ms.DriverName())
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), stars)
	proStore := store.NewProStore(ms.DB(), ms.DriverName())
	prov := live.NewMockMediaProvider()
	voiceSvc := voice.NewService(vs, gs, ps, us, stars, es, prov)

	vcfg, _ := vs.GetSettings(ctx)
	vcfg.VoiceEnabled = true
	_ = vs.UpdateSettings(ctx, vcfg)

	ph := NewProHandler(proStore, stars, es, true, func(ctx context.Context, userID string) []*store.VoiceRoom {
		rooms, _ := voiceSvc.UpgradeActiveRoomsForHost(ctx, userID)
		return rooms
	})

	host, _ := us.Register("pro_host", "Pro Host", "password123")
	grp, err := gs.CreateGroup("Grup PRO Upgrade", "", "", host.ID, "", false, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	_, _ = stars.TestGrant(ctx, "default", "staf", host.ID, 500, "test", "g_pro_api")

	// 1. Offer saat disabled
	req := withVoiceClaims(httptest.NewRequest(http.MethodGet, "/api/me/pro/offer", nil), host.ID, "default", "user")
	rec := httptest.NewRecorder()
	ph.HandleOffer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("offer harus 200, got %d", rec.Code)
	}
	var offer struct {
		Enabled     bool   `json:"enabled"`
		PriceStars  int    `json:"price_stars"`
		CurrentPlan string `json:"current_plan"`
		StarBalance int    `json:"star_balance"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &offer)
	if offer.Enabled || offer.PriceStars != 300 || offer.CurrentPlan != "free" || offer.StarBalance != 500 {
		t.Fatalf("offer awal salah: %+v", offer)
	}

	// 2. Purchase saat disabled -> 503
	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/me/pro/purchase", bytes.NewBufferString(`{"idempotency_key":"k1"}`)), host.ID, "default", "user")
	rec = httptest.NewRecorder()
	ph.HandlePurchase(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("purchase saat disabled harus 503, got %d", rec.Code)
	}

	// 3. Non-admin PUT /api/admin/pro/settings -> 403
	req = withVoiceClaims(httptest.NewRequest(http.MethodPut, "/api/admin/pro/settings", bytes.NewBufferString(`{"pro_purchase_enabled":true,"pro_price_stars":300,"pro_duration_days":30,"pro_play_product_id":"star_pro_30d","pro_play_product_stars":300}`)), host.ID, "default", "user")
	rec = httptest.NewRecorder()
	ph.HandleAdminSettings(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin harus 403, got %d", rec.Code)
	}

	// 4. Admin aktifkan pembelian PRO
	req = withVoiceClaims(httptest.NewRequest(http.MethodPut, "/api/admin/pro/settings", bytes.NewBufferString(`{"pro_purchase_enabled":true,"pro_price_stars":300,"pro_duration_days":30,"pro_play_product_id":"star_pro_30d","pro_play_product_stars":300}`)), host.ID, "default", "wuzz_admin")
	rec = httptest.NewRecorder()
	ph.HandleAdminSettings(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin PUT settings harus 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Host mulai voice room Free (60m), lalu beli PRO -> room langsung naik ke PRO (1440m)!
	startRes, err := voiceSvc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: grp.ID, ActorID: host.ID, Title: "Upgrade Live", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	if startRes.Room.PlanTier != store.VoicePlanFree {
		t.Fatalf("awal harus free")
	}

	req = withVoiceClaims(httptest.NewRequest(http.MethodPost, "/api/me/pro/purchase", bytes.NewBufferString(`{"idempotency_key":"k_buy_1","payment_method":"star_purchase"}`)), host.ID, "default", "user")
	rec = httptest.NewRecorder()
	ph.HandlePurchase(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("purchase harus 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var buyResp struct {
		NewBalance         int               `json:"new_balance"`
		UpgradedVoiceRooms []store.VoiceRoom `json:"upgraded_voice_rooms"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &buyResp)
	if buyResp.NewBalance != 200 || len(buyResp.UpgradedVoiceRooms) != 1 || buyResp.UpgradedVoiceRooms[0].PlanTier != store.VoicePlanPro || buyResp.UpgradedVoiceRooms[0].BaseDurationMinutes != 1440 {
		t.Fatalf("mid-session upgrade gagal: %+v", buyResp)
	}

	// 6. Admin list purchases
	req = withVoiceClaims(httptest.NewRequest(http.MethodGet, "/api/admin/pro/purchases?limit=10", nil), host.ID, "default", "wuzz_admin")
	rec = httptest.NewRecorder()
	ph.HandleAdminPurchases(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin purchases harus 200, got %d", rec.Code)
	}
}
