package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestRoleLabelsHandler_RBACConfigSyncAndCRUD(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", "file:role_labels_api_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	userStore := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	adminUser, _ := userStore.Register("super_admin_rl", "Super Admin", "Secret123!")
	modUser, _ := userStore.Register("mod_user_rl", "Mod User", "Secret123!")
	regUser, _ := userStore.Register("reg_user_rl", "Regular User", "Secret123!")
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_admin' WHERE id = ?`, adminUser.ID)
	_, _ = ms.DB().Exec(`UPDATE users SET system_role = 'wuzz_moderator' WHERE id = ?`, modUser.ID)

	modStore, err := store.NewSQLModerationStore(ms.DB(), ms.DriverName())
	if err != nil {
		t.Fatalf("NewSQLModerationStore: %v", err)
	}
	rolePolicy := authz.NewRolePolicy(modStore)
	rlStore := store.NewGroupRoleLabelStore(ms.DB(), ms.DriverName())
	rlHandler := NewRoleLabelsHandler(rlStore, rolePolicy)

	mediaHandler := NewMediaHandler(nil, ms)
	mediaHandler.SetGroupRoleLabelStore(rlStore)

	withUser := func(req *http.Request, u *store.User, role string) *http.Request {
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:     u.ID,
			Username:   u.Username,
			SystemRole: role,
		})
		return req.WithContext(ctx)
	}

	// 1. Public GET /api/config memuat default "Creator", "Admin", "Anggota"
	recCfg := httptest.NewRecorder()
	mediaHandler.Config(recCfg, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if recCfg.Code != http.StatusOK {
		t.Fatalf("GET /api/config status %d", recCfg.Code)
	}
	var cfg1 AppConfigResponse
	if err := json.Unmarshal(recCfg.Body.Bytes(), &cfg1); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if len(cfg1.GroupRoleLabels) != 3 || cfg1.GroupRoleLabels[0].DisplayLabel != "Creator" || cfg1.ConfigVersion == "" {
		t.Fatalf("unexpected default config: %+v", cfg1)
	}

	// 2. User biasa & wuzz_moderator ditolak 403 di /api/admin/group-role-labels
	for _, tc := range []struct {
		name string
		u    *store.User
		role string
	}{
		{"regular user", regUser, "user"},
		{"moderator", modUser, "wuzz_moderator"},
	} {
		rec := httptest.NewRecorder()
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/admin/group-role-labels", nil), tc.u, tc.role)
		rlHandler.Handle(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s expected 403, got %d", tc.name, rec.Code)
		}
	}

	// 3. wuzz_admin ubah label "creator" -> "Pemilik" -> langsung tercermin di GET /api/config
	bodyPut := bytes.NewBufferString(`{"display_label":"Pemilik","display_label_en":"Owner","badge_variant":"amber","show_in_chat":true,"sort_order":10}`)
	recPut := httptest.NewRecorder()
	rlHandler.Handle(recPut, withUser(httptest.NewRequest(http.MethodPut, "/api/admin/group-role-labels/creator", bodyPut), adminUser, "wuzz_admin"))
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT creator expected 200, got %d: %s", recPut.Code, recPut.Body.String())
	}

	recCfg2 := httptest.NewRecorder()
	mediaHandler.Config(recCfg2, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	var cfg2 AppConfigResponse
	_ = json.Unmarshal(recCfg2.Body.Bytes(), &cfg2)
	if cfg2.GroupRoleLabels[0].DisplayLabel != "Pemilik" || cfg2.GroupRoleLabels[0].DisplayLabelEN != "Owner" || cfg2.ConfigVersion == cfg1.ConfigVersion {
		t.Fatalf("expected /api/config to reflect Pemilik/Owner and a new version, got %+v", cfg2)
	}

	// 4. wuzz_admin tambah custom role "mentor", hapus "mentor", dan gagal hapus "creator" (400)
	bodyPost := bytes.NewBufferString(`{"role_key":"mentor","display_label":"Mentor","badge_variant":"emerald","show_in_chat":true,"sort_order":35}`)
	recPost := httptest.NewRecorder()
	rlHandler.Handle(recPost, withUser(httptest.NewRequest(http.MethodPost, "/api/admin/group-role-labels", bodyPost), adminUser, "wuzz_admin"))
	if recPost.Code != http.StatusOK {
		t.Fatalf("POST mentor expected 200, got %d: %s", recPost.Code, recPost.Body.String())
	}

	recDelCore := httptest.NewRecorder()
	rlHandler.Handle(recDelCore, withUser(httptest.NewRequest(http.MethodDelete, "/api/admin/group-role-labels/creator", nil), adminUser, "wuzz_admin"))
	if recDelCore.Code != http.StatusBadRequest {
		t.Fatalf("DELETE core role expected 400, got %d", recDelCore.Code)
	}

	recDelCustom := httptest.NewRecorder()
	rlHandler.Handle(recDelCustom, withUser(httptest.NewRequest(http.MethodDelete, "/api/admin/group-role-labels/mentor", nil), adminUser, "wuzz_admin"))
	if recDelCustom.Code != http.StatusOK {
		t.Fatalf("DELETE mentor expected 200, got %d: %s", recDelCustom.Code, recDelCustom.Body.String())
	}
}
