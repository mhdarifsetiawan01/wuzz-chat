package store

import (
	"context"
	"database/sql"
	"sort"
	"strings"
)

func dedupSortedIDs(ids ...string) []string {
	if len(ids) == 0 {
		return nil
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	uniq := sorted[:0]
	for _, id := range sorted {
		if id == "" {
			continue
		}
		if len(uniq) > 0 && uniq[len(uniq)-1] == id {
			continue
		}
		uniq = append(uniq, id)
	}
	return uniq
}

func sqlPlaceholders(count int) string {
	if count <= 0 {
		return ""
	}
	if count == 1 {
		return "?"
	}
	return strings.Repeat("?,", count-1) + "?"
}

func lockContactUsersQuery(driver string, count int) string {
	inClause := sqlPlaceholders(count)
	if driver == "postgres" {
		return rebindQuery(driver, `SELECT id FROM users WHERE tenant_id=? AND id IN (`+inClause+`) ORDER BY id FOR UPDATE`)
	}
	return `UPDATE users SET id=id WHERE tenant_id=? AND id IN (` + inClause + `)`
}

// LockContactUsers is the shared runtime lock protocol for P2/P3/P4.
// Always lock distinct users lexicographically BEFORE reading policy/room state.
// SQLite's first UPDATE acquires its database write lock before any snapshot read.
// Callers must separately validate tenant, existence and tombstones in this tx.
func LockContactUsers(ctx context.Context, tx *sql.Tx, driver, tenant string, ids ...string) error {
	uniq := dedupSortedIDs(ids...)
	if len(uniq) == 0 {
		return nil
	}
	args := make([]any, 0, 1+len(uniq))
	args = append(args, tenant)
	for _, id := range uniq {
		args = append(args, id)
	}
	q := lockContactUsersQuery(driver, len(uniq))
	if driver == "postgres" {
		rows, err := tx.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var found string
			if err := rows.Scan(&found); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}
