package store

import (
	"context"
	"database/sql"
	"sort"
)

// LockContactUsers is the shared runtime lock protocol for P2/P3/P4.
// Always lock distinct users lexicographically BEFORE reading policy/room state.
// SQLite's first UPDATE acquires its database write lock before any snapshot read.
// Callers must separately validate tenant, existence and tombstones in this tx.
func LockContactUsers(ctx context.Context, tx *sql.Tx, driver, tenant string, ids ...string) error {
	ids = append([]string(nil), ids...)
	sort.Strings(ids)
	for i, id := range ids {
		if i > 0 && id == ids[i-1] {
			continue
		}
		if driver == "postgres" {
			var found string
			err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&found)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET id=id WHERE tenant_id=? AND id=?`, tenant, id); err != nil {
				return err
			}
		}
	}
	return nil
}
