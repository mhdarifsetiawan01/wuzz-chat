package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestAccountEraser_SkipsForeignURLsAndProtectsGroupAvatarAndFeedMedia(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b2_eraser.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	db := ms.DB()
	us := store.NewSQLUserStore(db, ms.DriverName())
	gs := store.NewSQLGroupStore(db, ms.DriverName())
	queue := store.NewSQLMediaPurgeQueue(db, ms.DriverName())

	attacker, _ := us.Register("attacker_e", "Attacker", "password123")
	victim, _ := us.Register("victim_e", "Victim", "password123")
	grp, _ := gs.CreateGroup("Grup Korban", "", "", victim.ID, "", false, []string{attacker.ID})

	r2Prefix := "https://media.wuzzhub.id/"
	googleAvatar := "https://lh3.googleusercontent.com/a/fake-avatar"
	victimGroupAvatar := r2Prefix + "group-victim.jpg"
	victimFeedPhoto := r2Prefix + "feed-victim.jpg"
	attackerOwnMedia := r2Prefix + "attacker-own.jpg"

	now := time.Now().UTC()
	if _, err := db.Exec(`UPDATE conversations SET avatar_url = ? WHERE id = ?`, victimGroupAvatar, grp.ID); err != nil {
		t.Fatalf("update group avatar: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO feed_posts (id, user_id, content, media_urls, created_at, updated_at) VALUES ('fp_v1', ?, 'hi', ?, ?, ?)`, victim.ID, `["`+victimFeedPhoto+`"]`, now, now); err != nil {
		t.Fatalf("insert feed post: %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET avatar_url = ? WHERE id = ?`, googleAvatar, attacker.ID); err != nil {
		t.Fatalf("update attacker avatar: %v", err)
	}
	// Attacker mencoba menyisipkan URL avatar grup & foto feed korban di pesannya lalu menghapus akun sendiri
	for _, m := range []struct{ id, url string }{
		{"m_a1", victimGroupAvatar},
		{"m_a2", victimFeedPhoto},
		{"m_a3", attackerOwnMedia},
	} {
		if err := ms.Save(store.StoredMessage{
			ID: m.id, RoomID: grp.ID, FromID: attacker.ID, Nickname: attacker.DisplayName,
			MediaURL: m.url, MediaStatus: "active", Timestamp: now,
		}); err != nil {
			t.Fatalf("save %s: %v", m.id, err)
		}
	}

	eraser := store.NewSQLAccountEraser(db, ms.DriverName())
	eraser.SetMediaOwnershipCheck(func(u string) bool {
		return strings.HasPrefix(u, r2Prefix)
	})

	if err := eraser.EraseUser(context.Background(), attacker.ID); err != nil {
		t.Fatalf("EraseUser failed: %v", err)
	}

	due, err := queue.ClaimDue(context.Background(), 50)
	if err != nil {
		t.Fatalf("ClaimDue failed: %v", err)
	}
	if len(due) != 1 || due[0] != attackerOwnMedia {
		t.Fatalf("ONLY attackerOwnMedia should be queued (not Google avatar, group avatar, or victim feed photo), got: %v", due)
	}
}
