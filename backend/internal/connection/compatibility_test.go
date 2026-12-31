package connection_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestFollowCompatibilityMixedClients(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			repo := connectioninfra.NewSQLConnectionRepository(e.ms.DB(), driver)
			us := store.NewSQLUserStore(e.ms.DB(), driver)
			legacy := connection.NewConnectionService(repo, us, e.cfg)
			legacy.ConfigureContactPolicy(true, false)
			modern := legacy.FollowService()
			h := api.NewConnectionHandlerWithService(legacy)
			// Exercise old URL/payloads after cutover. No implicit reverse follow,
			// stale acceptance or unfriend translation may write either model.
			for _, req := range []struct{ method, path, body string }{
				{"POST", "/api/connections/request", `{"target_user_id":"b"}`},
				{"POST", "/api/connections/respond", `{"connection_id":"archived-id","action":"accept"}`},
				{"DELETE", "/api/connections/b", ``},
				{"GET", "/api/connections/pending?direction=incoming", ``},
			} {
				r := httptest.NewRequest(req.method, req.path, strings.NewReader(req.body))
				r = r.WithContext(auth.SetUserContext(e.ctx, &auth.UserClaims{UserID: "a", TenantID: "default"}))
				w := httptest.NewRecorder()
				h.RouteConnectionRequest(w, r)
				if w.Code != 426 || !strings.Contains(w.Body.String(), "UPGRADE_REQUIRED") {
					t.Fatalf("%s: %d %s", req.path, w.Code, w.Body.String())
				}
			}
			e.count(`SELECT COUNT(*) FROM user_connections`, 0)
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			if _, err := modern.Mutate(e.ctx, "a", "b", "follow"); err != nil {
				t.Fatal(err)
			}
			r, err := legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || r.Status != connection.StatusNone || !r.CanMessage || r.CanCall {
				t.Fatalf("one-way %+v %v", r, err)
			}
			if _, err = modern.Mutate(e.ctx, "b", "a", "follow"); err != nil {
				t.Fatal(err)
			}
			list, err := legacy.ListFriends(e.ctx, "a", "", 1)
			if err != nil || len(list.Friends) != 1 || list.Friends[0].ID != "b" {
				t.Fatalf("mutual %+v %v", list, err)
			}
			r, err = legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || r.Status != connection.StatusAccepted || !r.CanCall {
				t.Fatalf("mutual status %+v %v", r, err)
			}
			// New privacy applies to the legacy can_call flag; old IsFriend cache
			// must not survive an unfollow or be consulted for grants.
			nobody := "nobody"
			if _, err = modern.Privacy(e.ctx, "b", &connection.PrivacyPatch{Call: &nobody}); err != nil {
				t.Fatal(err)
			}
			r, err = legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || r.CanCall {
				t.Fatal("nobody projection", r, err)
			}
			if _, err = modern.Mutate(e.ctx, "a", "b", "unfollow"); err != nil {
				t.Fatal(err)
			}
			if friend, err := legacy.IsFriend(e.ctx, "default", "a", "b"); err != nil || friend {
				t.Fatal("stale mutual", friend, err)
			}
			if err = legacy.BlockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			r, err = legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || !r.BlockedByMe || r.CanMessage || r.CanCall {
				t.Fatal("block", r, err)
			}
			if err = legacy.UnblockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			if _, err = legacy.GetConnectionStatus(e.ctx, "a", "x"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal("tenant", err)
			}
			// Single pending is representable; crossed pending is ambiguous.
			e.private("a", true)
			e.private("b", true)
			if _, err = modern.Mutate(e.ctx, "a", "b", "follow"); err != nil {
				t.Fatal(err)
			}
			r, err = legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || r.Status != connection.StatusPending || r.Direction != "outgoing" || r.ConnectionID == "" {
				t.Fatal("pending", r, err)
			}
			if _, err = modern.Mutate(e.ctx, "b", "a", "follow"); err != nil {
				t.Fatal(err)
			}
			r, err = legacy.GetConnectionStatus(e.ctx, "a", "b")
			if err != nil || r.Status != connection.StatusNone || r.ConnectionID != "" {
				t.Fatal("crossed", r, err)
			}
		})
	}
}

