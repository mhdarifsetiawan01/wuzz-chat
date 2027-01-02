package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MaxStickersPerPack  = 30
	MaxFavoriteStickers = 100

	TierFree = "free"
	TierPro  = "pro"
)

var (
	ErrStickerPackNotFound  = errors.New("sticker pack tidak ditemukan")
	ErrStickerNotFound      = errors.New("stiker tidak ditemukan")
	ErrStickerPackFull      = errors.New("jumlah stiker dalam pack sudah mencapai batas maksimal")
	ErrStickerFavoriteLimit = errors.New("jumlah stiker favorit sudah mencapai batas maksimal")
	ErrStickerSlugConflict  = errors.New("slug sticker pack sudah digunakan")
	ErrStickerInvalidTier   = errors.New("tier akses stiker tidak valid")
)

// StickerPack merepresentasikan satu paket stiker resmi (atau masa depan: kreator/personal).
type StickerPack struct {
	ID           string        `json:"id"`
	Slug         string        `json:"slug"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	CoverURL     string        `json:"cover_url"`
	AccessTier   string        `json:"access_tier"`
	SourceType   string        `json:"source_type"`
	CreatorID    string        `json:"creator_id,omitempty"`
	PriceStars   int           `json:"price_stars,omitempty"`
	SortOrder    int           `json:"sort_order"`
	IsActive     bool          `json:"is_active"`
	CreatedBy    string        `json:"created_by,omitempty"`
	UpdatedBy    string        `json:"updated_by,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	StickerCount int           `json:"sticker_count"`
	Stickers     []StickerItem `json:"stickers"`
}

