package store_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func playCredit(user, hash string, stars int) store.PlayCreditInput {
	return store.PlayCreditInput{UserID: user, TokenHash: hash, PurchaseToken: "tok-" + hash, OrderID: "GPA." + hash,
		ProductID: store.PlayProductID(stars), Stars: stars}
}

func TestStarsPlay_ProductMapping(t *testing.T) {
	st := store.DefaultStarSettings()
	if n, ok := st.PlayProductStars("star_100"); !ok || n != 100 {
		t.Fatalf("star_100 = %d %v", n, ok)
	}
	for _, bad := range []string{"star_75", "stars_100", "star_", "star_abc", ""} {
		if _, ok := st.PlayProductStars(bad); ok {
			t.Fatalf("%q seharusnya tidak dikenal", bad)
		}
	}
	if store.PlayProductID(500) != "star_500" {
		t.Fatal("PlayProductID")
	}
}

func TestStarsPlay_CreditIdempotentAndOwned(t *testing.T) {
	f, _ := setupStars(t, "st_play_credit.db")
	ctx := t.Context()

	res, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "h1", 100))
	if err != nil || res.StarsAdded != 100 || res.Balance != 100 || res.AlreadyCredited {
		t.Fatalf("kredit pertama: %+v %v", res, err)
	}
	again, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "h1", 100))
	if err != nil || !again.AlreadyCredited || again.Balance != 100 || again.StarsAdded != 0 {
		t.Fatalf("kredit ulang token sama: %+v %v", again, err)
	}
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.member, "h1", 100)); !errors.Is(err, store.ErrPlayPurchaseOtherUser) {
		t.Fatalf("token milik akun lain: %v", err)
	}
	f.assertInvariant(t, f.guest)

	p, err := f.stars.PlayPurchaseByHash(ctx, "h1")
	if err != nil || p == nil || p.State != store.PlayStateCredited || p.Consumed || p.LedgerID == "" {
		t.Fatalf("baris pembelian: %+v %v", p, err)
	}
	pending, _ := f.stars.PlayConsumePending(ctx, 10)
	if len(pending) != 1 {
		t.Fatalf("belum dikonsumsi: %d", len(pending))
	}
	if err := f.stars.MarkPlayConsumed(ctx, "h1"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := f.stars.PlayConsumePending(ctx, 10); len(pending) != 0 {
		t.Fatalf("setelah konsumsi masih tertunda: %d", len(pending))
	}
	w, _ := f.stars.Wallet(ctx, "default", f.guest)
	if len(w.History) != 1 || w.History[0].Kind != store.StarKindPurchase || w.History[0].Delta != 100 {
		t.Fatalf("riwayat: %+v", w.History)
	}
}

