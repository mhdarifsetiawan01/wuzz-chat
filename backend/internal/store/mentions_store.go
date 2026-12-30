package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

const (
	MentionKindDirect = "direct"
	MentionKindAll    = "all"
	MentionAllToken   = "all"
)

var (
	ErrNotConversationMember = errors.New("bukan anggota percakapan")
	ErrMessageNotFound       = errors.New("pesan tidak ditemukan")
)

// MentionRecordInput membawa daftar penerima mention yang sudah tervalidasi untuk dicatat ke message_mentions.
type MentionRecordInput struct {
	RoomID        string
	MessageID     string
	SenderID      string
	DirectUserIDs []string
	IncludeAll    bool
	CreatedAt     time.Time
}

// MentionStore adalah interface opsional untuk pelacakan mention presisi per user tanpa mengubah kontrak MessageStore.
type MentionStore interface {
	RecordMessageMentions(ctx context.Context, input MentionRecordInput) error
	GetUnreadMentionCounts(ctx context.Context, userID string) (map[string]int, error)
	GetUnreadMentionMessageIDs(ctx context.Context, roomID, userID string, limit int) ([]string, error)
	MarkMentionsRead(ctx context.Context, roomID, userID string, messageIDs []string) (int, error)
}

// NotifyMuteStore adalah interface opsional untuk preferensi mute notifikasi user per percakapan (terpisah dari moderasi admin).
type NotifyMuteStore interface {
	SetConversationNotifyMuted(ctx context.Context, conversationID, userID string, muted bool) error
	GetNotifyMutedUserIDs(ctx context.Context, roomID string, userIDs []string) (map[string]bool, error)
}

// RoomMessageContextReader memuat jendela pesan di sekitar message_id target untuk room reguler (grp_* / dm_*).
type RoomMessageContextReader interface {
	GetRoomMessageContext(ctx context.Context, roomID, userID, messageID string) ([]StoredMessage, error)
}

func isSubgroupRoomID(roomID string) bool {
	return strings.HasPrefix(strings.TrimSpace(roomID), "sub_")
}

func isGroupRoomID(roomID string) bool {
	return strings.HasPrefix(strings.TrimSpace(roomID), "grp_")
}

