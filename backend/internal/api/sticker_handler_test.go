package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

type memStickerStorage struct {
	files map[string][]byte
}

func (m *memStickerStorage) Upload(_ context.Context, file io.Reader, filename string, _ string) (string, error) {
	b, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	if m.files == nil {
		m.files = make(map[string][]byte)
	}
	m.files[filename] = b
	return "https://media.wuzzhub.id/" + filename, nil
}

func (m *memStickerStorage) CreateSignedUploadURL(_ context.Context, _ string, _ string) (*storage.SignedUploadResult, error) {
	return nil, storage.ErrSignedUploadNotSupported
}

func (m *memStickerStorage) Delete(_ context.Context, fileKey string) error {
	delete(m.files, fileKey)
	return nil
}

func (m *memStickerStorage) DriverName() string { return "mem" }

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func makeMultipartUpload(t *testing.T, filename string, content []byte, emojiTag string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if emojiTag != "" {
		_ = mw.WriteField("emoji_tag", emojiTag)
	}
	_ = mw.Close()
	return &body, mw.FormDataContentType()
}

func withClaims(req *http.Request, userID, tenantID, role string) *http.Request {
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
		UserID:     userID,
		TenantID:   tenantID,
		SystemRole: role,
	})
	return req.WithContext(ctx)
}

