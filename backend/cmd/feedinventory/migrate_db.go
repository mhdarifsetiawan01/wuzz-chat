package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

var (
	errConflict = errors.New("unsafe or changed references")
	errState    = errors.New("unexpected post state")
)

type change struct {
	ID, Tenant, Owner, Before, After string
	Images                           []copySpec
}
type copySpec struct {
	Source, Target, Hash string
	Bytes                int
}
type manifest struct {
	Version int
	Scope   string
	Posts   []change
}

func (m *manifest) references() []string {
	var refs []string
	for _, p := range m.Posts {
		for _, img := range p.Images {
			refs = append(refs, img.Source, img.Target)
		}
	}
	return refs
}

func (t *transfer) matchesTenant(raw, tenant string) bool {
	key, ok := t.key(raw)
	return ok && tenant != "" && key == tenantPrefix(tenant)+path.Base(key)
}

func (t *transfer) validate(m *manifest) error {
	if m.Version != 1 || m.Scope != t.scope || len(m.Posts) == 0 || len(m.Posts) > 5000 {
		return errState
	}
	seen := make(map[string]bool)
	for _, p := range m.Posts {
		var old, next []string
		if p.ID == "" || p.Owner == "" || json.Unmarshal([]byte(p.Before), &old) != nil || json.Unmarshal([]byte(p.After), &next) != nil ||
			len(old) < 1 || len(old) > 4 || len(old) != len(next) || len(old) != len(p.Images) {
			return errState
		}
		for j, img := range p.Images {
			if img.Source != old[j] || img.Target != next[j] || !t.matchesTenant(img.Source, p.Tenant) || !t.matchesTenant(img.Target, p.Tenant) ||
				strings.HasPrefix(img.Source, privatePrefix) || !strings.HasPrefix(img.Target, privatePrefix) || seen[img.Source] || seen[img.Target] ||
				len(img.Hash) != 64 || img.Bytes <= 0 || img.Bytes > maxImageBytes {
				return errConflict
			}
			seen[img.Source], seen[img.Target] = true, true
		}
	}
	return nil
}

// Snapshot every non-empty post in the migration window. Only plan creation
// generates keys. Replays require exactly the same raw array, author and tenant.
func (t *transfer) snapshot(ctx context.Context, tx *sql.Tx, m *manifest, create, after bool) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.tenant_id,p.user_id,p.media_urls,p.post_type='announcement',
		EXISTS (SELECT 1 FROM users u WHERE u.id=p.user_id AND u.tenant_id=p.tenant_id
		AND NOT (u.username=SUBSTR('deleted_' || REPLACE(u.id,'-',''),1,60) AND u.password_hash=''))
		FROM feed_posts p WHERE p.media_urls IS NOT NULL AND p.media_urls<>'' AND p.media_urls<>'[]'
		ORDER BY p.id LIMIT 5001`)
	if err != nil {
		return err
	}
	defer rows.Close()
	official := map[string]bool{}
	count, n := 0, 0
	for rows.Next() {
		count++
		var p change
		var announcement, owner bool
		if err := rows.Scan(&p.ID, &p.Tenant, &p.Owner, &p.Before, &announcement, &owner); err != nil {
			return err
		}
		var media []string
		if count > 5000 || json.Unmarshal([]byte(p.Before), &media) != nil || len(media) == 0 {
			return errConflict
		}
		if announcement {
			for _, raw := range media {
				raw = strings.TrimSpace(raw)
				if j := strings.IndexAny(raw, "?#"); j >= 0 {
					raw = raw[:j]
				}
				official[raw] = true
			}
			continue
		}
		if !owner || len(media) > 4 {
			return errConflict
		}
		if !create {
			if n >= len(m.Posts) {
				return errState
			}
			want := m.Posts[n]
			raw := want.Before
			if after {
				raw = want.After
			}
			if p.ID != want.ID || p.Tenant != want.Tenant || p.Owner != want.Owner || p.Before != raw {
				return errState
			}
		} else {
			for j, raw := range media {
				if !t.matchesTenant(raw, p.Tenant) || strings.HasPrefix(raw, privatePrefix) {
					return errOrigin
				}
				id, err := uuid.NewRandom()
				if err != nil {
					return err
				}
				media[j] = privatePrefix + tenantPrefix(p.Tenant) + id.String() + path.Ext(raw)
				p.Images = append(p.Images, copySpec{Source: raw, Target: media[j]})
			}
			ordered, err := json.Marshal(media)
			if err != nil {
				return err
			}
			p.After = string(ordered)
			m.Posts = append(m.Posts, p)
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n == 0 || n != len(m.Posts) {
		return errState
	}
	refs := m.references()
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref] || official[ref] {
			return errConflict
		}
		seen[ref] = true
	}
	// Reuse the inventory's single batch check, including pending purges.
	var conflict bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS ("+overlaps+")", pq.Array(refs)).Scan(&conflict); err != nil {
		return err
	}
	if conflict {
		return errConflict
	}
	// Existing upload tickets must not allow a foreign owner to claim a source
	// or any user to claim a migrated destination. Never fabricate new tickets.
	tickets, err := tx.QueryContext(ctx, `SELECT public_url,user_id,tenant_id,purpose FROM upload_tickets WHERE public_url=ANY($1::text[])`, pq.Array(refs))
	if err != nil {
		return err
	}
	defer tickets.Close()
	owners := map[string]int{}
	for j, p := range m.Posts {
		for _, img := range p.Images {
			owners[img.Source] = j
		}
	}
	for tickets.Next() {
		var ref, user, tenant, purpose string
		if err := tickets.Scan(&ref, &user, &tenant, &purpose); err != nil {
			return err
		}
		j, ok := owners[ref]
		if !ok || user != m.Posts[j].Owner || tenant != m.Posts[j].Tenant || purpose != "feed" {
			return errConflict
		}
	}
	return tickets.Err()
}

func (t *transfer) checkDB(ctx context.Context, db *sql.DB, m *manifest, create, after bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return t.snapshot(ctx, tx, m, create, after)
}

// No storage I/O under database locks. Any mismatch cancels the entire batch.
func (t *transfer) swap(ctx context.Context, db *sql.DB, m *manifest, rollback bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '3s'"); err != nil {
		return err
	}
	if err := t.snapshot(ctx, tx, m, false, rollback); err != nil {
		return err
	}
	for _, p := range m.Posts {
		from, to := p.Before, p.After
		if rollback {
			from, to = to, from
		}
		res, err := tx.ExecContext(ctx, `UPDATE feed_posts SET media_urls=$1
			WHERE id=$2 AND tenant_id=$3 AND user_id=$4 AND post_type<>'announcement' AND media_urls=$5`, to, p.ID, p.Tenant, p.Owner, from)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errConflict
		}
	}
	return tx.Commit()
}