// RecordMessageMentions menyimpan catatan mention per penerima secara atomik.
// - Sub-grup (sub_*) dilewati sesuai cakupan saat ini.
// - Pengirim tidak pernah dicatat sebagai penerima mention diri sendiri.
// - Untuk @all di grup, 1 query INSERT ... SELECT mencatat semua anggota aktif saat pesan dikirim.
func (s *SQLMessageStore) RecordMessageMentions(ctx context.Context, input MentionRecordInput) error {
	roomID := strings.TrimSpace(input.RoomID)
	msgID := strings.TrimSpace(input.MessageID)
	senderID := strings.TrimSpace(input.SenderID)
	if roomID == "" || msgID == "" || isSubgroupRoomID(roomID) {
		return nil
	}

	includeAll := input.IncludeAll && isGroupRoomID(roomID)
	directSet := make(map[string]struct{}, len(input.DirectUserIDs))
	directIDs := make([]string, 0, len(input.DirectUserIDs))
	for _, raw := range input.DirectUserIDs {
		uid := strings.TrimSpace(raw)
		if uid == "" || uid == senderID || strings.EqualFold(uid, MentionAllToken) {
			continue
		}
		if _, dup := directSet[uid]; dup {
			continue
		}
		directSet[uid] = struct{}{}
		directIDs = append(directIDs, uid)
	}

	if !includeAll && len(directIDs) == 0 {
		return nil
	}

	createdAt := input.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	} else {
		createdAt = createdAt.UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi mention: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if includeAll {
		var allQuery string
		if s.driverName == "postgres" {
			allQuery = `
				INSERT INTO message_mentions (room_id, message_id, user_id, mention_kind, created_at)
				SELECT cm.conversation_id, $1, cm.user_id, $2, $3
				FROM conversation_members cm
				WHERE cm.conversation_id = $4 AND cm.user_id != $5
				ON CONFLICT (room_id, message_id, user_id) DO NOTHING
			`
		} else {
			allQuery = `
				INSERT INTO message_mentions (room_id, message_id, user_id, mention_kind, created_at)
				SELECT cm.conversation_id, ?, cm.user_id, ?, ?
				FROM conversation_members cm
				WHERE cm.conversation_id = ? AND cm.user_id != ?
				ON CONFLICT (room_id, message_id, user_id) DO NOTHING
			`
		}
		if _, err := tx.ExecContext(ctx, allQuery, msgID, MentionKindAll, createdAt, roomID, senderID); err != nil {
			return fmt.Errorf("gagal mencatat @all mention: %w", err)
		}
	}

	if len(directIDs) > 0 {
		var directQuery string
		if s.driverName == "postgres" {
			directQuery = `
				INSERT INTO message_mentions (room_id, message_id, user_id, mention_kind, created_at)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (room_id, message_id, user_id)
				DO UPDATE SET mention_kind = EXCLUDED.mention_kind
			`
		} else {
			directQuery = `
				INSERT INTO message_mentions (room_id, message_id, user_id, mention_kind, created_at)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (room_id, message_id, user_id)
				DO UPDATE SET mention_kind = excluded.mention_kind
			`
		}
		for _, uid := range directIDs {
			if _, err := tx.ExecContext(ctx, directQuery, roomID, msgID, uid, MentionKindDirect, createdAt); err != nil {
				return fmt.Errorf("gagal mencatat direct mention: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gagal commit mention: %w", err)
	}
	return nil
}

func queryUnreadMentionCountsDB(ctx context.Context, db *sql.DB, driverName, userID string) (map[string]int, error) {
	out := make(map[string]int)
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return out, nil
	}

	var query string
	var rows *sql.Rows
	var err error
	if driverName == "postgres" {
		query = `
			SELECT mm.room_id, COUNT(*)
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = $1
			WHERE mm.user_id = $1
			  AND mm.read_at IS NULL
			  AND mm.room_id NOT LIKE 'sub\_%' ESCAPE '\'
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, FALSE) = FALSE
			  AND STRPOS(COALESCE(m.deleted_for_users, '[]'), '"' || $1 || '"') = 0
			GROUP BY mm.room_id
		`
		rows, err = db.QueryContext(ctx, query, userID)
	} else {
		query = `
			SELECT mm.room_id, COUNT(*)
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = ?
			WHERE mm.user_id = ?
			  AND mm.read_at IS NULL
			  AND mm.room_id NOT LIKE 'sub\_%' ESCAPE '\'
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, 0) = 0
			  AND INSTR(COALESCE(m.deleted_for_users, '[]'), '"' || ? || '"') = 0
			GROUP BY mm.room_id
		`
		rows, err = db.QueryContext(ctx, query, userID, userID, userID)
	}
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var rID string
		var cnt int
		if err := rows.Scan(&rID, &cnt); err == nil && cnt > 0 {
			out[rID] = cnt
		}
	}
	return out, rows.Err()
}

// GetUnreadMentionCounts menghitung jumlah mention belum dibaca per percakapan dalam 1 query terindeks.
func (s *SQLMessageStore) GetUnreadMentionCounts(ctx context.Context, userID string) (map[string]int, error) {
	return queryUnreadMentionCountsDB(ctx, s.db, s.driverName, userID)
}

func (s *SQLUserStore) queryConversationUnreadMentionCounts(userID string) map[string]int {
	counts, err := queryUnreadMentionCountsDB(context.Background(), s.db, s.driverName, userID)
	if err != nil {
		return make(map[string]int)
	}
	return counts
}

