package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	feedinfra "github.com/bms-del112/wuzz-chat/internal/feed/infra"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestSocialProfileAudience(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "profile.db")
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			messageStore, err := store.NewSQLMessageStore(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer messageStore.Close()
			db := messageStore.DB()
			if _, err = store.PrepareFollowContactMigration(t.Context(), db, driver); err != nil {
				t.Fatal(err)
			}
			users := store.NewSQLUserStore(db, driver)
			owner := createTestUser(t, messageStore, users, "profile_owner", "Owner", "user")
			guest := createTestUser(t, messageStore, users, "profile_guest", "Guest", "user")
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`UPDATE users SET bio='Private bio',metadata='{"website":"https://example.test"}',is_private_account=TRUE WHERE id=$1`, owner.ID)
			exec(`INSERT INTO user_follows VALUES ('out','default',$1,$2,'accepted',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, owner.ID, guest.ID)
			exec(`INSERT INTO user_follows VALUES ('in','default',$1,$2,'pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, guest.ID, owner.ID)
			handler := api.NewChatHandler(users, messageStore)
			handler.SetFollowHandler(&api.FollowHandler{
				Ready: true, Service: connection.NewFollowService(connectioninfra.NewSQLConnectionRepository(db, driver), config.ConfigConnection{}),
			})
			feedRepo := feedinfra.NewSQLFeedRepository(db, driver)
			feedRepo.SetFollowActive(true)
			feedService := feed.NewFeedService(feedRepo)
			for _, content := range []string{"First post", "Second post"} {
				if _, err := feedService.CreatePost(t.Context(), "default", owner.ID, "user", feed.CreatePostInput{Content: content}); err != nil {
					t.Fatal(err)
				}
			}
			feedHandler := api.NewFeedHandlerWithService(feedService)
			posts := func(viewer *store.User, tenant, cursor string, privacyHeader bool) feed.AuthorPostsResponse {
				t.Helper()
				r := withClaims(httptest.NewRequest(http.MethodGet, "/api/feed/authors/"+owner.ID+"?limit=1", nil), viewer, tenant)
				q := r.URL.Query()
				q.Set("before", cursor)
				r.URL.RawQuery = q.Encode()
				if privacyHeader {
					r.Header.Set("X-Feed-Privacy", "1")
				}
				w := httptest.NewRecorder()
				feedHandler.RouteFeedRequest(w, r)
				var page feed.AuthorPostsResponse
				if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" || json.Unmarshal(w.Body.Bytes(), &page) != nil {
					t.Fatalf("author posts: %d %s", w.Code, w.Body)
				}
				return page
			}
			profile := func(viewer *store.User, social bool) map[string]any {
				t.Helper()
				path := "/api/users/profile?id=" + owner.ID
				if social {
					path += "&social=1"
				}
				w := httptest.NewRecorder()
				handler.GetUserProfile(w, withClaims(httptest.NewRequest(http.MethodGet, path, nil), viewer, "default"))
				if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
					t.Fatalf("profile: %d %s", w.Code, w.Body)
				}
				var body map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				return body
			}

			locked := profile(guest, true)
			if locked["social_profile_access"] != false || locked["bio"] != nil || locked["metadata"] != nil ||
				locked["following_count"] != float64(1) || locked["follower_count"] != float64(0) {
				t.Fatalf("pending profile: %+v", locked)
			}
			if legacy := profile(guest, false); legacy["following_count"] != nil || legacy["bio"] != nil || legacy["metadata"] != nil {
				t.Fatalf("legacy profile: %+v", legacy)
			}
			if page := posts(guest, "default", "", true); page.Total == nil || *page.Total != 0 || len(page.Posts) != 0 || page.HasMore {
				t.Fatalf("pending follower saw posts: %+v", page)
			}
			exec(`UPDATE user_follows SET status='accepted' WHERE id='in'`)
			for _, viewer := range []*store.User{guest, owner} {
				body := profile(viewer, true)
				if body["social_profile_access"] != true || body["bio"] != "Private bio" || body["metadata"] == nil || body["follower_count"] != float64(1) {
					t.Fatalf("authorized profile: %+v", body)
				}
			}
			first := posts(guest, "default", "", true)
			if first.Total == nil || *first.Total != 2 || len(first.Posts) != 1 || !first.HasMore || first.NextCursor == "" {
				t.Fatalf("approved follower page: %+v", first)
			}
			next := posts(guest, "default", first.NextCursor, true)
			if next.Total != nil || next.HasMore || len(next.Posts) != 1 || next.Posts[0].ID == first.Posts[0].ID {
				t.Fatalf("invalid continuation: %+v", next)
			}
			if legacy := posts(guest, "default", "", false); len(legacy.Posts) != 0 {
				t.Fatalf("legacy client saw private profile posts: %+v", legacy)
			}
			if other := posts(guest, "other", "", true); len(other.Posts) != 0 {
				t.Fatalf("cross-tenant profile posts: %+v", other)
			}
			r := withClaims(httptest.NewRequest(http.MethodGet, "/api/users/profile?id="+owner.ID+"&social=1", nil), guest, "other")
			w := httptest.NewRecorder()
			handler.GetUserProfile(w, r.WithContext(tenantshared.WithTenant(r.Context(), "other")))
			if w.Code != http.StatusNotFound {
				t.Fatalf("cross-tenant profile response: %d %s", w.Code, w.Body)
			}
			exec(`DELETE FROM user_follows WHERE id='in'`)
			if revoked := posts(guest, "default", first.NextCursor, true); len(revoked.Posts) != 0 {
				t.Fatalf("stale cursor retained private access: %+v", revoked)
			}
			exec(`UPDATE users SET is_private_account=FALSE WHERE id=$1`, owner.ID)
			for _, pair := range [][2]string{{guest.ID, owner.ID}, {owner.ID, guest.ID}} {
				exec(`INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at)
					VALUES ('block','default',$1,$2,'blocked',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, pair[0], pair[1])
				body := profile(guest, true)
				if body["social_profile_access"] != false || body["bio"] != nil || body["metadata"] != nil ||
					body["follower_count"] != nil || body["following_count"] != nil {
					t.Fatalf("blocked profile: %+v", body)
				}
				if page := posts(guest, "default", "", true); len(page.Posts) != 0 || page.Total == nil || *page.Total != 0 {
					t.Fatalf("blocked guest saw posts: %+v", page)
				}
				exec(`DELETE FROM user_connections WHERE id='block'`)
			}
		})
	}
}