// StickerItem merepresentasikan satu item stiker di dalam pack.
type StickerItem struct {
	ID          string    `json:"id"`
	PackID      string    `json:"pack_id"`
	ImageURL    string    `json:"image_url"`
	MediaFormat string    `json:"media_format"`
	AudioURL    string    `json:"audio_url,omitempty"`
	MimeType    string    `json:"mime_type"`
	EmojiTag    string    `json:"emoji_tag"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	FileSize    int64     `json:"file_size"`
	SortOrder   int       `json:"sort_order"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

// FavoriteStickerItem adalah item stiker favorit pengguna beserta metadata pack.
type FavoriteStickerItem struct {
	StickerItem
	PackName       string    `json:"pack_name"`
	PackAccessTier string    `json:"pack_access_tier"`
	FavoritedAt    time.Time `json:"favorited_at"`
}

// CreateStickerPackInput adalah payload pembuatan pack baru.
type CreateStickerPackInput struct {
	Slug        string
	Name        string
	Description string
	AccessTier  string
	SortOrder   int
	IsActive    bool
	CreatedBy   string
}

// UpdateStickerPackInput adalah payload pembaruan pack.
type UpdateStickerPackInput struct {
	Name        string
	Slug        string
	Description string
	CoverURL    *string
	AccessTier  string
	SortOrder   int
	IsActive    bool
	UpdatedBy   string
}

// AddStickerItemInput adalah payload penambahan item stiker ke pack.
type AddStickerItemInput struct {
	ID       string
	PackID   string
	ImageURL string
	MimeType string
	EmojiTag string
	Width    int
	Height   int
	FileSize int64
}

// ReorderStickerEntry adalah entry urutan/emoji tag untuk batch update.
type ReorderStickerEntry struct {
	ID        string  `json:"id"`
	SortOrder int     `json:"sort_order"`
	EmojiTag  *string `json:"emoji_tag,omitempty"`
}

// StickerStore mendefinisikan operasi penyimpanan stiker chat.
type StickerStore interface {
	ListActiveCatalog(ctx context.Context) ([]StickerPack, time.Time, error)
	ListAllPacksAdmin(ctx context.Context) ([]StickerPack, error)
	GetPackByID(ctx context.Context, packID string) (*StickerPack, error)
	GetStickerWithPack(ctx context.Context, stickerID string) (*StickerItem, *StickerPack, error)
	CreatePack(ctx context.Context, in CreateStickerPackInput) (*StickerPack, error)
	UpdatePack(ctx context.Context, packID string, in UpdateStickerPackInput) (*StickerPack, error)
	DeletePack(ctx context.Context, packID string) ([]string, error)
	AddStickerItem(ctx context.Context, in AddStickerItemInput) (*StickerItem, error)
	ReorderAndTagStickers(ctx context.Context, packID string, items []ReorderStickerEntry) error
	DeleteStickerItem(ctx context.Context, packID, stickerID string) (string, error)
	ListFavoriteStickers(ctx context.Context, userID string) ([]FavoriteStickerItem, error)
	AddFavoriteSticker(ctx context.Context, userID, stickerID string) error
	RemoveFavoriteSticker(ctx context.Context, userID, stickerID string) error
}

// SQLStickerStore adalah implementasi StickerStore berbasis SQLite & PostgreSQL.
type SQLStickerStore struct {
	db         *sql.DB
	driverName string
}

// NewSQLStickerStore membuat instance baru SQLStickerStore.
func NewSQLStickerStore(db *sql.DB, driverName string) *SQLStickerStore {
	return &SQLStickerStore{db: db, driverName: driverName}
}

func (s *SQLStickerStore) rebind(query string) string {
	if s.driverName != "postgres" {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isValidStickerTier(tier string) bool {
	return tier == TierFree || tier == TierPro
}

func (s *SQLStickerStore) ListActiveCatalog(ctx context.Context) ([]StickerPack, time.Time, error) {
	packs, err := s.listPacks(ctx, true)
	if err != nil {
		return nil, time.Time{}, err
	}
	var latest time.Time
	for _, p := range packs {
		if p.UpdatedAt.After(latest) {
			latest = p.UpdatedAt
		}
	}
	if latest.IsZero() {
		latest = time.Now().UTC()
	}
	return packs, latest.UTC(), nil
}

func (s *SQLStickerStore) ListAllPacksAdmin(ctx context.Context) ([]StickerPack, error) {
	return s.listPacks(ctx, false)
}

func (s *SQLStickerStore) listPacks(ctx context.Context, activeOnly bool) ([]StickerPack, error) {
	where := ""
	if activeOnly {
		where = "WHERE is_active = TRUE"
	}
	q := fmt.Sprintf(`SELECT id, slug, name, description, cover_url, access_tier, source_type, creator_id, price_stars, sort_order, is_active, created_by, updated_by, created_at, updated_at
		FROM sticker_packs %s
		ORDER BY CASE WHEN access_tier = 'free' THEN 0 ELSE 1 END ASC, sort_order ASC, created_at DESC`, where)

	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	packs := make([]StickerPack, 0)
	packIndex := make(map[string]int)
	for rows.Next() {
		var p StickerPack
		if err := rows.Scan(
			&p.ID, &p.Slug, &p.Name, &p.Description, &p.CoverURL, &p.AccessTier,
			&p.SourceType, &p.CreatorID, &p.PriceStars, &p.SortOrder, &p.IsActive,
			&p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		p.Stickers = make([]StickerItem, 0)
		packIndex[p.ID] = len(packs)
		packs = append(packs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(packs) == 0 {
		return packs, nil
	}

	itemWhere := ""
	if activeOnly {
		itemWhere = "WHERE is_active = TRUE"
	}
	iq := fmt.Sprintf(`SELECT id, pack_id, image_url, media_format, audio_url, mime_type, emoji_tag, width, height, file_size, sort_order, is_active, created_at
		FROM stickers %s
		ORDER BY sort_order ASC, created_at ASC`, itemWhere)

	irows, err := s.db.QueryContext(ctx, iq)
	if err != nil {
		return nil, err
	}
	defer irows.Close()

	for irows.Next() {
		var it StickerItem
		if err := irows.Scan(
			&it.ID, &it.PackID, &it.ImageURL, &it.MediaFormat, &it.AudioURL,
			&it.MimeType, &it.EmojiTag, &it.Width, &it.Height, &it.FileSize,
			&it.SortOrder, &it.IsActive, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		if idx, ok := packIndex[it.PackID]; ok {
			packs[idx].Stickers = append(packs[idx].Stickers, it)
			packs[idx].StickerCount = len(packs[idx].Stickers)
		}
	}
	if err := irows.Err(); err != nil {
		return nil, err
	}
	return packs, nil
}

func (s *SQLStickerStore) GetPackByID(ctx context.Context, packID string) (*StickerPack, error) {
	var p StickerPack
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT id, slug, name, description, cover_url, access_tier, source_type, creator_id, price_stars, sort_order, is_active, created_by, updated_by, created_at, updated_at
		FROM sticker_packs WHERE id = ?`), packID).Scan(
		&p.ID, &p.Slug, &p.Name, &p.Description, &p.CoverURL, &p.AccessTier,
		&p.SourceType, &p.CreatorID, &p.PriceStars, &p.SortOrder, &p.IsActive,
		&p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, ErrStickerPackNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Stickers = make([]StickerItem, 0)
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT id, pack_id, image_url, media_format, audio_url, mime_type, emoji_tag, width, height, file_size, sort_order, is_active, created_at
		FROM stickers WHERE pack_id = ? ORDER BY sort_order ASC, created_at ASC`), packID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it StickerItem
		if err := rows.Scan(
			&it.ID, &it.PackID, &it.ImageURL, &it.MediaFormat, &it.AudioURL,
			&it.MimeType, &it.EmojiTag, &it.Width, &it.Height, &it.FileSize,
			&it.SortOrder, &it.IsActive, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		p.Stickers = append(p.Stickers, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	p.StickerCount = len(p.Stickers)
	return &p, nil
}

func (s *SQLStickerStore) GetStickerWithPack(ctx context.Context, stickerID string) (*StickerItem, *StickerPack, error) {
	var it StickerItem
	var p StickerPack
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT
		st.id, st.pack_id, st.image_url, st.media_format, st.audio_url, st.mime_type, st.emoji_tag, st.width, st.height, st.file_size, st.sort_order, st.is_active, st.created_at,
		pk.id, pk.slug, pk.name, pk.description, pk.cover_url, pk.access_tier, pk.source_type, pk.creator_id, pk.price_stars, pk.sort_order, pk.is_active, pk.created_by, pk.updated_by, pk.created_at, pk.updated_at
		FROM stickers st
		JOIN sticker_packs pk ON pk.id = st.pack_id
		WHERE st.id = ?`), stickerID).Scan(
		&it.ID, &it.PackID, &it.ImageURL, &it.MediaFormat, &it.AudioURL, &it.MimeType, &it.EmojiTag, &it.Width, &it.Height, &it.FileSize, &it.SortOrder, &it.IsActive, &it.CreatedAt,
		&p.ID, &p.Slug, &p.Name, &p.Description, &p.CoverURL, &p.AccessTier, &p.SourceType, &p.CreatorID, &p.PriceStars, &p.SortOrder, &p.IsActive, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil, ErrStickerNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return &it, &p, nil
}

func (s *SQLStickerStore) CreatePack(ctx context.Context, in CreateStickerPackInput) (*StickerPack, error) {
	tier := strings.TrimSpace(strings.ToLower(in.AccessTier))
	if tier == "" {
		tier = TierFree
	}
	if !isValidStickerTier(tier) {
		return nil, ErrStickerInvalidTier
	}

	var dup int
	if err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM sticker_packs WHERE slug = ?`), in.Slug).Scan(&dup); err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, ErrStickerSlugConflict
	}

	now := time.Now().UTC()
	id := "spk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	_, err := s.db.ExecContext(ctx, s.rebind(`INSERT INTO sticker_packs
		(id, slug, name, description, cover_url, access_tier, source_type, creator_id, price_stars, sort_order, is_active, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, '', ?, 'official', '', 0, ?, ?, ?, ?, ?, ?)`),
		id, in.Slug, in.Name, in.Description, tier, in.SortOrder, in.IsActive, in.CreatedBy, in.CreatedBy, now, now,
	)
	if err != nil {
		return nil, err
	}
	return s.GetPackByID(ctx, id)
}

func (s *SQLStickerStore) UpdatePack(ctx context.Context, packID string, in UpdateStickerPackInput) (*StickerPack, error) {
	tier := strings.TrimSpace(strings.ToLower(in.AccessTier))
	if !isValidStickerTier(tier) {
		return nil, ErrStickerInvalidTier
	}

	var existingCover string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT cover_url FROM sticker_packs WHERE id = ?`), packID).Scan(&existingCover)
	if err == sql.ErrNoRows {
		return nil, ErrStickerPackNotFound
	}
	if err != nil {
		return nil, err
	}

	var dup int
	if err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM sticker_packs WHERE slug = ? AND id <> ?`), in.Slug, packID).Scan(&dup); err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, ErrStickerSlugConflict
	}

	coverURL := existingCover
	if in.CoverURL != nil {
		coverURL = strings.TrimSpace(*in.CoverURL)
	}

	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx, s.rebind(`UPDATE sticker_packs
		SET name = ?, slug = ?, description = ?, cover_url = ?, access_tier = ?, sort_order = ?, is_active = ?, updated_by = ?, updated_at = ?
		WHERE id = ?`),
		in.Name, in.Slug, in.Description, coverURL, tier, in.SortOrder, in.IsActive, in.UpdatedBy, now, packID,
	)
	if err != nil {
		return nil, err
	}
	return s.GetPackByID(ctx, packID)
}

func (s *SQLStickerStore) DeletePack(ctx context.Context, packID string) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var coverURL string
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT cover_url FROM sticker_packs WHERE id = ?`), packID).Scan(&coverURL)
	if err == sql.ErrNoRows {
		return nil, ErrStickerPackNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT image_url FROM stickers WHERE pack_id = ?`), packID)
	if err != nil {
		return nil, err
	}
	urls := make([]string, 0)
	seen := make(map[string]bool)
	if coverURL != "" {
		seen[coverURL] = true
		urls = append(urls, coverURL)
	}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM user_favorite_stickers WHERE sticker_id IN (SELECT id FROM stickers WHERE pack_id = ?)`), packID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM stickers WHERE pack_id = ?`), packID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM sticker_packs WHERE id = ?`), packID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return urls, nil
}