func checkMemberExists(ctx context.Context, db *sql.DB, driverName, roomID, userID string) (bool, error) {
	var query string
	if driverName == "postgres" {
		query = `
			SELECT 1
			FROM conversation_members cm
			JOIN conversations c ON c.id = cm.conversation_id
			WHERE cm.conversation_id = $1
			  AND cm.user_id = $2
			  AND COALESCE(c.status, 'active') != 'deleted'
			LIMIT 1
		`
	} else {
		query = `
			SELECT 1
			FROM conversation_members cm
			JOIN conversations c ON c.id = cm.conversation_id
			WHERE cm.conversation_id = ?
			  AND cm.user_id = ?
			  AND COALESCE(c.status, 'active') != 'deleted'
			LIMIT 1
		`
	}
	var one int
	err := db.QueryRowContext(ctx, query, roomID, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetUnreadMentionMessageIDs mengembalikan daftar ID pesan yang me-mention user dan belum dibaca, urut kronologis ASC.
func (s *SQLMessageStore) GetUnreadMentionMessageIDs(ctx context.Context, roomID, userID string, limit int) ([]string, error) {
	roomID = strings.TrimSpace(roomID)
	userID = strings.TrimSpace(userID)
	if roomID == "" || userID == "" {
		return nil, ErrNotConversationMember
	}
	isMember, err := checkMemberExists(ctx, s.db, s.driverName, roomID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrNotConversationMember
	}
	if isSubgroupRoomID(roomID) {
		return []string{}, nil
	}

	if limit <= 0 || limit > 100 {
		limit = 100
	}

	var query string
	var rows *sql.Rows
	if s.driverName == "postgres" {
		query = `
			SELECT mm.message_id
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = $1
			WHERE mm.room_id = $2
			  AND mm.user_id = $1
			  AND mm.read_at IS NULL
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, FALSE) = FALSE
			  AND STRPOS(COALESCE(m.deleted_for_users, '[]'), '"' || $1 || '"') = 0
			ORDER BY mm.created_at ASC, mm.message_id ASC
			LIMIT $3
		`
		rows, err = s.db.QueryContext(ctx, query, userID, roomID, limit)
	} else {
		query = `
			SELECT mm.message_id
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = ?
			WHERE mm.room_id = ?
			  AND mm.user_id = ?
			  AND mm.read_at IS NULL
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, 0) = 0
			  AND INSTR(COALESCE(m.deleted_for_users, '[]'), '"' || ? || '"') = 0
			ORDER BY mm.created_at ASC, mm.message_id ASC
			LIMIT ?
		`
		rows, err = s.db.QueryContext(ctx, query, userID, roomID, userID, userID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var msgID string
		if err := rows.Scan(&msgID); err == nil && msgID != "" {
			ids = append(ids, msgID)
		}
	}
	return ids, rows.Err()
}

// MarkMentionsRead menandai pesan-pesan mention tertentu sebagai telah terbaca dan mengembalikan sisa unread mention di room tsb.
func (s *SQLMessageStore) MarkMentionsRead(ctx context.Context, roomID, userID string, messageIDs []string) (int, error) {
	roomID = strings.TrimSpace(roomID)
	userID = strings.TrimSpace(userID)
	if roomID == "" || userID == "" {
		return 0, ErrNotConversationMember
	}
	isMember, err := checkMemberExists(ctx, s.db, s.driverName, roomID, userID)
	if err != nil {
		return 0, err
	}
	if !isMember {
		return 0, ErrNotConversationMember
	}

	seen := make(map[string]struct{}, len(messageIDs))
	cleaned := make([]string, 0, len(messageIDs))
	for _, raw := range messageIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
		if len(cleaned) >= 100 {
			break
		}
	}

	if len(cleaned) > 0 {
		now := time.Now().UTC()
		placeholders := make([]string, len(cleaned))
		args := make([]any, 0, len(cleaned)+3)
		args = append(args, now, roomID, userID)
		for i, id := range cleaned {
			if s.driverName == "postgres" {
				placeholders[i] = fmt.Sprintf("$%d", i+4)
			} else {
				placeholders[i] = "?"
			}
			args = append(args, id)
		}

		var updateQuery string
		if s.driverName == "postgres" {
			updateQuery = fmt.Sprintf(
				`UPDATE message_mentions SET read_at = $1 WHERE room_id = $2 AND user_id = $3 AND read_at IS NULL AND message_id IN (%s)`,
				strings.Join(placeholders, ","),
			)
		} else {
			updateQuery = fmt.Sprintf(
				`UPDATE message_mentions SET read_at = ? WHERE room_id = ? AND user_id = ? AND read_at IS NULL AND message_id IN (%s)`,
				strings.Join(placeholders, ","),
			)
		}
		if _, err := s.db.ExecContext(ctx, updateQuery, args...); err != nil {
			return 0, fmt.Errorf("gagal menandai mention terbaca: %w", err)
		}
	}

	// Hitung sisa unread mention di room ini secara akurat
	var countQuery string
	var countArgs []any
	if s.driverName == "postgres" {
		countQuery = `
			SELECT COUNT(*)
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = $1
			WHERE mm.room_id = $2
			  AND mm.user_id = $1
			  AND mm.read_at IS NULL
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, FALSE) = FALSE
			  AND STRPOS(COALESCE(m.deleted_for_users, '[]'), '"' || $1 || '"') = 0
		`
		countArgs = []any{userID, roomID}
	} else {
		countQuery = `
			SELECT COUNT(*)
			FROM message_mentions mm
			JOIN messages m ON m.id = mm.message_id AND m.room_id = mm.room_id
			JOIN conversation_members cm ON cm.conversation_id = mm.room_id AND cm.user_id = ?
			WHERE mm.room_id = ?
			  AND mm.user_id = ?
			  AND mm.read_at IS NULL
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			  AND COALESCE(m.is_deleted, 0) = 0
			  AND INSTR(COALESCE(m.deleted_for_users, '[]'), '"' || ? || '"') = 0
		`
		countArgs = []any{userID, roomID, userID, userID}
	}
	var remaining int
	if err := s.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&remaining); err != nil {
		return 0, err
	}
	return remaining, nil
}

// SetConversationNotifyMuted memperbarui preferensi mute notifikasi pribadi user pada suatu percakapan (Grup/DM).
// Sama sekali tidak menyentuh kolom moderasi admin (muted_until, muted_by, mute_reason).
func (s *SQLUserStore) SetConversationNotifyMuted(ctx context.Context, conversationID, userID string, muted bool) error {
	conversationID = strings.TrimSpace(conversationID)
	userID = strings.TrimSpace(userID)
	if conversationID == "" || userID == "" {
		return ErrNotConversationMember
	}
	isMember, err := checkMemberExists(ctx, s.db, s.driverName, conversationID, userID)
	if err != nil {
		return fmt.Errorf("gagal memeriksa keanggotaan percakapan: %w", err)
	}
	if !isMember {
		return ErrNotConversationMember
	}

	var query string
	var val any = muted
	if s.driverName == "postgres" {
		query = `UPDATE conversation_members SET notify_muted = $1 WHERE conversation_id = $2 AND user_id = $3`
	} else {
		query = `UPDATE conversation_members SET notify_muted = ? WHERE conversation_id = ? AND user_id = ?`
		if muted {
			val = 1
		} else {
			val = 0
		}
	}
	res, err := s.db.ExecContext(ctx, query, val, conversationID, userID)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status bisukan notifikasi: %w", err)
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		return ErrNotConversationMember
	}
	return nil
}

