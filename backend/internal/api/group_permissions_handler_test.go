package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestGroupPermissionsHandler_MuteAndSlowModeEndpoints(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gperm_api.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	gh := NewGroupHandler(gs, us)
	gh.SetPermissionStore(ps)

	mk := func(u string) (string, string) {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		tok, err := auth.GenerateToken(usr.ID, usr.Username, usr.Role)
		if err != nil {
			t.Fatalf("token %s: %v", u, err)
		}
		return usr.ID, tok
	}

	creatorID, creatorTok := mk("gpapi_creator")
	adminID, adminTok := mk("gpapi_admin")
	memberID, memberTok := mk("gpapi_member")

	grp, err := gs.CreateGroup("Grup API", "", "", creatorID, "gpapi1", true, []string{adminID, memberID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := gs.UpdateMemberRole(grp.ID, creatorID, adminID, "admin"); err != nil {
		t.Fatalf("promote admin: %v", err)
	}

	reqJSON := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		auth.RequireJWT()(http.HandlerFunc(gh.RouteGroupRequest)).ServeHTTP(rr, req)
		return rr
	}

	// 1. PATCH slow_mode_seconds tidak valid -> 400 invalid_slow_mode
	rr := reqJSON(http.MethodPatch, "/api/groups/"+grp.ID+"/permissions", creatorTok, map[string]any{
		"member_permissions": map[string]any{
			"send_messages":     true,
			"send_media":        true,
			"send_links":        false,
			"slow_mode_seconds": 45,
		},
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("slow_mode=45 expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 2. PATCH slow_mode_seconds=30 & send_links=false -> 200
	rr = reqJSON(http.MethodPatch, "/api/groups/"+grp.ID+"/permissions", creatorTok, map[string]any{
		"member_permissions": map[string]any{
			"send_messages":     true,
			"send_media":        false,
			"send_links":        false,
			"slow_mode_seconds": 30,
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("PATCH permissions expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 3. POST mute member oleh admin -> 200
	rr = reqJSON(http.MethodPost, "/api/groups/"+grp.ID+"/members/"+memberID+"/mute", adminTok, map[string]any{
		"duration": "1h",
		"reason":   "Spam tautan",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("POST mute expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 4. POST mute creator oleh admin -> 403
	rr = reqJSON(http.MethodPost, "/api/groups/"+grp.ID+"/members/"+creatorID+"/mute", adminTok, map[string]any{
		"duration": "15m",
	})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("admin mute creator expected 403, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 5. GET permissions oleh member menampilkan my_mute.is_muted=true dan slow_mode_seconds=30
	rr = reqJSON(http.MethodGet, "/api/groups/"+grp.ID+"/permissions", memberTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET permissions expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}
	var parsed struct {
		Permissions store.GroupPermissions  `json:"permissions"`
		MyRole      string                  `json:"my_role"`
		MyMute      *store.MemberMuteStatus `json:"my_mute"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal GET permissions: %v", err)
	}
	if parsed.Permissions.Member.SlowModeSeconds != 30 || parsed.Permissions.Member.SendLinks || parsed.MyRole != "member" || parsed.MyMute == nil || !parsed.MyMute.IsMuted {
		t.Fatalf("GET permissions payload salah: %+v", parsed)
	}

	// 6. DELETE unmute oleh admin -> 200
	rr = reqJSON(http.MethodDelete, "/api/groups/"+grp.ID+"/members/"+memberID+"/mute", adminTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE mute expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}
}
