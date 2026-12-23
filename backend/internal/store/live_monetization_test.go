package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type liveMonetizeFixture struct {
	ms        *store.SQLMessageStore
	us        *store.SQLUserStore
	gs        *store.SQLGroupStore
	stars     *store.StarStore
	live      *store.LiveStore
	creatorID string
	adminID   string
	viewerID  string
	groupID   string
	clock     time.Time
}

func setupLiveMonetize(t *testing.T, name string) *liveMonetizeFixture {
	t.Helper()
	ms := openMessageStore(t, name)
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	stars := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	live := store.NewLiveStore(ms.DB(), ms.DriverName())

	f := &liveMonetizeFixture{
		ms:    ms,
		us:    us,
		gs:    gs,
		stars: stars,
		live:  live,
		clock: time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC),
	}
	stars.SetClock(func() time.Time { return f.clock })
	live.SetClock(func() time.Time { return f.clock })

	mk := func(u string) string {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr.ID
	}
	f.creatorID = mk("lm_creator")
	f.adminID = mk("lm_admin")
	f.viewerID = mk("lm_viewer")

	grp, err := gs.CreateGroup("Grup Monetisasi Live", "", "", f.creatorID, "", false, []string{f.adminID, f.viewerID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	f.groupID = grp.ID
	return f
}

func (f *liveMonetizeFixture) grant(t *testing.T, userID string, stars int, key string) {
	t.Helper()
	if _, err := f.stars.TestGrant(t.Context(), "default", "staf", userID, stars, "uji_live", key); err != nil {
		t.Fatalf("grant %s: %v", userID, err)
	}
}

func (f *liveMonetizeFixture) assertWalletInvariant(t *testing.T, userID string) int {
	t.Helper()
	w, err := f.stars.Wallet(t.Context(), "default", userID)
	if err != nil {
		t.Fatalf("Wallet(%s): %v", userID, err)
	}
	sum, err := f.stars.SumLedger(t.Context(), userID)
	if err != nil {
		t.Fatalf("SumLedger(%s): %v", userID, err)
	}
	if w.Balance != sum || w.Balance < 0 {
		t.Fatalf("invarian saldo rusak untuk %s: balance=%d sum=%d", userID, w.Balance, sum)
	}
	return w.Balance
}

func (f *liveMonetizeFixture) createPaidLive(t *testing.T, hostID string, price int) *store.LiveSession {
	t.Helper()
	return f.createPaidLiveInGroup(t, f.groupID, hostID, price)
}

func (f *liveMonetizeFixture) createPaidLiveInGroup(t *testing.T, groupID, hostID string, price int) *store.LiveSession {
	t.Helper()
	sess, err := f.live.CreateSession(t.Context(), store.LiveSession{
		GroupID:            groupID,
		CreatorID:          f.creatorID,
		HostUserID:         hostID,
		Title:              "Kelas Live Premium",
		Status:             store.LiveStatusLive,
		IsPaid:             true,
		TicketPriceStars:   price,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "mock",
		MediaRoomName:      "wuzz_live_monetize_" + fmt.Sprintf("%d", time.Now().UnixNano()),
		StartedAt:          f.clock,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return sess
}

func TestLiveMonetization_TicketGiftAndPausedSlot(t *testing.T) {
	ctx := context.Background()
	f := setupLiveMonetize(t, "live_monetize")

	// Sesi dijalankan oleh Admin sebagai Host, tetapi Creator pemilik grup adalah f.creatorID.
	sess := f.createPaidLive(t, f.adminID, 50)
	grp2, err := f.gs.CreateGroup("Grup Monetisasi Live 2", "", "", f.creatorID, "", false, []string{f.adminID, f.viewerID})
	if err != nil {
		t.Fatalf("create group 2: %v", err)
	}
	sess2 := f.createPaidLiveInGroup(t, grp2.ID, f.adminID, 40)

	// 1. Tanpa Idempotency-Key ditolak
	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, ""); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("tanpa idempotency key harus ErrIdempotencyKeyMissing, got: %v", err)
	}

	// 2. Saldo kurang ditolak tanpa membuat baris tiket
	f.grant(t, f.viewerID, 30, "g_init")
	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, "tk_low"); !errors.Is(err, store.ErrInsufficientStars) {
		t.Fatalf("saldo kurang harus ErrInsufficientStars, got: %v", err)
	}
	if has, _ := f.live.HasTicket(ctx, sess.ID, f.viewerID); has {
		t.Fatalf("tiket tidak boleh tercatat jika saldo kurang")
	}

	// 3. Penonton punya star_debts > 0 ditolak ErrStarsDebt
	f.grant(t, f.viewerID, 200, "g_more")
	_, err = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `INSERT INTO star_debts (tenant_id, user_id, amount, updated_at) VALUES ('default', ?, 15, ?)`), f.viewerID, f.clock)
	if err != nil {
		t.Fatalf("insert star_debts: %v", err)
	}
	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, "tk_debt"); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("pengguna berutang harus ErrStarsDebt saat beli tiket, got: %v", err)
	}
	if _, err := f.live.SendGift(ctx, sess.ID, f.viewerID, "fire", 1, "gf_debt"); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("pengguna berutang harus ErrStarsDebt saat kirim gift, got: %v", err)
	}
	// Hapus utang
	_, _ = f.ms.DB().ExecContext(ctx, qFor(f.ms.DriverName(), `DELETE FROM star_debts WHERE user_id = ?`), f.viewerID)

	// 4. Pembelian tiket saat sesi 'paused' ditolak (Star tidak terpotong)
	if _, err := f.live.PauseSession(ctx, sess.ID, f.clock.Add(time.Minute)); err != nil {
		t.Fatalf("PauseSession: %v", err)
	}
	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, "tk_paused"); !errors.Is(err, store.ErrLiveNotActive) {
		t.Fatalf("beli tiket saat paused harus ErrLiveNotActive, got: %v", err)
	}
	if b := f.assertWalletInvariant(t, f.viewerID); b != 230 {
		t.Fatalf("saldo tidak boleh berkurang saat paused: %d", b)
	}
	if _, err := f.live.ResumeSession(ctx, sess.ID, f.clock.Add(2*time.Minute)); err != nil {
		t.Fatalf("ResumeSession: %v", err)
	}

	// 5. Pembelian tiket sukses (saldo 230 -> 180)
	tkRes, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, "tk_ok_1")
	if err != nil {
		t.Fatalf("PurchaseTicket gagal: %v", err)
	}
	if tkRes.AlreadyPaid || tkRes.PriceStars != 50 || tkRes.Balance != 180 {
		t.Fatalf("hasil PurchaseTicket salah: %+v", tkRes)
	}
	// Replay dengan kunci sama & kunci berbeda pada sesi sama -> AlreadyPaid tanpa potongan kedua
	for _, k := range []string{"tk_ok_1", "tk_ok_2"} {
		rep, rerr := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, k)
		if rerr != nil || !rep.AlreadyPaid || rep.Balance != 180 {
			t.Fatalf("replay tiket (%s): %+v err=%v", k, rep, rerr)
		}
	}
	// Kunci idempoten yang sama dipakai untuk sesi berbeda -> ditolak ErrIdempotencyKeyMissing
	if _, err := f.live.PurchaseTicket(ctx, sess2.ID, f.viewerID, "tk_ok_1"); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("reuse idempotency key lintas sesi harus ErrIdempotencyKeyMissing, got: %v", err)
	}

	// Pause & Resume tidak menagih ulang penonton bertiket
	_, _ = f.live.PauseSession(ctx, sess.ID, f.clock.Add(3*time.Minute))
	_, _ = f.live.ResumeSession(ctx, sess.ID, f.clock.Add(4*time.Minute))
	if has, _ := f.live.HasTicket(ctx, sess.ID, f.viewerID); !has {
		t.Fatalf("penonton bertiket harus tetap memiliki tiket setelah pause/resume")
	}

	// 6. Kirim Gift (rose=10 Star x 2 = 20 Star; saldo 180 -> 160)
	gfRes, err := f.live.SendGift(ctx, sess.ID, f.viewerID, "rose", 2, "gf_1")
	if err != nil {
		t.Fatalf("SendGift gagal: %v", err)
	}
	if gfRes.AlreadyProcessed || gfRes.TotalStars != 20 || gfRes.Balance != 160 || gfRes.Gift.Code != "rose" {
		t.Fatalf("hasil SendGift salah: %+v", gfRes)
	}
	// Replay gift dengan kunci sama -> AlreadyProcessed tanpa potongan
	gfRep, err := f.live.SendGift(ctx, sess.ID, f.viewerID, "rose", 2, "gf_1")
	if err != nil || !gfRep.AlreadyProcessed || gfRep.Balance != 160 {
		t.Fatalf("replay gift: %+v err=%v", gfRep, err)
	}
	// Reuse kunci gift pada sesi lain ditolak
	if _, err := f.live.SendGift(ctx, sess2.ID, f.viewerID, "rose", 2, "gf_1"); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("reuse gift key lintas sesi harus ditolak, got: %v", err)
	}

	// Verifikasi agregat live_sessions & atribusi 100% creator_earnings ke creatorID (BUKAN adminID)
	reloaded, _ := f.live.GetSession(ctx, sess.ID)
	if reloaded.TotalTicketsSold != 1 || reloaded.TotalTicketStars != 50 || reloaded.TotalGiftStars != 20 {
		t.Fatalf("agregat sesi salah: %+v", reloaded)
	}
	var creatorStars, adminStars int
	_ = f.ms.DB().QueryRowContext(ctx, qFor(f.ms.DriverName(), `SELECT COALESCE(SUM(stars), 0) FROM creator_earnings WHERE creator_id = ? AND item_type IN ('live_ticket','live_gift')`), f.creatorID).Scan(&creatorStars)
	_ = f.ms.DB().QueryRowContext(ctx, qFor(f.ms.DriverName(), `SELECT COALESCE(SUM(stars), 0) FROM creator_earnings WHERE creator_id = ?`), f.adminID).Scan(&adminStars)
	if creatorStars != 70 || adminStars != 0 {
		t.Fatalf("atribusi creator_earnings salah: creator=%d admin=%d, want 70/0", creatorStars, adminStars)
	}
	f.assertWalletInvariant(t, f.viewerID)

	// 7. Beli slot paused tambahan oleh Creator (100% platform, 0 creator_earnings)
	f.grant(t, f.creatorID, 120, "g_creator")
	slotRes, err := f.live.PurchasePausedSlot(ctx, f.creatorID, 1, "slot_1")
	if err != nil {
		t.Fatalf("PurchasePausedSlot gagal: %v", err)
	}
	if slotRes.AlreadyProcessed || slotRes.TotalStars != 50 || slotRes.ExtraPausedSlots != 1 || slotRes.TotalSlotLimit != 4 || slotRes.Balance != 70 {
		t.Fatalf("hasil PurchasePausedSlot salah: %+v", slotRes)
	}
	// Replay kunci sama -> tidak menambah slot kedua kali
	slotRep, err := f.live.PurchasePausedSlot(ctx, f.creatorID, 1, "slot_1")
	if err != nil || !slotRep.AlreadyProcessed || slotRep.ExtraPausedSlots != 1 || slotRep.Balance != 70 {
		t.Fatalf("replay slot: %+v err=%v", slotRep, err)
	}
	// Pastikan 0 creator_earnings untuk live_paused_slot
	var slotEarnCount int
	_ = f.ms.DB().QueryRowContext(ctx, qFor(f.ms.DriverName(), `SELECT COUNT(*) FROM creator_earnings WHERE item_type = 'live_paused_slot'`)).Scan(&slotEarnCount)
	if slotEarnCount != 0 {
		t.Fatalf("live_paused_slot tidak boleh menghasilkan creator_earnings, got %d", slotEarnCount)
	}
	f.assertWalletInvariant(t, f.creatorID)
}

