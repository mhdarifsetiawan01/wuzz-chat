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

// Discovery supplies lock IDs only. All authority is re-read inside the tx,
// after sorted account locks and then sorted room locks. Never trust a room ID prefix.
func (s *SQLMessageStore) readContactRoom(ctx context.Context, db contactQuery, id string, lock bool) (*contactRoom, error) {
	r := &contactRoom{id: id, permissions: map[string]string{}}
	q := `SELECT tenant_id,type FROM conversations WHERE id=?`
	if lock && s.driverName == "postgres" {
		q += ` FOR UPDATE`
	}
	if err := db.QueryRowContext(ctx, rebindQuery(s.driverName, q), id).Scan(&r.tenant, &r.kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrContactRoom
		}
		return nil, err
	}
	rows, err := db.QueryContext(ctx, rebindQuery(s.driverName, `SELECT user_id,reply_permission FROM conversation_members WHERE conversation_id=? ORDER BY user_id`), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u, p string
		if err := rows.Scan(&u, &p); err != nil {
			return nil, err
		}
		r.members = append(r.members, u)
		r.permissions[u] = p
	}
	return r, rows.Err()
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
	if err = LockContactUsers(ctx, tx, s.driverName, tenant, ids...); err != nil {
		return err
	}
	valid, err := s.validContactUser(ctx, tx, tenant, actor)
	if err != nil {
		return err
	}
	if !valid {
		return ErrContactRoom
	}
	current := map[string]*contactRoom{}
	for _, id := range roomIDs {
		r, e := s.readContactRoom(ctx, tx, id, true)
		if e != nil {
			return e
		}
		old := rooms[id]
		if r.tenant != tenant || !r.has(actor) || r.kind != old.kind || strings.Join(r.members, "\x00") != strings.Join(old.members, "\x00") {
			return ErrContactRoom
		}
		if r.kind == "direct" {
			if len(r.members) != 2 && !r.self(actor) {
				return ErrContactRoom
			}
			for _, u := range r.members {
				valid, e := s.validContactUser(ctx, tx, tenant, u)
				if e != nil {
					return e
				}
				if !valid {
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
		current[id] = r
	}
	if err = fn(tx, current); err != nil {
		return err
	}
	return tx.Commit()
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
	if r.permissions[peer] == "allowed" {
		return nil
	}
	// Typing cannot initiate contact, even when a first message would be allowed.
	if typing {
		return ErrContactRestricted
	}
	var rule sql.NullString
	if err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT dm_privacy FROM users WHERE tenant_id=? AND id=?`), r.tenant, peer).Scan(&rule); err != nil {
		return err
	}
	if !rule.Valid || (rule.String != "everyone" && rule.String != "friends" && rule.String != "followers") {
		return ErrContactUnavailable
	}
	var outgoing, incoming int
	err = tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT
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

func (s *SQLMessageStore) openContactDM(ctx context.Context, tx *sql.Tx, r *contactRoom, actor string) ([]ContactEvent, error) {
	if r.kind != "direct" || r.self(actor) {
		return nil, nil
	}
	// Only a truly empty, never-decided room opens both directions. Deleted,
	// cleared and system/call history never reset a revoked decision.
	var evidence int
	err := tx.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT COUNT(*) FROM messages WHERE room_id=? AND from_id IN (?,?)`), r.id, actor, r.peer(actor)).Scan(&evidence)
	if err != nil {
		return nil, err
	}
	targets := []string{actor}
	if evidence == 0 && r.permissions[actor] == "unopened" && r.permissions[r.peer(actor)] == "unopened" {
		targets = append(targets, r.peer(actor))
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
	rooms := map[string]*contactRoom{}
	for _, m := range msgs {
		if m.FromID != actor || m.ID == "" || m.RoomID == "" || (m.TenantID != "" && m.TenantID != tenant) {
			return nil, ErrContactRoom
		}
		r, err := s.readContactRoom(ctx, s.db, m.RoomID, false)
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
		r, err := s.readContactRoom(ctx, s.db, sourceRoom, false)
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

// CanSendContactTyping performs a fresh, fail-closed check; it never opens permission.
func (s *SQLMessageStore) CanSendContactTyping(ctx context.Context, tenant, room, actor string) bool {
	if !s.dmContactPolicy {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r, err := s.readContactRoom(ctx, s.db, room, false)
	if err != nil {
		return false
	}
	return s.contactRoomTx(ctx, map[string]*contactRoom{room: r}, actor, tenant, func(tx *sql.Tx, rs map[string]*contactRoom) error {
		return s.allowContactDM(ctx, tx, rs[room], actor, true)
	}) == nil
}

func (s *SQLMessageStore) RevokeReplyPermission(ctx context.Context, tenant, room, actor string) error {
	if !s.dmContactPolicy {
		return ErrContactUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.readContactRoom(ctx, s.db, room, false)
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
