package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/shared/contactpolicy"
)

var (
	ErrContactRestricted  = errors.New("contact restricted")
	ErrContactUnavailable = errors.New("contact policy unavailable")
	ErrContactRoom        = errors.New("contact room not found")
	ErrMessageScope       = errors.New("message scope conflict")
)

// ContactEvent is an invalidation, emitted only after a successful commit.
// ClearedAt is nonzero only for the owner's conversation_cleared event.
type ContactEvent struct {
	TenantID, UserID, PeerID, RoomID string
	ClearedAt                        time.Time
}

// ConfigureDMContactPolicy is startup-only. P7 uses the persistent cutover seal:
// recovery must retain enabled=true after activation.
func (s *SQLMessageStore) ConfigureDMContactPolicy(enabled bool, notify func(ContactEvent)) {
	s.dmContactPolicy, s.contactNotifier = enabled, notify
}
func (s *SQLMessageStore) DMContactPolicyEnabled() bool { return s.dmContactPolicy }
func (s *SQLMessageStore) notifyContact(events []ContactEvent) {
	if s.contactNotifier != nil {
		seen := map[ContactEvent]bool{}
		for _, e := range events {
			if !seen[e] {
				seen[e] = true
				s.contactNotifier(e)
			}
		}
	}
}

type contactRoom struct {
	id, tenant, kind string
	members          []string
	permissions      map[string]string
}

type contactQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readContactRoomQuery(driverName string, lock bool) string {
	q := `SELECT c.tenant_id, c.type, COALESCE(cm.user_id, ''), COALESCE(cm.reply_permission, '')
FROM conversations c
LEFT JOIN conversation_members cm ON cm.conversation_id = c.id
  AND (c.type = 'direct' OR cm.user_id = ?)
WHERE c.id = ?
ORDER BY cm.user_id`
	if lock && driverName == "postgres" {
		q += ` FOR UPDATE OF c`
	}
	return rebindQuery(driverName, q)
}

func readContactRoomSingleMsgQuery(driverName string, lock bool) string {
	q := `SELECT c.tenant_id, c.type, COALESCE(cm.user_id, ''), COALESCE(cm.reply_permission, ''),
       (SELECT room_id FROM messages WHERE id = ?),
       (SELECT from_id FROM messages WHERE id = ?),
       CASE WHEN c.type = 'direct' AND cm.user_id IS NOT NULL AND cm.user_id != ? THEN
         (SELECT COUNT(1) FROM user_connections uc
          WHERE uc.tenant_id = c.tenant_id AND uc.status = 'blocked'
            AND ((uc.requester_id = ? AND uc.receiver_id = cm.user_id)
              OR (uc.requester_id = cm.user_id AND uc.receiver_id = ?)))
       ELSE 0 END
FROM conversations c
LEFT JOIN conversation_members cm ON cm.conversation_id = c.id
  AND (c.type = 'direct' OR cm.user_id = ?)
WHERE c.id = ?
ORDER BY cm.user_id`
	if lock && driverName == "postgres" {
		q += ` FOR UPDATE OF c`
	}
	return rebindQuery(driverName, q)
}

func lockAndValidateUsersQuery(driverName string, count int) string {
	q := `SELECT id, username, password_hash FROM users WHERE tenant_id=? AND id IN (` + sqlPlaceholders(count) + `) ORDER BY id`
	if driverName == "postgres" {
		q += ` FOR UPDATE`
	}
	return rebindQuery(driverName, q)
}