// GetNotifyMutedUserIDs mengembalikan himpunan user_id (lowercase) yang membisukan notifikasi untuk roomID tertentu.
// Memakai 1 parameter tetap (tanpa klausul IN dinamis) agar kebal batas 999 bind SQLite & plan query PostgreSQL stabil.
func (s *SQLUserStore) GetNotifyMutedUserIDs(ctx context.Context, roomID string, userIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	roomID = strings.TrimSpace(roomID)
	if roomID == "" || len(userIDs) == 0 {
		return out, nil
	}

	wanted := make(map[string]struct{}, len(userIDs))
	for _, raw := range userIDs {
		uid := strings.ToLower(strings.TrimSpace(raw))
		if uid != "" {
			wanted[uid] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return out, nil
	}

	var query string
	if s.driverName == "postgres" {
		query = `SELECT user_id FROM conversation_members WHERE conversation_id = $1 AND COALESCE(notify_muted, FALSE) = TRUE`
	} else {
		query = `SELECT user_id FROM conversation_members WHERE conversation_id = ? AND COALESCE(notify_muted, 0) = 1`
	}

	rows, err := s.db.QueryContext(ctx, query, roomID)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err == nil {
			low := strings.ToLower(strings.TrimSpace(uid))
			if _, ok := wanted[low]; ok {
				out[low] = true
			}
		}
	}
	return out, rows.Err()
}

