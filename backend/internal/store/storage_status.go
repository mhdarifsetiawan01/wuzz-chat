package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (s *SQLMessageStore) migrateStorageStatus() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	queries := []string{
		`CREATE TABLE IF NOT EXISTS media_purge_failures (
			id VARCHAR(36) PRIMARY KEY,
			attempts INT NOT NULL,
			category VARCHAR(32) NOT NULL,
			failed_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_media_purge_failures_time ON media_purge_failures(failed_at);`,
		`CREATE TABLE IF NOT EXISTS media_bucket_usage_daily (
			bucket_scope VARCHAR(64) NOT NULL,
			sample_day VARCHAR(10) NOT NULL,
			collected_at TIMESTAMP NOT NULL,
			used_bytes BIGINT NOT NULL,
			object_count BIGINT NOT NULL,
			PRIMARY KEY (bucket_scope, sample_day)
		);`,
	}
	if s.driverName == "postgres" {
		queries = append(queries,
			`ALTER TABLE media_purge_failures ENABLE ROW LEVEL SECURITY`,
			`ALTER TABLE media_bucket_usage_daily ENABLE ROW LEVEL SECURITY`,
			`REVOKE ALL ON media_purge_failures, media_bucket_usage_daily FROM PUBLIC`,
			`DO $$
			DECLARE api_role text;
			BEGIN
				FOR api_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated', 'service_role') LOOP
					EXECUTE format('REVOKE ALL ON media_purge_failures, media_bucket_usage_daily FROM %I', api_role);
				END LOOP;
			END $$`,
		)
	}
	for _, query := range queries {
		if _, err := tx.Exec(query); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type PurgeFailure struct {
	ID       string    `json:"id"`
	Attempts int       `json:"attempts"`
	Category string    `json:"category"`
	FailedAt time.Time `json:"failed_at"`
}

type PurgeStatus struct {
	Waiting      int64          `json:"waiting"`
	Retrying     int64          `json:"retrying"`
	Failed       int64          `json:"failed_last_30_days"`
	NextAttempt  *time.Time     `json:"next_attempt_at,omitempty"`
	RecentFailed []PurgeFailure `json:"recent_failures"`
}

func (q *SQLMediaPurgeQueue) Status(ctx context.Context, now time.Time) (*PurgeStatus, error) {
	status := &PurgeStatus{RecentFailed: []PurgeFailure{}}
	if err := q.db.QueryRowContext(ctx, `SELECT
		COUNT(CASE WHEN attempts = 0 THEN 1 END),
		COUNT(CASE WHEN attempts > 0 THEN 1 END)
		FROM media_purge_queue`).Scan(&status.Waiting, &status.Retrying); err != nil {
		return nil, err
	}
	if err := q.db.QueryRowContext(ctx, `SELECT next_attempt_at FROM media_purge_queue
		ORDER BY next_attempt_at LIMIT 1`).Scan(&status.NextAttempt); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, q.rebind(`SELECT id, attempts, category, failed_at, COUNT(*) OVER ()
		FROM media_purge_failures WHERE failed_at >= ? ORDER BY failed_at DESC, id DESC LIMIT 50`), now.AddDate(0, 0, -30))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var row PurgeFailure
		if err := rows.Scan(&row.ID, &row.Attempts, &row.Category, &row.FailedAt, &status.Failed); err != nil {
			return nil, err
		}
		status.RecentFailed = append(status.RecentFailed, row)
	}
	return status, rows.Err()
}

type BucketUsageSample struct {
	CollectedAt time.Time `json:"collected_at"`
	UsedBytes   int64     `json:"used_bytes"`
	ObjectCount int64     `json:"object_count"`
}

func (q *SQLMediaPurgeQueue) BucketHistory(ctx context.Context, scope string) ([]BucketUsageSample, error) {
	rows, err := q.db.QueryContext(ctx, q.rebind(`SELECT collected_at, used_bytes, object_count
		FROM media_bucket_usage_daily WHERE bucket_scope = ? ORDER BY sample_day DESC LIMIT 30`), scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := make([]BucketUsageSample, 0, 30)
	for rows.Next() {
		var point BucketUsageSample
		if err := rows.Scan(&point.CollectedAt, &point.UsedBytes, &point.ObjectCount); err != nil {
			return nil, err
		}
		history = append(history, point)
	}
	return history, rows.Err()
}

func (q *SQLMediaPurgeQueue) HasBucketSample(ctx context.Context, scope string, day time.Time) (bool, error) {
	var found bool
	err := q.db.QueryRowContext(ctx, q.rebind(`SELECT EXISTS(SELECT 1 FROM media_bucket_usage_daily WHERE bucket_scope = ? AND sample_day = ?)`),
		scope, day.Format(time.DateOnly)).Scan(&found)
	return found, err
}

func (q *SQLMediaPurgeQueue) SaveBucketSample(ctx context.Context, scope string, day time.Time, sample BucketUsageSample) error {
	_, err := q.db.ExecContext(ctx, q.rebind(`INSERT INTO media_bucket_usage_daily
		(bucket_scope, sample_day, collected_at, used_bytes, object_count) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`),
		scope, day.Format(time.DateOnly), sample.CollectedAt, sample.UsedBytes, sample.ObjectCount)
	return err
}

func (q *SQLMediaPurgeQueue) TrimStorageHistory(ctx context.Context, now time.Time) error {
	if _, err := q.db.ExecContext(ctx, q.rebind(`DELETE FROM media_purge_failures WHERE failed_at < ?`), now.AddDate(0, 0, -30)); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, q.rebind(`DELETE FROM media_bucket_usage_daily WHERE sample_day < ?`), now.AddDate(0, 0, -29).Format(time.DateOnly))
	return err
}