// lockAndValidateContactUsers mengunci seluruh user secara leksikografis dan memvalidasi keberadaan + non-tombstone
// dalam 1 round-trip PostgreSQL (atau 1 UPDATE lock + 1 SELECT di SQLite).
func (s *SQLMessageStore) lockAndValidateContactUsers(ctx context.Context, tx *sql.Tx, tenant string, ids ...string) (map[string]bool, error) {
	uniq := dedupSortedIDs(ids...)
	valid := make(map[string]bool, len(uniq))
	if len(uniq) == 0 {
		return valid, nil
	}
	if s.driverName != "postgres" {
		if err := LockContactUsers(ctx, tx, s.driverName, tenant, uniq...); err != nil {
			return nil, err
		}
	}
	args := make([]any, 0, 1+len(uniq))
	args = append(args, tenant)
	for _, id := range uniq {
		args = append(args, id)
	}
	rows, err := tx.QueryContext(ctx, lockAndValidateUsersQuery(s.driverName, len(uniq)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, username, password string
		if err := rows.Scan(&id, &username, &password); err != nil {
			return nil, err
		}
		valid[id] = !isTombstoneContactUser(id, username, password)
	}
	return valid, rows.Err()
}

// Discovery supplies lock IDs only. All authority is re-read inside the tx,
// after sorted account locks and then sorted room locks. Never trust a room ID prefix.
func (s *SQLMessageStore) readContactRoom(ctx context.Context, db contactQuery, id, actor string, lock bool) (*contactRoom, error) {
	rows, err := db.QueryContext(ctx, readContactRoomQuery(s.driverName, lock), actor, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	r := &contactRoom{id: id, permissions: map[string]string{}}
	found := false
	for rows.Next() {
		var convTenant, convKind, u, p string
		if err := rows.Scan(&convTenant, &convKind, &u, &p); err != nil {
			return nil, err
		}
		if !found {
			r.tenant = convTenant
			r.kind = convKind
			found = true
		}
		if u != "" {
			r.members = append(r.members, u)
			r.permissions[u] = p
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrContactRoom
	}
	return r, nil
}

func (s *SQLMessageStore) readContactRoomSingleMsg(ctx context.Context, tx *sql.Tx, roomID, actor, msgID string, lock bool) (*contactRoom, bool, string, string, int, error) {
	rows, err := tx.QueryContext(ctx, readContactRoomSingleMsgQuery(s.driverName, lock), msgID, msgID, actor, actor, actor, actor, roomID)
	if err != nil {
		return nil, false, "", "", 0, err
	}
	defer rows.Close()
	r := &contactRoom{id: roomID, permissions: map[string]string{}}
	found := false
	var existingFound bool
	var existingRoom, existingSender string
	blockedTotal := 0
	for rows.Next() {
		var convTenant, convKind, u, p string
		var exRoom, exSender sql.NullString
		var blocked int
		if err := rows.Scan(&convTenant, &convKind, &u, &p, &exRoom, &exSender, &blocked); err != nil {
			return nil, false, "", "", 0, err
		}
		if !found {
			r.tenant = convTenant
			r.kind = convKind
			found = true
			if exRoom.Valid {
				existingFound = true
				existingRoom = exRoom.String
				existingSender = exSender.String
			}
		}
		if u != "" {
			r.members = append(r.members, u)
			r.permissions[u] = p
		}
		blockedTotal += blocked
	}
	if err := rows.Err(); err != nil {
		return nil, false, "", "", 0, err
	}
	if !found {
		return nil, false, "", "", 0, ErrContactRoom
	}
	return r, existingFound, existingRoom, existingSender, blockedTotal, nil
}
func (r *contactRoom) has(id string) bool { _, ok := r.permissions[id]; return ok }
func (r *contactRoom) peer(actor string) string {
	for _, id := range r.members {
		if id != actor {
			return id
		}
	}
	return actor
}
func (r *contactRoom) self(actor string) bool {
	if len(r.members) != 1 || !r.has(actor) {
		return false
	}
	id := fmt.Sprintf("dm_%s_%s_%s", r.tenant, actor, actor)
	if len(id) > 128 {
		id = fmt.Sprintf("dm_%x", sha256.Sum256([]byte(r.tenant+":"+actor+":"+actor)))
	}
	return r.id == id
}

func validateLockedContactRoom(r, old *contactRoom, actor, tenant string, validUsers map[string]bool) error {
	if r.tenant != tenant || !r.has(actor) || r.kind != old.kind || strings.Join(r.members, "\x00") != strings.Join(old.members, "\x00") {
		return ErrContactRoom
	}
	if r.kind == "direct" {
		if len(r.members) != 2 && !r.self(actor) {
			return ErrContactRoom
		}
		for _, u := range r.members {
			if !validUsers[u] {
				return ErrContactRoom
			}
			switch r.permissions[u] {
			case "unopened", "allowed", "revoked":
			default:
				return ErrContactUnavailable
			}
		}
	} else if r.kind != "group" {
		return ErrContactRoom
	}
	return nil
}

func (s *SQLMessageStore) contactRoomTx(ctx context.Context, rooms map[string]*contactRoom, actor, tenant string, fn func(*sql.Tx, map[string]*contactRoom) error) error {
	ids := []string{actor}
	roomIDs := make([]string, 0, len(rooms))
	for id, r := range rooms {
		roomIDs = append(roomIDs, id)
		if r.kind == "direct" {
			ids = append(ids, r.members...)
		}
	}
	sort.Strings(roomIDs)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	validUsers, err := s.lockAndValidateContactUsers(ctx, tx, tenant, ids...)
	if err != nil {
		return err
	}
	if !validUsers[actor] {
		return ErrContactRoom
	}
	current := map[string]*contactRoom{}
	for _, id := range roomIDs {
		r, e := s.readContactRoom(ctx, tx, id, actor, true)
		if e != nil {
			return e
		}
		if e = validateLockedContactRoom(r, rooms[id], actor, tenant, validUsers); e != nil {
			return e
		}
		current[id] = r
	}
	if err = fn(tx, current); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLMessageStore) allowContactDMPrivacy(ctx context.Context, tx *sql.Tx, r *contactRoom, actor string, typing bool) error {
	peer := r.peer(actor)
	if r.permissions[peer] == "allowed" {
		return nil
	}
	// Typing cannot initiate contact, even when a first message would be allowed.
	if typing {
		return ErrContactRestricted
	}
	var rule sql.NullString
	if err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT dm_privacy FROM users WHERE tenant_id=? AND id=?`), r.tenant, peer).Scan(&rule); err != nil {
		return err
	}
	if !rule.Valid || (rule.String != "everyone" && rule.String != "friends" && rule.String != "followers") {
		return ErrContactUnavailable
	}
	var outgoing, incoming int
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT
 (SELECT COUNT(*) FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=? AND status='accepted'),
 (SELECT COUNT(*) FROM user_follows WHERE tenant_id=? AND follower_id=? AND followee_id=? AND status='accepted')`), r.tenant, actor, peer, r.tenant, peer, actor).Scan(&outgoing, &incoming)
	if err != nil {
		return err
	}
	if !contactpolicy.Allows(rule.String, outgoing > 0, outgoing > 0 && incoming > 0) {
		return ErrContactRestricted
	}
	return nil
}

func (s *SQLMessageStore) allowContactDM(ctx context.Context, tx *sql.Tx, r *contactRoom, actor string, typing bool) error {
	if r.kind != "direct" || r.self(actor) {
		return nil
	}
	peer := r.peer(actor)
	blocked, err := s.contactBlocked(ctx, tx, r.tenant, actor, peer)
	if err != nil {
		return err
	}
	if blocked {
		return ErrContactRestricted
	}
	return s.allowContactDMPrivacy(ctx, tx, r, actor, typing)
}

func (s *SQLMessageStore) openContactDM(ctx context.Context, tx *sql.Tx, r *contactRoom, actor string) ([]ContactEvent, error) {
	if r.kind != "direct" || r.self(actor) {
		return nil, nil
	}
	peer := r.peer(actor)
	// Fast path: 99.9% pesan DM harian sudah berstatus 'allowed' di kedua arah (0 query SQL).
	if r.permissions[actor] == "allowed" && r.permissions[peer] == "allowed" {
		return nil, nil
	}
	targets := []string{actor}
	// Only a truly empty, never-decided room opens both directions. Deleted,
	// cleared and system/call history never reset a revoked decision.
	if r.permissions[actor] == "unopened" && r.permissions[peer] == "unopened" {
		var hasEvidence int
		err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT CASE WHEN EXISTS(SELECT 1 FROM messages WHERE room_id=? AND from_id IN (?,?)) THEN 1 ELSE 0 END`), r.id, actor, peer).Scan(&hasEvidence)
		if err != nil {
			return nil, err
		}
		if hasEvidence == 0 {
			targets = append(targets, peer)
		}
	}
	var events []ContactEvent
	for _, u := range targets {
		if r.permissions[u] == "allowed" {
			continue
		}
		res, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=? AND user_id=?`), r.id, u)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, ErrContactRoom
		}
		events = append(events, ContactEvent{TenantID: r.tenant, UserID: u, PeerID: r.peer(u), RoomID: r.id})
		events = append(events, ContactEvent{TenantID: r.tenant, UserID: r.peer(u), PeerID: u, RoomID: r.id})
	}
	return events, nil
}