func TestLiveMonetization_Concurrency(t *testing.T) {
	ctx := context.Background()
	f := setupLiveMonetize(t, "live_monetize_conc")
	sess := f.createPaidLive(t, f.adminID, 50)

	// 1. 8 pembelian tiket bersamaan untuk sesi & penonton sama dengan kunci berbeda -> terpotong TEPAT SEKALI!
	f.grant(t, f.viewerID, 500, "g_conc_v")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, fmt.Sprintf("tk-conc-%d", i))
		}(i)
	}
	wg.Wait()
	if b := f.assertWalletInvariant(t, f.viewerID); b != 450 {
		t.Fatalf("8 pembelian tiket bersamaan: saldo=%d, want 450 (potong tepat sekali)", b)
	}
	sAfter, _ := f.live.GetSession(ctx, sess.ID)
	if sAfter.TotalTicketsSold != 1 || sAfter.TotalTicketStars != 50 {
		t.Fatalf("total tiket harus tepat 1/50, got %d/%d", sAfter.TotalTicketsSold, sAfter.TotalTicketStars)
	}

	// 2. 10 pengiriman gift bersamaan (saldo tepat 100 Star, gift coffee x6 = 30 Star -> maks 3 sukses, saldo tak pernah negatif)
	viewer2, _ := f.us.Register("lm_viewer2", "Viewer2", "password123")
	f.grant(t, viewer2.ID, 100, "g_conc_v2")
	var mu sync.Mutex
	giftOK, giftInsufficient, giftBusy := 0, 0, 0
	for i := range 10 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := f.live.SendGift(ctx, sess.ID, viewer2.ID, "coffee", 6, fmt.Sprintf("gf-conc-%d", i))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				giftOK++
			case errors.Is(err, store.ErrInsufficientStars):
				giftInsufficient++
			case isSQLiteBusyErr(f.ms.DriverName(), err):
				giftBusy++
			default:
				t.Errorf("galat gift tak terduga: %v", err)
			}
		}(i)
	}
	wg.Wait()
	b2 := f.assertWalletInvariant(t, viewer2.ID)
	if b2 != 100-30*giftOK || giftOK > 3 || giftOK+giftInsufficient+giftBusy != 10 {
		t.Fatalf("gift bersamaan: ok=%d kurang=%d busy=%d saldo=%d", giftOK, giftInsufficient, giftBusy, b2)
	}
	if f.ms.DriverName() == "postgres" && (giftOK != 3 || giftInsufficient != 7) {
		t.Fatalf("Postgres gift bersamaan: ok=%d kurang=%d, want 3/7", giftOK, giftInsufficient)
	}

	// 3. 5 pembelian slot paused bersamaan (saldo 120, harga 50 -> maks 2 sukses)
	f.grant(t, f.creatorID, 120, "g_conc_cr")
	slotOK, slotInsufficient, slotBusy := 0, 0, 0
	for i := range 5 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := f.live.PurchasePausedSlot(ctx, f.creatorID, 1, fmt.Sprintf("slot-conc-%d", i))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				slotOK++
			case errors.Is(err, store.ErrInsufficientStars):
				slotInsufficient++
			case isSQLiteBusyErr(f.ms.DriverName(), err):
				slotBusy++
			default:
				t.Errorf("galat slot tak terduga: %v", err)
			}
		}(i)
	}
	wg.Wait()
	bc := f.assertWalletInvariant(t, f.creatorID)
	extraSlots, _ := f.live.GetCreatorExtraPausedSlots(ctx, f.creatorID)
	if bc != 120-50*slotOK || extraSlots != slotOK || slotOK > 2 || slotOK+slotInsufficient+slotBusy != 5 {
		t.Fatalf("slot bersamaan: ok=%d kurang=%d busy=%d extra=%d saldo=%d", slotOK, slotInsufficient, slotBusy, extraSlots, bc)
	}
	if f.ms.DriverName() == "postgres" && (slotOK != 2 || slotInsufficient != 3) {
		t.Fatalf("Postgres slot bersamaan: ok=%d kurang=%d, want 2/3", slotOK, slotInsufficient)
	}
}

