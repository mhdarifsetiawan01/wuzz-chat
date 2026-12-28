package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	feedinfra "github.com/bms-del112/wuzz-chat/internal/feed/infra"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type testAdminReleaser struct{ calls [][]string }

func (r *testAdminReleaser) Release(_ context.Context, urls ...string) {
	r.calls = append(r.calls, urls)
}

func setupAdminAnnouncementsTest(t *testing.T) (*api.AdminAnnouncementsHandler, *api.FeedHandler, *testAdminReleaser, store.UserStore, *store.SQLMessageStore, func()) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_admin_ann.db")
	sqlStore, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("Gagal inisialisasi SQL store: %v", err)
	}
	userStore := store.NewSQLUserStore(sqlStore.DB(), sqlStore.DriverName())
	feedRepo := feedinfra.NewSQLFeedRepository(sqlStore.DB(), sqlStore.DriverName())
	feedSvc := feed.NewFeedService(feedRepo)
	rel := &testAdminReleaser{}
	feedSvc.SetMediaReleaser(rel)

	feedHandler := api.NewFeedHandlerWithService(feedSvc)
	adminHandler := api.NewAdminAnnouncementsHandler(feedSvc, nil)

	return adminHandler, feedHandler, rel, userStore, sqlStore, func() { _ = sqlStore.Close() }
}

func withClaims(req *http.Request, u *store.User, tenantID string) *http.Request {
	claims := &auth.UserClaims{
		UserID:     u.ID,
		Username:   u.Username,
		SystemRole: u.SystemRole,
		TenantID:   tenantID,
	}
	return req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
}

