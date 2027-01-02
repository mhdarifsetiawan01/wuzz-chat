package feed

import (
	"context"
	"time"
)

// FeedRepository mendefinisikan kontrak persistensi data domain Community Feed.
// Seluruh method mengedepankan isolasi multi-tenant (tenantID) dan konteks operasi.
type FeedRepository interface {
	// CreatePost menyimpan postingan baru ke basis data.
	CreatePost(ctx context.Context, post *FeedPost) error

	// GetPostByID mengambil postingan tunggal beserta data author dan status like pemanggil.
	GetPostByID(ctx context.Context, tenantID, postID, currentUserID string) (*FeedPost, error)
	GetPostMedia(ctx context.Context, tenantID, postID, viewerID string) ([]string, error)

	GetPostForModeration(ctx context.Context, tenantID, postID string) (*FeedPost, error)

	VisibleIDs(ctx context.Context, tenant, viewer string, ids []string) ([]string, error)

	// ListTimeline mengambil daftar postingan linimasa ber-cursor atau berbasis skor/seed.
	ListTimeline(ctx context.Context, tenantID, currentUserID, tab, sort, seed string, before TimelineCursor, offset, limit int, nowUTC time.Time) ([]*FeedPost, error)

	ListAuthorPosts(ctx context.Context, tenantID, viewerID, authorID string, before TimelineCursor, limit int, preview bool) ([]*FeedPost, int, error)

	// ToggleLike melakukan switch suka/batal suka secara atomic dan mengembalikan state terkini.
	ToggleLike(ctx context.Context, tenantID, postID, userID string) (liked bool, likesCount int, err error)

	// CreateComment menambahkan komentar baru dan menaikkan comments_count pada postingan.
	CreateComment(ctx context.Context, comment *FeedComment) error

	// ListComments mengambil daftar komentar pada postingan terurut kronologis (created_at ASC).
	ListComments(ctx context.Context, tenantID, postID, viewer string, before time.Time, limit int) ([]*FeedComment, error)

	// DeletePost menghapus postingan beserta likes dan komentar terkait (cascade).
	DeletePost(ctx context.Context, tenantID, postID string) error

	// UpdatePost memperbarui konten, lampiran, pin, dan metadata postingan pengumuman resmi.
	UpdatePost(ctx context.Context, post *FeedPost) error

	// LatestOfficialPostAt mengembalikan waktu pembuatan pengumuman resmi terbaru di tenant (zero jika belum ada).
	LatestOfficialPostAt(ctx context.Context, tenantID string) (time.Time, error)
}

// Legacy clients persist unversioned post bodies. This can only narrow access,
// never grant a relationship or bypass the normal tenant and block filters.
type legacyClientKey struct{}

func WithLegacyClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, legacyClientKey{}, true)
}

func LegacyClient(ctx context.Context) bool {
	legacy, _ := ctx.Value(legacyClientKey{}).(bool)
	return legacy
}
