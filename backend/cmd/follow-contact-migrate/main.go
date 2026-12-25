// Command follow-contact-migrate prepares and seals an offline contact cutover.
// It requires an explicit DSN and never loads .env files.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "follow migration:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("follow-contact-migrate", flag.ContinueOnError)
	driver := flags.String("driver", "", "sqlite or postgres")
	action := flags.String("action", "schema", "schema, pause, backfill, preflight or activate (all writers stopped)")
	tenant := flags.String("tenant", "", "explicit tenant for backfill")
	offline := flags.Bool("offline", false, "operator confirms every application writer, worker and cron is stopped")
	batch := flags.Int("batch", 100, "batch size, 1..1000")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if (*driver != "sqlite" && *driver != "postgres") || (*action != "schema" && *action != "backfill" && *action != "pause" && *action != "preflight" && *action != "activate") ||
		(*action == "backfill" && *tenant == "") || *batch < 1 || *batch > 1000 {
		return fmt.Errorf("provide valid -driver, -action, -batch and -tenant for backfill")
	}
	if (*action == "pause" || *action == "backfill" || *action == "activate") && !*offline {
		return fmt.Errorf("stop every writer/worker first and provide -offline")
	}
	dsn := os.Getenv("FOLLOW_MIGRATION_DSN")
	if dsn == "" {
		return fmt.Errorf("FOLLOW_MIGRATION_DSN is required")
	}
	db, err := sql.Open(*driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	// One connection also keeps SQLite PRAGMAs effective for every batch.
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if *driver == "sqlite" {
		if _, err := db.ExecContext(ctx, `PRAGMA busy_timeout=5000`); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=ON`); err != nil {
			return err
		}
	}
	migrator, err := store.PrepareFollowContactMigration(ctx, db, *driver)
	if err != nil {
		return err
	}
	if *action == "schema" {
		fmt.Println("schema-ready; backfill and activation unchanged")
		return nil
	}
	switch *action {
	case "pause":
		return migrator.PauseFollowContact(ctx)
	case "preflight":
		p, err := migrator.PreflightFollowContact(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(p)
	case "activate":
		p, err := migrator.ActivateFollowContact(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(p)
	}
	state, err := migrator.FollowContactState(ctx)
	if err != nil {
		return err
	}
	if state != "paused" {
		return fmt.Errorf("backfill requires certified pause before snapshot; active markers must never be reset")
	}
	if err := migrator.BeginFollowContactBackfill(ctx, *tenant); err != nil {
		return err
	}
	for _, phase := range []string{"users", "relations", "dm"} {
		for {
			result, err := migrator.BackfillFollowContactBatch(ctx, *tenant, phase, *batch)
			if err != nil {
				return err
			}
			if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
				return err
			}
			if result.Completed {
				break
			}
		}
	}
	return nil
}
