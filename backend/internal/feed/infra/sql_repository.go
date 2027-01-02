package infra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/feed"
)

// SQLFeedRepository mengimplementasikan feed.FeedRepository menggunakan database SQL (PostgreSQL & SQLite).
type SQLFeedRepository struct {
	followActive bool
	db           *sql.DB
	driverName   string
}

// NewSQLFeedRepository membuat instance baru SQLFeedRepository.
func NewSQLFeedRepository(db *sql.DB, driverName string) *SQLFeedRepository {
	return &SQLFeedRepository{
		db:         db,
		driverName: driverName,
	}
}

// Ensure interface compliance at compile time.
var _ feed.FeedRepository = (*SQLFeedRepository)(nil)

func (r *SQLFeedRepository) isPostgres() bool {
	return r.driverName == "postgres"
}

// CreatePost menyimpan postingan baru ke tabel feed_posts.
func (r *SQLFeedRepository) CreatePost(ctx context.Context, post *feed.FeedPost) error {
	mediaJSON := feed.MediaURLsToJSON(post.MediaURLs)
	if post.PostType == "" {
		post.PostType = feed.PostTypeStandard
	}
	metaStr := "{}"
	if len(post.Metadata) > 0 {
		metaStr = string(post.Metadata)
	}

	var query string
	if r.isPostgres() {
		query = `INSERT INTO feed_posts (
			id, tenant_id, user_id, content, media_urls, post_type, is_pinned, metadata, likes_count, comments_count, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	} else {
		query = `INSERT INTO feed_posts (
			id, tenant_id, user_id, content, media_urls, post_type, is_pinned, metadata, likes_count, comments_count, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	}

	_, err := r.db.ExecContext(ctx, query,
		post.ID,
		post.TenantID,
		post.UserID,
		post.Content,
		mediaJSON,
		post.PostType,
		post.IsPinned,
		metaStr,
		post.LikesCount,
		post.CommentsCount,
		post.CreatedAt,
		post.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("gagal membuat postingan: %w", err)
	}
	return nil
}

// SetFollowActive uses the P7 seal, including recovery. Before cutover the
// follow table may be absent and no follower grants are trusted.
func (r *SQLFeedRepository) SetFollowActive(active bool) { r.followActive = active }

// Numbered parameters can be reused in correlated lookups in both dialects.
func (r *SQLFeedRepository) bind(q string) string {
	if r.isPostgres() {
		return strings.ReplaceAll(q, "?", "$")
	}
	return q
}

const postFrom = ` FROM feed_posts p JOIN users u ON u.id=p.user_id AND u.tenant_id=p.tenant_id `
const postColumnTail = `,
 p.likes_count,p.comments_count,p.created_at,p.updated_at,
 u.username,u.display_name,COALESCE(u.avatar_url,''),COALESCE(u.role,''),COALESCE(u.is_verified,FALSE),
 CASE WHEN l.user_id IS NOT NULL THEN 1 ELSE 0 END`
const postColumns = `SELECT p.id,p.tenant_id,p.user_id,p.content,p.media_urls,p.post_type,p.is_pinned,p.metadata` + postColumnTail

const profilePreviewPrefix = `SELECT p.id,p.tenant_id,p.user_id,`
const profilePreviewSuffix = `,p.media_urls,p.post_type,FALSE,''` + postColumnTail

var profilePreviewExcerpt = fmt.Sprintf(`substr(p.content,1,%d)`, feed.ProfilePreviewTextLimit+1)
var profilePreviewColumns = profilePreviewPrefix + profilePreviewExcerpt + profilePreviewSuffix

// SQL_ASCII can contain UTF-8 bytes but substr counts them individually. Let Go
// count runes for those databases so a prefix never splits a Unicode character.
var postgresProfilePreviewColumns = profilePreviewPrefix + `CASE WHEN current_setting('server_encoding')='SQL_ASCII'
	THEN p.content ELSE ` + profilePreviewExcerpt + ` END` + profilePreviewSuffix

const postWithLikes = postFrom + `LEFT JOIN feed_likes l ON l.tenant_id=p.tenant_id AND l.post_id=p.id AND l.user_id=?2 `
const postSelect = postColumns + postWithLikes

// ?1 = JWT tenant, ?2 = viewer. Never apply LIMIT, OFFSET or ranking before this predicate.
func (r *SQLFeedRepository) visible(ctx context.Context) string {
	return r.visibleCondition(ctx, false)
}

func (r *SQLFeedRepository) visibleCondition(ctx context.Context, useFollowJoin bool) string {
	audience := `u.is_private_account=FALSE`
	if !feed.LegacyClient(ctx) {
		audience += " OR p.user_id=?2"
	}
	if r.followActive && !feed.LegacyClient(ctx) {
		if useFollowJoin {
			audience += ` OR f.followee_id IS NOT NULL`
		} else {
			audience += ` OR EXISTS (SELECT 1 FROM user_follows f WHERE f.tenant_id=p.tenant_id
 AND f.follower_id=?2 AND f.followee_id=p.user_id AND f.status='accepted')`
		}
	}
	return `p.tenant_id=?1 AND (p.post_type='announcement' OR (
 ?2<>'' AND NOT (u.username=SUBSTR('deleted_' || REPLACE(u.id,'-',''),1,60) AND u.password_hash='')
 AND NOT EXISTS (SELECT 1 FROM user_connections b WHERE b.tenant_id=p.tenant_id AND b.status='blocked'
 AND b.requester_id=?2 AND b.receiver_id=p.user_id)
 AND NOT EXISTS (SELECT 1 FROM user_connections b WHERE b.tenant_id=p.tenant_id AND b.status='blocked'
 AND b.receiver_id=?2 AND b.requester_id=p.user_id)
 AND (` + audience + `)))`
}

func scanPost(row interface{ Scan(...any) error }, extra ...any) (*feed.FeedPost, error) {
	var p feed.FeedPost
	var mediaRaw, metaRaw string
	var liked int
	fields := []any{&p.ID, &p.TenantID, &p.UserID, &p.Content, &mediaRaw, &p.PostType, &p.IsPinned, &metaRaw,
		&p.LikesCount, &p.CommentsCount, &p.CreatedAt, &p.UpdatedAt,
		&p.Author.Username, &p.Author.DisplayName, &p.Author.AvatarURL, &p.Author.Role, &p.Author.IsVerified, &liked}
	err := row.Scan(append(fields, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, feed.ErrPostNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Author.ID = p.UserID
	p.MediaURLs = feed.ParseMediaURLs(mediaRaw)
	if metaRaw == "" || metaRaw == "null" {
		metaRaw = "{}"
	}
	p.Metadata = []byte(metaRaw)
	p.IsLiked = liked == 1
	return &p, nil
}

func (r *SQLFeedRepository) GetPostByID(ctx context.Context, tenantID, postID, currentUserID string) (*feed.FeedPost, error) {
	q := postSelect + "WHERE p.id=?3 AND " + r.visible(ctx)
	return scanPost(r.db.QueryRowContext(ctx, r.bind(q), tenantID, currentUserID, postID))
}

func (r *SQLFeedRepository) GetPostMedia(ctx context.Context, tenantID, postID, viewerID string) ([]string, error) {
	var raw string
	query := `SELECT p.media_urls` + postFrom + `WHERE p.id=?3 AND p.post_type<>'announcement' AND ` + r.visible(ctx)
	if err := r.db.QueryRowContext(ctx, r.bind(query), tenantID, viewerID, postID).Scan(&raw); err != nil {
		return nil, err
	}
	return feed.ParseMediaURLs(raw), nil
}

// Only the staff deletion service uses this lookup. Never return the row to the caller.
func (r *SQLFeedRepository) GetPostForModeration(ctx context.Context, tenantID, postID string) (*feed.FeedPost, error) {
	q := postSelect + "WHERE p.tenant_id=?1 AND p.id=?3"
	return scanPost(r.db.QueryRowContext(ctx, r.bind(q), tenantID, "", postID))
}

func (r *SQLFeedRepository) ListTimeline(ctx context.Context, tenantID, currentUserID, tab, sort, seed string, before feed.TimelineCursor, offset, limit int, nowUTC time.Time) ([]*feed.FeedPost, error) {
	if limit <= 0 {
		limit = 20
	}
	tab = strings.ToLower(strings.TrimSpace(tab))
	sort = strings.ToLower(strings.TrimSpace(sort))
	if tab == "following" && !r.followActive {
		return []*feed.FeedPost{}, nil
	}

	args := []any{tenantID, currentUserID, limit}
	q := postSelect + "WHERE "
	switch tab {
	case "official":
		q += "p.tenant_id=?1 AND p.post_type='announcement'"
	case "following":
		q += "p.post_type<>'announcement' AND " + r.visible(ctx) +
			" AND EXISTS (SELECT 1 FROM user_follows f WHERE f.tenant_id=p.tenant_id AND f.follower_id=?2 AND f.followee_id=p.user_id AND f.status='accepted')"
	case "explore":
		q += "p.post_type<>'announcement' AND u.is_private_account=FALSE AND " + r.visible(ctx)
	default:
		q += "p.post_type<>'announcement' AND " + r.visible(ctx)
	}

	if tab == "for_you" && sort != "latest" {
		if seed == "" {
			seed = "for_you_seed"
		}
		if nowUTC.IsZero() {
			nowUTC = time.Now().UTC()
		}
		useFollowJoin := r.followActive && !feed.LegacyClient(ctx)
		followJoin := ""
		followedExpr := "0"
		if useFollowJoin {
			followJoin = ` LEFT JOIN user_follows f ON f.tenant_id=p.tenant_id AND f.follower_id=?2 AND f.followee_id=p.user_id AND f.status='accepted'`
			followedExpr = `CASE WHEN f.followee_id IS NOT NULL THEN 1 ELSE 0 END`
		}
		var nowArg any = nowUTC.UTC().Format("2006-01-02 15:04:05")
		ageHours := "COALESCE(MAX(0.0, (julianday(substr(?4,1,19)) - julianday(substr(created_at,1,19))) * 24.0), 0.0)"
		tieBreak := "(id || ?5)"
		if r.isPostgres() {
			nowArg = nowUTC.UTC()
			// created_at is TIMESTAMP WITHOUT TIME ZONE storing UTC; anchor to UTC so
			// non-UTC PostgreSQL session TimeZone never shifts post age.
			ageHours = "GREATEST(0.0, EXTRACT(EPOCH FROM (?4::timestamptz - (created_at AT TIME ZONE 'UTC'))) / 3600.0)"
			tieBreak = "md5(id || ?5)"
		}
		score := "((1.0 + (CASE WHEN likes_count > 50 THEN 50 WHEN likes_count > 0 THEN likes_count ELSE 0 END) * 0.5 + (CASE WHEN comments_count > 30 THEN 30 WHEN comments_count > 0 THEN comments_count ELSE 0 END) * 1.0 + (CASE WHEN is_followed = 1 THEN 1.5 ELSE 0.0 END)) / (1.0 + " + ageHours + " * 0.1))"
		// Filter authorization first and bound the candidate pool with idx_feed_posts_tenant_created
		// before computing ranking scores so large tables never trigger unbounded full-table sorts.
		q = `WITH candidates AS (` +
			`SELECT p.id,p.tenant_id,p.user_id,p.content,p.media_urls,p.post_type,p.is_pinned,p.metadata,` +
			`p.likes_count,p.comments_count,p.created_at,p.updated_at,` +
			`u.username,u.display_name,COALESCE(u.avatar_url,'') AS avatar_url,COALESCE(u.role,'') AS role,COALESCE(u.is_verified,FALSE) AS is_verified,` +
			`CASE WHEN l.user_id IS NOT NULL THEN 1 ELSE 0 END AS is_liked,` +
			followedExpr + ` AS is_followed` +
			postWithLikes + followJoin +
			`WHERE p.post_type<>'announcement' AND ` + r.visibleCondition(ctx, useFollowJoin) +
			` ORDER BY p.is_pinned DESC,p.created_at DESC,p.id DESC LIMIT 500` +
			`) SELECT id,tenant_id,user_id,content,media_urls,post_type,is_pinned,metadata,` +
			`likes_count,comments_count,created_at,updated_at,` +
			`username,display_name,avatar_url,role,is_verified,is_liked FROM candidates` +
			` ORDER BY is_pinned DESC,` + score + ` DESC,` + tieBreak + ` ASC,created_at DESC,id DESC LIMIT ?3 OFFSET ?6`
		args = append(args, nowArg, seed, max(0, offset))
	} else if tab == "explore" {
		if seed == "" {
			seed = "explore_seed"
		}
		rank := "(p.id || ?4)"
		if r.isPostgres() {
			rank = "md5" + rank
		}
		q += " ORDER BY p.is_pinned DESC," + rank + " LIMIT ?3 OFFSET ?5"
		args = append(args, seed, max(0, offset))
	} else {
		if before.ID != "" {
			q += " AND (p.is_pinned,p.created_at,p.id) < (?4,?5,?6)"
			args = append(args, before.IsPinned, before.CreatedAt, before.ID)
		} else if !before.CreatedAt.IsZero() {
			q += " AND p.is_pinned=FALSE AND p.created_at<?4"
			args = append(args, before.CreatedAt)
		}
		q += " ORDER BY p.is_pinned DESC,p.created_at DESC,p.id DESC LIMIT ?3"
	}
	rows, err := r.db.QueryContext(ctx, r.bind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []*feed.FeedPost
	for rows.Next() {
		post, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, post)
	}
	return posts, rows.Err()
}

func (r *SQLFeedRepository) ListAuthorPosts(ctx context.Context, tenantID, viewerID, authorID string, before feed.TimelineCursor, limit int, preview bool) ([]*feed.FeedPost, int, error) {
	args := []any{tenantID, viewerID, authorID, limit}
	query := postColumns
	if preview {
		query = profilePreviewColumns
		if r.isPostgres() {
			query = postgresProfilePreviewColumns
		}
	}
	if before.ID == "" {
		// Every private/personal row for this author has the same audience. The
		// count is only returned with an authorized row, in the same snapshot.
		query += `,(SELECT COUNT(*) FROM feed_posts WHERE tenant_id=?1 AND user_id=?3 AND post_type<>'announcement')`
	}
	query += postWithLikes + `WHERE p.user_id=?3 AND p.post_type<>'announcement' AND ` + r.visible(ctx)
	if before.ID != "" {
		query += ` AND (p.created_at,p.id)<(?5,?6)`
		args = append(args, before.CreatedAt, before.ID)
	}
	query += ` ORDER BY p.created_at DESC,p.id DESC LIMIT ?4`
	rows, err := r.db.QueryContext(ctx, r.bind(query), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var posts []*feed.FeedPost
	var total int
	var extra []any
	if before.ID == "" {
		extra = []any{&total}
	}
	for rows.Next() {
		post, err := scanPost(rows, extra...)
		if err != nil {
			return nil, 0, err
		}
		posts = append(posts, post)
	}
	return posts, total, rows.Err()
}

func (r *SQLFeedRepository) checkInteraction(ctx context.Context, tx *sql.Tx, tenant, viewer, id string, author *feed.FeedAuthor) error {
	// P7 mutations lock both user rows before changing a grant. A shared lock
	// on the author waits for earlier mutations before taking a fresh snapshot
	// and allows concurrent interactions on distinct posts. SQLite upgrades a
	// stale read transaction to a writer only if no intervening commit occurred.
	if r.isPostgres() {
		var locked string
		err := tx.QueryRowContext(ctx, `SELECT u.id`+postFrom+`WHERE p.id=$1 AND p.tenant_id=$2 FOR SHARE OF u`, id, tenant).Scan(&locked)
		if errors.Is(err, sql.ErrNoRows) {
			return feed.ErrPostNotFound
		}
		if err != nil {
			return err
		}
	}
	columns := "1"
	var one int
	var kind, meta string
	dest := []any{&one}
	if author != nil {
		columns = `v.id,v.username,v.display_name,COALESCE(v.avatar_url,''),COALESCE(v.role,''),COALESCE(v.is_verified,FALSE),p.post_type,p.metadata`
		dest = []any{&author.ID, &author.Username, &author.DisplayName, &author.AvatarURL, &author.Role, &author.IsVerified, &kind, &meta}
	}
	q := "SELECT " + columns + postFrom + "JOIN users v ON v.tenant_id=p.tenant_id AND v.id=?2 WHERE p.id=?3 AND " + r.visible(ctx)
	if r.isPostgres() {
		q += " FOR UPDATE OF p"
	}
	err := tx.QueryRowContext(ctx, r.bind(q), tenant, viewer, id).Scan(dest...)
	if err == nil && kind == feed.PostTypeAnnouncement && !feed.ParseOfficialMetadata([]byte(meta)).CommentsEnabled {
		return feed.ErrCommentsDisabled
	}
	if errors.Is(err, sql.ErrNoRows) {
		return feed.ErrPostNotFound
	}
	return err
}

func (r *SQLFeedRepository) ToggleLike(ctx context.Context, tenantID, postID, userID string) (bool, int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, fmt.Errorf("gagal memulai transaksi like: %w", err)
	}
	defer tx.Rollback()

	if err := r.checkInteraction(ctx, tx, tenantID, userID, postID, nil); err != nil {
		return false, 0, err
	}

	// 2. Cek apakah user sudah menyukai postingan ini
	var checkLikeQuery string
	if r.isPostgres() {
		checkLikeQuery = `SELECT COUNT(1) FROM feed_likes WHERE post_id = $1 AND user_id = $2 AND tenant_id=$3`
	} else {
		checkLikeQuery = `SELECT COUNT(1) FROM feed_likes WHERE post_id = ? AND user_id = ? AND tenant_id=?`
	}
	var count int
	if err := tx.QueryRowContext(ctx, checkLikeQuery, postID, userID, tenantID).Scan(&count); err != nil {
		return false, 0, err
	}

	var liked bool
	if count > 0 {
		// Batalkan suka (Unlike)
		liked = false
		var deleteLikeQuery string
		var decrementPostQuery string
		if r.isPostgres() {
			deleteLikeQuery = `DELETE FROM feed_likes WHERE post_id = $1 AND user_id = $2 AND tenant_id=$3`
			decrementPostQuery = `UPDATE feed_posts SET likes_count = GREATEST(likes_count - 1, 0) WHERE id = $1 AND tenant_id = $2`
		} else {
			deleteLikeQuery = `DELETE FROM feed_likes WHERE post_id = ? AND user_id = ? AND tenant_id=?`
			decrementPostQuery = `UPDATE feed_posts SET likes_count = MAX(likes_count - 1, 0) WHERE id = ? AND tenant_id = ?`
		}

		if _, err := tx.ExecContext(ctx, deleteLikeQuery, postID, userID, tenantID); err != nil {
			return false, 0, err
		}
		if _, err := tx.ExecContext(ctx, decrementPostQuery, postID, tenantID); err != nil {
			return false, 0, err
		}
	} else {
		// Tambahkan suka (Like)
		liked = true
		now := time.Now().UTC()
		var insertLikeQuery string
		var incrementPostQuery string
		if r.isPostgres() {
			insertLikeQuery = `INSERT INTO feed_likes (post_id, tenant_id, user_id, created_at) VALUES ($1, $2, $3, $4)`
			incrementPostQuery = `UPDATE feed_posts SET likes_count = likes_count + 1 WHERE id = $1 AND tenant_id = $2`
		} else {
			insertLikeQuery = `INSERT INTO feed_likes (post_id, tenant_id, user_id, created_at) VALUES (?, ?, ?, ?)`
			incrementPostQuery = `UPDATE feed_posts SET likes_count = likes_count + 1 WHERE id = ? AND tenant_id = ?`
		}

		if _, err := tx.ExecContext(ctx, insertLikeQuery, postID, tenantID, userID, now); err != nil {
			return false, 0, err
		}
		if _, err := tx.ExecContext(ctx, incrementPostQuery, postID, tenantID); err != nil {
			return false, 0, err
		}
	}

	// 3. Ambil likes_count terbaru
	var selectCountQuery string
	if r.isPostgres() {
		selectCountQuery = `SELECT likes_count FROM feed_posts WHERE id = $1 AND tenant_id = $2`
	} else {
		selectCountQuery = `SELECT likes_count FROM feed_posts WHERE id = ? AND tenant_id = ?`
	}
	var newCount int
	if err := tx.QueryRowContext(ctx, selectCountQuery, postID, tenantID).Scan(&newCount); err != nil {
		return false, 0, err
	}

	if err := tx.Commit(); err != nil {
		return false, 0, fmt.Errorf("gagal commit transaksi like: %w", err)
	}

	return liked, newCount, nil
}

// CreateComment menambahkan komentar baru dan menaikkan comments_count pada postingan.
func (r *SQLFeedRepository) CreateComment(ctx context.Context, comment *feed.FeedComment) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal mulai transaksi komentar: %w", err)
	}
	defer tx.Rollback()

	if err := r.checkInteraction(ctx, tx, comment.TenantID, comment.UserID, comment.PostID, &comment.Author); err != nil {
		return err
	}

	// 2. Simpan komentar
	var insertCommentQuery string
	if r.isPostgres() {
		insertCommentQuery = `INSERT INTO feed_comments (id, tenant_id, post_id, user_id, content, created_at) VALUES ($1, $2, $3, $4, $5, $6)`
	} else {
		insertCommentQuery = `INSERT INTO feed_comments (id, tenant_id, post_id, user_id, content, created_at) VALUES (?, ?, ?, ?, ?, ?)`
	}
	if _, err := tx.ExecContext(ctx, insertCommentQuery, comment.ID, comment.TenantID, comment.PostID, comment.UserID, comment.Content, comment.CreatedAt); err != nil {
		return fmt.Errorf("gagal insert komentar: %w", err)
	}

	// 3. Increment comments_count di feed_posts
	var incrementQuery string
	if r.isPostgres() {
		incrementQuery = `UPDATE feed_posts SET comments_count = comments_count + 1 WHERE id = $1 AND tenant_id = $2`
	} else {
		incrementQuery = `UPDATE feed_posts SET comments_count = comments_count + 1 WHERE id = ? AND tenant_id = ?`
	}
	if _, err := tx.ExecContext(ctx, incrementQuery, comment.PostID, comment.TenantID); err != nil {
		return fmt.Errorf("gagal menaikkan comments_count: %w", err)
	}

	return tx.Commit()
}

// ListComments mengambil daftar komentar terurut kronologis (created_at ASC).
func (r *SQLFeedRepository) ListComments(ctx context.Context, tenantID, postID, viewer string, before time.Time, limit int) ([]*feed.FeedComment, error) {
	// LEFT JOIN distinguishes a visible empty thread from a missing or hidden post.
	q := `SELECT c.id,p.tenant_id,p.id,COALESCE(c.user_id,''),COALESCE(c.content,''),c.created_at,
 COALESCE(a.username,''),COALESCE(a.display_name,''),COALESCE(a.avatar_url,''),COALESCE(a.role,''),COALESCE(a.is_verified,FALSE)` + postFrom +
		`LEFT JOIN feed_comments c ON c.post_id=p.id AND c.tenant_id=p.tenant_id`
	args := []any{tenantID, viewer, postID, limit}
	if !before.IsZero() {
		q += " AND c.created_at>?5"
		args = append(args, before)
	}
	q += " LEFT JOIN users a ON a.id=c.user_id AND a.tenant_id=c.tenant_id WHERE p.id=?3 AND " + r.visible(ctx) + " ORDER BY c.created_at ASC LIMIT ?4"
	rows, err := r.db.QueryContext(ctx, r.bind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := false
	var comments []*feed.FeedComment
	for rows.Next() {
		found = true
		var c feed.FeedComment
		var id sql.NullString
		var created sql.NullTime
		if err := rows.Scan(
			&id, &c.TenantID, &c.PostID, &c.UserID, &c.Content, &created,
			&c.Author.Username, &c.Author.DisplayName, &c.Author.AvatarURL, &c.Author.Role, &c.Author.IsVerified,
		); err != nil {
			return nil, fmt.Errorf("gagal scan baris komentar: %w", err)
		}
		if !id.Valid {
			continue
		}
		c.CreatedAt = created.Time
		c.ID = id.String
		c.Author.ID = c.UserID
		comments = append(comments, &c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, feed.ErrPostNotFound
	}
	return comments, nil
}

// DeletePost menghapus postingan beserta seluruh likes dan komentar terkait secara atomik.
func (r *SQLFeedRepository) DeletePost(ctx context.Context, tenantID, postID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal mulai transaksi delete post: %w", err)
	}
	defer tx.Rollback()

	var delLikesQuery, delCommentsQuery, delPostQuery string
	if r.isPostgres() {
		delLikesQuery = `DELETE FROM feed_likes WHERE post_id = $1 AND tenant_id=$2`
		delCommentsQuery = `DELETE FROM feed_comments WHERE post_id = $1 AND tenant_id=$2`
		delPostQuery = `DELETE FROM feed_posts WHERE id = $1 AND tenant_id = $2`
	} else {
		delLikesQuery = `DELETE FROM feed_likes WHERE post_id = ? AND tenant_id=?`
		delCommentsQuery = `DELETE FROM feed_comments WHERE post_id = ? AND tenant_id=?`
		delPostQuery = `DELETE FROM feed_posts WHERE id = ? AND tenant_id = ?`
	}

	if _, err := tx.ExecContext(ctx, delLikesQuery, postID, tenantID); err != nil {
		return fmt.Errorf("gagal hapus likes post: %w", err)
	}
	if _, err := tx.ExecContext(ctx, delCommentsQuery, postID, tenantID); err != nil {
		return fmt.Errorf("gagal hapus komentar post: %w", err)
	}
	res, err := tx.ExecContext(ctx, delPostQuery, postID, tenantID)
	if err != nil {
		return fmt.Errorf("gagal hapus postingan: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return feed.ErrPostNotFound
	}

	return tx.Commit()
}

// UpdatePost memperbarui konten, lampiran, status pin, dan metadata pengumuman resmi.
func (r *SQLFeedRepository) UpdatePost(ctx context.Context, post *feed.FeedPost) error {
	mediaJSON := feed.MediaURLsToJSON(post.MediaURLs)
	metaStr := "{}"
	if len(post.Metadata) > 0 {
		metaStr = string(post.Metadata)
	}

	var query string
	if r.isPostgres() {
		query = `UPDATE feed_posts
			SET content = $1, media_urls = $2, is_pinned = $3, metadata = $4, updated_at = $5
			WHERE id = $6 AND tenant_id = $7 AND post_type = 'announcement'`
	} else {
		query = `UPDATE feed_posts
			SET content = ?, media_urls = ?, is_pinned = ?, metadata = ?, updated_at = ?
			WHERE id = ? AND tenant_id = ? AND post_type = 'announcement'`
	}

	res, err := r.db.ExecContext(ctx, query, post.Content, mediaJSON, post.IsPinned, metaStr, post.UpdatedAt, post.ID, post.TenantID)
	if err != nil {
		return fmt.Errorf("gagal memperbarui pengumuman: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return feed.ErrPostNotFound
	}
	return nil
}

// LatestOfficialPostAt mengembalikan waktu pembuatan pengumuman resmi terbaru di tenant.
func (r *SQLFeedRepository) LatestOfficialPostAt(ctx context.Context, tenantID string) (time.Time, error) {
	var query string
	if r.isPostgres() {
		query = `SELECT created_at FROM feed_posts WHERE tenant_id = $1 AND post_type = 'announcement' ORDER BY created_at DESC LIMIT 1`
	} else {
		query = `SELECT created_at FROM feed_posts WHERE tenant_id = ? AND post_type = 'announcement' ORDER BY created_at DESC LIMIT 1`
	}
	var latest time.Time
	err := r.db.QueryRowContext(ctx, query, tenantID).Scan(&latest)
	if err != nil {
		if err == sql.ErrNoRows {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	return latest, nil
}

// VisibleIDs rechecks mounted cards in one indexed query, without returning post bodies.
func (r *SQLFeedRepository) VisibleIDs(ctx context.Context, tenant, viewer string, ids []string) ([]string, error) {
	args := []any{tenant, viewer}
	params := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		params[i] = fmt.Sprintf("?%d", i+3)
	}
	q := "SELECT p.id" + postFrom + "WHERE p.id IN (" + strings.Join(params, ",") + ") AND " + r.visible(ctx)
	rows, err := r.db.QueryContext(ctx, r.bind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