func TestFollowCompatibilityRecoveryPreservesEnforcement(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			repo := connectioninfra.NewSQLConnectionRepository(e.ms.DB(), driver)
			legacy := connection.NewConnectionService(repo, store.NewSQLUserStore(e.ms.DB(), driver), e.cfg)
			legacy.ConfigureContactPolicy(true, true)
			modern := legacy.FollowService()
			e.ms.ConfigureDMContactPolicy(true, nil)
			room := dmRoom(t, e, "a", "b")
			e.exec(`UPDATE users SET dm_privacy='friends',call_privacy='nobody' WHERE id='b'`)
			e.exec(`UPDATE conversation_members SET reply_permission='revoked' WHERE user_id='b'`)
			if _, err := modern.Mutate(e.ctx, "a", "b", "follow"); !errors.Is(err, connection.ErrContactUnavailable) {
				t.Fatal(err)
			}
			if err := modern.RemoveFollower(e.ctx, "b", "a", "old"); !errors.Is(err, connection.ErrContactUnavailable) {
				t.Fatal(err)
			}
			if _, err := modern.Review(e.ctx, "b", "stale", "accept"); !errors.Is(err, connection.ErrContactUnavailable) {
				t.Fatal(err)
			}
			if _, err := modern.Privacy(e.ctx, "b", &connection.PrivacyPatch{}); !errors.Is(err, connection.ErrContactUnavailable) {
				t.Fatal(err)
			}
			dmDenied(t, e, "old-client-send", room, "a", store.ErrContactRestricted)
			checker := connection.NewPrivacyCallChecker(store.NewSQLUserStore(e.ms.DB(), driver), legacy)
			checker.ConfigureContactPolicy(connection.NewCallService(repo), true)
			if ok, code := checker.IsCallAllowed(e.ctx, "default", "a", room); ok || code != "CONTACT_RESTRICTED" {
				t.Fatal(ok, code)
			}
			if err := legacy.BlockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			if err := legacy.UnblockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, room, "b", "revoked")
			if err := e.ms.RevokeReplyPermission(e.ctx, "default", room, "a"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFollowCompatibilityMutualPagination(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			legacy := connection.NewConnectionService(connectioninfra.NewSQLConnectionRepository(e.ms.DB(), driver), store.NewSQLUserStore(e.ms.DB(), driver), e.cfg)
			legacy.ConfigureContactPolicy(true, false)
			for _, peer := range []string{"b", "c", "d"} {
				e.mutate("a", peer, "follow")
				e.mutate(peer, "a", "follow")
			}
			// A stable ID tie break must handle all directions with the same timestamp.
			e.exec(`UPDATE user_follows SET created_at=?`, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
			seen := map[string]bool{}
			cursor := ""
			for page := 0; page < 3; page++ {
				p, err := legacy.ListFriends(e.ctx, "a", cursor, 1)
				if err != nil || len(p.Friends) != 1 || seen[p.Friends[0].ID] {
					t.Fatalf("page %+v %v", p, err)
				}
				seen[p.Friends[0].ID] = true
				if p.HasMore != (page < 2) {
					t.Fatal("pagination", page, p.HasMore)
				}
				cursor = p.NextCursor
			}
			if err := legacy.BlockUser(e.ctx, "a", "c"); err != nil {
				t.Fatal(err)
			}
			e.exec(`UPDATE users SET username='deleted_d',password_hash='' WHERE id='d'`)
			p, err := legacy.ListFriends(e.ctx, "a", "", 50)
			if err != nil || len(p.Friends) != 1 || p.Friends[0].ID != "b" {
				t.Fatalf("filtered %+v %v", p, err)
			}
		})
	}
}