func TestLiveStage_ConcurrentApprovalLimit(t *testing.T) {
	ctx := context.Background()
	f := setupLiveMonetize(t, "live_stage_conc")
	sess := f.createPaidLive(t, f.creatorID, 10)

	// 6 tamu disetujui bersamaan dengan batas maxGuests = 3 -> maksimal 3 lolos (Postgres: tepat 3 lolos, 3 ErrLiveStageFull)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, full, busy := 0, 0, 0
	for i := range 6 {
		uid := fmt.Sprintf("guest_%d", i)
		wg.Add(1)
		go func(uid string) {
			defer wg.Done()
			_, err := f.live.ApproveStageParticipantAtomic(ctx, sess.ID, uid, 3)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, store.ErrLiveStageFull):
				full++
			case isSQLiteBusyErr(f.ms.DriverName(), err):
				busy++
			default:
				t.Errorf("galat stage approval tak terduga: %v", err)
			}
		}(uid)
	}
	wg.Wait()

	onStage, err := f.live.CountOnStage(ctx, sess.ID)
	if err != nil {
		t.Fatalf("CountOnStage: %v", err)
	}
	if onStage != ok || onStage > 3 || ok+full+busy != 6 {
		t.Fatalf("stage concurrent: ok=%d full=%d busy=%d onStage=%d", ok, full, busy, onStage)
	}
	if f.ms.DriverName() == "postgres" && (ok != 3 || full != 3) {
		t.Fatalf("Postgres stage concurrent: ok=%d full=%d, want 3/3", ok, full)
	}
}