func (s *SQLStickerStore) AddStickerItem(ctx context.Context, in AddStickerItemInput) (*StickerItem, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var coverURL string
	packSelect := `SELECT cover_url FROM sticker_packs WHERE id = ?`
	if s.driverName == "postgres" {
		packSelect += ` FOR UPDATE`
	}
	err = tx.QueryRowContext(ctx, s.rebind(packSelect), in.PackID).Scan(&coverURL)
	if err == sql.ErrNoRows {
		return nil, ErrStickerPackNotFound
	}
	if err != nil {
		return nil, err
	}

	var count int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM stickers WHERE pack_id = ? AND is_active = TRUE`), in.PackID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= MaxStickersPerPack {
		return nil, ErrStickerPackFull
	}

	var maxOrder int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COALESCE(MAX(sort_order), 0) FROM stickers WHERE pack_id = ?`), in.PackID).Scan(&maxOrder); err != nil {
		return nil, err
	}

	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = "stk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	}
	now := time.Now().UTC()
	nextOrder := maxOrder + 1

	_, err = tx.ExecContext(ctx, s.rebind(`INSERT INTO stickers
		(id, pack_id, image_url, media_format, audio_url, mime_type, emoji_tag, width, height, file_size, sort_order, is_active, created_at)
		VALUES (?, ?, ?, 'static', '', ?, ?, ?, ?, ?, ?, TRUE, ?)`),
		id, in.PackID, in.ImageURL, in.MimeType, in.EmojiTag, in.Width, in.Height, in.FileSize, nextOrder, now,
	)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(coverURL) == "" {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE sticker_packs SET cover_url = ?, updated_at = ? WHERE id = ?`), in.ImageURL, now, in.PackID); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE sticker_packs SET updated_at = ? WHERE id = ?`), now, in.PackID); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &StickerItem{
		ID:          id,
		PackID:      in.PackID,
		ImageURL:    in.ImageURL,
		MediaFormat: "static",
		MimeType:    in.MimeType,
		EmojiTag:    in.EmojiTag,
		Width:       in.Width,
		Height:      in.Height,
		FileSize:    in.FileSize,
		SortOrder:   nextOrder,
		IsActive:    true,
		CreatedAt:   now,
	}, nil
}

