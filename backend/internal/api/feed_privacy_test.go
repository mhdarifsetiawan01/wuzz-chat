package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	feedinfra "github.com/bms-del112/wuzz-chat/internal/feed/infra"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestFeedTimelineStableCursor(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "cursor.db")
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			sqlStore, err := store.NewSQLMessageStore(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer sqlStore.Close()
			db := sqlStore.DB()
			users := store.NewSQLUserStore(db, driver)
			owner := createTestUser(t, sqlStore, users, "cursor_owner", "Owner", "user")
			service := feed.NewFeedService(feedinfra.NewSQLFeedRepository(db, driver))
			ctx := t.Context()
			stamp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
			for i := range 6 {
				post, err := service.CreatePost(ctx, "default", owner.ID, "user", feed.CreatePostInput{Content: "Cursor fixture"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`UPDATE feed_posts SET is_pinned=$1, created_at=$2 WHERE id=$3`, i < 3, stamp, post.ID); err != nil {
					t.Fatal(err)
				}
			}
			list := func(cursor string, limit int) *feed.FeedTimelineResponse {
				t.Helper()
				page, err := service.ListTimeline(ctx, "default", owner.ID, "latest", "", "", cursor, 0, limit)
				if err != nil {
					t.Fatal(err)
				}
				return page
			}
			want := list("", 20).Posts
			cursor := ""
			for i := 0; i < 6; i += 2 {
				page := list(cursor, 2)
				if len(page.Posts) != 2 || page.HasMore != (i < 4) || page.NextCursor == cursor {
					t.Fatalf("invalid page at offset %d: %+v", i, page)
				}
				for j, post := range page.Posts {
					if post.ID != want[i+j].ID || post.IsPinned != (i+j < 3) {
						t.Fatalf("unexpected post at index %d", i+j)
					}
				}
				cursor = page.NextCursor
			}
			if len(list(cursor, 2).Posts) != 0 || len(list("unpinned", 20).Posts) != 3 ||
				len(list(stamp.Add(time.Second).Format(time.RFC3339Nano), 20).Posts) != 3 {
				t.Fatal("end boundary or legacy cursor changed")
			}

			if _, err := db.Exec(`INSERT INTO feed_posts(id, tenant_id, user_id, content, post_type, created_at, updated_at)
				VALUES ('official','default',$1,'excluded','announcement',$2,$2)`, owner.ID, stamp); err != nil {
				t.Fatal(err)
			}
			cursor = ""
			prev := ""
			for i := 0; i < 6; i += 2 {
				page, err := service.ListAuthorPosts(ctx, "default", owner.ID, owner.ID, cursor, 2, false)
				if err != nil || len(page.Posts) != 2 || page.HasMore != (i < 4) {
					t.Fatalf("author cursor offset %d: %+v %v", i, page, err)
				}
				if i == 0 && (page.Total == nil || *page.Total != 6) || i > 0 && page.Total != nil {
					t.Fatalf("count visible only on the first page: %+v", page)
				}
				for _, post := range page.Posts {
					if post.PostType == "announcement" || (prev != "" && post.ID >= prev) {
						t.Fatalf("expected a unique personal post in descending ID order: %s after %s", post.ID, prev)
					}
					prev = post.ID
				}
				cursor = page.NextCursor
			}
		})
	}
}

func TestFeedPrivacyLifecycle(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "feed.db")
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			testFeedPrivacy(t, driver, dsn)
		})
	}
}

