package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestProStore_SettingsValidationAndPersistence(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "pro_settings")
	ps := store.NewProStore(ms.DB(), ms.DriverName())

	cfg, err := ps.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if cfg.PurchaseEnabled || cfg.PriceStars != 300 || cfg.DurationDays != 30 || cfg.PlayProductID != "star_pro_30d" {
		t.Fatalf("default ProSettings tidak sesuai: %+v", cfg)
	}

	bad := cfg
	bad.PlayProductID = "pro_30d" // wajib awalan star_
	if err := ps.UpdateSettings(ctx, bad, "admin"); !errors.Is(err, store.ErrProSettingsInvalid) {
		t.Fatalf("PlayProductID tanpa star_ wajib ditolak ErrProSettingsInvalid, got %v", err)
	}

	good := cfg
	good.PurchaseEnabled = true
	good.PriceStars = 350
	if err := ps.UpdateSettings(ctx, good, "admin"); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	reloaded, err := ps.GetSettings(ctx)
	if err != nil || !reloaded.PurchaseEnabled || reloaded.PriceStars != 350 {
		t.Fatalf("reloaded ProSettings tidak persisten: %+v err=%v", reloaded, err)
	}
}

func TestProStore_PurchaseStackingIdempotencyAndRevoke(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "pro_purchase")
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	ss := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	es := store.NewSQLEntitlementStore(ms.DB(), ms.DriverName())
	ps := store.NewProStore(ms.DB(), ms.DriverName())

	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	ps.SetClock(func() time.Time { return now })

	u, err := us.Register("pro_buyer", "Pro Buyer", "password123")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. Disabled -> ErrProPurchaseDisabled
	if _, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_0", store.ProPayMethodStar); !errors.Is(err, store.ErrProPurchaseDisabled) {
		t.Fatalf("saat disabled harus ErrProPurchaseDisabled, got %v", err)
	}

	cfg := store.DefaultProSettings()
	cfg.PurchaseEnabled = true
	if err := ps.UpdateSettings(ctx, cfg, "admin"); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	// 2. Saldo kurang -> ErrInsufficientStars
	if _, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_0", store.ProPayMethodStar); !errors.Is(err, store.ErrInsufficientStars) {
		t.Fatalf("saldo 0 harus ErrInsufficientStars, got %v", err)
	}

	// 3. Top up 700 Star -> beli ke-1 (300 Star -> sisa 400, +30 hari)
	if _, err := ss.TestGrant(ctx, "default", "staf", u.ID, 700, "test", "g_pro_1"); err != nil {
		t.Fatalf("TestGrant: %v", err)
	}
	res1, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_1", store.ProPayMethodStar)
	if err != nil {
		t.Fatalf("Purchase 1: %v", err)
	}
	if res1.AlreadyProcessed || res1.NewBalance != 400 {
		t.Fatalf("Purchase 1 hasil salah: %+v", res1)
	}
	expectedEnd1 := now.Add(30 * 24 * time.Hour)
	if !res1.ValidUntil.Equal(expectedEnd1) {
		t.Fatalf("ValidUntil 1 salah: got %v want %v", res1.ValidUntil, expectedEnd1)
	}

	// 4. Replay idempotency key sama -> tidak potong saldo lagi
	resDup, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_1", store.ProPayMethodStar)
	if err != nil || !resDup.AlreadyProcessed || resDup.NewBalance != 400 {
		t.Fatalf("Replay idempotency gagal: %+v err=%v", resDup, err)
	}

	// 5. Beli ke-2 -> stacking +30 hari dari expectedEnd1 (total +60 hari), sisa 100 Star
	res2, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_2", store.ProPayMethodPlay)
	if err != nil || res2.AlreadyProcessed || res2.NewBalance != 100 {
		t.Fatalf("Purchase 2 gagal: %+v err=%v", res2, err)
	}
	expectedEnd2 := expectedEnd1.Add(30 * 24 * time.Hour)
	if !res2.ValidUntil.Equal(expectedEnd2) {
		t.Fatalf("Stacking ValidUntil 2 salah: got %v want %v", res2.ValidUntil, expectedEnd2)
	}

	// 6. RevokeProOnPlayVoid mencabut PRO hasil pembelian self-service
	if err := ps.RevokeProOnPlayVoid(ctx, u.ID, "buyer_play_voided"); err != nil {
		t.Fatalf("RevokeProOnPlayVoid: %v", err)
	}
	ent, err := es.GetEntitlement(ctx, "default", u.ID)
	if err != nil || ent.EffectivePlan(now) != entitlement.PlanFree {
		t.Fatalf("setelah revoke harus kembali Free, got %+v err=%v", ent, err)
	}

	// 7. Grant manual admin tidak boleh dicabut oleh RevokeProOnPlayVoid
	manualUntil := now.Add(30 * 24 * time.Hour)
	if _, err := es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: u.ID,
		Plan: entitlement.PlanPro, ValidUntil: &manualUntil, Source: entitlement.SourceManual,
	}); err != nil {
		t.Fatalf("SetEntitlement manual: %v", err)
	}
	_ = ps.RevokeProOnPlayVoid(ctx, u.ID, "buyer_play_voided")
	entManual, _ := es.GetEntitlement(ctx, "default", u.ID)
	if entManual.EffectivePlan(now) != entitlement.PlanPro {
		t.Fatalf("grant manual admin tidak boleh dicabut oleh RevokeProOnPlayVoid")
	}

	// 8. User berutang Star (star_debts.amount > 0) wajib ditolak ErrStarsDebt meski saldo >= harga PRO
	if _, err := ms.DB().ExecContext(ctx, `UPDATE star_wallets SET balance = 500 WHERE user_id = $1`, u.ID); err != nil {
		t.Fatalf("set wallet balance: %v", err)
	}
	if _, err := ms.DB().ExecContext(ctx, `INSERT INTO star_debts (tenant_id, user_id, amount, updated_at) VALUES ('default', $1, 50, $2)`, u.ID, now); err != nil {
		t.Fatalf("insert star_debts: %v", err)
	}
	if _, err := ps.PurchaseProWithStars(ctx, "default", u.ID, "idem_debt_1", store.ProPayMethodStar); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("user dengan debt > 0 wajib ditolak ErrStarsDebt, got %v", err)
	}
}
