package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MediaPurgeQueue adalah antrean penghapusan berkas fisik yang tidak lagi punya baris pesan
// (mis. sisa akun yang dihapus), sehingga tak terjangkau GetExpiredMediaMessages.
type MediaPurgeQueue interface {
	// ClaimDue mengambil paling banyak limit berkas yang sudah waktunya dicoba hapus.
	ClaimDue(ctx context.Context, limit int) ([]string, error)
	// Schedule menjadwalkan penghapusan yang belum dicoba.
	Schedule(ctx context.Context, mediaURL string) error
	// Enqueue memasukkan berkas yang gagal dihapus oleh PurgeWorker agar dicoba ulang dengan jeda bertambah
	// (percobaan pertama sudah terjadi, jadi percobaan ulang pertama dijadwalkan 1 jam lagi). Idempoten.
	Enqueue(ctx context.Context, mediaURL string) error
	// Complete membuang berkas dari antrean (sudah terhapus).
	Complete(ctx context.Context, mediaURL string) error
	// Fail menjadwalkan percobaan ulang dengan jeda bertambah; setelah maxAttempts berkas dibuang dari antrean
	// dan dicatat sebagai kegagalan permanen dalam transaksi yang sama.
	Fail(ctx context.Context, mediaURL string, maxAttempts int, category string) (gaveUp bool, err error)
}

// SQLMediaPurgeQueue adalah implementasi MediaPurgeQueue untuk SQLite & PostgreSQL.
type SQLMediaPurgeQueue struct {
	db         *sql.DB
	driverName string
}

// NewSQLMediaPurgeQueue membuat antrean; tabelnya dibuat oleh migrasi SQLMessageStore.
func NewSQLMediaPurgeQueue(db *sql.DB, driverName string) *SQLMediaPurgeQueue {
	return &SQLMediaPurgeQueue{db: db, driverName: driverName}
}

func (q *SQLMediaPurgeQueue) rebind(query string) string {
	if q.driverName != "postgres" {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (q *SQLMediaPurgeQueue) ClaimDue(ctx context.Context, limit int) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, q.rebind(`SELECT media_url FROM media_purge_queue WHERE next_attempt_at <= ? ORDER BY next_attempt_at LIMIT ?`), time.Now().UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca antrean hapus media: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (q *SQLMediaPurgeQueue) Schedule(ctx context.Context, mediaURL string) error {
	return q.schedule(ctx, mediaURL, 0)
}

func (q *SQLMediaPurgeQueue) Enqueue(ctx context.Context, mediaURL string) error {
	return q.schedule(ctx, mediaURL, 1)
}

func (q *SQLMediaPurgeQueue) schedule(ctx context.Context, mediaURL string, attempts int) error {
	if mediaURL == "" {
		return nil
	}
	now := time.Now().UTC()
	_, err := q.db.ExecContext(ctx, q.rebind(`INSERT INTO media_purge_queue (media_url, attempts, next_attempt_at, created_at) VALUES (?, ?, ?, ?) ON CONFLICT(media_url) DO NOTHING`),
		mediaURL, attempts, now.Add(time.Hour), now)
	return err
}

func (q *SQLMediaPurgeQueue) Complete(ctx context.Context, mediaURL string) error {
	_, err := q.db.ExecContext(ctx, q.rebind(`DELETE FROM media_purge_queue WHERE media_url = ?`), mediaURL)
	return err
}

func (q *SQLMediaPurgeQueue) Fail(ctx context.Context, mediaURL string, maxAttempts int, category string) (bool, error) {
	var attempts int
	if err := q.db.QueryRowContext(ctx, q.rebind(`SELECT attempts FROM media_purge_queue WHERE media_url = ?`), mediaURL).Scan(&attempts); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	next := attempts + 1
	now := time.Now().UTC()
	if next >= maxAttempts {
		tx, err := q.db.BeginTx(ctx, nil)
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, q.rebind(`DELETE FROM media_purge_queue WHERE media_url = ? AND attempts = ?`), mediaURL, attempts)
		if err != nil {
			return false, err
		}
		removed, err := result.RowsAffected()
		if err != nil || removed == 0 {
			return false, err
		}
		switch category {
		case "timeout", "permission", "provider_unavailable":
		default:
			category = "delete_failed"
		}
		if _, err := tx.ExecContext(ctx, q.rebind(`INSERT INTO media_purge_failures (id, attempts, category, failed_at) VALUES (?, ?, ?, ?)`),
			uuid.NewString(), next, category, now); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	// Jeda eksponensial 1, 2, 4, 8, 16, lalu 24 jam.
	delay := 24 * time.Hour
	if next <= 5 {
		delay = time.Hour << (next - 1)
	}
	_, err := q.db.ExecContext(ctx, q.rebind(`UPDATE media_purge_queue SET attempts = ?, next_attempt_at = ? WHERE media_url = ? AND attempts = ?`),
		next, now.Add(delay), mediaURL, attempts)
	return false, err
}
