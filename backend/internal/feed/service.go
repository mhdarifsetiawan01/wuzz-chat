package feed

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// FeedService mengorkestrasi logika bisnis untuk domain Community Social Feed.
type FeedService struct {
	repo FeedRepository
	// releaser (opsional) melepas berkas media postingan yang dihapus agar dibersihkan PurgeWorker.
	releaser MediaReleaser
	// mediaVerifier (opsional) memverifikasi magic bytes objek R2 pasca-upload sebelum postingan disimpan.
	mediaVerifier FeedMediaVerifier
}

// FeedMediaVerifier memverifikasi bahwa berkas gambar di storage benar-benar gambar valid (bukan file palsu/HTML).
type FeedMediaVerifier interface {
	VerifyFeedImage(ctx context.Context, mediaURL string) (valid bool, err error)
}

// SetMediaVerifier memasang verifier pasca-upload untuk lampiran gambar feed.
func (s *FeedService) SetMediaVerifier(v FeedMediaVerifier) { s.mediaVerifier = v }

// MediaReleaser melepas berkas media yang tidak lagi dirujuk (best-effort, tidak mengembalikan galat).
type MediaReleaser interface {
	Release(ctx context.Context, urls ...string)
}

// SetMediaReleaser memasang pelepas media. nil = postingan dihapus tanpa menyentuh berkasnya.
func (s *FeedService) SetMediaReleaser(r MediaReleaser) { s.releaser = r }

// NewFeedService membuat instance baru FeedService.
func NewFeedService(repo FeedRepository) *FeedService {
	return &FeedService{
		repo: repo,
	}
}

// CreatePost memvalidasi dan membuat postingan komunitas baru.
func (s *FeedService) CreatePost(ctx context.Context, tenantID, userID, callerSystemRole string, input CreatePostInput) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	content := strings.TrimSpace(input.Content)
	if content == "" {
		return nil, ErrContentEmpty
	}
	if utf8.RuneCountInString(content) > 1000 {
		return nil, ErrContentTooLong
	}

	var cleanedMedia []string
	for _, m := range input.MediaURLs {
		trimmed := strings.TrimSpace(m)
		if trimmed != "" {
			cleanedMedia = append(cleanedMedia, trimmed)
		}
	}
	if len(cleanedMedia) > 4 {
		return nil, ErrTooManyMedia
	}
	for _, m := range cleanedMedia {
		if !isSafeMediaURL(m) {
			return nil, ErrInvalidMediaURL
		}
	}
	if s.mediaVerifier != nil && len(cleanedMedia) > 0 {
		if err := s.verifyMediaBatch(ctx, cleanedMedia); err != nil {
			return nil, err
		}
	}

	// Default nilai tipe postingan, pinning, dan metadata
	postType := PostTypeStandard
	isPinned := false
	metadata := []byte("{}")

	// Authorization Guard: Hanya pengguna dengan systemRole == "wuzz_admin" yang berhak mem-pin atau mengatur tipe postingan khusus / metadata
	if callerSystemRole == SystemRoleWuzzAdmin {
		if input.PostType != "" {
			switch input.PostType {
			case PostTypeStandard, PostTypeAnnouncement, PostTypeArticle, PostTypeSponsored:
				postType = input.PostType
			default:
				postType = PostTypeStandard
			}
		}
		isPinned = input.IsPinned
		if len(input.Metadata) > 0 && json.Valid(input.Metadata) {
			metadata = input.Metadata
		}
	}

	now := time.Now().UTC()
	postID := uuid.New().String()

	post := &FeedPost{
		ID:            postID,
		TenantID:      tenantID,
		UserID:        userID,
		Content:       content,
		MediaURLs:     cleanedMedia,
		PostType:      postType,
		IsPinned:      isPinned,
		Metadata:      metadata,
		LikesCount:    0,
		CommentsCount: 0,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.repo.CreatePost(ctx, post); err != nil {
		return nil, err
	}

	// Ambil kembali postingan utuh yang sudah di-JOIN dengan data author
	fullPost, err := s.repo.GetPostByID(ctx, tenantID, postID, userID)
	if err == nil && fullPost != nil {
		return fullPost, nil
	}

	return post, nil
}