func (s *SQLStickerStore) ReorderAndTagStickers(ctx context.Context, packID string, items []ReorderStickerEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM sticker_packs WHERE id = ?`), packID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrStickerPackNotFound
	}

	for _, entry := range items {
		if entry.EmojiTag != nil {
			if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE stickers SET sort_order = ?, emoji_tag = ? WHERE id = ? AND pack_id = ?`),
				entry.SortOrder, *entry.EmojiTag, entry.ID, packID); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE stickers SET sort_order = ? WHERE id = ? AND pack_id = ?`),
				entry.SortOrder, entry.ID, packID); err != nil {
				return err
			}
		}
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE sticker_packs SET updated_at = ? WHERE id = ?`), time.Now().UTC(), packID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLStickerStore) DeleteStickerItem(ctx context.Context, packID, stickerID string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var coverURL string
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT cover_url FROM sticker_packs WHERE id = ?`), packID).Scan(&coverURL)
	if err == sql.ErrNoRows {
		return "", ErrStickerPackNotFound
	}
	if err != nil {
		return "", err
	}

	var imageURL string
	err = tx.QueryRowContext(ctx, s.rebind(`SELECT image_url FROM stickers WHERE id = ? AND pack_id = ?`), stickerID, packID).Scan(&imageURL)
	if err == sql.ErrNoRows {
		return "", ErrStickerNotFound
	}
	if err != nil {
		return "", err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM user_favorite_stickers WHERE sticker_id = ?`), stickerID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM stickers WHERE id = ? AND pack_id = ?`), stickerID, packID); err != nil {
		return "", err
	}

	now := time.Now().UTC()
	if coverURL == imageURL {
		var nextCover string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT image_url FROM stickers WHERE pack_id = ? AND is_active = TRUE ORDER BY sort_order ASC, created_at ASC LIMIT 1`), packID).Scan(&nextCover)
		if err != nil && err != sql.ErrNoRows {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE sticker_packs SET cover_url = ?, updated_at = ? WHERE id = ?`), nextCover, now, packID); err != nil {
			return "", err
		}
	} else {
		if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE sticker_packs SET updated_at = ? WHERE id = ?`), now, packID); err != nil {
			return "", err
		}
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return imageURL, nil
}

