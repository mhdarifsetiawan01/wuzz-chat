package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

const base = "https://media.invalid"

type fakeBucket map[string]*storage.ListPage

func (b fakeBucket) KeyFromURL(raw string) (string, bool) {
	key, ok := strings.CutPrefix(raw, base+"/")
	return key, ok
}
func (b fakeBucket) ListObjects(_ context.Context, _, token string, _ int) (*storage.ListPage, error) {
	return b[token], nil
}

func TestAggregateOnly(t *testing.T) {
	b := fakeBucket{
		"":     {Objects: []storage.ObjectInfo{{Key: "a.jpg", Size: 8}, {Key: "b.mp4", Size: 30}}, NextToken: "more"},
		"more": {Objects: []storage.ObjectInfo{{Key: "b.thumb.jpg", Size: 2}, {Key: "official.jpg", Size: 7}}},
	}
	i := newInventory()
	i.post(b, true, `["https://media.invalid/official.jpg"]`, "default", true)
	i.post(b, false, `["https://media.invalid/a.jpg","https://media.invalid/b.mp4","https://media.invalid/missing.jpg"]`, "default", true)
	i.post(b, false, `["https://media.invalid/a.jpg","https://elsewhere.invalid/legacy"]`, "default", true)
	i.post(b, false, "malformed", "default", true)
	r, err := i.scan(t.Context(), b)
	if err != nil || r != (report{PostsWithMedia: 2, Attachments: 5, InvalidArrays: 1, OutsideBucket: 1, UniqueKeys: 3, FoundKeys: 2, MissingKeys: 1, ThumbnailCandidates: 1, ThumbnailsFound: 1, UniqueBytes: 38, CopyBytes: 46, ThumbnailBytes: 2, BucketBytes: 47, BucketObjects: 4, ListRequests: 2}) {
		t.Fatalf("%+v %v", r, err)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "invalid/") || strings.Contains(string(raw), ".jpg") {
		t.Fatal("object name exposed")
	}
	b["more"].NextToken = "more"
	if r, err := i.scan(t.Context(), b); err == nil || r != (report{}) {
		t.Fatal("partial report accepted")
	}
}

func TestLocalPostgres(t *testing.T) {
	dir := os.Getenv("FEED_TEST_SOCKET")
	if !regexp.MustCompile(`^/tmp/feedtest\.[a-zA-Z0-9]+$`).MatchString(dir) {
		t.Skip("needs isolated local PostgreSQL socket")
	}
	db, err := sql.Open("postgres", "host="+dir+" dbname=postgres port=5432 sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TEMP TABLE feed_posts(post_type text,media_urls text, tenant_id text DEFAULT 'default',user_id text DEFAULT 'u1');
		CREATE TEMP TABLE messages(media_url text);
		CREATE TEMP TABLE conversations(avatar_url text);
		CREATE TEMP TABLE users(avatar_url text, id text DEFAULT 'u1',tenant_id text DEFAULT 'default',username text DEFAULT 'tester',password_hash text DEFAULT '');
		CREATE TEMP TABLE media_purge_queue(media_url text);
		INSERT INTO feed_posts VALUES ('standard','["https://media.invalid/a.jpg","https://media.invalid/b.jpg"]'),
		('standard','["https://media.invalid/a.jpg"]'),('announcement','["https://media.invalid/b.jpg"]');
		INSERT INTO users VALUES ('https://media.invalid/a.jpg');
		INSERT INTO messages VALUES ('https://media.invalid/a.jpg?x=2'),('https://media.invalid/b.jpg#test');
		INSERT INTO media_purge_queue VALUES ('https://media.invalid/a.jpg');`)
	if err != nil {
		t.Fatal(err)
	}
	i := newInventory()
	i.simulation = newSimulation(base)
	if err := i.references(t.Context(), db, fakeBucket{}, base); err != nil {
		t.Fatal(err)
	}
	if !i.simulation.conflict["a.jpg"] || !i.simulation.conflict["b.jpg"] || !i.simulation.posts[0].ownerOK || i.SharedWithChatOrAvatar != 2 || i.SharedWithOfficial != 1 || i.Queued != 1 || i.ReusedKeys != 1 || i.PostsWithMedia != 2 {
		t.Fatalf("%+v", i.report)
	}
	testLegacyMetadata(t, db)
}

func TestLegacySourceOriginAndPath(t *testing.T) {
	s, ok := legacyConfig("https://old.invalid/", "")
	if !ok || s.bucket != "chat-media" {
		t.Fatal("legacy config")
	}
	if _, ok := legacyConfig("https://test@old.invalid", "bucket"); ok {
		t.Fatal("userinfo accepted")
	}
	for _, raw := range []string{"https://fake.invalid/storage/v1/object/public/chat-media/x.jpg", "https://old.invalid/storage/v1/object/public/other/x.jpg", s.base + "/../file.jpg", s.base + "/%2e%2e/file.jpg", s.base + "//file.jpg"} {
		if _, ok := s.KeyFromURL(raw); ok {
			t.Fatal("unexpected key accepted")
		}
	}
	if k, ok := s.KeyFromURL(s.base + "/team/picture.jpg?private=value"); !ok || k != "team/picture.jpg" {
		t.Fatal("query leaked into key")
	}
}

func testLegacyMetadata(t *testing.T, db *sql.DB) {
	t.Helper()
	// Only used under TestLocalPostgres on the isolated, synthetic socket.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
		CREATE SCHEMA storage;
		CREATE TABLE storage.buckets (id text, public boolean);
		CREATE TABLE storage.objects (name text,bucket_id text,metadata jsonb,archived_at timestamp);
		INSERT INTO storage.buckets VALUES ('chat-media',true);
		INSERT INTO storage.objects VALUES
			('old.jpg','chat-media','{"size":"1234"}',NULL),
			('old.jpg','chat-media','{"size":"4000"}',now()),
			('broken.jpg','chat-media','{"size":"unknown"}',NULL),
			('missing.jpg','other','{"size":27}',NULL);
		INSERT INTO feed_posts VALUES
			('standard','["https://old.invalid/storage/v1/object/public/chat-media/old.jpg"]'),
			('standard','["https://old.invalid/storage/v1/object/public/chat-media/missing.jpg","https://old.invalid/storage/v1/object/public/chat-media/broken.jpg"]'),
			('announcement','["https://old.invalid/storage/v1/object/public/chat-media/old.jpg"]'),
			('standard','["https://other.invalid/storage/v1/object/public/chat-media/old.jpg"]');
		INSERT INTO messages VALUES ('https://old.invalid/storage/v1/object/public/chat-media/old.jpg?x=2');`)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := legacyConfig("https://old.invalid", "")
	r, err := s.inspect(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	if r != (legacyReport{PatternAttachments: 4, ConfigMatched: 3, UniqueKeys: 3, SharedWithOfficial: 1, SharedWithChatOrAvatar: 1,
		MetadataMatches: 2, UnresolvedKeys: 1, UnknownSizes: 1, PublicBucketKeys: 2, KnownBytes: 1234}) {
		t.Fatalf("unexpected totals %+v", r)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "invalid") || strings.Contains(string(raw), "old.jpg") {
		t.Fatal("unredacted metadata")
	}
}