// GetPostByID mengambil postingan tunggal berdasarkan ID.
func (s *FeedService) GetPostByID(ctx context.Context, tenantID, postID, currentUserID string) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	return s.repo.GetPostByID(ctx, tenantID, postID, currentUserID)
}

// ListTimeline mengambil linimasa postingan dengan pagination berbasis cursor waktu (tab latest) atau seed-based explore (tab explore).
func (s *FeedService) ListTimeline(ctx context.Context, tenantID, currentUserID, tab, seed, beforeStr string, offset, limit int) (*FeedTimelineResponse, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	tab = strings.ToLower(strings.TrimSpace(tab))
	if tab == "" {
		tab = "latest"
	}

	var before time.Time
	if strings.TrimSpace(beforeStr) != "" {
		t, err := time.Parse(time.RFC3339Nano, beforeStr)
		if err != nil {
			t, err = time.Parse(time.RFC3339, beforeStr)
		}
		if err == nil {
			before = t
		}
	}

	// Query limit + 1 untuk mengetahui ketersediaan halaman berikutnya (has_more)
	posts, err := s.repo.ListTimeline(ctx, tenantID, currentUserID, tab, seed, before, offset, limit+1)
	if err != nil {
		return nil, err
	}

	hasMore := false
	var nextCursor string

	if len(posts) > limit {
		hasMore = true
		posts = posts[:limit]
	}

	if len(posts) > 0 {
		lastPost := posts[len(posts)-1]
		nextCursor = lastPost.CreatedAt.Format(time.RFC3339Nano)
	}

	if posts == nil {
		posts = []*FeedPost{}
	}

	return &FeedTimelineResponse{
		Posts:      posts,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// ToggleLike melakukan toggle suka/batal suka pada postingan.
func (s *FeedService) ToggleLike(ctx context.Context, tenantID, postID, userID string) (*ToggleLikeResult, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if strings.TrimSpace(postID) == "" {
		return nil, ErrPostNotFound
	}

	liked, newCount, err := s.repo.ToggleLike(ctx, tenantID, postID, userID)
	if err != nil {
		return nil, err
	}

	return &ToggleLikeResult{
		Liked:      liked,
		LikesCount: newCount,
	}, nil
}

// CreateComment menambahkan komentar baru pada postingan.
func (s *FeedService) CreateComment(ctx context.Context, tenantID, postID, userID string, input CreateCommentInput) (*FeedComment, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	content := strings.TrimSpace(input.Content)
	if content == "" {
		return nil, ErrCommentEmpty
	}
	if utf8.RuneCountInString(content) > 500 {
		return nil, ErrCommentTooLong
	}

	now := time.Now().UTC()
	commentID := uuid.New().String()

	comment := &FeedComment{
		ID:        commentID,
		TenantID:  tenantID,
		PostID:    postID,
		UserID:    userID,
		Content:   content,
		CreatedAt: now,
	}

	if err := s.repo.CreateComment(ctx, comment); err != nil {
		return nil, err
	}

	// Ambil daftar komentar untuk mengambil objek komentar yang baru dibuat beserta data author
	comments, err := s.repo.ListComments(ctx, tenantID, postID, time.Time{}, 50)
	if err == nil {
		for _, c := range comments {
			if c.ID == commentID {
				return c, nil
			}
		}
	}

	return comment, nil
}

// ListComments mengambil daftar komentar suatu postingan dengan cursor pagination.
func (s *FeedService) ListComments(ctx context.Context, tenantID, postID, beforeStr string, limit int) (*FeedCommentsResponse, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	var before time.Time
	if strings.TrimSpace(beforeStr) != "" {
		t, err := time.Parse(time.RFC3339Nano, beforeStr)
		if err != nil {
			t, err = time.Parse(time.RFC3339, beforeStr)
		}
		if err == nil {
			before = t
		}
	}

	comments, err := s.repo.ListComments(ctx, tenantID, postID, before, limit+1)
	if err != nil {
		return nil, err
	}

	hasMore := false
	var nextCursor string

	if len(comments) > limit {
		hasMore = true
		comments = comments[:limit]
	}

	if len(comments) > 0 {
		lastComment := comments[len(comments)-1]
		nextCursor = lastComment.CreatedAt.Format(time.RFC3339Nano)
	}

	if comments == nil {
		comments = []*FeedComment{}
	}

	return &FeedCommentsResponse{
		Comments:   comments,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// DeletePost menghapus postingan. Memvalidasi bahwa pemanggil adalah author atau moderator di tenant yang sama.
func (s *FeedService) DeletePost(ctx context.Context, tenantID, postID, callerUserID, callerSystemRole string) error {
	if tenantID == "" {
		tenantID = "default"
	}

	post, err := s.repo.GetPostByID(ctx, tenantID, postID, callerUserID)
	if err != nil {
		return err
	}
	if post == nil {
		return ErrPostNotFound
	}

	// Authorization Guard:
	// Postingan hanya boleh dihapus oleh pembuat aslinya ATAU staf (wuzz_admin / wuzz_moderator) tenant yang sama
	isAuthor := (post.UserID == callerUserID)
	isStaff := (callerSystemRole == SystemRoleWuzzAdmin || callerSystemRole == SystemRoleWuzzModerator) && (post.TenantID == tenantID)

	if !isAuthor && !isStaff {
		return ErrUnauthorizedAction
	}

	if err := s.repo.DeletePost(ctx, tenantID, postID); err != nil {
		return err
	}
	// Setelah baris terhapus: lepas berkas lampirannya (yang masih dirujuk tempat lain dipertahankan oleh releaser).
	if s.releaser != nil && len(post.MediaURLs) > 0 {
		s.releaser.Release(ctx, post.MediaURLs...)
	}
	return nil
}

// isSafeMediaURL memastikan URL lampiran hanya http/https absolut (berhost, tanpa userinfo)
// atau path relatif /uploads/ dari storage lokal. Menolak javascript:, file:, data:, dsb.
func isSafeMediaURL(raw string) bool {
	if len(raw) > 2048 {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(raw, "/uploads/") {
		return !strings.Contains(raw, "..") && hasAllowedMediaExt(strings.SplitN(raw, "?", 2)[0])
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return hasAllowedMediaExt(u.Path)
}

// allowedMediaExts: lampiran feed hanya gambar. Berlaku untuk SEMUA versi klien (aplikasi lama yang
// melampirkan file non-gambar akan ditolak saat membuat postingan).
var allowedMediaExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".heic": true, ".heif": true,
}

func hasAllowedMediaExt(path string) bool {
	return allowedMediaExts[strings.ToLower(filepath.Ext(path))]
}

// verifyMediaBatch memverifikasi hingga 4 lampiran media secara paralel dengan timeout ketat 5 detik.
// File yang terbukti bukan gambar dilepas lewat releaser (best-effort) agar tidak mengotori bucket.
func (s *FeedService) verifyMediaBatch(ctx context.Context, urls []string) error {
	verifyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	type result struct {
		url   string
		valid bool
		err   error
	}
	results := make([]result, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			ok, err := s.mediaVerifier.VerifyFeedImage(verifyCtx, target)
			results[idx] = result{url: target, valid: ok, err: err}
		}(i, u)
	}
	wg.Wait()

	var invalidURLs []string
	var transientErr error
	for _, r := range results {
		if r.err != nil {
			transientErr = r.err
			continue
		}
		if !r.valid {
			invalidURLs = append(invalidURLs, r.url)
		}
	}
	if len(invalidURLs) > 0 {
		if s.releaser != nil {
			s.releaser.Release(ctx, invalidURLs...)
		}
		return ErrInvalidMediaURL
	}
	if transientErr != nil {
		return ErrMediaVerificationUnavailable
	}
	return nil
}
