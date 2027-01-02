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
	// videoVerifier (opsional) memverifikasi magic bytes video MP4/WebM/MOV pasca-upload.
	videoVerifier FeedVideoVerifier
	// pushClaimMu menyerialisasi klaim pengiriman push pengumuman resmi agar klik ganda paralel tidak mengirim 2x.
	pushClaimMu sync.Mutex
}

// FeedMediaVerifier memverifikasi bahwa berkas gambar di storage benar-benar gambar valid (bukan file palsu/HTML).
type FeedMediaVerifier interface {
	VerifyFeedImage(ctx context.Context, mediaURL string) (valid bool, err error)
}

// FeedVideoVerifier memverifikasi bahwa berkas video di storage benar-benar video valid (MP4/WebM/MOV).
type FeedVideoVerifier interface {
	VerifyFeedVideo(ctx context.Context, mediaURL string) (valid bool, err error)
}

// SetMediaVerifier memasang verifier pasca-upload untuk lampiran gambar feed.
func (s *FeedService) SetMediaVerifier(v FeedMediaVerifier) { s.mediaVerifier = v }

// SetVideoVerifier memasang verifier pasca-upload untuk lampiran video pengumuman resmi.
func (s *FeedService) SetVideoVerifier(v FeedVideoVerifier) { s.videoVerifier = v }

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
	post, err := s.repo.GetPostByID(ctx, tenantID, postID, currentUserID)
	if err != nil {
		return nil, err
	}
	MaskOfficialAuthor(post)
	return post, nil
}

func (s *FeedService) GetPostMedia(ctx context.Context, tenantID, postID, viewerID string) ([]string, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	return s.repo.GetPostMedia(ctx, tenantID, postID, viewerID)
}

// ListTimeline mengambil linimasa postingan sesuai tab (for_you, following, explore, official, serta latest untuk kompatibilitas mundur).
func (s *FeedService) ListTimeline(ctx context.Context, tenantID, currentUserID, tab, sort, seed, beforeStr string, offset, limit int) (*FeedTimelineResponse, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if offset < 0 || offset > MaxTimelineOffset {
		return nil, ErrInvalidTimelineParam
	}
	tab = strings.ToLower(strings.TrimSpace(tab))
	if tab == "" {
		tab = "latest"
	}
	switch tab {
	case "latest", "for_you", "following", "explore", "official":
	default:
		return nil, ErrInvalidTimelineParam
	}
	sort = strings.ToLower(strings.TrimSpace(sort))
	if tab == "for_you" {
		if sort == "" {
			sort = "recommended"
		}
		if sort != "recommended" && sort != "latest" {
			return nil, ErrInvalidTimelineParam
		}
	} else if sort != "" {
		return nil, ErrInvalidTimelineParam
	}

	before := parseTimelineCursor(beforeStr)
	nowUTC := time.Now().UTC()

	// Query limit + 1 untuk mengetahui ketersediaan halaman berikutnya (has_more)
	posts, err := s.repo.ListTimeline(ctx, tenantID, currentUserID, tab, sort, seed, before, offset, limit+1, nowUTC)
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
		nextCursor = timelineCursor(posts[len(posts)-1])
	}

	if posts == nil {
		posts = []*FeedPost{}
	}
	for _, p := range posts {
		MaskOfficialAuthor(p)
	}

	// Hemat beban DB: hanya ambil latest_official_at di halaman pertama tab non-official;
	// pada tab official halaman 1 cukup hitung dari hasil halaman itu sendiri (0 query ekstra).
	var latestOfficialAt string
	if before.CreatedAt.IsZero() && offset == 0 {
		if tab == "official" {
			var newest time.Time
			for _, p := range posts {
				if p.CreatedAt.After(newest) {
					newest = p.CreatedAt
				}
			}
			if !newest.IsZero() {
				latestOfficialAt = newest.UTC().Format(time.RFC3339Nano)
			}
		} else if ts, lErr := s.repo.LatestOfficialPostAt(ctx, tenantID); lErr == nil && !ts.IsZero() {
			latestOfficialAt = ts.UTC().Format(time.RFC3339Nano)
		}
	}

	return &FeedTimelineResponse{
		Posts:            posts,
		NextCursor:       nextCursor,
		HasMore:          hasMore,
		LatestOfficialAt: latestOfficialAt,
	}, nil
}

