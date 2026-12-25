package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/maintenance"
)

func TestMaintenanceControl(t *testing.T) {
	dir := t.TempDir()
	healthy := true
	ready := false
	controller := &control{
		key: strings.Repeat("a", 64), flagPath: filepath.Join(dir, "enabled"),
		manualFlagPath: filepath.Join(dir, "manual"),
		backendHealthy: func(context.Context) bool { return healthy },
		featureReady:   func(context.Context) bool { return ready },
	}
	request := func(method, body string, authenticated bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authenticated {
			req.Header.Set("Authorization", "Bearer "+controller.key)
		}
		rec := httptest.NewRecorder()
		controller.ServeHTTP(rec, req)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("maintenance responses must not be cached")
		}
		return rec
	}
	code := func(rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want {
			t.Fatalf("HTTP %d, want %d: %s", rec.Code, want, rec.Body)
		}
	}
	read := func(want status) {
		t.Helper()
		rec := request(http.MethodGet, "", true)
		code(rec, http.StatusOK)
		var got status
		if want.Mode == "" {
			want.Mode = maintenance.ModeNormal
			if want.Enabled {
				want.Mode = maintenance.ModeFull
			}
		}
		if want.AccountIDs == nil {
			want.AccountIDs = []string{}
		}
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("status = %+v (%v), want %+v", got, err, want)
		}
	}

	code(request(http.MethodGet, "", false), http.StatusUnauthorized)
	code(request(http.MethodPut, `{"enabled":true}`, false), http.StatusUnauthorized)
	for _, body := range []string{
		`{}`, `{"enabled":null}`, `{"enabled":"yes"}`, `{"enabled":true,"command":"restart"}`,
		`{"enabled":true}{}`, `{"enabled":true}` + strings.Repeat(" ", 8192),
	} {
		code(request(http.MethodPut, body, true), http.StatusBadRequest)
	}
	read(status{BackendHealthy: true})

	healthy = false
	code(request(http.MethodPut, `{"enabled":true}`, true), http.StatusOK)
	code(request(http.MethodPut, `{"enabled":true}`, true), http.StatusOK)
	read(status{Enabled: true})
	if _, err := os.Stat(controller.flagPath); err != nil {
		t.Fatal(err)
	}
	code(request(http.MethodPut, `{"enabled":false}`, true), http.StatusConflict)
	read(status{Enabled: true})

	healthy = true
	if err := os.WriteFile(controller.manualFlagPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	read(status{Enabled: true, BackendHealthy: true, ManualOverride: true})
	code(request(http.MethodPut, `{"enabled":false}`, true), http.StatusConflict)
	if err := os.Remove(controller.manualFlagPath); err != nil {
		t.Fatal(err)
	}
	code(request(http.MethodPut, `{"enabled":false}`, true), http.StatusOK)
	code(request(http.MethodPut, `{"enabled":false}`, true), http.StatusOK)
	if _, err := os.Stat(controller.flagPath); !os.IsNotExist(err) {
		t.Fatalf("managed flag should be gone: %v", err)
	}
	read(status{BackendHealthy: true})
	const tester = "54bb72c8-e3fc-41d5-b03c-c5f3b0e21cdc"
	feature := `{"mode":"feature","account_ids":["` + tester + `"],"account_labels":{"` + tester + `":"tester"}}`
	code(request(http.MethodPut, feature, true), http.StatusConflict)
	ready = true
	code(request(http.MethodPut, `{"mode":"feature","account_ids":[]}`, true), http.StatusBadRequest)
	code(request(http.MethodPut, feature, true), http.StatusOK)
	gate := maintenance.Gate{Dir: dir}
	if !gate.Allows(tester) || gate.Allows("blocked") {
		t.Fatal("expected only the tester to have access")
	}
	read(status{Mode: maintenance.ModeFeature, Enabled: true, BackendHealthy: true, FeatureReady: true,
		AccountIDs: []string{tester}, AccountLabels: map[string]string{tester: "tester"}})
	code(request(http.MethodPut, `{"mode":"full"}`, true), http.StatusOK)
	code(request(http.MethodPut, `{"mode":"feature"}`, true), http.StatusOK)
	if !gate.Allows(tester) || gate.Allows("blocked") {
		t.Fatal("full to feature transition should preserve the allowlist")
	}
	code(request(http.MethodPut, `{"mode":"normal"}`, true), http.StatusOK)
	if !gate.Allows("blocked") {
		t.Fatal("returning to normal should reopen access")
	}
}

func TestCheckHealth(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/health", http.StatusFound)
	})
	mux.HandleFunc("/starting", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"starting"}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	for path, want := range map[string]bool{"/health": true, "/redirect": false, "/starting": false} {
		if got := checkHealth(context.Background(), server.URL+path); got != want {
			t.Errorf("%s health = %t, want %t", path, got, want)
		}
	}
}