func TestStarsPlay_VoidWithBalanceAndDebt(t *testing.T) {
	f, tok := setupStars(t, "st_play_void.db")
	ctx := t.Context()

	// Saldo cukup: pembalikan penuh, tanpa utang.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "a", 50)); err != nil {
		t.Fatal(err)
	}
	changed, err := f.stars.VoidPlayPurchase(ctx, "a", 1)
	if err != nil || !changed {
		t.Fatalf("void a: %v %v", changed, err)
	}
	if again, _ := f.stars.VoidPlayPurchase(ctx, "a", 1); again {
		t.Fatal("void kedua seharusnya tidak berubah")
	}
	if changed, _ := f.stars.VoidPlayPurchase(ctx, "tidak-dikenal", 1); changed {
		t.Fatal("token tak dikenal seharusnya diabaikan")
	}
	if b := f.assertInvariant(t, f.guest); b != 0 {
		t.Fatalf("saldo setelah void penuh: %d", b)
	}
	if d, _ := f.stars.Debt(ctx, f.guest); d != 0 {
		t.Fatalf("utang: %d", d)
	}

	// Star dibelanjakan lalu pembeliannya dibatalkan: saldo 0, sisanya utang, belanja diblokir.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "b", 100)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchaseAccess(ctx, tok, f.guest, 100, "k1"); err != nil {
		t.Fatal(err)
	}
	if changed, err := f.stars.VoidPlayPurchase(ctx, "b", 7); err != nil || !changed {
		t.Fatalf("void b: %v %v", changed, err)
	}
	if b := f.assertInvariant(t, f.guest); b != 0 {
		t.Fatalf("saldo tidak boleh negatif: %d", b)
	}
	if d, _ := f.stars.Debt(ctx, f.guest); d != 100 {
		t.Fatalf("utang = %d, want 100", d)
	}
	w, _ := f.stars.Wallet(ctx, "default", f.guest)
	if w.Debt != 100 {
		t.Fatalf("dompet.debt = %d", w.Debt)
	}
	debtors, _ := f.stars.ListDebtors(ctx, 10)
	if len(debtors) != 1 || debtors[0].UserID != f.guest || debtors[0].Amount != 100 {
		t.Fatalf("daftar utang: %+v", debtors)
	}

	// Grup berbayar lain: ditolak karena utang, walau saldo cukup setelah kredit uji.
	g, err := f.gs.CreateGroup("Grup Lain", "", "", f.creator, "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, g.ID, 10, true); err != nil {
		t.Fatal(err)
	}
	l, err := f.inv.CreateOrReset(ctx, g.ID, f.creator, false)
	if err != nil {
		t.Fatal(err)
	}
	f.grant(t, f.guest, 20, "g20")
	if _, err := f.stars.PurchaseAccess(ctx, l.Token, f.guest, 10, "k2"); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("belanja saat berutang: %v", err)
	}

	// Kredit berikutnya melunasi utang lebih dulu: 20 + 150 - 100 = 70, utang 0, belanja kembali boleh.
	res, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "c", 150))
	if err != nil || res.Debt != 0 || res.Balance != 70 {
		t.Fatalf("kredit pelunasan: %+v %v", res, err)
	}
	if _, err := f.stars.PurchaseAccess(ctx, l.Token, f.guest, 10, "k3"); err != nil {
		t.Fatalf("belanja setelah lunas: %v", err)
	}
	if b := f.assertInvariant(t, f.guest); b != 60 {
		t.Fatalf("saldo akhir: %d", b)
	}

	// Saldo 40 lalu pembelian 50 dibatalkan: utang 10; kredit 5 hanya melunasi sebagian.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.member, "m1", 50)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchaseAccess(ctx, l.Token, f.member, 10, "m-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.VoidPlayPurchase(ctx, "m1", 5); err != nil {
		t.Fatal(err)
	}
	res, err = f.stars.CreditPlayPurchase(ctx, playCredit(f.member, "m2", 5))
	if err != nil || res.Debt != 5 || res.Balance != 0 {
		t.Fatalf("lunas sebagian: %+v %v", res, err)
	}
	f.assertInvariant(t, f.member)
}

func TestStarsPlay_VoidedCursor(t *testing.T) {
	f, _ := setupStars(t, "st_play_cursor.db")
	ctx := t.Context()
	c, err := f.stars.PlayVoidedCursor(ctx)
	if err != nil || !c.IsZero() {
		t.Fatalf("cursor awal: %v %v", c, err)
	}
	want := f.clock.Truncate(1e6)
	if err := f.stars.SetPlayVoidedCursor(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, _ := f.stars.PlayVoidedCursor(ctx)
	if !got.Equal(want) {
		t.Fatalf("cursor = %v, want %v", got, want)
	}
	// Kunci cursor di star_settings tidak mengganggu pengaturan.
	if st, err := f.stars.GetSettings(ctx); err != nil || st.StarValueMinor != 100 {
		t.Fatalf("pengaturan: %+v %v", st, err)
	}
}

func TestStarsPlay_ConcurrentSameToken(t *testing.T) {
	f, _ := setupStars(t, "st_play_conc.db")
	ctx := t.Context()
	var wg sync.WaitGroup
	var mu sync.Mutex
	credited, replay, busy := 0, 0, 0
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "same", 100))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil && !res.AlreadyCredited:
				credited++
			case err == nil:
				replay++
			case f.ms.DriverName() == "sqlite" && strings.Contains(err.Error(), "SQLITE_BUSY"):
				busy++
			default:
				t.Errorf("permintaan %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if credited != 1 {
		t.Fatalf("token sama bersamaan: credited=%d replay=%d busy=%d, want tepat 1 kredit", credited, replay, busy)
	}
	if b := f.assertInvariant(t, f.guest); b != 100 {
		t.Fatalf("saldo %d, want 100", b)
	}
}

