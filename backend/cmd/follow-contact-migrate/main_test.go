package main

import (
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestFollowCutoverRunner(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "runner.db")
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			ms, err := store.NewSQLMessageStore(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			ms.Close()
			t.Setenv("FOLLOW_MIGRATION_DSN", dsn)
			for _, step := range []struct {
				args []string
				pass bool
			}{
				{[]string{"-action", "schema"}, true},
				{[]string{"-action", "pause"}, false},
				{[]string{"-action", "activate", "-offline"}, false},
				{[]string{"-action", "backfill", "-tenant", "default", "-offline"}, false},
				{[]string{"-action", "pause", "-offline"}, true},
				{[]string{"-action", "pause", "-offline"}, true},
				{[]string{"-action", "preflight"}, true},
				{[]string{"-action", "activate", "-offline"}, false},
				{[]string{"-action", "backfill", "-tenant", "default"}, false},
				{[]string{"-action", "backfill", "-tenant", "default", "-offline", "-batch", "1"}, true},
				{[]string{"-action", "preflight"}, true},
				{[]string{"-action", "activate", "-offline"}, true},
				{[]string{"-action", "activate", "-offline"}, true},
				{[]string{"-action", "pause", "-offline"}, false},
				{[]string{"-action", "backfill", "-tenant", "default", "-offline"}, false},
				{[]string{"-action", "unknown"}, false},
			} {
				err := run(append([]string{"-driver", driver}, step.args...))
				if (err == nil) != step.pass {
					t.Fatalf("%v err=%v expected success=%v", step.args, err, step.pass)
				}
			}
		})
	}
}