func (s *FeedService) ListAuthorPosts(ctx context.Context, tenantID, viewerID, authorID, cursor string, limit int, preview bool) (*AuthorPostsResponse, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if limit < 1 {
		limit = 20
	}
	limit = min(limit, 30)
	before := parseTimelineCursor(cursor)
	posts, total, err := s.repo.ListAuthorPosts(ctx, tenantID, viewerID, authorID, before, limit+1, preview)
	if err != nil {
		return nil, err
	}
	result := &AuthorPostsResponse{HasMore: len(posts) > limit}
	if before.ID == "" {
		result.Total = &total
	}
	if result.HasMore {
		posts = posts[:limit]
		result.NextCursor = timelineCursor(posts[len(posts)-1])
	}
	if posts == nil {
		posts = []*FeedPost{}
	}
	result.Posts = posts
	return result, nil
}

func ValidAuthorPostsCursor(cursor string) bool {
	return cursor == "" || parseTimelineCursor(cursor).ID != ""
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

	post, err := s.repo.GetPostByID(ctx, tenantID, postID, userID)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, ErrPostNotFound
	}
	if post.PostType == PostTypeAnnouncement && !ParseOfficialMetadata(post.Metadata).CommentsEnabled {
		return nil, ErrCommentsDisabled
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

	// The interaction query already loaded the caller. Avoid fetching 50
	// unrelated comments, which also missed the author on longer threads.
	return comment, nil
}

// ListComments mengambil daftar komentar suatu postingan dengan cursor pagination.
func (s *FeedService) ListComments(ctx context.Context, tenantID, postID, viewer, beforeStr string, limit int) (*FeedCommentsResponse, error) {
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

	comments, err := s.repo.ListComments(ctx, tenantID, postID, viewer, before, limit+1)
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

	var post *FeedPost
	var err error
	if callerSystemRole == SystemRoleWuzzAdmin || callerSystemRole == SystemRoleWuzzModerator {
		post, err = s.repo.GetPostForModeration(ctx, tenantID, postID)
	} else {
		post, err = s.repo.GetPostByID(ctx, tenantID, postID, callerUserID)
	}
	if err != nil {
		return err
	}
	if post == nil {
		return ErrPostNotFound
	}

	// Authorization Guard:
	// Pengumuman resmi hanya boleh dihapus oleh wuzz_admin (wuzz_moderator tidak boleh menghapus pengumuman resmi).
	// Postingan biasa boleh dihapus oleh pembuat aslinya ATAU staf (wuzz_admin / wuzz_moderator) di tenant yang sama.
	if post.PostType == PostTypeAnnouncement {
		if callerSystemRole != SystemRoleWuzzAdmin || post.TenantID != tenantID {
			return ErrUnauthorizedAction
		}
	} else {
		isAuthor := (post.UserID == callerUserID)
		isStaff := (callerSystemRole == SystemRoleWuzzAdmin || callerSystemRole == SystemRoleWuzzModerator) && (post.TenantID == tenantID)
		if !isAuthor && !isStaff {
			return ErrUnauthorizedAction
		}
	}

	if err := s.repo.DeletePost(ctx, tenantID, postID); err != nil {
		return err
	}
	// Setelah baris terhapus: lepas berkas lampirannya (yang masih dirujuk tempat lain dipertahankan oleh releaser).
	if s.releaser != nil {
		if urls := CollectPostMediaURLs(post); len(urls) > 0 {
			s.releaser.Release(ctx, urls...)
		}
	}
	return nil
}

// ─── Official Announcement Admin Methods ─────────────────────────────────────

