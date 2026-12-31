package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/lib/pq"
)

// No HTTP client or service key. Compare only the operator's configured origin
// and bucket with metadata in the same database as the feed.
type legacySource struct{ base, bucket string }

func legacyConfig(origin, bucket string) (legacySource, bool) {
	origin = strings.TrimRight(origin, "/")
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || origin != "https://"+u.Host {
		return legacySource{}, false
	}
	if bucket == "" {
		bucket = "chat-media"
	}
	if strings.ContainsAny(bucket, "/?#%\\ ") || bucket == "." || bucket == ".." {
		return legacySource{}, false
	}
	return legacySource{origin + "/storage/v1/object/public/" + bucket, bucket}, true
}

func (s legacySource) KeyFromURL(raw string) (string, bool) {
	key, ok := strings.CutPrefix(raw, s.base+"/")
	if !ok {
		return "", false
	}
	if idx := strings.IndexAny(key, "?#"); idx >= 0 {
		key = key[:idx]
	}
	return key, key != "" && key == path.Clean(key) && !strings.HasPrefix(key, "/") && !strings.Contains(key, "..") && !strings.ContainsAny(key, "%\\\x00")
}

type legacyReport struct {
	PatternAttachments, ConfigMatched, NonCanonical, OwnerOrTenantMismatch                    int
	InvalidArrays, UniqueKeys, ReusedKeys, SharedWithOfficial, SharedWithChatOrAvatar, Queued int
	MetadataMatches, UnresolvedKeys, UnknownSizes, PublicBucketKeys                           int
	KnownBytes                                                                                int64
}

// Newer versions may retain archived objects. to_jsonb also works with
// schemas predating archived_at. Missing or inaccessible rows stay unresolved.
const legacyMetadata = `
SELECT count(*), count(*) FILTER (WHERE size_bytes IS NULL),
       count(*) FILTER (WHERE public), COALESCE(sum(size_bytes),0)
FROM (
 SELECT o.name, bool_or(b.public) AS public,
        CASE WHEN count(*)=1 AND max(o.metadata->>'size') ~ '^[0-9]{1,15}$'
             THEN max(o.metadata->>'size')::bigint END AS size_bytes
 FROM storage.objects o JOIN storage.buckets b ON b.id=o.bucket_id
 WHERE o.bucket_id=$1 AND o.name=ANY($2::text[]) AND to_jsonb(o)->>'archived_at' IS NULL
 GROUP BY o.name
) AS matched`

func (s legacySource) inspect(ctx context.Context, tx *sql.Tx) (legacyReport, error) {
	i := newInventory()
	i.simulation = newSimulation(s.base)
	if err := i.loadReferences(ctx, tx, s, s.base); err != nil {
		return legacyReport{}, err
	}
	r := legacyReport{InvalidArrays: i.InvalidArrays, UniqueKeys: len(i.copies), ReusedKeys: i.ReusedKeys,
		SharedWithOfficial: i.SharedWithOfficial, SharedWithChatOrAvatar: i.SharedWithChatOrAvatar, Queued: i.Queued}
	var patterns migrationPlan
	for _, p := range i.simulation.posts {
		for _, raw := range p.urls {
			patterns.classify(raw)
			k, ok := s.KeyFromURL(strings.TrimSpace(raw))
			if !ok {
				continue
			}
			r.ConfigMatched++
			if raw != s.base+"/"+k {
				r.NonCanonical++
			}
			if !p.ownerOK || p.tenant == "" || k != tenantPrefix(p.tenant)+path.Base(k) {
				r.OwnerOrTenantMismatch++
			}
		}
	}
	r.PatternAttachments = patterns.SupabasePattern
	if len(i.copies) == 0 {
		return r, nil
	}
	keys := make([]string, 0, len(i.copies))
	for k := range i.copies {
		keys = append(keys, k)
	}
	err := tx.QueryRowContext(ctx, legacyMetadata, s.bucket, pq.Array(keys)).Scan(&r.MetadataMatches, &r.UnknownSizes, &r.PublicBucketKeys, &r.KnownBytes)
	if err != nil {
		return legacyReport{}, err
	}
	r.UnresolvedKeys = r.UniqueKeys - r.MetadataMatches
	return r, nil
}

func checkSupabase(db *sql.DB) string {
	s, ok := legacyConfig(os.Getenv("SUPABASE_URL"), os.Getenv("SUPABASE_STORAGE_BUCKET"))
	if !ok {
		return "Periksa SUPABASE_URL dan SUPABASE_STORAGE_BUCKET di konfigurasi lokal operator."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "Transaksi PostgreSQL baca-saja gagal."
	}
	defer tx.Rollback()
	r, err := s.inspect(ctx, tx)
	if err != nil {
		var pg *pq.Error
		if errors.As(err, &pg) && (pg.Code == "42501" || pg.Code == "42P01" || pg.Code == "3F000") {
			return "Metadata tidak tersedia dengan akses saat ini. Periksa melalui dashboard operator tanpa mengubah izin."
		}
		return "Pembacaan metadata gagal atau melewati batas. Laporan dibatalkan."
	}
	if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
		return "Gagal mencetak laporan."
	}
	return ""
}
