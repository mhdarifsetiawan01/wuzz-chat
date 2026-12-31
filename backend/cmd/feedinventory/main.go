// Command feedinventory defaults to a read-only aggregate inventory.
// Only migrate can change references. The local backup helper reads sources.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

type keyMapper interface {
	KeyFromURL(string) (string, bool)
}

type bucket interface {
	keyMapper
	ListObjects(context.Context, string, string, int) (*storage.ListPage, error)
}

type report struct {
	PostsWithMedia, Attachments, InvalidArrays, OutsideBucket                  int
	UniqueKeys, ReusedKeys, SharedWithOfficial, SharedWithChatOrAvatar, Queued int
	FoundKeys, MissingKeys, ThumbnailCandidates, ThumbnailsFound               int
	UniqueBytes, CopyBytes, ThumbnailBytes, BucketBytes                        int64
	BucketObjects, ListRequests                                                int
}

type inventory struct {
	report
	copies           map[string]int64
	official, thumbs map[string]bool
	simulation       *simulation
}

func newInventory() *inventory {
	return &inventory{copies: make(map[string]int64), official: make(map[string]bool), thumbs: make(map[string]bool)}
}

func (i *inventory) post(b keyMapper, official bool, raw string, tenant string, ownerOK bool) {
	var urls []string
	if json.Unmarshal([]byte(raw), &urls) != nil || urls == nil {
		i.InvalidArrays++
		return
	}
	if !official && len(urls) > 0 {
		i.PostsWithMedia++
		if i.simulation != nil {
			i.simulation.posts = append(i.simulation.posts, sourcePost{tenant, ownerOK, urls})
		}
	}
	for _, u := range urls {
		key, ok := b.KeyFromURL(strings.TrimSpace(u))
		if official {
			if ok {
				i.official[key] = true
			}
			continue
		}
		i.Attachments++
		if !ok {
			i.OutsideBucket++
			continue
		}
		i.copies[key]++
		if thumb, ok := storage.VideoThumbnailURL(key); ok {
			i.thumbs[thumb] = true
		}
	}
}

// Filter other references inside Postgres. No message bodies, account IDs or
// unrelated attachment URLs need to cross the connection.
const overlaps = `
WITH target(url,idx) AS (SELECT * FROM unnest($1::text[]) WITH ORDINALITY),
refs(url,queued) AS (
 SELECT media_url,false FROM messages WHERE media_url IS NOT NULL AND media_url <> ''
 UNION ALL SELECT avatar_url,false FROM users WHERE avatar_url IS NOT NULL AND avatar_url <> ''
 UNION ALL SELECT avatar_url,false FROM conversations WHERE avatar_url IS NOT NULL AND avatar_url <> ''
 UNION ALL SELECT media_url,true FROM media_purge_queue
)
SELECT target.idx, bool_or(NOT queued), bool_or(queued)
FROM refs JOIN target ON split_part(split_part(btrim(refs.url),'?',1),'#',1) = target.url GROUP BY target.idx`

func (i *inventory) references(ctx context.Context, db *sql.DB, b bucket, base string) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return i.loadReferences(ctx, tx, b, base)
}

