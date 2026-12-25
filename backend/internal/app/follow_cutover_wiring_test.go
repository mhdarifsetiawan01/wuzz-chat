package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestFollowCutoverWiringAndRecovery(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "cutover.db")
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("DB_DRIVER", "")
	t.Setenv("AI_PROVIDER", "mock")
	ms, err := store.NewSQLMessageStore("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = ms.PauseFollowContact(ctx); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTSecret: "test_secret", UploadDir: t.TempDir(), MemoryWorkerDisabled: true, Connection: config.LoadConnectionConfig()}
	if a, err := New(cfg); err == nil {
		a.Close()
		t.Fatal("paused DB constructed running app")
	}
	if err = ms.BeginFollowContactBackfill(ctx, "default"); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"users", "relations", "dm"} {
		if _, err = ms.BackfillFollowContactBatch(ctx, "default", phase, 100); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = ms.ActivateFollowContact(ctx); err != nil {
		t.Fatal(err)
	}
	ms.Close()
	for _, recovery := range []bool{false, true, false} {
		cfg.FollowContactRecovery = recovery
		a, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if a.FollowHandler == nil || !a.FollowHandler.Ready || a.CallHandler == nil || !a.CallHandler.Ready || !a.MessageStore.(*store.SQLMessageStore).DMContactPolicyEnabled() {
			a.Close()
			t.Fatal("partial activation")
		}
		w := httptest.NewRecorder()
		a.MediaHandler.Config(w, httptest.NewRequest("GET", "/api/config", nil))
		var got struct {
			Enabled  bool `json:"follow_contact_enabled"`
			Enforced bool `json:"contact_policy_enforced"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			a.Close()
			t.Fatal(err)
		}
		if !got.Enforced || got.Enabled == recovery {
			a.Close()
			t.Fatalf("capabilities %+v recovery=%v", got, recovery)
		}
		a.Close()
	}
}
