package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type trackingStorage struct {
	deleted []string
	failErr error
}

func (s *trackingStorage) Upload(context.Context, io.Reader, string, string) (string, error) {
	return "", nil
}
func (s *trackingStorage) Delete(_ context.Context, key string) error {
	if s.failErr != nil {
		return s.failErr
	}
	s.deleted = append(s.deleted, key)
	return nil
}
func (s *trackingStorage) CreateSignedUploadURL(context.Context, string, string) (*SignedUploadResult, error) {
	return nil, ErrSignedUploadNotSupported
}
func (s *trackingStorage) DriverName() string { return "tracking" }

func TestLocalStorage_Delete_RejectsPathTraversal(t *testing.T) {
	parent := t.TempDir()
	baseDir := filepath.Join(parent, "uploads")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// File sensitif di luar baseDir
	outside := filepath.Join(parent, "secret.env")
	if err := os.WriteFile(outside, []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	// File sah di dalam baseDir
	inside := filepath.Join(baseDir, "ok.txt")
	if err := os.WriteFile(inside, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	ls, err := NewLocalStorage(baseDir, "/uploads")
	if err != nil {
		t.Fatal(err)
	}

	if err := ls.Delete(context.Background(), "/uploads/../secret.env"); err == nil {
		t.Fatalf("expected path traversal delete to fail")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file should NOT have been deleted: %v", err)
	}

	if err := ls.Delete(context.Background(), "/uploads/ok.txt"); err != nil {
		t.Fatalf("valid file delete failed: %v", err)
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Fatalf("expected valid file to be deleted")
	}
}

func TestPurgeWorker_ProtectsReferencedMediaAndFailsSafeWithoutQueue(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b2_purge.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	db := ms.DB()
	userStore := store.NewSQLUserStore(db, ms.DriverName())
	groupStore := store.NewSQLGroupStore(db, ms.DriverName())
	alice, _ := userStore.Register("alice_p", "Alice", "password123")
	bob, _ := userStore.Register("bob_p", "Bob", "password123")
	grp, _ := groupStore.CreateGroup("Grup", "", "", alice.ID, "", false, []string{bob.ID})

	// Pastikan tabel feed_posts ada untuk cek referensi Feed
	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS feed_posts (id TEXT PRIMARY KEY, user_id TEXT, media_urls TEXT)`)

	oldTime := time.Now().UTC().Add(-48 * time.Hour)
	now := time.Now().UTC()

	urlAvatar := "https://media.wuzzhub.id/avatar-victim.jpg"
	urlGroupAv := "https://media.wuzzhub.id/group-avatar.jpg"
	urlFeed := "https://media.wuzzhub.id/feed-photo.jpg"
	urlForwarded := "https://media.wuzzhub.id/forwarded.jpg"
	urlUnref := "https://media.wuzzhub.id/unref-old.jpg"

	if _, err := db.Exec(`UPDATE users SET avatar_url = ? WHERE id = ?`, urlAvatar, bob.ID); err != nil {
		t.Fatalf("update user avatar: %v", err)
	}
	if _, err := db.Exec(`UPDATE conversations SET avatar_url = ? WHERE id = ?`, urlGroupAv, grp.ID); err != nil {
		t.Fatalf("update group avatar: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO feed_posts (id, user_id, content, media_urls, created_at, updated_at) VALUES ('fp1', ?, 'foto feed', ?, ?, ?)`, bob.ID, `["`+urlFeed+`"]`, now, now); err != nil {
		t.Fatalf("insert feed post: %v", err)
	}

	// Pesan forward yang masih aktif (baru) merujuk urlForwarded
	_ = ms.Save(store.StoredMessage{
		ID: "msg-fwd-new", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice",
		MediaURL: urlForwarded, MediaStatus: "active", Timestamp: now,
	})

	// 5 pesan lama (> 24 jam): 4 masih dirujuk tempat lain, 1 benar-benar yatim
	for _, m := range []store.StoredMessage{
		{ID: "old-avatar", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlAvatar, MediaStatus: "active", Timestamp: oldTime},
		{ID: "old-grpav", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlGroupAv, MediaStatus: "active", Timestamp: oldTime},
		{ID: "old-feed", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlFeed, MediaStatus: "active", Timestamp: oldTime},
		{ID: "old-fwd", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlForwarded, MediaStatus: "active", Timestamp: oldTime},
		{ID: "old-unref", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlUnref, MediaStatus: "active", Timestamp: oldTime},
	} {
		if err := ms.Save(m); err != nil {
			t.Fatalf("save %s: %v", m.ID, err)
		}
	}

	st := &trackingStorage{}
	owns := func(u string) bool { return true }
	releaser := store.NewMediaReleaser(db, ms.DriverName(), nil, owns)
	worker := NewPurgeWorker(st, ms, 1, time.Hour)
	worker.SetRefChecker(releaser)

	purged := worker.PurgeOnce(context.Background())
	if purged != 5 {
		t.Fatalf("expected 5 expired messages marked expired, got %d", purged)
	}
	if len(st.deleted) != 1 || st.deleted[0] != urlUnref {
		t.Fatalf("ONLY unreferenced media should be deleted physically, got: %v", st.deleted)
	}

	// Uji fail-safe saat delete gagal dan queue == nil -> tidak boleh ditandai expired
	urlFail := "https://media.wuzzhub.id/fail-delete.jpg"
	_ = ms.Save(store.StoredMessage{
		ID: "old-fail", RoomID: grp.ID, FromID: alice.ID, MediaURL: urlFail, MediaStatus: "active", Timestamp: oldTime,
	})
	st.failErr = errors.New("r2 timeout")
	if n := worker.PurgeOnce(context.Background()); n != 0 {
		t.Fatalf("expected 0 marked expired when delete fails without queue, got %d", n)
	}
	msg, _ := ms.GetMessageByID("old-fail")
	if msg == nil || msg.MediaStatus == "expired" {
		t.Fatalf("message should remain active when delete fails without queue, got %+v", msg)
	}
}