func TestStarsPlay_ConcurrentVoidVsSpend(t *testing.T) {
	f, tok := setupStars(t, "st_play_void_spend.db")
	ctx := t.Context()

	// Pembeli punya tepat 100 Star dari pembelian Play, lalu void berjalan bersamaan dengan PurchaseAccess (100 Star).
	// Urutan kunci deterministik (star_escrows -> star_wallets FOR UPDATE) menjamin VoidPlayPurchaseDetailed tidak pernah
	// gagal ErrInsufficientStars, dan invarian akuntansi (balance - debt) tetap konsisten 100%.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "h-race", 100)); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	var voidErr, spendErr error
	var voidRes store.VoidPlayResult
	var spendRes *store.PurchaseResult

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		voidRes, voidErr = f.stars.VoidPlayPurchaseDetailed(ctx, "h-race", 7)
	}()
	go func() {
		defer wg.Done()
		<-start
		spendRes, spendErr = f.stars.PurchaseAccess(ctx, tok, f.guest, 100, "idem-race-1")
	}()
	close(start)
	wg.Wait()

	isBusy := func(err error) bool {
		return err != nil && f.ms.DriverName() == "sqlite" && strings.Contains(err.Error(), "SQLITE_BUSY")
	}

	if voidErr != nil && !isBusy(voidErr) {
		t.Fatalf("VoidPlayPurchaseDetailed tidak boleh gagal ErrInsufficientStars/lainnya: %v", voidErr)
	}
	if errors.Is(voidErr, store.ErrInsufficientStars) {
		t.Fatalf("race READ COMMITTED: VoidPlayPurchaseDetailed gagal ErrInsufficientStars")
	}
	if isBusy(voidErr) {
		// Pada SQLite, salah satu bisa SQLITE_BUSY; ulangi void untuk verifikasi akhir.
		var err error
		voidRes, err = f.stars.VoidPlayPurchaseDetailed(ctx, "h-race", 7)
		if err != nil {
			t.Fatalf("retry void gagal: %v", err)
		}
	}
	if !voidRes.Voided {
		t.Fatalf("pembelian seharusnya berhasil di-void")
	}

	bal := f.assertInvariant(t, f.guest)
	debt, err := f.stars.Debt(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	if spendErr == nil && spendRes != nil && spendRes.StarsPaid == 100 {
		// Spend menang duluan -> saldo 0, utang 100, earning kreator menjadi disputed.
		if bal != 0 || debt != 100 {
			t.Fatalf("setelah spend lalu void: bal=%d debt=%d, want 0/100", bal, debt)
		}
	} else {
		// Void menang duluan -> saldo 0, utang 0, spend gagal (insufficient_stars atau busy).
		if bal != 0 || debt != 0 {
			t.Fatalf("setelah void menang duluan: bal=%d debt=%d, want 0/0 (spendErr=%v)", bal, debt, spendErr)
		}
	}
}