func (s *SQLStickerStore) ListFavoriteStickers(ctx context.Context, userID string) ([]FavoriteStickerItem, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT
		st.id, st.pack_id, st.image_url, st.media_format, st.audio_url, st.mime_type, st.emoji_tag, st.width, st.height, st.file_size, st.sort_order, st.is_active, st.created_at,
		pk.name, pk.access_tier, fav.created_at
		FROM user_favorite_stickers fav
		JOIN stickers st ON st.id = fav.sticker_id
		JOIN sticker_packs pk ON pk.id = st.pack_id
		WHERE fav.user_id = ? AND st.is_active = TRUE AND pk.is_active = TRUE
		ORDER BY fav.created_at DESC`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]FavoriteStickerItem, 0)
	for rows.Next() {
		var item FavoriteStickerItem
		if err := rows.Scan(
			&item.ID, &item.PackID, &item.ImageURL, &item.MediaFormat, &item.AudioURL,
			&item.MimeType, &item.EmojiTag, &item.Width, &item.Height, &item.FileSize,
			&item.SortOrder, &item.IsActive, &item.CreatedAt,
			&item.PackName, &item.PackAccessTier, &item.FavoritedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLStickerStore) AddFavoriteSticker(ctx context.Context, userID, stickerID string) error {
	it, pk, err := s.GetStickerWithPack(ctx, stickerID)
	if err != nil {
		return err
	}
	if !it.IsActive || !pk.IsActive {
		return ErrStickerNotFound
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var already int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM user_favorite_stickers WHERE user_id = ? AND sticker_id = ?`), userID, stickerID).Scan(&already); err != nil {
		return err
	}
	if already > 0 {
		return nil
	}

	var count int
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM user_favorite_stickers WHERE user_id = ?`), userID).Scan(&count); err != nil {
		return err
	}
	if count >= MaxFavoriteStickers {
		return ErrStickerFavoriteLimit
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO user_favorite_stickers (user_id, sticker_id, created_at) VALUES (?, ?, ?) ON CONFLICT(user_id, sticker_id) DO NOTHING`),
		userID, stickerID, time.Now().UTC(),
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLStickerStore) RemoveFavoriteSticker(ctx context.Context, userID, stickerID string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM user_favorite_stickers WHERE user_id = ? AND sticker_id = ?`), userID, stickerID)
	return err
}
