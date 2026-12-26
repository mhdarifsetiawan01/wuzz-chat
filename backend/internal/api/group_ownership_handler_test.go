package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestGroupOwnershipHandler_TransferDeleteRestoreAndLeaveCodes(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "group_ownership_api.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	h := NewGroupHandler(gs, us)

	owner, _ := us.Register("own_api_1", "Owner", "password123")
	member, _ := us.Register("own_api_2", "Member", "password123")

	ownerTok, _, _ := auth.GenerateSessionTokenWithRole(owner.ID, owner.Username, owner.DisplayName, "default", "", "user")
	memberTok, _, _ := auth.GenerateSessionTokenWithRole(member.ID, member.Username, member.DisplayName, "default", "", "user")

	grp, err := gs.CreateGroup("Grup Api Test", "", "", owner.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	call := func(method, path, tok string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		auth.RequireJWT()(http.HandlerFunc(h.RouteGroupRequest)).ServeHTTP(rec, req)
		return rec
	}

	// 1. Creator self-leave saat masih ada anggota -> 409 creator_must_transfer
	rec := call(http.MethodDelete, "/api/groups/"+grp.ID+"/members/"+owner.ID, ownerTok, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("ekspektasi 409 creator_must_transfer, dapat %d: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "creator_must_transfer" {
		t.Fatalf("code harus creator_must_transfer, dapat: %+v", errResp)
	}

	// 2. Non-creator mencoba transfer -> 403 creator_only
	rec = call(http.MethodPost, "/api/groups/"+grp.ID+"/transfer-ownership", memberTok, map[string]string{"target_user_id": owner.ID})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-creator transfer harus 403, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Creator transfer ke member -> 200 OK
	rec = call(http.MethodPost, "/api/groups/"+grp.ID+"/transfer-ownership", ownerTok, map[string]string{"target_user_id": member.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("transfer valid harus 200, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Mantan creator (sekarang admin) keluar -> 200 OK
	rec = call(http.MethodDelete, "/api/groups/"+grp.ID+"/members/"+owner.ID, ownerTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mantan creator keluar harus 200, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Pemilik baru (satu-satunya anggota) mencoba self-leave -> 409 creator_must_delete
	rec = call(http.MethodDelete, "/api/groups/"+grp.ID+"/members/"+member.ID, memberTok, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("solo creator leave harus 409 creator_must_delete, dapat %d: %s", rec.Code, rec.Body.String())
	}
	errResp = map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "creator_must_delete" {
		t.Fatalf("code harus creator_must_delete, dapat: %+v", errResp)
	}

	// 6. Soft-delete dengan nama salah -> 400 confirm_title_mismatch
	rec = call(http.MethodDelete, "/api/groups/"+grp.ID, memberTok, map[string]string{"confirm_title": "Salah"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("confirm_title salah harus 400, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Soft-delete dengan earnings pending -> 409 pending_creator_earnings + earliest_clear_at
	now := time.Now().UTC()
	_, _ = ms.DB().Exec(
		`INSERT INTO creator_earnings (id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars, gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, dispute_reason, available_at, created_at)
		 VALUES ('ce_api_1', 'default', ?, ?, 'group_access', ?, ?, 'led_api_1', 50, 5000, 3250, 'IDR', 100, 15, 20, 'pending', '', ?, ?)`,
		member.ID, grp.ID, grp.ID, owner.ID, now.Add(5*24*time.Hour), now,
	)
	rec = call(http.MethodDelete, "/api/groups/"+grp.ID, memberTok, map[string]string{"confirm_title": "Grup Api Test"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("pending earnings harus 409, dapat %d: %s", rec.Code, rec.Body.String())
	}
	errResp = map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "pending_creator_earnings" || errResp["earliest_clear_at"] == nil {
		t.Fatalf("payload pending_creator_earnings tidak lengkap: %+v", errResp)
	}
	_, _ = ms.DB().Exec(`UPDATE creator_earnings SET status = 'available' WHERE id = 'ce_api_1'`)

	// 8. Soft-delete valid -> 200 pending_deletion
	rec = call(http.MethodDelete, "/api/groups/"+grp.ID, memberTok, map[string]string{"confirm_title": "Grup Api Test"})
	if rec.Code != http.StatusOK {
		t.Fatalf("soft-delete valid harus 200, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// 9. Restore dalam 7 hari -> 200 active
	rec = call(http.MethodPost, "/api/groups/"+grp.ID+"/restore", memberTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore valid harus 200, dapat %d: %s", rec.Code, rec.Body.String())
	}
}