// CreateOfficialPost membuat pengumuman resmi baru (khusus wuzz_admin).
func (s *FeedService) CreateOfficialPost(ctx context.Context, tenantID, adminUserID, adminUsername string, in UpsertOfficialInput) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	content, mediaURLs, meta, err := s.prepareOfficialPayload(ctx, in, OfficialPostMetadata{
		Version:         1,
		CommentsEnabled: true,
	}, adminUserID, adminUsername)
	if err != nil {
		return nil, err
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil || len(metaBytes) > MaxOfficialMetadataBytes {
		return nil, ErrInvalidOfficialPayload
	}

	now := time.Now().UTC()
	postID := uuid.New().String()
	post := &FeedPost{
		ID:            postID,
		TenantID:      tenantID,
		UserID:        adminUserID,
		Content:       content,
		MediaURLs:     mediaURLs,
		PostType:      PostTypeAnnouncement,
		IsPinned:      in.IsPinned,
		Metadata:      metaBytes,
		LikesCount:    0,
		CommentsCount: 0,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.repo.CreatePost(ctx, post); err != nil {
		return nil, err
	}
	if full, err := s.repo.GetPostByID(ctx, tenantID, postID, adminUserID); err == nil && full != nil {
		return full, nil
	}
	return post, nil
}

// UpdateOfficialPost memperbarui pengumuman resmi yang sudah ada dan melepas media lama yang tidak lagi dipakai.
func (s *FeedService) UpdateOfficialPost(ctx context.Context, tenantID, postID, adminUserID, adminUsername string, in UpsertOfficialInput) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	existing, err := s.repo.GetPostByID(ctx, tenantID, postID, adminUserID)
	if err != nil {
		return nil, err
	}
	if existing == nil || existing.PostType != PostTypeAnnouncement {
		return nil, ErrPostNotFound
	}
	oldURLs := CollectPostMediaURLs(existing)
	existingMeta := ParseOfficialMetadata(existing.Metadata)

	content, mediaURLs, meta, err := s.prepareOfficialPayload(ctx, in, existingMeta, adminUserID, adminUsername)
	if err != nil {
		return nil, err
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil || len(metaBytes) > MaxOfficialMetadataBytes {
		return nil, ErrInvalidOfficialPayload
	}

	updated := &FeedPost{
		ID:        existing.ID,
		TenantID:  tenantID,
		UserID:    existing.UserID,
		Content:   content,
		MediaURLs: mediaURLs,
		PostType:  PostTypeAnnouncement,
		IsPinned:  in.IsPinned,
		Metadata:  metaBytes,
		UpdatedAt: time.Now().UTC(),
	}
	if err := s.repo.UpdatePost(ctx, updated); err != nil {
		return nil, err
	}

	if s.releaser != nil && len(oldURLs) > 0 {
		newSet := make(map[string]bool)
		for _, u := range CollectPostMediaURLs(updated) {
			newSet[u] = true
		}
		var unused []string
		for _, oldU := range oldURLs {
			if !newSet[oldU] {
				unused = append(unused, oldU)
			}
		}
		if len(unused) > 0 {
			s.releaser.Release(ctx, unused...)
		}
	}

	if full, err := s.repo.GetPostByID(ctx, tenantID, postID, adminUserID); err == nil && full != nil {
		return full, nil
	}
	return updated, nil
}

// SetOfficialPin mengubah status pin pengumuman resmi secara cepat.
func (s *FeedService) SetOfficialPin(ctx context.Context, tenantID, postID, adminUserID, adminUsername string, pinned bool) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	existing, err := s.repo.GetPostByID(ctx, tenantID, postID, adminUserID)
	if err != nil {
		return nil, err
	}
	if existing == nil || existing.PostType != PostTypeAnnouncement {
		return nil, ErrPostNotFound
	}
	meta := ParseOfficialMetadata(existing.Metadata)
	meta.EditedBy = adminUserID
	meta.EditedByUsername = adminUsername
	metaBytes, err := json.Marshal(meta)
	if err != nil || len(metaBytes) > MaxOfficialMetadataBytes {
		return nil, ErrInvalidOfficialPayload
	}

	updated := &FeedPost{
		ID:        existing.ID,
		TenantID:  tenantID,
		UserID:    existing.UserID,
		Content:   existing.Content,
		MediaURLs: existing.MediaURLs,
		PostType:  PostTypeAnnouncement,
		IsPinned:  pinned,
		Metadata:  metaBytes,
		UpdatedAt: time.Now().UTC(),
	}
	if err := s.repo.UpdatePost(ctx, updated); err != nil {
		return nil, err
	}
	if full, err := s.repo.GetPostByID(ctx, tenantID, postID, adminUserID); err == nil && full != nil {
		return full, nil
	}
	return updated, nil
}