func (i *inventory) loadReferences(ctx context.Context, tx *sql.Tx, b keyMapper, base string) error {
	query := `SELECT post_type='announcement', media_urls, tenant_id, TRUE FROM feed_posts`
	if i.simulation != nil {
		query = `SELECT p.post_type='announcement', p.media_urls, p.tenant_id,
			EXISTS (SELECT 1 FROM users u WHERE u.id=p.user_id AND u.tenant_id=p.tenant_id
			AND NOT (u.username=SUBSTR('deleted_' || REPLACE(u.id,'-',''),1,60) AND u.password_hash=''))
			FROM feed_posts p`
	}
	rows, err := tx.QueryContext(ctx, query+` WHERE media_urls IS NOT NULL AND media_urls <> '' AND media_urls <> '[]'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var official, ownerOK bool
		var raw, tenant string
		if err := rows.Scan(&official, &raw, &tenant, &ownerOK); err != nil {
			return err
		}
		i.post(b, official, raw, tenant, ownerOK)
		if i.Attachments > 500000 || len(i.official) > 500000 {
			return errors.New("reference limit")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(i.copies) == 0 {
		return nil
	}
	urls := make([]string, 0, len(i.copies))
	for k, n := range i.copies {
		if n > 1 {
			i.ReusedKeys++
		}
		if i.official[k] {
			i.SharedWithOfficial++
		}
		urls = append(urls, base+"/"+k)
	}
	matches, err := tx.QueryContext(ctx, overlaps, pq.Array(urls))
	if err != nil {
		return err
	}
	defer matches.Close()
	for matches.Next() {
		var idx int
		var shared, queued bool
		if err := matches.Scan(&idx, &shared, &queued); err != nil {
			return err
		}
		if idx < 1 || idx > len(urls) {
			return errors.New("invalid match")
		}
		if shared {
			i.SharedWithChatOrAvatar++
		}
		if queued {
			i.Queued++
		}
		if i.simulation != nil {
			i.simulation.conflict[strings.TrimPrefix(urls[idx-1], base+"/")] = true
		}
	}
	return matches.Err()
}

func (i *inventory) scan(ctx context.Context, b bucket) (report, error) {
	r := i.report
	r.UniqueKeys, r.ThumbnailCandidates = len(i.copies), len(i.thumbs)
	token, previous := "", ""
	for range 500 {
		page, err := b.ListObjects(ctx, "", token, 1000)
		if err != nil {
			return report{}, err
		}
		r.ListRequests++
		for _, o := range page.Objects {
			// R2 lists lexicographically. Reject repeated/inconsistent pages.
			if o.Key <= previous || o.Size < 0 || o.Size > 5<<40 {
				return report{}, errors.New("invalid listing")
			}
			previous = o.Key
			r.BucketObjects++
			r.BucketBytes += o.Size
			if n := i.copies[o.Key]; n > 0 {
				r.FoundKeys++
				if i.simulation != nil {
					i.simulation.sizes[o.Key] = o.Size
				}
				r.UniqueBytes += o.Size
				r.CopyBytes += n * o.Size
			}
			if i.thumbs[o.Key] {
				r.ThumbnailsFound++
				r.ThumbnailBytes += o.Size
			}
		}
		if page.NextToken == "" {
			r.MissingKeys = r.UniqueKeys - r.FoundKeys
			return r, nil
		}
		if page.NextToken == token {
			break
		}
		token = page.NextToken
	}
	return report{}, errors.New("incomplete listing")
}

func run(args []string) string {
	dryRun := len(args) == 1 && args[0] == "-dry-run"
	checkLegacy := len(args) == 1 && args[0] == "-check-supabase"
	backup := len(args) == 1 && args[0] == "backup-media"
	migration := len(args) > 0 && args[0] == "migrate"
	if migration && !migrationArgs(args[1:]) {
		return migrateUsage
	}
	if len(args) > 0 && !dryRun && !checkLegacy && !migration && !backup {
		return "Pemakaian: feedinventory [-dry-run | -check-supabase]"
	}
	if os.Getenv("DATABASE_URL") == "" {
		return "Periksa konfigurasi DATABASE_URL."
	}
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		return "Konfigurasi PostgreSQL gagal."
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if backup {
		return backupMedia(db)
	}
	if migration {
		return migrate(db, args[1:])
	}
	if checkLegacy {
		return checkSupabase(db)
	}
	base := strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/")
	b, err := storage.NewR2Storage(storage.R2Config{
		AccountID: os.Getenv("R2_ACCOUNT_ID"), AccessKeyID: os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"), Bucket: os.Getenv("R2_BUCKET"),
		PublicBaseURL: base,
	})
	if err != nil {
		return "Periksa konfigurasi R2."
	}
	i := newInventory()
	if dryRun {
		i.simulation = newSimulation(base)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = i.references(ctx, db, b, base)
	cancel()
	if err != nil {
		return "Pembacaan PostgreSQL gagal atau melampaui batas. Laporan dibatalkan."
	}
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r, err := i.scan(ctx, b)
	if err != nil {
		return "Daftar R2 gagal atau tidak lengkap. Laporan dibatalkan."
	}
	var output any = r
	if dryRun {
		plan, err := i.plan(b, r)
		if err != nil {
			return "Simulasi gagal. Laporan dibatalkan."
		}
		output = struct {
			Inventory report
			DryRun    migrationPlan
		}{r, plan}
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		return "Gagal mencetak laporan."
	}
	return ""
}

func main() {
	if msg := run(os.Args[1:]); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
}
