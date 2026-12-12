package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/group"
	groupinfra "github.com/bms-del112/wuzz-chat/internal/group/infra"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestStarsEscrowAndPermissions_HTTPEndToEnd(t *testing.T) {
	sqlStore, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "stars_escrow_http.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlStore.Close() })

	us := store.NewSQLUserStore(sqlStore.DB(), sqlStore.DriverName())
	gs := store.NewSQLGroupStore(sqlStore.DB(), sqlStore.DriverName())
	perms := store.NewGroupPermissionStore(sqlStore.DB(), sqlStore.DriverName())
	inviteStore := store.NewInviteLinkStore(sqlStore.DB(), sqlStore.DriverName())
	starStore := store.NewStarStore(sqlStore.DB(), sqlStore.DriverName(), inviteStore)
	inviteStore.SetStarStore(starStore)

	mk := func(name string) *auth.UserClaims {
		u, err := us.Register(name, name, "pass12345")
		if err != nil {
			t.Fatal(err)
		}
		return &auth.UserClaims{UserID: u.ID, TenantID: "default"}
	}
	creator := mk("eh_creator")
	buyer := mk("eh_buyer")
	staf := mk("eh_staf")
	staf.SystemRole = store.SystemRoleWuzzAdmin

	// Beri creator Google link & umur akun 10 hari.
	old := time.Now().UTC().Add(-10 * 24 * time.Hour)
	_, _ = sqlStore.DB().Exec(`UPDATE users SET created_at = ? WHERE id = ?`, old, creator.UserID)
	_, _ = sqlStore.DB().Exec(`INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, name, created_at, updated_at) VALUES (?, ?, 'oauth', ?, '{}', 'Google', ?, ?)`,
		"cred_eh", creator.UserID, "google:sub_eh", old, old)

	pubGrp, err := gs.CreateGroup("Publik VIP", "komunitas", "", creator.UserID, "pubvip", true, nil)
	if err != nil {
		t.Fatal(err)
	}

	repo := groupinfra.NewSQLGroupRepository(gs, us)
	groupSvc := group.NewGroupService(repo, repo, nil, nil)
	groupSvc.SetPaidGroupChecker(starStore)
	h := NewGroupHandlerWithServices(groupSvc, nil, gs, us)
	h.SetPermissionStore(perms)
	h.SetInviteService(group.NewInviteService(inviteStore, repo))
	sh := NewStarsHandler(starStore, true, true, true)
	h.SetStarsHandler(sh)
	x := starsHTTP{t: t, group: h, stars: sh}

	// 1. Staf menyalakan open_creators_enabled & public_paid_groups_enabled
	st := store.DefaultStarSettings()
	st.OpenCreatorsEnabled = true
	st.PublicPaidGroupsEnabled = true
	st.UnverifiedPriceMax = 100
	if rr := x.do(http.MethodPut, "/api/admin/stars/settings", staf, st, nil); rr.Code != http.StatusOK {
		t.Fatalf("update settings: %d %s", rr.Code, rr.Body.String())
	}

	// 2. Non-admin ditolak di rute admin baru
	for _, path := range []string{"/api/admin/stars/disputes"} {
		if rr := x.do(http.MethodGet, path, buyer, nil, nil); rr.Code != http.StatusForbidden {
			t.Fatalf("non-admin %s harus 403, got %d", path, rr.Code)
		}
	}

	// 3. Creator mengatur grup publik berbayar 50 Star (tanpa approval manual Mitra!)
	if rr := x.do(http.MethodPut, "/api/groups/"+pubGrp.ID+"/paid", creator, map[string]any{"price_stars": 50, "enabled": true}, nil); rr.Code != http.StatusOK {
		t.Fatalf("set public paid: %d %s", rr.Code, rr.Body.String())
	}

	// 4. Bypass POST /api/groups/{id}/join wajib ditolak 402 payment_required!
	if rr := x.do(http.MethodPost, "/api/groups/"+pubGrp.ID+"/join", buyer, nil, nil); rr.Code != http.StatusPaymentRequired || !strings.Contains(rr.Body.String(), "payment_required") {
		t.Fatalf("bypass join publik berbayar harus 402 payment_required, got %d %s", rr.Code, rr.Body.String())
	}

	// 5. Search public groups mengembalikan is_paid & price_stars
	reqSearch := httptest.NewRequest(http.MethodGet, "/api/groups/search?q=Publik", nil)
	reqSearch = reqSearch.WithContext(auth.SetUserContext(reqSearch.Context(), buyer))
	rrSearch := httptest.NewRecorder()
	h.SearchPublicGroups(rrSearch, reqSearch)
	if rrSearch.Code != http.StatusOK || !strings.Contains(rrSearch.Body.String(), `"is_paid":true`) || !strings.Contains(rrSearch.Body.String(), `"price_stars":50`) {
		t.Fatalf("search public paid gagal: %d %s", rrSearch.Code, rrSearch.Body.String())
	}

	// 6. Nyalakan require_approval lewat PATCH /api/groups/{id}/permissions
	if rr := x.do(http.MethodPatch, "/api/groups/"+pubGrp.ID+"/permissions", creator, map[string]any{"require_approval": true}, nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"require_approval":true`) {
		t.Fatalf("patch permissions: %d %s", rr.Code, rr.Body.String())
	}

	// 7. Beri saldo uji ke buyer -> POST /api/groups/{id}/purchase masuk Escrow (pending)
	if rr := x.do(http.MethodPost, "/api/admin/stars/users/"+buyer.UserID+"/test-grant", staf, map[string]any{"stars": 200, "reason": "uji"}, map[string]string{"Idempotency-Key": "tg_eh_1"}); rr.Code != http.StatusOK {
		t.Fatalf("test-grant: %d %s", rr.Code, rr.Body.String())
	}
	rrBuy := x.do(http.MethodPost, "/api/groups/"+pubGrp.ID+"/purchase", buyer, map[string]any{"expected_price": 50}, map[string]string{"Idempotency-Key": "pub_esc_1"})
	if rrBuy.Code != http.StatusOK {
		t.Fatalf("public purchase escrow: %d %s", rrBuy.Code, rrBuy.Body.String())
	}
	var buyRes store.PurchaseResult
	_ = json.Unmarshal(rrBuy.Body.Bytes(), &buyRes)
	if buyRes.Status != store.InviteStatusPending || buyRes.Balance != 150 || buyRes.EscrowID == "" {
		t.Fatalf("hasil purchase escrow salah: %+v", buyRes)
	}

	// 8. GET /api/groups/{id} untuk buyer menampilkan my_join_status=pending & my_escrow_stars=50
	rrDet := x.do(http.MethodGet, "/api/groups/"+pubGrp.ID, buyer, nil, nil)
	if rrDet.Code != http.StatusOK || !strings.Contains(rrDet.Body.String(), `"my_join_status":"pending"`) || !strings.Contains(rrDet.Body.String(), `"my_escrow_stars":50`) {
		t.Fatalf("detail grup publik escrow salah: %d %s", rrDet.Code, rrDet.Body.String())
	}

	// 9. Buyer membatalkan sendiri via DELETE /api/groups/{id}/join-request -> Star balik 200!
	if rr := x.do(http.MethodDelete, "/api/groups/"+pubGrp.ID+"/join-request", buyer, nil, nil); rr.Code != http.StatusOK {
		t.Fatalf("cancel public escrow: %d %s", rr.Code, rr.Body.String())
	}
	rrW := x.do(http.MethodGet, "/api/me/stars", buyer, nil, nil)
	if rrW.Code != http.StatusOK || !strings.Contains(rrW.Body.String(), `"balance":200`) {
		t.Fatalf("saldo setelah cancel harus 200: %d %s", rrW.Code, rrW.Body.String())
	}

	// 10. Admin KYC + Blokir darurat
	if rr := x.do(http.MethodPost, "/api/admin/stars/creators/kyc", staf, map[string]any{"user": creator.UserID, "verified": true, "note": "ok"}, nil); rr.Code != http.StatusOK {
		t.Fatalf("kyc: %d %s", rr.Code, rr.Body.String())
	}
	if rr := x.do(http.MethodPost, "/api/admin/stars/creators/block", staf, map[string]any{"user": creator.UserID, "blocked": true, "reason": "uji blokir"}, nil); rr.Code != http.StatusOK {
		t.Fatalf("block: %d %s", rr.Code, rr.Body.String())
	}
}