func testFeedPrivacy(t *testing.T, driver, dsn string) {
	sqlStore, err := store.NewSQLMessageStore(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlStore.Close()
	users := store.NewSQLUserStore(sqlStore.DB(), driver)
	db := sqlStore.DB()
	if _, err := store.PrepareFollowContactMigration(context.Background(), db, driver); err != nil {
		t.Fatal(err)
	}
	owner := createTestUser(t, sqlStore, users, "feed_owner", "Owner", "user")
	guest := createTestUser(t, sqlStore, users, "feed_guest", "Guest", "user")
	staff := createTestUser(t, sqlStore, users, "feed_staff", "Staff", "user")
	staff.SystemRole = feed.SystemRoleWuzzModerator
	exec := func(q string, args ...any) {
		t.Helper()
		if driver == "postgres" {
			for i := range args {
				q = strings.Replace(q, "?", fmt.Sprintf("$%d", i+1), 1)
			}
		}
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	repo := feedinfra.NewSQLFeedRepository(db, driver)
	repo.SetFollowActive(true)
	svc := feed.NewFeedService(repo)
	h := api.NewFeedHandlerWithService(svc)
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 640, 480))); err != nil {
		t.Fatal(err)
	}
	var originReads atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/private/") || r.URL.Query().Get("X-Amz-Signature") == "" || r.Header.Get("Authorization") != "" {
			t.Errorf("invalid storage request")
		}
		originReads.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(original.Len()))
		w.Write(original.Bytes())
	}))
	defer upstream.Close()
	cfg := storage.R2Config{Endpoint: upstream.URL, AccessKeyID: "test", SecretAccessKey: "test", Bucket: "public", FeedBucket: "private", PublicBaseURL: "https://media.example"}
	r2, err := storage.NewR2Storage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	tickets := store.NewUploadTicketStore(db, driver)
	h.SetPrivateMedia(r2.PrivateFeed(), tickets)
	svc.SetMediaVerifier(api.NewR2FeedMediaVerifier(r2))
	request := func(user *store.User, tenant, method, path, body string, want int) string {
		t.Helper()
		r := withClaims(httptest.NewRequest(method, "/api/feed"+path, strings.NewReader(body)), user, tenant)
		r.Header.Set("X-Feed-Privacy", "1")
		w := httptest.NewRecorder()
		if r.URL.Path == "/api/feed" {
			h.HandleFeedRoot(w, r)
		} else {
			h.RouteFeedRequest(w, r)
		}
		if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("Location") != "" {
			t.Fatalf("%s %s want %d got %d %s", method, path, want, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "feed.invalid") || strings.Contains(w.Body.String(), "media.example") {
			t.Fatal("storage handle disclosed")
		}
		return w.Body.String()
	}
	upload := api.NewMediaHandler(r2, nil)
	// A real SQL insert into a store without a ticket table must never expose the signed PUT.
	broken, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	upload.SetUploadTicketRecorder(store.NewUploadTicketStore(broken, "sqlite"))
	failed := httptest.NewRecorder()
	failReq := withClaims(httptest.NewRequest("POST", "/api/media/signed-upload-url?purpose=feed", strings.NewReader(`{"file_name":"example.png","mime_type":"image/png","file_size":608}`)), owner, "default")
	failReq.Header.Set("X-Feed-Privacy", "1")
	upload.CreateSignedUploadURL(failed, failReq)
	if failed.Code != 503 || failed.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(failed.Body.String(), "https:") || strings.Contains(failed.Body.String(), "object_key") {
		t.Fatal("failed ticket must withhold upload credentials")
	}
	upload.SetUploadTicketRecorder(tickets)
	rec := httptest.NewRecorder()
	uploadReq := withClaims(httptest.NewRequest("POST", "/api/media/signed-upload-url?purpose=feed", strings.NewReader(`{"file_name":"example.png","mime_type":"image/png","file_size":608}`)), owner, "default")
	uploadReq.Header.Set("X-Feed-Privacy", "1")
	upload.CreateSignedUploadURL(rec, uploadReq)
	var ticket struct {
		URL    string `json:"public_url"`
		Signed string `json:"signed_url"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &ticket) != nil || !r2.PrivateFeed().IsFeedObject(ticket.URL) || !strings.Contains(ticket.Signed, "/private/") {
		t.Fatalf("ticket %d %s", rec.Code, rec.Body.String())
	}
	content := "secret " + strings.Repeat("界", feed.ProfilePreviewTextLimit) + " END OF POST"
	payload := func(url string) string { return fmt.Sprintf(`{"content":%q,"media_urls":[%q]}`, content, url) }
	request(guest, "default", "POST", "", payload(ticket.URL), 400)
	request(owner, "default", "POST", "", payload(ticket.URL+"?x"), 400)
	request(owner, "default", "POST", "", payload("https://media.example/old.png"), 400)
	var post feed.FeedPost
	if err := json.Unmarshal([]byte(request(owner, "default", "POST", "", payload(ticket.URL), 201)), &post); err != nil {
		t.Fatal(err)
	}
	path := "/" + post.ID
	previewPath := "/authors/" + owner.ID + "?view=preview"
	thumbnailPath := path + "/thumbnail/0"
	if post.Content != content {
		t.Fatal("full detail must retain all post text")
	}
	before := originReads.Load()
	for range 2 {
		body := request(guest, "default", "GET", thumbnailPath, "", 200)
		cfg, err := jpeg.DecodeConfig(strings.NewReader(body))
		if err != nil || cfg.Width != 320 || cfg.Height != 240 || len(body) > 64<<10 {
			t.Fatalf("expected bounded JPEG, received %+v, %d bytes: %v", cfg, len(body), err)
		}
	}
	if originReads.Load() != before+1 {
		t.Fatal("repeated thumbnail request read the original again")
	}
	request(guest, "other", "GET", thumbnailPath, "", 404)
	request(guest, "default", "GET", path+"/thumbnail/1", "", 404)
	if len(post.MediaURLs) != 1 || post.MediaURLs[0] != "/api/feed"+path+"/media/0" {
		t.Fatalf("media projection %v", post.MediaURLs)
	}
	request(guest, "default", "GET", path+"/comments", "", 200)
	if body := request(guest, "default", "POST", path+"/comments", `{"content":"comment secret"}`, 201); !strings.Contains(body, guest.Username) {
		t.Fatal("comment missing author")
	}
	request(guest, "other", "GET", path, "", 404)
	request(guest, "default", "GET", path+"/media/0/thumb", "", 404)
	request(guest, "default", "GET", path+"/media/1", "", 404)
	ownerPrivate := false
	check := func(want bool) {
		t.Helper()
		status := 404
		if want {
			status = 200
		}
		for _, tab := range []string{"latest", "for_you", "explore"} {
			body := request(guest, "default", "GET", "?tab="+tab+"&limit=1", "", 200)
			wantTab := want
			if tab == "explore" && ownerPrivate {
				wantTab = false
			}
			if strings.Contains(body, "secret") != wantTab {
				t.Fatalf("timeline %s visibility %v", tab, wantTab)
			}
		}
		var profile feed.AuthorPostsResponse
		body := request(guest, "default", "GET", "/authors/"+owner.ID+"?limit=1", "", 200)
		if err := json.Unmarshal([]byte(body), &profile); err != nil {
			t.Fatal(err)
		}
		expected := 0
		if want {
			expected = 1
			if len(profile.Posts) == 1 {
				found := profile.Posts[0]
				if found.ID != post.ID || len(found.MediaURLs) != 1 || found.MediaURLs[0] != "/api/feed"+path+"/media/0" {
					t.Fatalf("profile projected a different post or image path: %+v", found)
				}
			}
		}
		if profile.Total == nil || *profile.Total != expected || len(profile.Posts) != expected || profile.HasMore {
			t.Fatalf("profile visibility want %v, got %s", want, body)
		}
		var preview feed.AuthorPostPreviewsResponse
		body = request(guest, "default", "GET", previewPath, "", 200)
		if err := json.Unmarshal([]byte(body), &preview); err != nil || len(preview.Posts) != expected || preview.Total == nil || *preview.Total != expected {
			t.Fatalf("preview visibility want %v, got %s: %v", want, body, err)
		}
		if want {
			item := preview.Posts[0]
			if item.ID != post.ID || !item.HasImage || item.PreviewImageURL != "/api/feed"+thumbnailPath ||
				item.Content != string([]rune(content)[:feed.ProfilePreviewTextLimit])+"…" ||
				strings.Contains(body, `"media_urls"`) || strings.Contains(body, `"metadata"`) {
				t.Fatalf("unexpected preview payload: %s", body)
			}
		}
		ids := request(guest, "default", "POST", "/access", fmt.Sprintf(`{"ids":[%q,"missing"]}`, post.ID), 200)
		if strings.Contains(ids, post.ID) != want {
			t.Fatal("batch visibility")
		}
		for _, suffix := range []string{"", "/comments", "/media/0", "/thumbnail/0"} {
			body := request(guest, "default", "GET", path+suffix, "", status)
			if want && suffix == "/media/0" && !bytes.Equal([]byte(body), original.Bytes()) {
				t.Fatal("image mismatch")
			}
			if !want && strings.Contains(body, "secret") {
				t.Fatal("denied data")
			}
		}
		request(guest, "default", "POST", path+"/like", "", status)
		if !want {
			request(guest, "default", "POST", path+"/comments", `{"content":"deny"}`, 404)
		}
	}
	check(true)
	for _, tenant := range []string{"other", "default"} {
		authorID := owner.ID
		if tenant == "default" {
			authorID = "missing"
		}
		if body := request(guest, tenant, "GET", "/authors/"+authorID, "", 200); !strings.Contains(body, `"total":0`) || strings.Contains(body, "secret") {
			t.Fatalf("invisible author response: %s", body)
		}
	}
	request(guest, "default", "GET", "/authors/"+owner.ID+"?before=invalid", "", 400)
	exec("UPDATE users SET is_private_account=TRUE WHERE id=?", owner.ID)
	ownerPrivate = true
	check(false)
	// An authorized public post must fill page one even behind a newer hidden post.
	exec("INSERT INTO feed_posts(id,tenant_id,user_id,content,created_at,updated_at) VALUES ('visible','default',?,'allowed','2025-01-01 00:00:00','2025-01-01 00:00:00')", guest.ID)
	body := request(guest, "default", "GET", "?tab=latest&limit=1", "", 200)
	if !strings.Contains(body, "allowed") || strings.Contains(body, "secret") || strings.Contains(body, `"has_more":true`) {
		t.Fatal("filtered after pagination")
	}
	exec("DELETE FROM feed_posts WHERE id='visible'")
	request(owner, "default", "GET", path, "", 200)
	request(staff, "default", "GET", path, "", 404)
	exec("INSERT INTO user_follows VALUES ('f','default',?,?,'pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", guest.ID, owner.ID)
	check(false)
	exec("UPDATE user_follows SET status='declined'")
	check(false)
	exec("UPDATE user_follows SET status='accepted'")
	check(true)
	// Old clients cannot cache restricted posts, even as approved followers.
	legacy := httptest.NewRecorder()
	h.RouteFeedRequest(legacy, withClaims(httptest.NewRequest("GET", "/api/feed"+path, nil), guest, "default"))
	if legacy.Code != 404 || strings.Contains(legacy.Body.String(), "secret") {
		t.Fatal("legacy client received private content")
	}
	legacy = httptest.NewRecorder()
	h.RouteFeedRequest(legacy, withClaims(httptest.NewRequest("GET", "/api/feed/authors/"+owner.ID, nil), guest, "default"))
	if legacy.Code != 200 || !strings.Contains(legacy.Body.String(), `"total":0`) || strings.Contains(legacy.Body.String(), "secret") {
		t.Fatal("legacy client received private profile posts")
	}
	repo.SetFollowActive(false)
	check(false)
	repo.SetFollowActive(true)
	followHandler := &api.FollowHandler{Ready: true, Service: connection.NewFollowService(connectioninfra.NewSQLConnectionRepository(db, driver), config.ConfigConnection{})}
	remove := httptest.NewRecorder()
	followHandler.ServeHTTP(remove, withClaims(httptest.NewRequest("DELETE", "/api/follows/followers/"+guest.ID+"?follow_id=f", nil), owner, "default"))
	if remove.Code != http.StatusNoContent {
		t.Fatalf("remove follower: %d %s", remove.Code, remove.Body)
	}
	check(false)
	exec("UPDATE users SET is_private_account=FALSE WHERE id=?", owner.ID)
	ownerPrivate = false
	check(true)
	for _, pair := range [][2]string{{guest.ID, owner.ID}, {owner.ID, guest.ID}} {
		exec("INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES ('b','default',?,?,'blocked',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", pair[0], pair[1])
		check(false)
		exec("DELETE FROM user_connections WHERE id='b'")
	}
	exec("UPDATE feed_posts SET media_urls='[\"https://media.example/old.png\"]' WHERE id=?", post.ID)
	request(guest, "default", "GET", path, "", 200)
	request(guest, "default", "GET", path+"/media/0", "", 404)
	exec("UPDATE users SET is_private_account=TRUE WHERE id=?", owner.ID)
	request(staff, "default", "DELETE", path, "", 200)
	request(owner, "default", "GET", path, "", 404)
	request(owner, "default", "GET", thumbnailPath, "", 404)
}

func TestFeedFourTabsR3(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "r3.db")
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			sqlStore, err := store.NewSQLMessageStore(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer sqlStore.Close()
			db := sqlStore.DB()
			users := store.NewSQLUserStore(db, driver)

			viewer := createTestUser(t, sqlStore, users, "r3_viewer", "Viewer", "user")
			followedPub := createTestUser(t, sqlStore, users, "r3_fpub", "FollowedPub", "user")
			followedPriv := createTestUser(t, sqlStore, users, "r3_fpriv", "FollowedPriv", "user")
			strangerPub := createTestUser(t, sqlStore, users, "r3_spub", "StrangerPub", "user")
			strangerPriv := createTestUser(t, sqlStore, users, "r3_spriv", "StrangerPriv", "user")
			blockedPub := createTestUser(t, sqlStore, users, "r3_bpub", "BlockedPub", "user")

			exec := func(q string, args ...any) {
				t.Helper()
				if driver == "postgres" {
					for i := 1; strings.Contains(q, "?"); i++ {
						q = strings.Replace(q, "?", fmt.Sprintf("$%d", i), 1)
					}
				}
				if _, err := db.Exec(q, args...); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			exec("UPDATE users SET is_private_account=TRUE WHERE id IN (?,?)", followedPriv.ID, strangerPriv.ID)
			exec("INSERT INTO user_follows VALUES ('f1','default',?,?,'accepted',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", viewer.ID, followedPub.ID)
			exec("INSERT INTO user_follows VALUES ('f2','default',?,?,'accepted',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", viewer.ID, followedPriv.ID)
			exec("INSERT INTO user_follows VALUES ('f3','default',?,?,'pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", viewer.ID, strangerPriv.ID)
			exec("INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES ('b1','default',?,?,'blocked',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", viewer.ID, blockedPub.ID)

			repo := feedinfra.NewSQLFeedRepository(db, driver)
			repo.SetFollowActive(true)
			service := feed.NewFeedService(repo)
			h := api.NewFeedHandlerWithService(service)

			createPost := func(author *store.User, content string, postType string) string {
				t.Helper()
				p, err := service.CreatePost(t.Context(), "default", author.ID, "wuzz_admin", feed.CreatePostInput{
					Content:  content,
					PostType: postType,
				})
				if err != nil {
					t.Fatal(err)
				}
				return p.ID
			}

			selfID := createPost(viewer, "self post", feed.PostTypeStandard)
			fPubID := createPost(followedPub, "followed pub", feed.PostTypeStandard)
			fPrivID := createPost(followedPriv, "followed priv", feed.PostTypeStandard)
			sPubID := createPost(strangerPub, "stranger pub", feed.PostTypeStandard)
			sPrivID := createPost(strangerPriv, "stranger priv", feed.PostTypeStandard)
			bPubID := createPost(blockedPub, "blocked pub", feed.PostTypeStandard)
			officialID := createPost(viewer, "official ann", feed.PostTypeAnnouncement)

			fetch := func(query string) feed.FeedTimelineResponse {
				t.Helper()
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/api/feed"+query, nil)
				req.Header.Set("X-Feed-Privacy", "1")
				h.HandleFeedRoot(rec, withClaims(req, viewer, "default"))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET /api/feed%s: %d %s", query, rec.Code, rec.Body.String())
				}
				var resp feed.FeedTimelineResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatal(err)
				}
				return resp
			}
			ids := func(resp feed.FeedTimelineResponse) map[string]bool {
				m := map[string]bool{}
				for _, p := range resp.Posts {
					m[p.ID] = true
				}
				return m
			}

			// 1. Backward compat: ?tab=latest and no tab
			for _, q := range []string{"", "?tab=latest"} {
				got := ids(fetch(q))
				if !got[selfID] || !got[fPubID] || !got[fPrivID] || !got[sPubID] || got[sPrivID] || got[bPubID] || got[officialID] {
					t.Fatalf("legacy/latest %q unexpected: %+v", q, got)
				}
			}

			// 2. for_you sort=recommended (default) & sort=latest
			for _, q := range []string{"?tab=for_you&seed=s1", "?tab=for_you&sort=recommended&seed=s1", "?tab=for_you&sort=latest"} {
				got := ids(fetch(q))
				if !got[selfID] || !got[fPubID] || !got[fPrivID] || !got[sPubID] || got[sPrivID] || got[bPubID] || got[officialID] {
					t.Fatalf("for_you %q unexpected: %+v", q, got)
				}
			}
			// Pagination on for_you sort=recommended (offset) and sort=latest (cursor)
			p1 := fetch("?tab=for_you&sort=recommended&seed=s1&limit=2")
			p2 := fetch("?tab=for_you&sort=recommended&seed=s1&limit=2&offset=2")
			if len(p1.Posts) != 2 || !p1.HasMore || len(p2.Posts) != 2 || p1.Posts[0].ID == p2.Posts[0].ID {
				t.Fatalf("for_you recommended pagination failed: p1=%d p2=%d", len(p1.Posts), len(p2.Posts))
			}
			l1 := fetch("?tab=for_you&sort=latest&limit=2")
			l2 := fetch("?tab=for_you&sort=latest&limit=2&before=" + l1.NextCursor)
			if len(l1.Posts) != 2 || !l1.HasMore || len(l2.Posts) != 2 || l1.Posts[0].ID == l2.Posts[0].ID {
				t.Fatalf("for_you latest pagination failed: l1=%d l2=%d", len(l1.Posts), len(l2.Posts))
			}

			// 3. following: only accepted followees, NO self-posts, fail-closed when !followActive
			fg := ids(fetch("?tab=following"))
			if fg[selfID] || !fg[fPubID] || !fg[fPrivID] || fg[sPubID] || fg[sPrivID] || fg[bPubID] || fg[officialID] {
				t.Fatalf("following unexpected: %+v", fg)
			}
			fPage1 := fetch("?tab=following&limit=1")
			fPage2 := fetch("?tab=following&limit=1&before=" + fPage1.NextCursor)
			if len(fPage1.Posts) != 1 || !fPage1.HasMore || len(fPage2.Posts) != 1 || fPage1.Posts[0].ID == fPage2.Posts[0].ID {
				t.Fatalf("following cursor pagination failed")
			}
			repo.SetFollowActive(false)
			if len(fetch("?tab=following").Posts) != 0 {
				t.Fatal("following must fail closed to [] when !followActive")
			}
			repo.SetFollowActive(true)

			// 4. explore: MUST exclude private accounts (even followedPriv!)
			ex := ids(fetch("?tab=explore&seed=e1"))
			if !ex[selfID] || !ex[fPubID] || ex[fPrivID] || !ex[sPubID] || ex[sPrivID] || ex[bPubID] || ex[officialID] {
				t.Fatalf("explore unexpected (private leaked?): %+v", ex)
			}

			// 5. official: only announcement
			of := ids(fetch("?tab=official"))
			if len(of) != 1 || !of[officialID] {
				t.Fatalf("official unexpected: %+v", of)
			}

			// 6. Legacy client (no X-Feed-Privacy: 1 header) must NOT see private accounts on for_you/following
			fetchRaw := func(query string, privacyHeader bool, wantCode int) feed.FeedTimelineResponse {
				t.Helper()
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/api/feed"+query, nil)
				if privacyHeader {
					req.Header.Set("X-Feed-Privacy", "1")
				}
				h.HandleFeedRoot(rec, withClaims(req, viewer, "default"))
				if rec.Code != wantCode {
					t.Fatalf("GET /api/feed%s (privacy=%v): got %d want %d (%s)", query, privacyHeader, rec.Code, wantCode, rec.Body.String())
				}
				var resp feed.FeedTimelineResponse
				if wantCode == http.StatusOK {
					if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
						t.Fatal(err)
					}
				}
				return resp
			}
			legacyFY := ids(fetchRaw("?tab=for_you&sort=recommended&seed=s1", false, http.StatusOK))
			if legacyFY[fPrivID] || legacyFY[sPrivID] || !legacyFY[fPubID] || !legacyFY[sPubID] {
				t.Fatalf("legacy for_you leaked private post or dropped public post: %+v", legacyFY)
			}
			legacyFG := ids(fetchRaw("?tab=following", false, http.StatusOK))
			if legacyFG[fPrivID] || !legacyFG[fPubID] || legacyFG[selfID] {
				t.Fatalf("legacy following leaked private post: %+v", legacyFG)
			}

			// 7. Strict input validation for tab, sort, and offset bounds
			fetchRaw("?tab=unknown_tab", true, http.StatusBadRequest)
			fetchRaw("?tab=for_you&sort=invalid_sort", true, http.StatusBadRequest)
			fetchRaw("?tab=following&sort=latest", true, http.StatusBadRequest)
			fetchRaw("?tab=for_you&offset=501", true, http.StatusBadRequest)
			fetchRaw("?tab=explore&offset=-1", true, http.StatusBadRequest)

			// 8. Ranking score verification:
			//    (a) Equal timestamp & engagement: followed post must rank above stranger post.
			//    (b) Viral 30-day-old post (capped likes=5000) must NOT outrank brand-new followed post.
			now := time.Now().UTC().Truncate(time.Second)
			old30d := now.Add(-30 * 24 * time.Hour)
			exec("UPDATE feed_posts SET created_at=?, updated_at=?, likes_count=0, comments_count=0 WHERE id IN (?,?,?,?)", now, now, fPubID, sPubID, fPrivID, selfID)
			exec("UPDATE feed_posts SET created_at=?, updated_at=?, likes_count=5000, comments_count=0 WHERE id=?", old30d, old30d, sPubID)
			ranked := fetch("?tab=for_you&sort=recommended&seed=rank1&limit=10")
			pos := map[string]int{}
			for i, p := range ranked.Posts {
				pos[p.ID] = i
			}
			if pos[fPubID] >= pos[sPubID] {
				t.Fatalf("expected fresh followed post (%s @%d) to outrank 30d viral stranger post (%s @%d)", fPubID, pos[fPubID], sPubID, pos[sPubID])
			}
			// Equal timestamp & zero engagement: followed post must beat stranger post.
			exec("UPDATE feed_posts SET created_at=?, updated_at=?, likes_count=0, comments_count=0 WHERE id=?", now, now, sPubID)
			rankedTie := fetch("?tab=for_you&sort=recommended&seed=rank2&limit=10")
			posTie := map[string]int{}
			for i, p := range rankedTie.Posts {
				posTie[p.ID] = i
			}
			if posTie[fPubID] >= posTie[sPubID] {
				t.Fatalf("expected followed post (%s @%d) to outrank unfollowed post (%s @%d) at equal age", fPubID, posTie[fPubID], sPubID, posTie[sPubID])
			}

			// 9. Per-user timeline rate limiter (90 req/min) must enforce 429 on burst abuse.
			burstUser := createTestUser(t, sqlStore, users, "r3_burst", "Burst", "user")
			got429 := false
			for i := 0; i < 95; i++ {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/api/feed?tab=for_you&limit=1", nil)
				req.Header.Set("X-Feed-Privacy", "1")
				h.HandleFeedRoot(rec, withClaims(req, burstUser, "default"))
				if rec.Code == http.StatusTooManyRequests {
					got429 = true
					break
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("burst req %d unexpected status %d", i, rec.Code)
				}
			}
			if !got429 {
				t.Fatal("expected GET /api/feed rate limiter to trigger 429 within 95 requests")
			}
		})
	}
}