// GetRoomMessageContext memuat jendela pesan terikat (20 sebelum + anchor + 20 sesudah) untuk room reguler (grp_* / dm_*).
// Kontrak sub_* tetap terisolasi di GetMessageContext (message_context.go).
func (s *SQLMessageStore) GetRoomMessageContext(ctx context.Context, roomID, userID, messageID string) ([]StoredMessage, error) {
	roomID = strings.TrimSpace(roomID)
	userID = strings.TrimSpace(userID)
	messageID = strings.TrimSpace(messageID)
	if roomID == "" || userID == "" || messageID == "" || isSubgroupRoomID(roomID) {
		return nil, ErrMessageNotFound
	}

	isMember, err := checkMemberExists(ctx, s.db, s.driverName, roomID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrNotConversationMember
	}

	query := `WITH anchor AS (
 SELECT m.id, m.created_at FROM messages m
 JOIN conversations c ON c.id = m.room_id AND c.tenant_id = ?
 JOIN users u ON u.id = ? AND u.tenant_id = c.tenant_id
 JOIN conversation_members cm ON cm.conversation_id = c.id AND cm.user_id = u.id
 WHERE m.room_id = ? AND m.id = ? AND COALESCE(m.is_deleted, FALSE) = FALSE
 AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
), older AS (
 SELECT m.* FROM messages m JOIN anchor a ON 1=1
 WHERE m.room_id = ? AND (m.created_at < a.created_at OR (m.created_at = a.created_at AND m.id < a.id))
 ORDER BY m.created_at DESC, m.id DESC LIMIT 20
), newer AS (
 SELECT m.* FROM messages m JOIN anchor a ON 1=1
 WHERE m.room_id = ? AND (m.created_at > a.created_at OR (m.created_at = a.created_at AND m.id > a.id))
 ORDER BY m.created_at ASC, m.id ASC LIMIT 20
), context_window AS (
 SELECT * FROM older UNION ALL SELECT * FROM newer UNION ALL
 SELECT m.* FROM messages m JOIN anchor a ON m.id = a.id
)
SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content,
 COALESCE(m.status, 'sent'), COALESCE(m.reply_to_id, ''), COALESCE(m.reply_to_nickname, ''), COALESCE(m.reply_to_content, ''), COALESCE(m.reactions, '[]'),
 COALESCE(m.media_url, ''), COALESCE(m.media_type, ''), COALESCE(m.file_name, ''), COALESCE(m.file_size, 0), COALESCE(m.media_status, 'active'),
 COALESCE(m.is_deleted, FALSE), COALESCE(m.deleted_for_users, '[]'), COALESCE(m.mentions, '[]'),
 COALESCE(m.is_edited, FALSE), m.edited_at, COALESCE(m.is_forwarded, FALSE), m.created_at
FROM context_window m JOIN conversation_members cm ON cm.conversation_id = m.room_id AND cm.user_id = ?
WHERE (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
ORDER BY m.created_at ASC, m.id ASC`

	tenantArg := tenantshared.MustFromContext(ctx).TenantID()
	if tenantArg == tenantshared.DefaultTenantID {
		query = strings.Replace(query, "c.tenant_id = ?", "c.tenant_id = (SELECT tenant_id FROM users WHERE id = ?)", 1)
		tenantArg = userID
	}
	if s.driverName == "postgres" {
		n := 0
		query = strings.ReplaceAll(query, "?", "PLACEHOLDER")
		for strings.Contains(query, "PLACEHOLDER") {
			n++
			query = strings.Replace(query, "PLACEHOLDER", fmt.Sprintf("$%d", n), 1)
		}
	}

	rows, err := s.db.QueryContext(ctx, query, tenantArg, userID, roomID, messageID, roomID, roomID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var createdAt time.Time
		var status, replyToID, replyToNickname, replyToContent, reactions string
		var mediaURL, mediaType, fileName, mediaStatus string
		var fileSize int64
		var isDeleted bool
		var deletedForUsers, mentions string

		if err := rows.Scan(
			&m.ID,
			&m.RoomID,
			&m.FromID,
			&m.Nickname,
			&m.ToID,
			&m.Content,
			&status,
			&replyToID,
			&replyToNickname,
			&replyToContent,
			&reactions,
			&mediaURL,
			&mediaType,
			&fileName,
			&fileSize,
			&mediaStatus,
			&isDeleted,
			&deletedForUsers,
			&mentions,
			&m.IsEdited,
			&m.EditedAt,
			&m.IsForwarded,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("gagal scan baris context pesan: %w", err)
		}

		if userID != "" && deletedForUsers != "" && deletedForUsers != "[]" {
			var delUsers []string
			if err := json.Unmarshal([]byte(deletedForUsers), &delUsers); err != nil {
				continue
			}
			skip := false
			for _, u := range delUsers {
				if u == userID {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
		}

		if isDeleted {
			continue
		}
		m.Status = status
		m.ReplyToID = replyToID
		m.ReplyToNickname = replyToNickname
		m.ReplyToContent = replyToContent
		m.Reactions = reactions
		m.MediaURL = mediaURL
		m.MediaType = mediaType
		m.FileName = fileName
		m.FileSize = fileSize
		m.MediaStatus = mediaStatus
		m.IsDeleted = isDeleted
		m.DeletedForUsers = ""
		m.Mentions = mentions
		m.Timestamp = createdAt.UTC()
		history = append(history, m)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	foundAnchor := false
	for _, m := range history {
		if m.ID == messageID && !m.IsDeleted {
			foundAnchor = true
			break
		}
	}
	if !foundAnchor {
		return nil, ErrMessageNotFound
	}
	return history, nil
}