func isSQLiteBusyErr(driver string, err error) bool {
	if driver != "sqlite" || err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

func TestLiveMonetization_AntiFraudSelfGiftAndVoidRevokesTicket(t *testing.T) {
	f := setupLiveMonetize(t, "live_antifraud")
	ctx := t.Context()

	sess := f.createPaidLive(t, f.adminID, 50)

	// 1. Self-gifting oleh Creator maupun Host wajib ditolak ErrLiveSelfGift.
	f.grant(t, f.creatorID, 100, "g_af_cr")
	f.grant(t, f.adminID, 100, "g_af_adm")
	if _, err := f.live.SendGift(ctx, sess.ID, f.creatorID, "rose", 1, "gf_self_cr"); !errors.Is(err, store.ErrLiveSelfGift) {
		t.Fatalf("self-gift creator: got %v, want ErrLiveSelfGift", err)
	}
	if _, err := f.live.SendGift(ctx, sess.ID, f.adminID, "rose", 1, "gf_self_host"); !errors.Is(err, store.ErrLiveSelfGift) {
		t.Fatalf("self-gift host: got %v, want ErrLiveSelfGift", err)
	}
	if b := f.assertWalletInvariant(t, f.creatorID); b != 100 {
		t.Fatalf("saldo creator tidak boleh berkurang: %d", b)
	}

	// 2. Penonton beli 50 Star lewat Play -> beli tiket Live 50 Star -> Play di-void:
	//    earning menjadi disputed, tiket Live dicabut (HasTicket=false), dan StarsReceived.AmountMinor tidak menghitung disputed.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.viewerID, "h-live-tk", 50)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, "tk_void_1"); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.live.HasTicket(ctx, sess.ID, f.viewerID); err != nil || !ok {
		t.Fatalf("HasTicket sebelum void: %v %v", ok, err)
	}

	vres, err := f.stars.VoidPlayPurchaseDetailed(ctx, "h-live-tk", 7)
	if err != nil {
		t.Fatalf("VoidPlayPurchaseDetailed gagal: %v", err)
	}
	if !vres.Voided || vres.DisputedEarnings != 1 || vres.RevokedLiveTickets != 1 {
		t.Fatalf("hasil void tiket live: %+v, want Voided=true Disputed=1 RevokedTickets=1", vres)
	}
	if len(vres.RevokedLiveTicketsList) != 1 || vres.RevokedLiveTicketsList[0].LiveID != sess.ID || vres.RevokedLiveTicketsList[0].UserID != f.viewerID {
		t.Fatalf("RevokedLiveTicketsList salah: %+v, want live=%s user=%s", vres.RevokedLiveTicketsList, sess.ID, f.viewerID)
	}
	if ok, err := f.live.HasTicket(ctx, sess.ID, f.viewerID); err != nil || ok {
		t.Fatalf("HasTicket sesudah void harus false: %v %v", ok, err)
	}

	// 3. StarsReceived tidak boleh memasukkan nominal disputed ke AmountMinor.
	recv, err := f.stars.StarsReceived(ctx, "default", f.creatorID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recv) != 1 || recv[0].DisputedStars != 50 || recv[0].AmountMinor != 0 || recv[0].AvailableStars != 0 {
		t.Fatalf("StarsReceived dengan disputed: %+v, want DisputedStars=50 AmountMinor=0", recv)
	}
}