func TestStickerHandlers_AuthValidationCatalogAndFavorites(t *testing.T) {
	ms, err := store.NewSQLMessageStore("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer func() { _ = ms.Close() }()

	ss := store.NewSQLStickerStore(ms.DB(), ms.DriverName())
	es := store.NewSQLEntitlementStore(ms.DB(), ms.DriverName())
	memStore := &memStickerStorage{}

	adminH := NewAdminStickerHandler(ss, memStore, nil)
	userH := NewStickerHandler(ss, es)

	// Seed user for entitlement test.
	now := time.Now().UTC()
	if _, err := ms.DB().Exec(`INSERT INTO users (id, tenant_id, username, display_name, password_hash, created_at) VALUES ('usr_pro', 'default', 'prouser', 'Pro User', 'h', ?)`, now); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := es.SetEntitlement(context.Background(), store.SetEntitlementInput{
		TenantID: "default",
		ActorID:  "admin_1",
		UserID:   "usr_pro",
		Plan:     entitlement.PlanPro,
		Source:   "admin_grant",
	}); err != nil {
		t.Fatalf("SetEntitlement: %v", err)
	}

	// 1. Non-admin & non-default tenant rejected on admin routes.
	reqNonAdmin := withClaims(httptest.NewRequest(http.MethodGet, "/api/admin/stickers/packs", nil), "usr_1", "default", "user")
	rec := httptest.NewRecorder()
	adminH.HandlePacksRoot(rec, reqNonAdmin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}

	reqOtherTenant := withClaims(httptest.NewRequest(http.MethodGet, "/api/admin/stickers/packs", nil), "admin_t2", "tenant_2", store.SystemRoleWuzzAdmin)
	rec = httptest.NewRecorder()
	adminH.HandlePacksRoot(rec, reqOtherTenant)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-default tenant, got %d", rec.Code)
	}

	// 2. Admin creates an inactive draft pack & an active pack.
	createReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs", strings.NewReader(`{"name":"Wuzz Daily","access_tier":"free","sort_order":1,"is_active":true}`)), "admin_1", "default", store.SystemRoleWuzzAdmin)
	rec = httptest.NewRecorder()
	adminH.HandlePacksRoot(rec, createReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var createResp struct {
		Pack store.StickerPack `json:"pack"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("unmarshal createResp: %v", err)
	}
	packID := createResp.Pack.ID

	draftReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs", strings.NewReader(`{"name":"Draft Pack","access_tier":"pro","sort_order":2,"is_active":false}`)), "admin_1", "default", store.SystemRoleWuzzAdmin)
	rec = httptest.NewRecorder()
	adminH.HandlePacksRoot(rec, draftReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 draft, got %d", rec.Code)
	}

	// 3. Reject SVG, oversized >512KB, and >512x512 PNG.
	svgBody, svgCT := makeMultipartUpload(t, "evil.svg", []byte(`<svg></svg>`), "")
	svgReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", svgBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	svgReq.Header.Set("Content-Type", svgCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, svgReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for SVG, got %d", rec.Code)
	}

	bigBytes := bytes.Repeat([]byte("A"), 512*1024+10)
	bigBody, bigCT := makeMultipartUpload(t, "big.png", bigBytes, "")
	bigReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", bigBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	bigReq.Header.Set("Content-Type", bigCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, bigReq)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >512KB, got %d", rec.Code)
	}

	largePNG := makeTestPNG(t, 600, 600)
	dimBody, dimCT := makeMultipartUpload(t, "large.png", largePNG, "")
	dimReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", dimBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	dimReq.Header.Set("Content-Type", dimCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, dimReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for 600x600 PNG, got %d", rec.Code)
	}

	// 4. Valid 128x128 PNG succeeds.
	validPNG := makeTestPNG(t, 128, 128)
	okBody, okCT := makeMultipartUpload(t, "thumbsup.png", validPNG, "👍")
	okReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", okBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	okReq.Header.Set("Content-Type", okCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, okReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 valid PNG, got %d (%s)", rec.Code, rec.Body.String())
	}
	var itemResp struct {
		Sticker store.StickerItem `json:"sticker"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &itemResp)

	// 5. Catalog returns only active pack + user_plan ("pro" vs "free").
	catProReq := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_pro", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleCatalog(rec, catProReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 catalog pro, got %d", rec.Code)
	}
	var catPro struct {
		UserPlan string              `json:"user_plan"`
		Packs    []store.StickerPack `json:"packs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &catPro)
	if catPro.UserPlan != entitlement.PlanPro || len(catPro.Packs) != 1 || len(catPro.Packs[0].Stickers) != 1 {
		t.Fatalf("unexpected pro catalog response: %+v", catPro)
	}

	catFreeReq := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_free", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleCatalog(rec, catFreeReq)
	var catFree struct {
		UserPlan string `json:"user_plan"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &catFree)
	if catFree.UserPlan != entitlement.PlanFree {
		t.Fatalf("expected user_plan=free, got %q", catFree.UserPlan)
	}

	// 6. Favorites add/get/delete idempotent.
	favAdd := withClaims(httptest.NewRequest(http.MethodPost, "/api/stickers/favorites/"+itemResp.Sticker.ID, nil), "usr_free", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleFavoritesItem(rec, favAdd)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 add favorite, got %d", rec.Code)
	}

	favGet := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/favorites", nil), "usr_free", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleFavoritesRoot(rec, favGet)
	var favResp struct {
		StickerIDs []string `json:"sticker_ids"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &favResp)
	if len(favResp.StickerIDs) != 1 || favResp.StickerIDs[0] != itemResp.Sticker.ID {
		t.Fatalf("unexpected favorites: %+v", favResp)
	}

	favDel := withClaims(httptest.NewRequest(http.MethodDelete, "/api/stickers/favorites/"+itemResp.Sticker.ID, nil), "usr_free", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleFavoritesItem(rec, favDel)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 delete favorite, got %d", rec.Code)
	}

	// 7. ETag & 304 Not Modified + cache invalidation.
	adminH.SetOnCatalogChanged(userH.InvalidateCatalogCache)
	etagReq1 := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_free", "default", "user")
	rec = httptest.NewRecorder()
	userH.HandleCatalog(rec, etagReq1)
	etag := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || etag == "" {
		t.Fatalf("expected 200 with ETag, got %d etag=%q", rec.Code, etag)
	}
	etagReq2 := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_free", "default", "user")
	etagReq2.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	userH.HandleCatalog(rec, etagReq2)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec.Code)
	}

	// 8. Invalid cover_url rejected (400).
	badCoverReq := withClaims(httptest.NewRequest(http.MethodPut, "/api/admin/stickers/packs/"+packID, bytes.NewBufferString(`{"name":"Wuzz Daily","slug":"wuzz-daily","access_tier":"free","cover_url":"javascript:alert(1)","is_active":true}`)), "admin_1", "default", store.SystemRoleWuzzAdmin)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, badCoverReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript: cover_url, got %d", rec.Code)
	}

	// 9. VP8X static WebP (alpha) accepted & VP8X animated WebP rejected.
	makeVP8X := func(w, h int, flags byte) []byte {
		buf := make([]byte, 30)
		copy(buf[0:4], "RIFF")
		buf[4] = 22
		copy(buf[8:12], "WEBP")
		copy(buf[12:16], "VP8X")
		buf[16] = 10
		buf[20] = flags
		wm1 := w - 1
		hm1 := h - 1
		buf[24], buf[25], buf[26] = byte(wm1), byte(wm1>>8), byte(wm1>>16)
		buf[27], buf[28], buf[29] = byte(hm1), byte(hm1>>8), byte(hm1>>16)
		return buf
	}
	animBody, animCT := makeMultipartUpload(t, "anim.webp", makeVP8X(256, 256, 0x02), "")
	animReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", animBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	animReq.Header.Set("Content-Type", animCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, animReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for animated VP8X WebP, got %d (%s)", rec.Code, rec.Body.String())
	}

	staticVP8XBody, staticVP8XCT := makeMultipartUpload(t, "alpha.webp", makeVP8X(256, 256, 0x10), "✨")
	staticVP8XReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+packID+"/items", staticVP8XBody), "admin_1", "default", store.SystemRoleWuzzAdmin)
	staticVP8XReq.Header.Set("Content-Type", staticVP8XCT)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, staticVP8XReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for static VP8X WebP with alpha, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestAdminStickerUpload_R2ImmutablePut(t *testing.T) {
	var gotMethod, gotCacheControl, gotContentType, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCacheControl = r.Header.Get("Cache-Control")
		gotContentType = r.Header.Get("Content-Type")
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	r2, err := storage.NewR2Storage(storage.R2Config{
		Endpoint:        srv.URL,
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key",
		Bucket:          "wuzz-media",
		PublicBaseURL:   "https://media.wuzzhub.id",
	})
	if err != nil {
		t.Fatalf("NewR2Storage: %v", err)
	}

	sqlMS, err := store.NewSQLMessageStore("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer func() { _ = sqlMS.Close() }()

	ss := store.NewSQLStickerStore(sqlMS.DB(), sqlMS.DriverName())
	adminH := NewAdminStickerHandler(ss, r2, nil)

	pack, err := ss.CreatePack(t.Context(), store.CreateStickerPackInput{
		Slug:       "r2-pack",
		Name:       "R2 Pack",
		AccessTier: store.TierFree,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack: %v", err)
	}

	body, ct := makeMultipartUpload(t, "ok.png", makeTestPNG(t, 128, 128), "🔥")
	req := withClaims(httptest.NewRequest(http.MethodPost, "/api/admin/stickers/packs/"+pack.ID+"/items", body), "admin_1", "default", store.SystemRoleWuzzAdmin)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on R2 upload, got %d (%s)", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("expected PUT to R2, got %s", gotMethod)
	}
	if gotCacheControl != "public, max-age=31536000, immutable" {
		t.Fatalf("expected immutable Cache-Control, got %q", gotCacheControl)
	}
	if gotContentType != "image/png" {
		t.Fatalf("expected image/png Content-Type, got %q", gotContentType)
	}
	if !strings.HasPrefix(gotPath, "/wuzz-media/stickers/"+pack.ID+"/stk_") {
		t.Fatalf("unexpected R2 object path: %q", gotPath)
	}
}

func TestStickerCatalogETagChangesOnOlderPackDeleteAndForwardProGate(t *testing.T) {
	sqlMS, err := store.NewSQLMessageStore("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer func() { _ = sqlMS.Close() }()
	us := store.NewSQLUserStore(sqlMS.DB(), sqlMS.DriverName())
	ss := store.NewSQLStickerStore(sqlMS.DB(), sqlMS.DriverName())
	es := store.NewSQLEntitlementStore(sqlMS.DB(), sqlMS.DriverName())

	now := time.Now().UTC()
	for _, u := range []struct{ id, name string }{
		{"usr_free_f", "free_f"},
		{"usr_pro_f", "pro_f"},
		{"admin_f", "admin_f"},
	} {
		if _, err := sqlMS.DB().Exec(`INSERT INTO users (id, tenant_id, username, display_name, password_hash, created_at) VALUES (?, 'default', ?, ?, 'h', ?)`, u.id, u.name, u.name, now); err != nil {
			t.Fatalf("insert user: %v", err)
		}
	}
	if _, err := es.SetEntitlement(t.Context(), store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin_f", UserID: "usr_pro_f", Plan: entitlement.PlanPro, Source: "admin_grant",
	}); err != nil {
		t.Fatalf("SetEntitlement: %v", err)
	}

	// 1. ETag berubah walau pack yang dihapus BUKAN yang paling baru.
	oldPack, err := ss.CreatePack(t.Context(), store.CreateStickerPackInput{
		Slug: "older-pack", Name: "Older Pack", AccessTier: store.TierFree, SortOrder: 1, IsActive: true, CreatedBy: "admin_f",
	})
	if err != nil {
		t.Fatalf("CreatePack old: %v", err)
	}
	proPack, err := ss.CreatePack(t.Context(), store.CreateStickerPackInput{
		Slug: "newer-pro", Name: "Newer PRO", AccessTier: store.TierPro, SortOrder: 2, IsActive: true, CreatedBy: "admin_f",
	})
	if err != nil {
		t.Fatalf("CreatePack pro: %v", err)
	}
	proStk, err := ss.AddStickerItem(t.Context(), store.AddStickerItemInput{
		PackID: proPack.ID, ImageURL: "https://media.wuzzhub.id/stickers/pro/s1.webp", MimeType: "image/webp", Width: 512, Height: 512, FileSize: 2048,
	})
	if err != nil {
		t.Fatalf("AddStickerItem pro: %v", err)
	}

	userH := NewStickerHandler(ss, es)
	adminH := NewAdminStickerHandler(ss, &memStickerStorage{files: map[string][]byte{}}, nil)
	adminH.SetOnCatalogChanged(userH.InvalidateCatalogCache)

	r1 := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_free_f", "default", "user")
	rec := httptest.NewRecorder()
	userH.HandleCatalog(rec, r1)
	etagBefore := rec.Header().Get("ETag")
	if etagBefore == "" {
		t.Fatalf("expected non-empty ETag")
	}

	delReq := withClaims(httptest.NewRequest(http.MethodDelete, "/api/admin/stickers/packs/"+oldPack.ID, nil), "admin_f", "default", store.SystemRoleWuzzAdmin)
	rec = httptest.NewRecorder()
	adminH.HandlePacksSubroute(rec, delReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete older pack failed: %d", rec.Code)
	}

	r2 := withClaims(httptest.NewRequest(http.MethodGet, "/api/stickers/catalog", nil), "usr_free_f", "default", "user")
	r2.Header.Set("If-None-Match", etagBefore)
	rec = httptest.NewRecorder()
	userH.HandleCatalog(rec, r2)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 (cache invalidated & ETag changed) after deleting older pack, got %d", rec.Code)
	}
	if rec.Header().Get("ETag") == etagBefore {
		t.Fatalf("expected ETag to change after deleting older pack, still %q", etagBefore)
	}

	// 2. REST ForwardMessage menolak user Free meneruskan stiker PRO (403 STICKER_PRO_REQUIRED).
	if err := sqlMS.Save(store.StoredMessage{
		ID:        "msg_pro_stk_1",
		RoomID:    "grp_src",
		FromID:    "usr_pro_f",
		Nickname:  "pro_f",
		Content:   "[Stiker]",
		MediaType: "sticker",
		MediaURL:  proStk.ImageURL,
		FileName:  proStk.ID,
		FileSize:  proStk.FileSize,
		Timestamp: now,
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	chatH := NewChatHandler(us, sqlMS)
	chatH.SetStickerGate(ws.NewStoreStickerGate(ss, es))

	fwdBody := bytes.NewBufferString(`{"message_id":"msg_pro_stk_1","target_room_ids":["grp_target"],"plaintext_content":"spoof"}`)
	fwdReq := withClaims(httptest.NewRequest(http.MethodPost, "/api/messages/forward", fwdBody), "usr_free_f", "default", "user")
	rec = httptest.NewRecorder()
	chatH.ForwardMessage(rec, fwdReq)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "STICKER_PRO_REQUIRED") {
		t.Fatalf("expected 403 STICKER_PRO_REQUIRED when free user forwards PRO sticker, got %d: %s", rec.Code, rec.Body.String())
	}
}
