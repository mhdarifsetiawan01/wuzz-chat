package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	LiveStageRequested = "requested"
	LiveStageInvited   = "invited"
	LiveStageOnStage   = "on_stage"
	LiveStageRemoved   = "removed"
)

// LiveStageParticipant merepresentasikan status permintaan/tamu naik panggung pada sesi Live.
type LiveStageParticipant struct {
	LiveID        string    `json:"live_id"`
	UserID        string    `json:"user_id"`
	State         string    `json:"state"`
	IsMutedByHost bool      `json:"is_muted_by_host"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (s *LiveStore) ListStageParticipants(ctx context.Context, liveID string) ([]LiveStageParticipant, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT live_id, user_id, state, is_muted_by_host, updated_at
		FROM live_stage_participants
		WHERE live_id = ? AND state != 'removed'
		ORDER BY updated_at ASC`), liveID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LiveStageParticipant, 0)
	for rows.Next() {
		var p LiveStageParticipant
		if err := rows.Scan(&p.LiveID, &p.UserID, &p.State, &p.IsMutedByHost, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *LiveStore) GetStageParticipant(ctx context.Context, liveID, userID string) (*LiveStageParticipant, error) {
	var p LiveStageParticipant
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT live_id, user_id, state, is_muted_by_host, updated_at
		FROM live_stage_participants
		WHERE live_id = ? AND user_id = ?`), liveID, userID).Scan(
		&p.LiveID, &p.UserID, &p.State, &p.IsMutedByHost, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *LiveStore) IsUserOnStage(ctx context.Context, liveID, userID string) (bool, error) {
	p, err := s.GetStageParticipant(ctx, liveID, userID)
	if err != nil || p == nil {
		return false, err
	}
	return p.State == LiveStageOnStage, nil
}

func (s *LiveStore) CountOnStage(ctx context.Context, liveID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM live_stage_participants
		WHERE live_id = ? AND state = 'on_stage'`), liveID).Scan(&n)
	return n, err
}

func (s *LiveStore) UpsertStageParticipant(ctx context.Context, liveID, userID, state string, muted bool) (*LiveStageParticipant, error) {
	now := s.now()
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO live_stage_participants (live_id, user_id, state, is_muted_by_host, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (live_id, user_id) DO UPDATE SET
			state = excluded.state,
			is_muted_by_host = excluded.is_muted_by_host,
			updated_at = excluded.updated_at`),
		liveID, userID, state, muted, now)
	if err != nil {
		return nil, err
	}
	return &LiveStageParticipant{
		LiveID:        liveID,
		UserID:        userID,
		State:         state,
		IsMutedByHost: muted,
		UpdatedAt:     now,
	}, nil
}

// ApproveStageParticipantAtomic mempromosikan tamu ke status 'on_stage' selama jumlah on_stage < maxGuests.
func (s *LiveStore) ApproveStageParticipantAtomic(ctx context.Context, liveID, userID string, maxGuests int) (*LiveStageParticipant, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Kunci baris sesi pada Postgres agar dua approval paralel tidak melewati maxGuests.
	var status string
	if s.driverName == "postgres" {
		err = tx.QueryRowContext(ctx, s.q(`SELECT status FROM live_sessions WHERE id = ? FOR UPDATE`), liveID).Scan(&status)
	} else {
		err = tx.QueryRowContext(ctx, s.q(`SELECT status FROM live_sessions WHERE id = ?`), liveID).Scan(&status)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != LiveStatusLive {
		return nil, ErrLiveNotActive
	}

	var currentOnStage int
	if err := tx.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM live_stage_participants
		WHERE live_id = ? AND state = 'on_stage' AND user_id != ?`), liveID, userID).Scan(&currentOnStage); err != nil {
		return nil, err
	}
	if maxGuests <= 0 || currentOnStage >= maxGuests {
		return nil, ErrLiveStageFull
	}

	now := s.now()
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO live_stage_participants (live_id, user_id, state, is_muted_by_host, updated_at)
		VALUES (?, ?, ?, FALSE, ?)
		ON CONFLICT (live_id, user_id) DO UPDATE SET
			state = excluded.state,
			is_muted_by_host = FALSE,
			updated_at = excluded.updated_at`),
		liveID, userID, LiveStageOnStage, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LiveStageParticipant{
		LiveID:        liveID,
		UserID:        userID,
		State:         LiveStageOnStage,
		IsMutedByHost: false,
		UpdatedAt:     now,
	}, nil
}

// ResetStageParticipants membersihkan seluruh status tamu panggung saat sesi dijeda atau diakhiri.
func (s *LiveStore) ResetStageParticipants(ctx context.Context, liveID string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE live_stage_participants
		SET state = ?, is_muted_by_host = FALSE, updated_at = ?
		WHERE live_id = ? AND state != ?`),
		LiveStageRemoved, s.now(), liveID, LiveStageRemoved)
	return err
}

// SetSessionBan mencatat moderasi penonton (kick atau mute_chat) dalam satu sesi Live.
func (s *LiveStore) SetSessionBan(ctx context.Context, liveID, userID, banType, bannedBy string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO live_session_bans (live_id, user_id, ban_type, banned_by, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (live_id, user_id) DO UPDATE SET
			ban_type = excluded.ban_type,
			banned_by = excluded.banned_by,
			created_at = excluded.created_at`),
		liveID, userID, banType, bannedBy, s.now())
	return err
}

// RemoveSessionBan mencabut jenis pembatasan tertentu (mis. unmute_chat tanpa menghapus kick).
func (s *LiveStore) RemoveSessionBan(ctx context.Context, liveID, userID, banType string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		DELETE FROM live_session_bans
		WHERE live_id = ? AND user_id = ? AND ban_type = ?`),
		liveID, userID, banType)
	return err
}