func TestLiveMonetization_InputBoundsValidation(t *testing.T) {
	f := setupLiveMonetize(t, "live_bounds")
	ctx := t.Context()
	sess := f.createPaidLive(t, f.adminID, 50)
	longKey := strings.Repeat("k", 101)

	if _, err := f.live.PurchaseTicket(ctx, sess.ID, f.viewerID, longKey); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("ticket long idempotency key: got %v, want ErrIdempotencyKeyMissing", err)
	}
	if _, err := f.live.SendGift(ctx, sess.ID, f.viewerID, "rose", 1, longKey); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("gift long idempotency key: got %v, want ErrIdempotencyKeyMissing", err)
	}
	if _, err := f.live.PurchasePausedSlot(ctx, f.creatorID, 1, longKey); !errors.Is(err, store.ErrIdempotencyKeyMissing) {
		t.Fatalf("slot long idempotency key: got %v, want ErrIdempotencyKeyMissing", err)
	}
	if _, err := f.live.UpsertGift(ctx, store.LiveGift{
		Code: "mega", Name: "Mega", IconKey: "star", AnimationTier: store.LiveGiftTierFullscreen, PriceStars: 100_001, IsActive: true,
	}); !errors.Is(err, store.ErrLiveGiftInvalid) {
		t.Fatalf("gift price > 100_000: got %v, want ErrLiveGiftInvalid", err)
	}
}
