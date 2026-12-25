package infra

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/game"
	"github.com/google/uuid"
)

// SQLRepository mengimplementasikan game.Repository dengan database SQL (PostgreSQL & SQLite).
type SQLRepository struct {
	db                  *sql.DB
	driverName          string
	followRelationships bool
}

// NewSQLRepository membuat instance baru SQLRepository.
func NewSQLRepository(db *sql.DB, driverName string) *SQLRepository {
	return &SQLRepository{db: db, driverName: driverName}
}

// NewFollowSQLRepository selects mutual follow pairs. Application cutover is P7;
// the legacy constructor remains active until all contact enforcement is ready.
func NewFollowSQLRepository(db *sql.DB, driverName string) *SQLRepository {
	return &SQLRepository{db: db, driverName: driverName, followRelationships: true}
}

var _ game.Repository = (*SQLRepository)(nil)

// q mengubah placeholder ? menjadi $n untuk PostgreSQL.
func (r *SQLRepository) q(query string) string {
	if r.driverName != "postgres" {
		return query
	}
	var b strings.Builder
	n := 0
	for _, c := range query {
		if c == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

// ─── Puzzle ──────────────────────────────────────────────────────────────────

func (r *SQLRepository) GetPuzzle(ctx context.Context, date string) (*game.Puzzle, error) {
	var (
		p                 game.Puzzle
		regionsJS, solnJS string
	)
	err := r.db.QueryRowContext(ctx, r.q(
		`SELECT puzzle_date, size, regions, solution, seed FROM game_puzzles WHERE puzzle_date = ?`), date,
	).Scan(&p.Date, &p.Size, &regionsJS, &solnJS, &p.Seed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, game.ErrPuzzleNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(regionsJS), &p.Regions); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(solnJS), &p.Solution); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SQLRepository) SavePuzzle(ctx context.Context, p *game.Puzzle) error {
	regions, err := json.Marshal(p.Regions)
	if err != nil {
		return err
	}
	soln, err := json.Marshal(p.Solution)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.q(`INSERT INTO game_puzzles
		(puzzle_date, size, regions, solution, seed, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (puzzle_date) DO NOTHING`),
		p.Date, p.Size, string(regions), string(soln), p.Seed, time.Now().UTC())
	return err
}

// ─── Percobaan ───────────────────────────────────────────────────────────────

func (r *SQLRepository) GetAttempt(ctx context.Context, tenantID, userID, date string) (*game.Attempt, error) {
	var (
		a        game.Attempt
		solvedAt sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, r.q(`SELECT puzzle_date, started_at, solved_at, duration_ms, mistakes, status
		FROM game_attempts WHERE tenant_id = ? AND user_id = ? AND puzzle_date = ?`), tenantID, userID, date,
	).Scan(&a.PuzzleDate, &a.StartedAt, &solvedAt, &a.DurationMs, &a.Mistakes, &a.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, game.ErrAttemptNotFound
	}
	if err != nil {
		return nil, err
	}
	a.TenantID, a.UserID = tenantID, userID
	a.StartedAt = a.StartedAt.UTC()
	if solvedAt.Valid {
		t := solvedAt.Time.UTC()
		a.SolvedAt = &t
	}
	return &a, nil
}

func (r *SQLRepository) CreateAttempt(ctx context.Context, a *game.Attempt) (bool, error) {
	res, err := r.db.ExecContext(ctx, r.q(`INSERT INTO game_attempts
		(tenant_id, user_id, puzzle_date, started_at, duration_ms, mistakes, status) VALUES (?, ?, ?, ?, 0, 0, ?)
		ON CONFLICT (tenant_id, user_id, puzzle_date) DO NOTHING`),
		a.TenantID, a.UserID, a.PuzzleDate, a.StartedAt.UTC(), game.StatusPlaying)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *SQLRepository) CompleteAttempt(ctx context.Context, tenantID, userID, date string, solvedAt time.Time, durationMs int64, status string) (bool, error) {
	res, err := r.db.ExecContext(ctx, r.q(`UPDATE game_attempts SET solved_at = ?, duration_ms = ?, status = ?
		WHERE tenant_id = ? AND user_id = ? AND puzzle_date = ? AND status = ?`),
		solvedAt.UTC(), durationMs, status, tenantID, userID, date, game.StatusPlaying)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *SQLRepository) AddMistake(ctx context.Context, tenantID, userID, date string) error {
	_, err := r.db.ExecContext(ctx, r.q(`UPDATE game_attempts SET mistakes = mistakes + 1
		WHERE tenant_id = ? AND user_id = ? AND puzzle_date = ? AND status = ?`),
		tenantID, userID, date, game.StatusPlaying)
	return err
}