func TestAdminAnnouncements_RBAC_CRUD_SeparationAndMasking(t *testing.T) {
	adminH, feedH, rel, userStore, sqlStore, cleanup := setupAdminAnnouncementsTest(t)
	defer cleanup()

	adminUser := createTestUser(t, sqlStore, userStore, "semantic_admin", "Admin", "wuzz_admin")
	modUser := createTestUser(t, sqlStore, userStore, "mod_user", "Mod", "wuzz_moderator")
	regUser := createTestUser(t, sqlStore, userStore, "dwi_user", "Dwi", "user")

	// 1. RBAC: user & moderator ditolak (403); non-default tenant ditolak (404)
	for _, tc := range []struct {
		name   string
		user   *store.User
		tenant string
		want   int
	}{
		{"regular_user", regUser, "default", http.StatusForbidden},
		{"moderator", modUser, "default", http.StatusForbidden},
		{"non_default_tenant", adminUser, "acme", http.StatusNotFound},
	} {
		req := withClaims(httptest.NewRequest(http.MethodGet, "/api/admin/announcements", nil), tc.user, tc.tenant)
		rec := httptest.NewRecorder()
		adminH.HandleRoot(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s: want %d, got %d (%s)", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}

	// 2. Validasi payload berbahaya (CTA javascript: & YouTube host palsu) -> 400
	badCTA := `{"title":"Test","category":"release","content":"Halo","media_kind":"none","cta":{"label":"Klik","url":"javascript:alert(1)"}}`
	reqBadCTA := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements", bytes.NewBufferString(badCTA)), adminUser, "default")
	recBadCTA := httptest.NewRecorder()
	adminH.HandleRoot(recBadCTA, reqBadCTA)
	if recBadCTA.Code != http.StatusBadRequest {
		t.Fatalf("bad CTA want 400, got %d", recBadCTA.Code)
	}

	badYT := `{"title":"Test","category":"release","content":"Halo","media_kind":"youtube","youtube_url":"https://evil.com/watch?v=dQw4w9WgXcQ"}`
	reqBadYT := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements", bytes.NewBufferString(badYT)), adminUser, "default")
	recBadYT := httptest.NewRecorder()
	adminH.HandleRoot(recBadYT, reqBadYT)
	if recBadYT.Code != http.StatusBadRequest {
		t.Fatalf("bad YouTube URL want 400, got %d", recBadYT.Code)
	}

	// 3. Create 3 tipe media (images, video, youtube) -> 201
	createImg := `{"title":"Rilis Gambar","category":"release","content":"**Baru**","is_pinned":true,"comments_enabled":false,"media_kind":"images","media_urls":["https://cdn.wuzzhub.id/a.png"]}`
	recImg := httptest.NewRecorder()
	adminH.HandleRoot(recImg, withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements", bytes.NewBufferString(createImg)), adminUser, "default"))
	if recImg.Code != http.StatusCreated {
		t.Fatalf("create images want 201, got %d (%s)", recImg.Code, recImg.Body.String())
	}
	var imgItem api.AdminAnnouncementItem
	_ = json.Unmarshal(recImg.Body.Bytes(), &imgItem)
	if imgItem.CreatedBy.Username != "semantic_admin" || imgItem.Post.Author.DisplayName != "WuzzChat Official" {
		t.Fatalf("unexpected admin item: %+v", imgItem)
	}

	createVid := `{"title":"Video Demo","category":"event","content":"Tonton video","media_kind":"video","video_url":"https://cdn.wuzzhub.id/demo.mp4","video_thumb_url":"https://cdn.wuzzhub.id/thumb.jpg"}`
	recVid := httptest.NewRecorder()
	adminH.HandleRoot(recVid, withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements", bytes.NewBufferString(createVid)), adminUser, "default"))
	if recVid.Code != http.StatusCreated {
		t.Fatalf("create video want 201, got %d (%s)", recVid.Code, recVid.Body.String())
	}
	var vidItem api.AdminAnnouncementItem
	_ = json.Unmarshal(recVid.Body.Bytes(), &vidItem)

	createYT := `{"title":"YouTube Live","category":"info","content":"Live sekarang","media_kind":"youtube","youtube_url":"https://youtu.be/dQw4w9WgXcQ","cta":{"label":"Buka","url":"https://wuzzhub.id"}}`
	recYT := httptest.NewRecorder()
	adminH.HandleRoot(recYT, withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements", bytes.NewBufferString(createYT)), adminUser, "default"))
	if recYT.Code != http.StatusCreated {
		t.Fatalf("create youtube want 201, got %d (%s)", recYT.Code, recYT.Body.String())
	}

	// 4. Buat 1 postingan user reguler di tab latest
	regPostBody := `{"content":"Postingan user biasa"}`
	recReg := httptest.NewRecorder()
	feedH.HandleFeedRoot(recReg, withClaims(httptest.NewRequest(http.MethodPost, "/api/feed", bytes.NewBufferString(regPostBody)), regUser, "default"))
	if recReg.Code != http.StatusCreated {
		t.Fatalf("create regular post want 201, got %d", recReg.Code)
	}

	// 5. Cek pemisahan tab: latest hanya berisi postingan user + latest_official_at terisi
	recLatest := httptest.NewRecorder()
	feedH.HandleFeedRoot(recLatest, withClaims(httptest.NewRequest(http.MethodGet, "/api/feed?tab=latest", nil), regUser, "default"))
	if recLatest.Code != http.StatusOK {
		t.Fatalf("GET latest want 200, got %d", recLatest.Code)
	}
	var latestResp feed.FeedTimelineResponse
	_ = json.Unmarshal(recLatest.Body.Bytes(), &latestResp)
	if len(latestResp.Posts) != 1 || latestResp.Posts[0].PostType != feed.PostTypeStandard {
		t.Fatalf("tab=latest must only contain standard posts, got %d", len(latestResp.Posts))
	}
	if latestResp.LatestOfficialAt == "" {
		t.Fatalf("latest_official_at should be populated")
	}

	// 6. Cek tab=official: hanya pengumuman, semua masked menjadi WuzzChat Official, dan cursor page 2 tidak duplikat pinned post
	recOff1 := httptest.NewRecorder()
	feedH.HandleFeedRoot(recOff1, withClaims(httptest.NewRequest(http.MethodGet, "/api/feed?tab=official&limit=2", nil), regUser, "default"))
	var offPage1 feed.FeedTimelineResponse
	_ = json.Unmarshal(recOff1.Body.Bytes(), &offPage1)
	if len(offPage1.Posts) != 2 || !offPage1.HasMore {
		t.Fatalf("tab=official page 1 want 2 posts + has_more=true, got %d has_more=%v", len(offPage1.Posts), offPage1.HasMore)
	}
	for _, p := range offPage1.Posts {
		if p.UserID != feed.OfficialAuthorID || p.Author.DisplayName != "WuzzChat Official" || p.Author.Username != "wuzzchat" {
			t.Fatalf("official author leaked admin identity: %+v", p.Author)
		}
		meta := feed.ParseOfficialMetadata(p.Metadata)
		if meta.EditedBy != "" || meta.EditedByUsername != "" || meta.PushSentAt != "" {
			t.Fatalf("public official metadata leaked internal admin fields: %+v", meta)
		}
	}
	recOff2 := httptest.NewRecorder()
	feedH.HandleFeedRoot(recOff2, withClaims(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/feed?tab=official&limit=2&before=%s", offPage1.NextCursor), nil), regUser, "default"))
	var offPage2 feed.FeedTimelineResponse
	_ = json.Unmarshal(recOff2.Body.Bytes(), &offPage2)
	if len(offPage2.Posts) != 1 {
		t.Fatalf("tab=official page 2 want 1 remaining post (no duplicate pinned post), got %d", len(offPage2.Posts))
	}

	// 7. Komentar pada pengumuman dengan comments_enabled=false wajib 403
	commentBody := `{"content":"Coba komentar"}`
	recComment := httptest.NewRecorder()
	feedH.RouteFeedRequest(recComment, withClaims(httptest.NewRequest(http.MethodPost, "/api/feed/"+imgItem.Post.ID+"/comments", bytes.NewBufferString(commentBody)), regUser, "default"))
	if recComment.Code != http.StatusForbidden {
		t.Fatalf("comment on locked announcement want 403, got %d (%s)", recComment.Code, recComment.Body.String())
	}

	// 8. Edit video announcement menjadi none -> 200 & melepas video + thumb lama
	editBody := `{"title":"Video Dihapus","category":"event","content":"Updated","media_kind":"none","comments_enabled":true}`
	recEdit := httptest.NewRecorder()
	adminH.HandleSubroute(recEdit, withClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/announcements/"+vidItem.Post.ID, bytes.NewBufferString(editBody)), adminUser, "default"))
	if recEdit.Code != http.StatusOK {
		t.Fatalf("edit announcement want 200, got %d (%s)", recEdit.Code, recEdit.Body.String())
	}
	if len(rel.calls) != 1 || len(rel.calls[0]) != 2 {
		t.Fatalf("expected 2 video/thumb URLs released on edit, got %v", rel.calls)
	}

	// 8b. Moderator tidak boleh menghapus pengumuman resmi via /api/feed/{id} -> 403
	recModDel := httptest.NewRecorder()
	feedH.RouteFeedRequest(recModDel, withClaims(httptest.NewRequest(http.MethodDelete, "/api/feed/"+imgItem.Post.ID, nil), modUser, "default"))
	if recModDel.Code != http.StatusForbidden {
		t.Fatalf("moderator delete official post want 403, got %d (%s)", recModDel.Code, recModDel.Body.String())
	}

	// 8c. Admin endpoint delete tidak boleh menghapus post user biasa -> 404
	recDelStd := httptest.NewRecorder()
	adminH.HandleSubroute(recDelStd, withClaims(httptest.NewRequest(http.MethodDelete, "/api/admin/announcements/"+latestResp.Posts[0].ID, nil), adminUser, "default"))
	if recDelStd.Code != http.StatusNotFound {
		t.Fatalf("admin delete standard post want 404, got %d (%s)", recDelStd.Code, recDelStd.Body.String())
	}

	// 8d. PATCH dengan send_push=true mengembalikan push_sent_at & pemanggilan ulang ditolak 409
	pushEditBody := `{"title":"Video Dihapus","category":"event","content":"Updated push","media_kind":"none","comments_enabled":true,"send_push":true}`
	recPush1 := httptest.NewRecorder()
	adminH.HandleSubroute(recPush1, withClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/announcements/"+vidItem.Post.ID, bytes.NewBufferString(pushEditBody)), adminUser, "default"))
	if recPush1.Code != http.StatusOK {
		t.Fatalf("first send_push edit want 200, got %d (%s)", recPush1.Code, recPush1.Body.String())
	}
	var pushedItem api.AdminAnnouncementItem
	_ = json.Unmarshal(recPush1.Body.Bytes(), &pushedItem)
	if feed.ParseOfficialMetadata(pushedItem.Post.Metadata).PushSentAt == "" {
		t.Fatalf("expected push_sent_at populated in PATCH response, got %s", string(pushedItem.Post.Metadata))
	}
	recPush2 := httptest.NewRecorder()
	adminH.HandleSubroute(recPush2, withClaims(httptest.NewRequest(http.MethodPatch, "/api/admin/announcements/"+vidItem.Post.ID, bytes.NewBufferString(pushEditBody)), adminUser, "default"))
	if recPush2.Code != http.StatusConflict {
		t.Fatalf("duplicate send_push edit want 409, got %d (%s)", recPush2.Code, recPush2.Body.String())
	}

	// 9. Pin/Unpin cepat -> 200
	pinBody := `{"is_pinned":false}`
	recPin := httptest.NewRecorder()
	adminH.HandleSubroute(recPin, withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/announcements/"+imgItem.Post.ID+"/pin", bytes.NewBufferString(pinBody)), adminUser, "default"))
	if recPin.Code != http.StatusOK {
		t.Fatalf("unpin want 200, got %d (%s)", recPin.Code, recPin.Body.String())
	}

	// 10. Delete -> 200 & melepas gambar lama
	recDel := httptest.NewRecorder()
	adminH.HandleSubroute(recDel, withClaims(httptest.NewRequest(http.MethodDelete, "/api/admin/announcements/"+imgItem.Post.ID, nil), adminUser, "default"))
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete want 200, got %d (%s)", recDel.Code, recDel.Body.String())
	}
	if len(rel.calls) != 2 {
		t.Fatalf("expected delete to release old image URL, calls=%v", rel.calls)
	}
}