// GetOfficialAdminByID mengambil 1 pengumuman resmi berdasarkan ID tanpa masking (khusus admin).
func (s *FeedService) GetOfficialAdminByID(ctx context.Context, tenantID, postID string) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	post, err := s.repo.GetPostByID(ctx, tenantID, postID, "")
	if err != nil {
		return nil, err
	}
	if post == nil || post.PostType != PostTypeAnnouncement {
		return nil, ErrPostNotFound
	}
	return post, nil
}

// DeleteOfficialPost menghapus khusus postingan bertipe announcement (menolak post user biasa).
func (s *FeedService) DeleteOfficialPost(ctx context.Context, tenantID, postID, callerUserID, callerSystemRole string) error {
	if tenantID == "" {
		tenantID = "default"
	}
	if callerSystemRole != SystemRoleWuzzAdmin {
		return ErrUnauthorizedAction
	}
	post, err := s.repo.GetPostByID(ctx, tenantID, postID, callerUserID)
	if err != nil {
		return err
	}
	if post == nil || post.PostType != PostTypeAnnouncement {
		return ErrPostNotFound
	}
	if err := s.repo.DeletePost(ctx, tenantID, postID); err != nil {
		return err
	}
	if s.releaser != nil {
		if urls := CollectPostMediaURLs(post); len(urls) > 0 {
			s.releaser.Release(ctx, urls...)
		}
	}
	return nil
}

// ClaimOfficialPushSend menandai push_sent_at secara terserialisasi agar push broadcast
// maksimal terkirim 1x per postingan meski terjadi klik ganda paralel.
func (s *FeedService) ClaimOfficialPushSend(ctx context.Context, tenantID, postID string, sentAt time.Time) (*FeedPost, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	s.pushClaimMu.Lock()
	defer s.pushClaimMu.Unlock()

	existing, err := s.repo.GetPostByID(ctx, tenantID, postID, "")
	if err != nil || existing == nil || existing.PostType != PostTypeAnnouncement {
		return nil, ErrPostNotFound
	}
	meta := ParseOfficialMetadata(existing.Metadata)
	if meta.PushSentAt != "" {
		return nil, ErrPushAlreadySent
	}
	meta.PushSentAt = sentAt.UTC().Format(time.RFC3339)
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	updated := &FeedPost{
		ID:        existing.ID,
		TenantID:  tenantID,
		UserID:    existing.UserID,
		Content:   existing.Content,
		MediaURLs: existing.MediaURLs,
		PostType:  PostTypeAnnouncement,
		IsPinned:  existing.IsPinned,
		Metadata:  metaBytes,
		UpdatedAt: time.Now().UTC(),
	}
	if err := s.repo.UpdatePost(ctx, updated); err != nil {
		return nil, err
	}
	if full, gErr := s.repo.GetPostByID(ctx, tenantID, postID, ""); gErr == nil && full != nil {
		return full, nil
	}
	return updated, nil
}

// MarkOfficialPushSent mencatat timestamp pengiriman push FCM agar tidak terkirim ulang.
func (s *FeedService) MarkOfficialPushSent(ctx context.Context, tenantID, postID string, sentAt time.Time) error {
	_, err := s.ClaimOfficialPushSend(ctx, tenantID, postID, sentAt)
	if err == ErrPushAlreadySent {
		return nil
	}
	return err
}