func (s *SQLMessageStore) saveSingleContactMessage(ctx context.Context, m StoredMessage, actor, tenant string) (bool, error) {
	if m.FromID != actor || m.ID == "" || m.RoomID == "" || (m.TenantID != "" && m.TenantID != tenant) {
		return false, ErrContactRoom
	}
	old, err := s.readContactRoom(ctx, s.db, m.RoomID, actor, false)
	if err != nil {
		return false, err
	}
	ids := []string{actor}
	if old.kind == "direct" {
		ids = append(ids, old.members...)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	validUsers, err := s.lockAndValidateContactUsers(ctx, tx, tenant, ids...)
	if err != nil {
		return false, err
	}
	if !validUsers[actor] {
		return false, ErrContactRoom
	}

	r, existingFound, existingRoom, existingSender, blockedCount, err := s.readContactRoomSingleMsg(ctx, tx, m.RoomID, actor, m.ID, true)
	if err != nil {
		return false, err
	}
	if err = validateLockedContactRoom(r, old, actor, tenant, validUsers); err != nil {
		return false, err
	}

	// Cek duplikat / scope conflict LEBIH DULU sebelum allowContactDM & openContactDM (invarian P3).
	if existingFound {
		if existingRoom != m.RoomID || existingSender != actor {
			return false, ErrMessageScope
		}
		if err = tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}
	if strings.TrimSpace(m.Content) == "" && strings.TrimSpace(m.MediaURL) == "" {
		return false, ErrContactRestricted
	}
	if r.kind == "direct" && !r.self(actor) {
		if blockedCount > 0 {
			return false, ErrContactRestricted
		}
		if err = s.allowContactDMPrivacy(ctx, tx, r, actor, false); err != nil {
			return false, err
		}
	}
	// Changes roll back with the insert. Read evidence before inserting this message.
	events, err := s.openContactDM(ctx, tx, r, actor)
	if err != nil {
		return false, err
	}
	m.Timestamp = time.Now().UTC() // server cutoff ordering after account/room locks
	inserted, err := s.insertMessage(ctx, tx, m)
	if err != nil {
		return false, err
	}
	if !inserted {
		return false, ErrMessageScope
	} // concurrent ID collision rolls permissions back
	if err = tx.Commit(); err != nil {
		return false, err
	}
	s.notifyContact(events)
	return true, nil
}

func (s *SQLMessageStore) saveContactMessages(ctx context.Context, msgs []StoredMessage, sourceID string) ([]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if len(msgs) == 0 {
		return nil, ErrContactRoom
	}
	actor, tenant := msgs[0].FromID, msgs[0].TenantID
	// Legacy in-process repository signatures carry actor ID. Infer its tenant,
	// while transports supply an explicit authenticated tenant for strict matching.
	if tenant == "" {
		if err := s.db.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT tenant_id FROM users WHERE id=?`), actor).Scan(&tenant); err != nil {
			return nil, ErrContactRoom
		}
	}
	if len(msgs) == 1 && sourceID == "" {
		ins, err := s.saveSingleContactMessage(ctx, msgs[0], actor, tenant)
		if err != nil {
			return nil, err
		}
		return []bool{ins}, nil
	}
	rooms := map[string]*contactRoom{}
	for _, m := range msgs {
		if m.FromID != actor || m.ID == "" || m.RoomID == "" || (m.TenantID != "" && m.TenantID != tenant) {
			return nil, ErrContactRoom
		}
		r, err := s.readContactRoom(ctx, s.db, m.RoomID, actor, false)
		if err != nil {
			return nil, err
		}
		rooms[r.id] = r
	}
	// Source membership/deletion is also checked under the same room locks.
	sourceRoom := ""
	if sourceID != "" {
		if err := s.db.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT room_id FROM messages WHERE id=?`), sourceID).Scan(&sourceRoom); err != nil {
			return nil, ErrContactRoom
		}
		r, err := s.readContactRoom(ctx, s.db, sourceRoom, actor, false)
		if err != nil {
			return nil, err
		}
		rooms[r.id] = r
	}
	inserted := make([]bool, len(msgs))
	var events []ContactEvent
	err := s.contactRoomTx(ctx, rooms, actor, tenant, func(tx *sql.Tx, rs map[string]*contactRoom) error {
		if sourceID != "" {
			var visible int
			// Source must still be visible to the actor, respecting clear and per-user deletion.
			q := `SELECT COUNT(*) FROM messages m JOIN conversation_members cm ON cm.conversation_id=m.room_id AND cm.user_id=?
    WHERE m.id=? AND m.room_id=? AND COALESCE(m.is_deleted,FALSE)=FALSE
    AND (cm.cleared_at IS NULL OR m.created_at>cm.cleared_at)
    AND NOT EXISTS(SELECT 1 FROM json_each(COALESCE(m.deleted_for_users,'[]')) WHERE value=?)`
			if s.driverName == "postgres" {
				q = strings.Replace(q, `json_each(COALESCE(m.deleted_for_users,'[]')) WHERE value=?`, `jsonb_array_elements_text(COALESCE(m.deleted_for_users,'[]')::jsonb) AS deleted(value) WHERE value=?`, 1)
			}
			if err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, q), actor, sourceID, sourceRoom, actor).Scan(&visible); err != nil {
				return err
			}
			if visible != 1 {
				return ErrContactRoom
			}
		}
		for i, m := range msgs {
			r := rs[m.RoomID]
			var room, sender string
			err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT room_id,from_id FROM messages WHERE id=?`), m.ID).Scan(&room, &sender)
			if err == nil {
				if room != m.RoomID || sender != actor {
					return ErrMessageScope
				}
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if strings.TrimSpace(m.Content) == "" && strings.TrimSpace(m.MediaURL) == "" {
				return ErrContactRestricted
			}
			if err = s.allowContactDM(ctx, tx, r, actor, false); err != nil {
				return err
			}
			// Changes roll back with the insert. Read evidence before inserting this message.
			ev, err := s.openContactDM(ctx, tx, r, actor)
			if err != nil {
				return err
			}
			m.Timestamp = time.Now().UTC() // server cutoff ordering after account/room locks
			inserted[i], err = s.insertMessage(ctx, tx, m)
			if err != nil {
				return err
			}
			if !inserted[i] {
				return ErrMessageScope
			} // concurrent ID collision rolls permissions back
			events = append(events, ev...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notifyContact(events)
	return inserted, nil
}

func isTombstoneContactUser(id, username, password string) bool {
	tombstone := "deleted_" + strings.ReplaceAll(id, "-", "")
	if len(tombstone) > 60 {
		tombstone = tombstone[:60]
	}
	return username == tombstone && password == ""
}

func canSendContactTypingQuery(driverName string) string {
	return rebindQuery(driverName, `SELECT c.tenant_id, c.type, cm.user_id, cm.reply_permission,
       COALESCE(u.username, ''), COALESCE(u.password_hash, ''),
       CASE WHEN u.id IS NOT NULL THEN 1 ELSE 0 END,
       CASE WHEN c.type = 'direct' AND cm.user_id != ? THEN
         (SELECT COUNT(1) FROM user_connections uc
          WHERE uc.tenant_id = c.tenant_id AND uc.status = 'blocked'
            AND ((uc.requester_id = ? AND uc.receiver_id = cm.user_id)
              OR (uc.requester_id = cm.user_id AND uc.receiver_id = ?)))
       ELSE 0 END
FROM conversations c
JOIN conversation_members cm ON cm.conversation_id = c.id
LEFT JOIN users u ON u.id = cm.user_id AND u.tenant_id = c.tenant_id
WHERE c.id = ? AND (c.type = 'direct' OR cm.user_id = ?)
ORDER BY cm.user_id`)
}

// CanSendContactTyping performs a fresh, fail-closed single-query read-only check; it never opens permission or acquires row locks.
func (s *SQLMessageStore) CanSendContactTyping(ctx context.Context, tenant, room, actor string) bool {
	if !s.dmContactPolicy {
		return true
	}
	if tenant == "" || room == "" || actor == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, canSendContactTypingQuery(s.driverName), actor, actor, actor, room, actor)
	if err != nil {
		return false
	}
	defer rows.Close()

	r := &contactRoom{id: room, permissions: map[string]string{}}
	validUsers := map[string]bool{}
	blockedTotal := 0
	rowCount := 0
	for rows.Next() {
		var convTenant, convKind, uid, perm, username, passwordHash string
		var userExists, blocked int
		if err := rows.Scan(&convTenant, &convKind, &uid, &perm, &username, &passwordHash, &userExists, &blocked); err != nil {
			return false
		}
		if rowCount == 0 {
			r.tenant = convTenant
			r.kind = convKind
		}
		rowCount++
		r.members = append(r.members, uid)
		r.permissions[uid] = perm
		validUsers[uid] = userExists == 1 && !isTombstoneContactUser(uid, username, passwordHash)
		blockedTotal += blocked
	}
	if err := rows.Err(); err != nil || rowCount == 0 {
		return false
	}
	if r.tenant != tenant || !r.has(actor) || !validUsers[actor] {
		return false
	}
	if r.kind == "group" {
		return true
	}
	if r.kind != "direct" {
		return false
	}
	if len(r.members) != 2 && !r.self(actor) {
		return false
	}
	for _, u := range r.members {
		if !validUsers[u] {
			return false
		}
		switch r.permissions[u] {
		case "unopened", "allowed", "revoked":
		default:
			return false
		}
	}
	if r.self(actor) {
		return true
	}
	if blockedTotal > 0 {
		return false
	}
	return r.permissions[r.peer(actor)] == "allowed"
}

func (s *SQLMessageStore) RevokeReplyPermission(ctx context.Context, tenant, room, actor string) error {
	if !s.dmContactPolicy {
		return ErrContactUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.readContactRoom(ctx, s.db, room, actor, false)
	if err != nil {
		return err
	}
	var events []ContactEvent
	err = s.contactRoomTx(ctx, map[string]*contactRoom{room: r}, actor, tenant, func(tx *sql.Tx, rs map[string]*contactRoom) error {
		r := rs[room]
		if r.kind != "direct" || r.self(actor) {
			return ErrContactRoom
		}
		if r.permissions[actor] == "revoked" {
			return nil
		}
		res, e := tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE conversation_members SET reply_permission='revoked' WHERE conversation_id=? AND user_id=?`), room, actor)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrContactRoom
		}
		events = []ContactEvent{{TenantID: tenant, UserID: actor, PeerID: r.peer(actor), RoomID: room}, {TenantID: tenant, UserID: r.peer(actor), PeerID: actor, RoomID: room}}
		return nil
	})
	if err == nil {
		s.notifyContact(events)
	}
	return err
}

