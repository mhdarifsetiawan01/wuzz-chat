package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

type stubObjects struct {
	t        *testing.T
	files    map[string][]byte
	puts     int
	failAt   int
	redirect bool
}

func (s *stubObjects) RoundTrip(req *http.Request) (*http.Response, error) {
	s.t.Helper()
	k := req.URL.Path
	out := func(status int, data []byte) *http.Response {
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Header: make(http.Header), Request: req}
	}
	switch req.URL.Host {
	case "legacy.invalid":
		if req.URL.RawQuery != "" || req.Method != "GET" || req.Header.Get("Authorization") != "" {
			s.t.Fatal("unexpected Supabase request")
		}
	case strings.Repeat("a", 32) + ".r2.cloudflarestorage.com":
		if req.URL.Query().Get("X-Amz-Signature") == "" {
			s.t.Fatal("unsigned R2 request")
		}
	default:
		s.t.Fatal("untrusted host")
	}
	if s.redirect {
		r := out(302, nil)
		r.Header.Set("Location", "https://unexpected.invalid/test")
		return r, nil
	}
	if req.Method == "GET" {
		if data, ok := s.files[k]; ok {
			return out(200, data), nil
		}
		return out(404, nil), nil
	}
	if req.Method != "PUT" || !strings.HasPrefix(k, "/private/") || req.Header.Get("If-None-Match") != "*" ||
		!strings.Contains(req.URL.Query().Get("X-Amz-SignedHeaders"), "if-none-match") || req.Header.Get("Cache-Control") != "private, no-store" {
		s.t.Fatal("unsafe write")
	}
	if _, ok := s.files[k]; ok {
		s.t.Fatal("attempted overwrite")
	}
	s.puts++
	if s.failAt == s.puts {
		return out(503, nil), nil
	}
	data, err := io.ReadAll(req.Body)
	if err != nil || int64(len(data)) != req.ContentLength || req.Header.Get("content-type") != "image/png" {
		s.t.Fatal("invalid upload")
	}
	s.files[k] = data
	return out(200, nil), nil
}

func fixtureTransfer(t *testing.T) (*transfer, *stubObjects) {
	t.Helper()
	for k, v := range map[string]string{"R2_ACCOUNT_ID": strings.Repeat("a", 32), "R2_ACCESS_KEY_ID": "sample", "R2_SECRET_ACCESS_KEY": "fake", "R2_BUCKET": "public", "R2_FEED_BUCKET": "private", "R2_PUBLIC_BASE_URL": base,
		"SUPABASE_URL": "https://legacy.invalid", "SUPABASE_STORAGE_BUCKET": "pictures"} {
		t.Setenv(k, v)
	}
	tr, err := configuredTransfer()
	if err != nil {
		t.Fatal(err)
	}
	f := &stubObjects{t: t, files: map[string][]byte{}}
	tr.client.Transport = f
	return tr, f
}

func TestTransferGuards(t *testing.T) {
	tr, objects := fixtureTransfer(t)
	t.Setenv("R2_FEED_BUCKET", "public")
	if _, err := configuredTransfer(); err == nil {
		t.Fatal("same bucket allowed")
	}
	for _, ref := range []string{base + "/" + second + "?token=x", tr.legacy.base + "/../" + first, "https://foreign.invalid/" + first, base + "/%2e/" + first, base + "/not-an-id.jpg"} {
		if _, err := tr.read(t.Context(), ref); !errors.Is(err, errOrigin) {
			t.Fatal("accepted unsafe source")
		}
	}
	objects.redirect = true
	if _, err := tr.read(t.Context(), tr.legacy.base+"/"+second); !errors.Is(err, errTransfer) {
		t.Fatal("redirect accepted")
	}
	if _, err := tr.r2.FeedMigrationRequest(t.Context(), base+"/"+first, []byte("x"), "image/jpeg"); err == nil {
		t.Fatal("source write allowed")
	}
	if _, err := imageType(first, []byte("\x89PNG\r\n\x1a\n")); err == nil {
		t.Fatal("extension mismatch")
	}
	if !migrationArgs([]string{"check"}) {
		t.Fatal("missing read-only check")
	}
	for _, args := range [][]string{{}, {"check", "id"}, {"check", "--maintenance-backup-private"}, {"apply"}, {"apply", "id"}, {"rollback", "id", "--maintenance-backup-private"}, {"plan", "--apply"}} {
		if migrationArgs(args) {
			t.Fatal("unsafe arguments")
		}
	}
}

func TestMigrationManifest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := &manifest{Version: 1, Scope: "test"}
	id, err := saveManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := loadManifest(id)
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Fatal("read manifest")
	}
	if _, err := saveManifest(m); err == nil {
		t.Fatal("overwrote manifest")
	}
	dir, _ := manifestDir()
	p := filepath.Join(dir, id+".json")
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0600 {
		t.Fatal("exposed manifest")
	}
	if err := os.WriteFile(p, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(id); err == nil {
		t.Fatal("tampered manifest")
	}
}

func migrationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dir := os.Getenv("FEED_TEST_SOCKET")
	if !regexp.MustCompile(`^/tmp/feedtest\.[a-zA-Z0-9]+$`).MatchString(dir) {
		t.Skip("needs isolated local PostgreSQL socket")
	}
	db, err := sql.Open("postgres", "host="+dir+" dbname=postgres port=5432 sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TEMP TABLE feed_posts(id text PRIMARY KEY,tenant_id text,user_id text,post_type text,media_urls text);
	CREATE TEMP TABLE users(id text,tenant_id text,username text,password_hash text,avatar_url text);
	CREATE TEMP TABLE conversations(avatar_url text);
	CREATE TEMP TABLE messages(media_url text);
	CREATE TEMP TABLE media_purge_queue(media_url text);
	CREATE TEMP TABLE upload_tickets(public_url text,user_id text,tenant_id text,purpose text);
	INSERT INTO users VALUES ('u','default','user','x',''),('v','team','other','x','');
	INSERT INTO feed_posts VALUES ('official','default','u','announcement','["https://example.invalid/official"]');`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrationPostgres(t *testing.T) {
	db := migrationTestDB(t)
	ex := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	tr, objects := fixtureTransfer(t)
	ctx := t.Context()
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	legacyKey := "30000000-0000-4000-8000-000000000003.png"
	teamKey := "team/40000000-0000-4000-8000-000000000004.png"
	for j, k := range []string{"/public/" + second, "/storage/v1/object/public/pictures/" + legacyKey, "/public/" + teamKey} {
		objects.files[k] = append(bytes.Clone(buf.Bytes()), byte(j))
	}
	before := `[ "` + base + "/" + second + `", "` + tr.legacy.base + "/" + legacyKey + `" ]`
	ex("INSERT INTO feed_posts VALUES ('p1','default','u','standard',$1),('p2','team','v','standard',$2)", before, `["`+base+"/"+teamKey+`"]`)
	assertFirst := func(want string) {
		t.Helper()
		var raw string
		if err := db.QueryRow("SELECT media_urls FROM feed_posts WHERE id='p1'").Scan(&raw); err != nil || raw != want {
			t.Fatal("partial database change")
		}
	}
	m, err := tr.prepare(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Posts) != 2 || len(m.Posts[0].Images) != 2 || !strings.HasPrefix(m.Posts[1].Images[0].Target, privatePrefix+"team/") || objects.puts != 0 {
		t.Fatal("wrong plan")
	}
	var ordered []string
	if err := json.Unmarshal([]byte(m.Posts[0].After), &ordered); err != nil || len(ordered) != 2 || ordered[1] != m.Posts[0].Images[1].Target {
		t.Fatal("order lost")
	}
	ex("INSERT INTO messages VALUES ($1)", base+"/"+second+"?x=1")
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errConflict) || objects.puts != 0 {
		t.Fatal("shared URL accepted", err)
	}
	ex("DELETE FROM messages")
	ex("INSERT INTO upload_tickets VALUES ($1,'alien','default','feed')", base+"/"+second)
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errConflict) {
		t.Fatal("ticket accepted", err)
	}
	ex("DELETE FROM upload_tickets")
	ex("UPDATE feed_posts SET media_urls='[]' WHERE id='p2'")
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errState) {
		t.Fatal("changed row accepted", err)
	}
	ex("UPDATE feed_posts SET media_urls=$1 WHERE id='p2'", m.Posts[1].Before)
	original := objects.files["/public/"+second]
	objects.files["/public/"+second] = append(bytes.Clone(original), 1)
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errIntegrity) {
		t.Fatal("changed source accepted", err)
	}
	objects.files["/public/"+second] = original
	objects.failAt = 2
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errTransfer) {
		t.Fatal("copy failure missed", err)
	}
	assertFirst(before)
	ex(`ALTER TABLE feed_posts ADD CONSTRAINT fail_second CHECK(id <> 'p2' OR media_urls NOT LIKE '%feed.invalid%')`)
	if err := tr.execute(ctx, db, m, "apply"); err == nil {
		t.Fatal("ignored constraint")
	}
	assertFirst(before)
	ex("ALTER TABLE feed_posts DROP CONSTRAINT fail_second")
	if err := tr.execute(ctx, db, m, "apply"); err != nil {
		t.Fatal(err)
	}
	if objects.puts != 4 {
		t.Fatalf("unexpected retries %s", strconv.Itoa(objects.puts))
	}
	assertFirst(m.Posts[0].After)
	if err := tr.execute(ctx, db, m, "verify"); err != nil {
		t.Fatal(err)
	}
	if err := tr.execute(ctx, db, m, "apply"); !errors.Is(err, errState) {
		t.Fatal("double apply")
	}
	key := "/private/" + strings.TrimPrefix(ordered[0], privatePrefix)
	objects.files[key] = append(objects.files[key], 2)
	if err := tr.execute(ctx, db, m, "verify"); !errors.Is(err, errIntegrity) {
		t.Fatal("corruption missed")
	}
	delete(objects.files, "/public/"+second)
	if err := tr.execute(ctx, db, m, "rollback"); !errors.Is(err, errMissing) {
		t.Fatal("lost source accepted", err)
	}
	assertFirst(m.Posts[0].After)
	objects.files["/public/"+second] = original
	if err := tr.execute(ctx, db, m, "rollback"); err != nil {
		t.Fatal(err)
	}
	assertFirst(before)
	if err := tr.checkDB(ctx, db, m, false, false); err != nil {
		t.Fatal(err)
	}
	if len(objects.files) != 6 {
		t.Fatal("deleted object")
	}
	if !storage.ValidFeedHandle(ordered[0]) {
		t.Fatal("invalid target")
	}
}

// Match the operator's aggregate sizes. Individual R2 sizes are synthetic.
func TestMigrationFiveImagesPostgres(t *testing.T) {
	db := migrationTestDB(t)
	tr, objects := fixtureTransfer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx := t.Context()
	before := make(map[string]string)
	for i := 1; i <= 5; i++ {
		id := strconv.Itoa(i)
		key := fmt.Sprintf("%d0000000-0000-4000-8000-000000000001.png", i)
		origin, path, size := base, "/public/", 1071208
		if i == 5 {
			origin, path, size = tr.legacy.base, "/storage/v1/object/public/pictures/", 1473700
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, i, i))); err != nil {
			t.Fatal(err)
		}
		// Pad the transport fixture to exercise full-length reads and digests.
		data := make([]byte, size)
		copy(data, buf.Bytes())
		objects.files[path+key] = data
		before[id] = `["` + origin + "/" + key + `"]`
		if _, err := db.Exec("INSERT INTO feed_posts VALUES ($1,'default','u','standard',$2)", id, before[id]); err != nil {
			t.Fatal(err)
		}
	}
	assertOriginal := func() {
		t.Helper()
		for id, raw := range before {
			var got string
			if err := db.QueryRow("SELECT media_urls FROM feed_posts WHERE id=$1", id).Scan(&got); err != nil || got != raw {
				t.Fatal("original reference mismatch", id, err)
			}
		}
	}
	stage := t.TempDir()
	if err := tr.exportMedia(ctx, db, stage); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(stage, "media.json"))
	var images []backupImage
	if err != nil || json.Unmarshal(b, &images) != nil || len(images) != 5 {
		t.Fatal("incomplete media backup")
	}
	for i, img := range images {
		data, err := os.ReadFile(filepath.Join(stage, img.File))
		if err != nil || img.Bytes != len(data) || checksum(data) != img.SHA256 || before[img.Post] != `["`+img.Source+`"]` || img.Owner != "u" || img.Tenant != "default" || (img.Provider == "supabase") != (i == 4) {
			t.Fatal("invalid backup or source mapping")
		}
	}
	if err := tr.exportMedia(ctx, db, stage); !os.IsExist(err) {
		t.Fatal("backup overwrite allowed")
	}
	if _, err := db.Exec("INSERT INTO feed_posts VALUES ('extra','default','u','standard',$1)", `["`+base+"/"+second+`"]`); err != nil {
		t.Fatal(err)
	}
	if err := tr.exportMedia(ctx, db, t.TempDir()); !errors.Is(err, errState) {
		t.Fatal("unexpected inventory accepted")
	}
	if _, err := db.Exec("DELETE FROM feed_posts WHERE id='extra'"); err != nil {
		t.Fatal(err)
	}
	report, err := tr.checkSources(ctx, db)
	if err != nil || report != "Mode=check Posts=5 Images=5 R2=4 R2Bytes=4284832 Supabase=1 SupabaseBytes=1473700 Bytes=5758532" {
		t.Fatal("unexpected summary", err)
	}
	objects.redirect = true
	if partial, err := tr.checkSources(ctx, db); !errors.Is(err, errTransfer) || partial != "" {
		t.Fatal("redirect accepted or partial summary returned")
	}
	objects.redirect = false
	if files, err := os.ReadDir(home); err != nil || len(files) != 0 || objects.puts != 0 || len(objects.files) != 5 {
		t.Fatal("read-only check created files or objects")
	}
	assertOriginal()
	m, err := tr.prepare(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	id, err := saveManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"apply", "verify", "rollback"} {
		saved, err := loadManifest(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := tr.execute(ctx, db, saved, mode); err != nil {
			t.Fatal(mode, err)
		}
	}
	assertOriginal()
	if objects.puts != 5 || len(objects.files) != 10 {
		t.Fatal("unexpected writes or object deletion")
	}
}
