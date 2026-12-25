// Local QA harness: copied into a disposable backend/cmd/p7device directory.
// Never load application .env or use production data.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/app"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	root := "/tmp/wuzz-follow-p7-device"
	dsn := filepath.Join(root, "fixture.db") + "?_pragma=busy_timeout(5000)"
	must(os.Setenv("DATABASE_URL", "sqlite://"+dsn))
	must(os.Setenv("CORS_ALLOWED_ORIGINS", "http://127.0.0.1:18085,https://chat.wuzzhub.id,http://localhost:3000"))
	must(os.Setenv("UPLOAD_DIR", filepath.Join(root, "uploads")))
	must(os.Setenv("STORAGE_DRIVER", "local"))
	if len(os.Args) != 2 {
		log.Fatal("init or serve")
	}
	if os.Args[1] == "init" {
		if _, err := os.Stat(filepath.Join(root, "fixture.db")); err == nil {
			log.Fatal("refusing to replace existing fixture")
		}
		ms, err := store.NewSQLMessageStore("sqlite", dsn)
		must(err)
		defer ms.Close()
		us := store.NewSQLUserStore(ms.DB(), "sqlite")
		ids := map[string]string{}
		for _, name := range []string{"p7phone", "p7peer", "p7legacy"} {
			u, err := us.Register(name, "P7 "+name, os.Getenv("P7_QA_PASSWORD"))
			must(err)
			ids[name] = u.ID
		}
		// Old preferences are mapped under certified pause; no live app exists yet.
		_, err = ms.DB().Exec(`UPDATE users SET dm_privacy=NULL,call_privacy=NULL,metadata='{}'`)
		must(err)
		_, err = ms.DB().Exec(`UPDATE users SET is_private_account=TRUE WHERE username='p7peer'`)
		must(err)
		now := time.Now().UTC()
		_, err = ms.DB().Exec(`INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,source_type,created_at,updated_at) VALUES('p7-historical-mutual','default',?,?,'accepted','in_app_request',?,?)`, ids["p7phone"], ids["p7legacy"], now, now)
		must(err)
		ctx := context.Background()
		must(ms.PauseFollowContact(ctx))
		must(ms.BeginFollowContactBackfill(ctx, "default"))
		for _, phase := range []string{"users", "relations", "dm"} {
			for {
				b, err := ms.BackfillFollowContactBatch(ctx, "default", phase, 10)
				must(err)
				if b.Completed {
					break
				}
			}
		}
		p, err := ms.ActivateFollowContact(ctx)
		must(err)
		must(json.NewEncoder(os.Stdout).Encode(map[string]any{"ids": ids, "preflight": p}))
		return
	}
	if os.Args[1] != "serve" {
		log.Fatal("unknown action")
	}
	cfg := &config.Config{Port: "18085", JWTSecret: os.Getenv("P7_QA_JWT"), UploadDir: filepath.Join(root, "uploads"), CORSAllowedOrigins: os.Getenv("CORS_ALLOWED_ORIGINS"), MemoryWorkerDisabled: true, AuthRateLimitIP: 1000, AuthRateLimitUser: 1000, MediaRetentionDays: 30, Connection: config.LoadConnectionConfig(), FollowContactRecovery: os.Getenv("P7_QA_RECOVERY") == "true"}
	a, err := app.New(cfg)
	must(err)
	defer a.Close()
	a.Server.Addr = "127.0.0.1:18085"
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { must(a.Run()) }()
	fmt.Println("P7 fixture listening on loopback 18085; enforcement follows persistent seal")
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	must(a.Shutdown(shutdown))
}