// ListOfficialAdmin mengambil daftar pengumuman resmi untuk dashboard admin TANPA masking author.
func (s *FeedService) ListOfficialAdmin(ctx context.Context, tenantID, beforeStr string, limit int) (*FeedTimelineResponse, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	before := parseTimelineCursor(beforeStr)
	posts, err := s.repo.ListTimeline(ctx, tenantID, "", "official", "", "", before, 0, limit+1, time.Now().UTC())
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
		nextCursor = timelineCursor(posts[len(posts)-1])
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

func (s *FeedService) prepareOfficialPayload(ctx context.Context, in UpsertOfficialInput, baseMeta OfficialPostMetadata, adminUserID, adminUsername string) (string, []string, OfficialPostMetadata, error) {
	content := SanitizeOfficialText(in.Content, true)
	if content == "" {
		return "", nil, OfficialPostMetadata{}, ErrContentEmpty
	}
	if utf8.RuneCountInString(content) > MaxOfficialContentRunes {
		return "", nil, OfficialPostMetadata{}, ErrInvalidOfficialPayload
	}

	title := SanitizeOfficialText(in.Title, false)
	if utf8.RuneCountInString(title) > MaxOfficialTitleRunes {
		return "", nil, OfficialPostMetadata{}, ErrInvalidOfficialPayload
	}

	category, ok := NormalizeOfficialCategory(in.Category)
	if !ok {
		return "", nil, OfficialPostMetadata{}, ErrInvalidOfficialPayload
	}

	cta, err := ValidateOfficialCTA(in.CTA)
	if err != nil {
		return "", nil, OfficialPostMetadata{}, err
	}

	commentsEnabled := baseMeta.CommentsEnabled
	if in.CommentsEnabled != nil {
		commentsEnabled = *in.CommentsEnabled
	}

	mediaKind := strings.ToLower(strings.TrimSpace(in.MediaKind))
	if mediaKind == "" {
		mediaKind = OfficialMediaNone
	}

	var mediaURLs []string
	var videoURL, videoThumbURL, youtubeID string

	switch mediaKind {
	case OfficialMediaNone:
		// Tidak ada lampiran media
	case OfficialMediaImages:
		for _, m := range in.MediaURLs {
			trimmed := strings.TrimSpace(m)
			if trimmed != "" {
				mediaURLs = append(mediaURLs, trimmed)
			}
		}
		if len(mediaURLs) == 0 || len(mediaURLs) > 4 {
			return "", nil, OfficialPostMetadata{}, ErrInvalidOfficialPayload
		}
		for _, m := range mediaURLs {
			if !isSafeMediaURL(m) {
				return "", nil, OfficialPostMetadata{}, ErrInvalidMediaURL
			}
		}
		if s.mediaVerifier != nil {
			if err := s.verifyMediaBatch(ctx, mediaURLs); err != nil {
				return "", nil, OfficialPostMetadata{}, err
			}
		}
	case OfficialMediaVideo:
		videoURL = strings.TrimSpace(in.VideoURL)
		if !isSafeVideoURL(videoURL) {
			return "", nil, OfficialPostMetadata{}, ErrInvalidVideoURL
		}
		if s.videoVerifier != nil {
			vCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			valid, vErr := s.videoVerifier.VerifyFeedVideo(vCtx, videoURL)
			cancel()
			if vErr != nil {
				return "", nil, OfficialPostMetadata{}, ErrMediaVerificationUnavailable
			}
			if !valid {
				if s.releaser != nil {
					s.releaser.Release(ctx, videoURL)
				}
				return "", nil, OfficialPostMetadata{}, ErrInvalidVideoURL
			}
		}
		videoThumbURL = strings.TrimSpace(in.VideoThumbURL)
		if videoThumbURL != "" {
			if !isSafeMediaURL(videoThumbURL) {
				return "", nil, OfficialPostMetadata{}, ErrInvalidMediaURL
			}
			if s.mediaVerifier != nil {
				if err := s.verifyMediaBatch(ctx, []string{videoThumbURL}); err != nil {
					return "", nil, OfficialPostMetadata{}, err
				}
			}
		}
	case OfficialMediaYouTube:
		rawYT := strings.TrimSpace(in.YouTubeURL)
		if rawYT == "" {
			rawYT = strings.TrimSpace(in.YouTubeID)
		}
		ytID, ok := ExtractYouTubeID(rawYT)
		if !ok {
			return "", nil, OfficialPostMetadata{}, ErrInvalidYouTubeURL
		}
		youtubeID = ytID
	default:
		return "", nil, OfficialPostMetadata{}, ErrInvalidOfficialPayload
	}

	meta := OfficialPostMetadata{
		Version:          1,
		Title:            title,
		Category:         category,
		CommentsEnabled:  commentsEnabled,
		CTA:              cta,
		MediaKind:        mediaKind,
		VideoURL:         videoURL,
		VideoThumbURL:    videoThumbURL,
		YouTubeID:        youtubeID,
		PushSentAt:       baseMeta.PushSentAt,
		EditedBy:         adminUserID,
		EditedByUsername: adminUsername,
	}
	return content, mediaURLs, meta, nil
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

func (s *FeedService) VisibleIDs(ctx context.Context, tenant, viewer string, ids []string) ([]string, error) {
	if tenant == "" {
		tenant = "default"
	}
	return s.repo.VisibleIDs(ctx, tenant, viewer, ids)
}