func TestStarsPlay_ConcurrentDebtRepayment(t *testing.T) {
	f, tok := setupStars(t, "st_play_debt_race.db")
	ctx := t.Context()

	// Buat utang tepat 100 Star (beli 100 -> belanjakan 100 -> void).
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "h-init", 100)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchaseAccess(ctx, tok, f.guest, 100, "idem-debt-init"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.VoidPlayPurchase(ctx, "h-init", 7); err != nil {
		t.Fatal(err)
	}
	if d, _ := f.stars.Debt(ctx, f.guest); d != 100 {
		t.Fatalf("utang awal = %d, want 100", d)
	}

	// Dua kredit pembelian Play berbeda (masing-masing 100 Star) masuk bersamaan.
	// Utang 100 hanya boleh dipotong tepat sekali (saldo akhir = 200 - 100 = 100, utang = 0).
	hashes := []string{"h-repay-1", "h-repay-2"}
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, len(hashes))
	for i, h := range hashes {
		wg.Add(1)
		go func(idx int, hash string) {
			defer wg.Done()
			<-start
			_, errs[idx] = f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, hash, 100))
		}(i, h)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil && f.ms.DriverName() == "sqlite" && strings.Contains(err.Error(), "SQLITE_BUSY") {
			// Pada SQLite, ulangi transaksi yang kena busy lock.
			if _, rerr := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, hashes[i], 100)); rerr != nil {
				t.Fatalf("retry kredit %s gagal: %v", hashes[i], rerr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("kredit paralel %s gagal: %v", hashes[i], err)
		}
	}

	bal := f.assertInvariant(t, f.guest)
	debt, err := f.stars.Debt(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	if bal != 100 || debt != 0 {
		t.Fatalf("hasil pelunasan paralel: balance=%d debt=%d, want 100/0", bal, debt)
	}
}

func TestStarsPlay_DebtBlocksEscrowAndInstantPurchase(t *testing.T) {
	f, tok := setupStars(t, "st_play_debt_escrow.db")
	ctx := t.Context()

	// Buat utang 100 Star: beli 100 -> masuk grup instan -> void.
	if _, err := f.stars.CreditPlayPurchase(ctx, playCredit(f.guest, "h-esc-init", 100)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.PurchaseAccess(ctx, tok, f.guest, 100, "idem-esc-init"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.VoidPlayPurchase(ctx, "h-esc-init", 7); err != nil {
		t.Fatal(err)
	}

	// Buat grup berbayar ber-escrow (require_approval=true) lalu beri saldo uji 200 ke f.guest.
	gEsc, err := f.gs.CreateGroup("Grup Escrow Utang", "", "", f.creator, "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, gEsc.ID, 50, true); err != nil {
		t.Fatal(err)
	}
	permStore := store.NewGroupPermissionStore(f.ms.DB(), f.ms.DriverName())
	reqApp := true
	if _, err := permStore.Update(ctx, gEsc.ID, f.creator, store.GroupPermissionsPatch{RequireApproval: &reqApp}); err != nil {
		t.Fatal(err)
	}
	linkEsc, err := f.inv.CreateOrReset(ctx, gEsc.ID, f.creator, false)
	if err != nil {
		t.Fatal(err)
	}

	// Saat saldo 0 DAN berutang, tetap mengembalikan ErrStarsDebt (bukan ErrInsufficientStars).
	if _, err := f.stars.PurchaseAccess(ctx, linkEsc.Token, f.guest, 50, "idem-debt-zero-bal"); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("escrow saldo 0 saat berutang: got %v, want ErrStarsDebt", err)
	}
	f.grant(t, f.guest, 200, "grant-debtor-200")

	// Pembelian escrow wajib ditolak ErrStarsDebt, tanpa escrow aktif & tanpa potongan saldo.
	if _, err := f.stars.PurchaseAccess(ctx, linkEsc.Token, f.guest, 50, "idem-debt-esc"); !errors.Is(err, store.ErrStarsDebt) {
		t.Fatalf("escrow saat berutang: got %v, want ErrStarsDebt", err)
	}
	if esc, err := f.stars.ActiveEscrowForGroupBuyer(ctx, gEsc.ID, f.guest); err != nil || esc != nil {
		t.Fatalf("tidak boleh ada escrow aktif: %+v %v", esc, err)
	}
	if bal := f.assertInvariant(t, f.guest); bal != 200 {
		t.Fatalf("saldo tidak boleh terpotong: %d, want 200", bal)
	}
}