// ClearOwnConversation only changes the owner's history cutoff, never reply_permission.
func (s *SQLMessageStore) ClearOwnConversation(ctx context.Context, tenant, room, actor string) error {
	if !s.dmContactPolicy {
		return ErrContactUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = LockContactUsers(ctx, tx, s.driverName, tenant, actor); err != nil {
		return err
	}
	var n int
	if err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM conversation_members cm JOIN conversations c ON c.id=cm.conversation_id JOIN users u ON u.id=cm.user_id WHERE c.id=? AND cm.user_id=? AND c.tenant_id=? AND u.tenant_id=?`), room, actor, tenant, tenant).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrContactRoom
	}
	// Lock the room after account locks, matching send/revoke/block order.
	var id string
	q := `SELECT id FROM conversations WHERE id=?`
	if s.driverName == "postgres" {
		q += ` FOR UPDATE`
	}
	if err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, q), room).Scan(&id); err != nil {
		return err
	}
	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE conversation_members SET cleared_at=? WHERE conversation_id=? AND user_id=?`), now, room, actor)
	if err != nil {
		return err
	}
	n64, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n64 != 1 {
		return ErrContactRoom
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.notifyContact([]ContactEvent{{TenantID: tenant, UserID: actor, RoomID: room, ClearedAt: now}})
	return nil
}
