package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func setupStickerTestStore(t *testing.T) (*SQLMessageStore, *SQLStickerStore) {
	t.Helper()
	ms, err := NewSQLMessageStore("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })
	return ms, NewSQLStickerStore(ms.DB(), ms.DriverName())
}

func TestStickerStore_CatalogOrderingAndLimits(t *testing.T) {
	_, ss := setupStickerTestStore(t)
	ctx := context.Background()

	proPack, err := ss.CreatePack(ctx, CreateStickerPackInput{
		Slug:       "kucing-sultan",
		Name:       "Kucing Sultan",
		AccessTier: TierPro,
		SortOrder:  1,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack pro: %v", err)
	}

	freePack, err := ss.CreatePack(ctx, CreateStickerPackInput{
		Slug:       "wuzz-daily",
		Name:       "Wuzz Daily",
		AccessTier: TierFree,
		SortOrder:  5,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack free: %v", err)
	}

	if _, err := ss.CreatePack(ctx, CreateStickerPackInput{
		Slug:       "draft-pack",
		Name:       "Draft Pack",
		AccessTier: TierFree,
		SortOrder:  0,
		IsActive:   false,
		CreatedBy:  "admin_1",
	}); err != nil {
		t.Fatalf("CreatePack draft: %v", err)
	}

	item1, err := ss.AddStickerItem(ctx, AddStickerItemInput{
		PackID:   freePack.ID,
		ImageURL: "https://media.wuzzhub.id/stickers/free/1.webp",
		MimeType: "image/webp",
		EmojiTag: "👍",
		Width:    512,
		Height:   512,
		FileSize: 10240,
	})
	if err != nil {
		t.Fatalf("AddStickerItem: %v", err)
	}

	// Auto-set cover_url from first item.
	loadedFree, err := ss.GetPackByID(ctx, freePack.ID)
	if err != nil {
		t.Fatalf("GetPackByID: %v", err)
	}
	if loadedFree.CoverURL != item1.ImageURL {
		t.Fatalf("expected CoverURL=%q, got %q", item1.ImageURL, loadedFree.CoverURL)
	}

	// Active catalog must put free pack before pro pack and exclude draft.
	catalog, _, err := ss.ListActiveCatalog(ctx)
	if err != nil {
		t.Fatalf("ListActiveCatalog: %v", err)
	}
	if len(catalog) != 2 {
		t.Fatalf("expected 2 active packs, got %d", len(catalog))
	}
	if catalog[0].ID != freePack.ID || catalog[1].ID != proPack.ID {
		t.Fatalf("unexpected catalog order: %s, %s", catalog[0].ID, catalog[1].ID)
	}

	// Max 30 items per pack.
	for i := 0; i < MaxStickersPerPack; i++ {
		if _, err := ss.AddStickerItem(ctx, AddStickerItemInput{
			PackID:   proPack.ID,
			ImageURL: fmt.Sprintf("https://media.wuzzhub.id/stickers/pro/%d.webp", i),
			MimeType: "image/webp",
			Width:    512,
			Height:   512,
			FileSize: 1000,
		}); err != nil {
			t.Fatalf("AddStickerItem #%d: %v", i, err)
		}
	}
	if _, err := ss.AddStickerItem(ctx, AddStickerItemInput{
		PackID:   proPack.ID,
		ImageURL: "https://media.wuzzhub.id/stickers/pro/overflow.webp",
		MimeType: "image/webp",
		Width:    512,
		Height:   512,
		FileSize: 1000,
	}); err != ErrStickerPackFull {
		t.Fatalf("expected ErrStickerPackFull, got %v", err)
	}
}

func TestStickerStore_FavoritesLimitAndIdempotency(t *testing.T) {
	_, ss := setupStickerTestStore(t)
	ctx := context.Background()

	// Create 4 packs x 30 stickers = 120 stickers to test 100 favorite limit.
	var stickerIDs []string
	for p := 0; p < 4; p++ {
		pk, err := ss.CreatePack(ctx, CreateStickerPackInput{
			Slug:       fmt.Sprintf("pack-%d", p),
			Name:       fmt.Sprintf("Pack %d", p),
			AccessTier: TierPro,
			SortOrder:  p,
			IsActive:   true,
			CreatedBy:  "admin_1",
		})
		if err != nil {
			t.Fatalf("CreatePack %d: %v", p, err)
		}
		for i := 0; i < 30; i++ {
			st, err := ss.AddStickerItem(ctx, AddStickerItemInput{
				PackID:   pk.ID,
				ImageURL: fmt.Sprintf("https://media.wuzzhub.id/stickers/%d/%d.webp", p, i),
				MimeType: "image/webp",
				Width:    512,
				Height:   512,
				FileSize: 1000,
			})
			if err != nil {
				t.Fatalf("AddStickerItem: %v", err)
			}
			stickerIDs = append(stickerIDs, st.ID)
		}
	}

	for i := 0; i < MaxFavoriteStickers; i++ {
		if err := ss.AddFavoriteSticker(ctx, "usr_1", stickerIDs[i]); err != nil {
			t.Fatalf("AddFavoriteSticker #%d: %v", i, err)
		}
	}
	// Idempotent add on existing favorite must succeed even at limit.
	if err := ss.AddFavoriteSticker(ctx, "usr_1", stickerIDs[0]); err != nil {
		t.Fatalf("idempotent AddFavoriteSticker failed: %v", err)
	}
	// 101st distinct favorite must fail with ErrStickerFavoriteLimit.
	if err := ss.AddFavoriteSticker(ctx, "usr_1", stickerIDs[MaxFavoriteStickers]); err != ErrStickerFavoriteLimit {
		t.Fatalf("expected ErrStickerFavoriteLimit, got %v", err)
	}

	if err := ss.RemoveFavoriteSticker(ctx, "usr_1", stickerIDs[0]); err != nil {
		t.Fatalf("RemoveFavoriteSticker: %v", err)
	}
	favs, err := ss.ListFavoriteStickers(ctx, "usr_1")
	if err != nil {
		t.Fatalf("ListFavoriteStickers: %v", err)
	}
	if len(favs) != MaxFavoriteStickers-1 {
		t.Fatalf("expected %d favorites, got %d", MaxFavoriteStickers-1, len(favs))
	}
}

func TestStickerStore_MediaPurgeProtectionOnMessageAndAccountErase(t *testing.T) {
	ms, ss := setupStickerTestStore(t)
	ctx := context.Background()

	stickerURL := "https://media.wuzzhub.id/stickers/spk_1/stk_1.webp"
	pk, err := ss.CreatePack(ctx, CreateStickerPackInput{
		Slug:       "safe-pack",
		Name:       "Safe Pack",
		AccessTier: TierFree,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack: %v", err)
	}
	st, err := ss.AddStickerItem(ctx, AddStickerItemInput{
		PackID:   pk.ID,
		ImageURL: stickerURL,
		MimeType: "image/webp",
		Width:    512,
		Height:   512,
		FileSize: 2048,
	})
	if err != nil {
		t.Fatalf("AddStickerItem: %v", err)
	}

	// Seed user + sticker message + favorite.
	now := time.Now().UTC()
	if _, err := ms.DB().ExecContext(ctx, `INSERT INTO users (id, tenant_id, username, display_name, password_hash, created_at) VALUES (?, 'default', 'stickeruser', 'Sticker User', 'hash', ?)`, "usr_erase", now); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := ms.DB().ExecContext(ctx, `INSERT INTO messages (id, room_id, from_id, from_nickname, to_id, content, media_url, media_type, file_name, created_at) VALUES ('msg_stk_1', 'dm_a_b', 'usr_erase', 'Sticker User', 'usr_other', '[Stiker]', ?, 'sticker', ?, ?)`, stickerURL, st.ID, now); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	if err := ss.AddFavoriteSticker(ctx, "usr_erase", st.ID); err != nil {
		t.Fatalf("AddFavoriteSticker: %v", err)
	}

	// MediaReleaser must report sticker URL as still referenced even when not in messages.
	purgeQueue := NewSQLMediaPurgeQueue(ms.DB(), ms.DriverName())
	releaser := NewMediaReleaser(ms.DB(), ms.DriverName(), purgeQueue, func(u string) bool { return true })

	ref, err := releaser.IsReferencedElsewhere(ctx, stickerURL, "msg_stk_1")
	if err != nil {
		t.Fatalf("IsReferencedElsewhere: %v", err)
	}
	if !ref {
		t.Fatalf("expected IsReferencedElsewhere=true for official sticker URL")
	}

	releaser.Release(ctx, stickerURL)
	var queued int
	if err := ms.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM media_purge_queue WHERE media_url = ?`, stickerURL).Scan(&queued); err != nil {
		t.Fatalf("query purge queue: %v", err)
	}
	if queued != 0 {
		t.Fatalf("expected 0 queued purges for official sticker URL, got %d", queued)
	}

	// AccountEraser must delete user's favorites and NEVER enqueue sticker URL for purge.
	eraser := NewSQLAccountEraser(ms.DB(), ms.DriverName())
	eraser.SetMediaOwnershipCheck(func(u string) bool { return true })
	if err := eraser.EraseUser(ctx, "usr_erase"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}

	if err := ms.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM media_purge_queue WHERE media_url = ?`, stickerURL).Scan(&queued); err != nil {
		t.Fatalf("query purge queue after erase: %v", err)
	}
	if queued != 0 {
		t.Fatalf("expected 0 queued purges after EraseUser, got %d", queued)
	}

	var favCount int
	if err := ms.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM user_favorite_stickers WHERE user_id = 'usr_erase'`).Scan(&favCount); err != nil {
		t.Fatalf("query user_favorite_stickers: %v", err)
	}
	if favCount != 0 {
		t.Fatalf("expected 0 user_favorite_stickers after EraseUser, got %d", favCount)
	}
}