// ─── Streak ──────────────────────────────────────────────────────────────────

func (r *SQLRepository) GetStreak(ctx context.Context, tenantID, userID string) (*game.Streak, error) {
	s := game.Streak{TenantID: tenantID, UserID: userID}
	err := r.db.QueryRowContext(ctx, r.q(`SELECT current_streak, best_streak, last_solved_date, freezes_available, freeze_week
		FROM game_streaks WHERE tenant_id = ? AND user_id = ?`), tenantID, userID,
	).Scan(&s.Current, &s.Best, &s.LastSolvedDate, &s.FreezesAvailable, &s.FreezeWeek)
	if errors.Is(err, sql.ErrNoRows) {
		return &s, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SQLRepository) SaveStreak(ctx context.Context, s *game.Streak) error {
	_, err := r.db.ExecContext(ctx, r.q(`INSERT INTO game_streaks
		(tenant_id, user_id, current_streak, best_streak, last_solved_date, freezes_available, freeze_week)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET
			current_streak = excluded.current_streak,
			best_streak = excluded.best_streak,
			last_solved_date = excluded.last_solved_date,
			freezes_available = excluded.freezes_available,
			freeze_week = excluded.freeze_week`),
		s.TenantID, s.UserID, s.Current, s.Best, s.LastSolvedDate, s.FreezesAvailable, s.FreezeWeek)
	return err
}

// ─── Pengaturan ──────────────────────────────────────────────────────────────

func (r *SQLRepository) GetSettings(ctx context.Context, tenantID, userID string) (*game.Settings, error) {
	s := game.Settings{TenantID: tenantID, UserID: userID}
	var changed sql.NullTime
	err := r.db.QueryRowContext(ctx, r.q(`SELECT leaderboard_public, reminder_enabled, hide_from_social, tz, tz_changed_at
		FROM game_settings WHERE tenant_id = ? AND user_id = ?`), tenantID, userID,
	).Scan(&s.LeaderboardPublic, &s.ReminderEnabled, &s.HideFromSocial, &s.Timezone, &changed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if changed.Valid {
		s.TimezoneChangedAt = changed.Time.UTC()
	}
	return &s, nil
}

func (r *SQLRepository) SaveSettings(ctx context.Context, s *game.Settings) error {
	var changed any
	if !s.TimezoneChangedAt.IsZero() {
		changed = s.TimezoneChangedAt.UTC()
	}
	_, err := r.db.ExecContext(ctx, r.q(`INSERT INTO game_settings
		(tenant_id, user_id, leaderboard_public, reminder_enabled, hide_from_social, tz, tz_changed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET
			leaderboard_public = excluded.leaderboard_public,
			reminder_enabled = excluded.reminder_enabled,
			hide_from_social = excluded.hide_from_social,
			tz = excluded.tz,
			tz_changed_at = excluded.tz_changed_at`),
		s.TenantID, s.UserID, s.LeaderboardPublic, s.ReminderEnabled, s.HideFromSocial, s.Timezone, changed)
	return err
}

// ─── Papan skor ──────────────────────────────────────────────────────────────

func (r *SQLRepository) IsGroupMember(ctx context.Context, tenantID, groupID, userID string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, r.q(`SELECT COUNT(1) FROM conversation_members cm
		JOIN conversations c ON c.id = cm.conversation_id
		WHERE cm.conversation_id = ? AND cm.user_id = ? AND c.tenant_id = ?`), groupID, userID, tenantID).Scan(&n)
	return n > 0, err
}

func (r *SQLRepository) ListBoard(ctx context.Context, q game.BoardQuery) ([]game.BoardEntry, error) {
	// Anggota papan: teman accepted (+ pemanggil) atau anggota grup.
	var membership string
	hideSocial := "" // penyaring "sembunyikan dari teman dan grup": hanya papan Teman/Grup, pemanggil selalu melihat barisnya sendiri
	var hideArgs []any
	args := []any{q.TenantID, q.From, q.To}
	switch q.Scope {
	case game.ScopeFriends:
		membership = `(a.user_id = ? OR a.user_id IN (
			SELECT CASE WHEN c.requester_id = ? THEN c.receiver_id ELSE c.requester_id END
			FROM user_connections c
			WHERE c.tenant_id = ? AND c.status = 'accepted' AND (c.requester_id = ? OR c.receiver_id = ?)))`
		args = append(args, q.UserID, q.UserID, q.TenantID, q.UserID, q.UserID)
		if r.followRelationships {
			membership = `(a.user_id = ? OR a.user_id IN (
				SELECT f.followee_id FROM user_follows f
				JOIN user_follows reverse ON reverse.tenant_id=f.tenant_id AND reverse.follower_id=f.followee_id AND reverse.followee_id=f.follower_id AND reverse.status='accepted'
				WHERE f.tenant_id=? AND f.follower_id=? AND f.status='accepted'))`
			args = args[:3]
			args = append(args, q.UserID, q.TenantID, q.UserID)
		}
	case game.ScopeGroup:
		membership = `(a.user_id IN (SELECT cm.user_id FROM conversation_members cm WHERE cm.conversation_id = ?))`
		args = append(args, q.GroupID)
	case game.ScopePublic:
		membership = `(a.user_id IN (SELECT s.user_id FROM game_settings s WHERE s.tenant_id = ? AND s.leaderboard_public = ?)
			AND a.user_id NOT IN (SELECT h.user_id FROM game_board_hides h WHERE h.tenant_id = ?))`
		args = append(args, q.TenantID, true, q.TenantID)
	default:
		return nil, game.ErrInvalidBoard
	}
	if q.Scope == game.ScopeFriends || q.Scope == game.ScopeGroup {
		hideSocial = `AND (a.user_id = ? OR a.user_id NOT IN (
			SELECT h.user_id FROM game_settings h WHERE h.tenant_id = ? AND h.hide_from_social = ?))`
		hideArgs = []any{q.UserID, q.TenantID, true}
	}

	order := `total_ms ASC`
	if q.Period == game.PeriodWeek {
		order = `solved_days DESC, total_ms ASC`
	}
	limit := q.Limit
	if limit <= 0 || limit > game.BoardLimit {
		limit = game.BoardLimit
	}

	query := `SELECT a.user_id, COALESCE(u.username, ''), COALESCE(u.display_name, ''), COALESCE(u.avatar_url, ''),
			COUNT(1) AS solved_days, CAST(SUM(a.duration_ms) AS BIGINT) AS total_ms
		FROM game_attempts a
		JOIN users u ON u.id = a.user_id AND u.tenant_id=a.tenant_id
		WHERE a.tenant_id = ? AND a.puzzle_date >= ? AND a.puzzle_date <= ? AND a.status = 'solved'
		  AND ` + membership + `
		  ` + hideSocial + `
		  AND NOT EXISTS (
			SELECT 1 FROM user_connections b
			WHERE b.tenant_id = a.tenant_id AND b.status = 'blocked'
			  AND ((b.requester_id = ? AND b.receiver_id = a.user_id) OR (b.receiver_id = ? AND b.requester_id = a.user_id)))
		GROUP BY a.user_id, u.username, u.display_name, u.avatar_url
		ORDER BY ` + order + `, MIN(a.solved_at) ASC, a.user_id ASC
		LIMIT ` + strconv.Itoa(limit)
	args = append(args, hideArgs...)
	args = append(args, q.UserID, q.UserID)

	rows, err := r.db.QueryContext(ctx, r.q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []game.BoardEntry
	for rows.Next() {
		var e game.BoardEntry
		if err := rows.Scan(&e.UserID, &e.Username, &e.DisplayName, &e.AvatarURL, &e.SolvedDays, &e.DurationMs); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ─── Moderasi papan publik ───────────────────────────────────────────────────

func (r *SQLRepository) IsBoardHidden(ctx context.Context, tenantID, userID string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, r.q(`SELECT COUNT(1) FROM game_board_hides WHERE tenant_id = ? AND user_id = ?`), tenantID, userID).Scan(&n)
	return n > 0, err
}

func (r *SQLRepository) SetBoardHidden(ctx context.Context, tenantID, userID, actorID string, hidden bool, note string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	action := "show"
	if hidden {
		action = "hide"
		if _, err := tx.ExecContext(ctx, r.q(`INSERT INTO game_board_hides (tenant_id, user_id, actor_id, note, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET actor_id = excluded.actor_id, note = excluded.note, created_at = excluded.created_at`),
			tenantID, userID, actorID, note, now); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, r.q(`DELETE FROM game_board_hides WHERE tenant_id = ? AND user_id = ?`), tenantID, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.q(`INSERT INTO game_board_audit (id, tenant_id, user_id, actor_id, action, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), uuid.New().String(), tenantID, userID, actorID, action, note, now); err != nil {
		return err
	}
	return tx.Commit()
}
