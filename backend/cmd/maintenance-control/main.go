// Command maintenance-control manages the Nginx maintenance flag independently of the chat backend.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/maintenance"
)

const (
	endpoint       = "/api/ops/maintenance"
	flagPath       = "/var/lib/wuzz-maintenance/enabled"
	manualFlagPath = "/etc/nginx/wuzz-chat-maintenance.enabled"
	healthURL      = "http://127.0.0.1:8080/health"
	readinessURL   = "http://127.0.0.1:8080/internal/maintenance/ready"
)

type status struct {
	Enabled        bool              `json:"enabled"`
	Mode           string            `json:"mode"`
	ManualOverride bool              `json:"manual_override"`
	BackendHealthy bool              `json:"backend_healthy"`
	FeatureReady   bool              `json:"feature_ready"`
	AccountIDs     []string          `json:"account_ids"`
	AccountLabels  map[string]string `json:"account_labels,omitempty"`
}

type change struct {
	Enabled       *bool             `json:"enabled"`
	Mode          string            `json:"mode"`
	AccountIDs    *[]string         `json:"account_ids"`
	AccountLabels map[string]string `json:"account_labels"`
}

func (c change) targetMode() string {
	if c.Enabled == nil {
		return c.Mode
	}
	if c.Mode != "" {
		return ""
	}
	if *c.Enabled {
		return maintenance.ModeFull
	}
	return maintenance.ModeNormal
}

type control struct {
	mu             sync.Mutex
	key            string
	flagPath       string
	manualFlagPath string
	backendHealthy func(context.Context) bool
	featureReady   func(context.Context) bool
}

func main() {
	credentials := os.Getenv("CREDENTIALS_DIRECTORY")
	if credentials == "" {
		log.Fatal("systemd credential directory is required")
	}
	raw, err := os.ReadFile(filepath.Join(credentials, "maintenance-token"))
	if err != nil {
		log.Fatal("cannot read maintenance credential")
	}
	key := strings.TrimSpace(string(raw))
	if _, err := hex.DecodeString(key); len(key) != 64 || err != nil {
		log.Fatal("maintenance credential must be a 32-byte hex token")
	}

	handler := &control{
		key: key, flagPath: flagPath, manualFlagPath: manualFlagPath,
		backendHealthy: func(ctx context.Context) bool { return checkHealth(ctx, healthURL) },
		featureReady:   func(ctx context.Context) bool { return checkHealth(ctx, readinessURL) },
	}
	server := &http.Server{
		Addr: "127.0.0.1:18089", Handler: handler,
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192,
	}
	log.Fatal(server.ListenAndServe())
}

func (c *control) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != endpoint || r.URL.RawQuery != "" {
		replyError(w, http.StatusNotFound, "Endpoint tidak ditemukan.")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.key)) != 1 {
		replyError(w, http.StatusUnauthorized, "Kunci maintenance tidak valid.")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		replyError(w, http.StatusMethodNotAllowed, "Metode tidak didukung.")
		return
	}

	var desired change
	if r.Method == http.MethodPut {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			replyError(w, http.StatusUnsupportedMediaType, "Gunakan JSON.")
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if dec.Decode(&desired) != nil || desired.targetMode() == "" || dec.Decode(new(any)) != io.EOF {
			replyError(w, http.StatusBadRequest, "Status maintenance tidak valid.")
			return
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	manual, manualErr := flagExists(c.manualFlagPath)
	full, flagErr := flagExists(c.flagPath)
	dir := filepath.Dir(c.flagPath)
	policy, policyErr := maintenance.ReadPolicy(dir)
	initPolicy := errors.Is(policyErr, os.ErrNotExist)
	if manualErr != nil || flagErr != nil || policyErr != nil && !initPolicy {
		replyError(w, http.StatusInternalServerError, "Status maintenance gagal diperiksa.")
		return
	}
	if initPolicy {
		if err := maintenance.WritePolicy(dir, policy); err != nil {
			replyError(w, http.StatusInternalServerError, "Gagal menyiapkan pengaturan maintenance.")
			return
		}
	}
	if policy.AccountIDs == nil {
		policy.AccountIDs = []string{}
	}
	current := status{
		Mode: maintenance.ModeNormal, ManualOverride: manual, BackendHealthy: c.backendHealthy(r.Context()),
		AccountIDs: policy.AccountIDs, AccountLabels: policy.AccountLabels,
	}
	if full || manual {
		current.Mode = maintenance.ModeFull
	} else if policy.Active {
		current.Mode = maintenance.ModeFeature
	}
	current.Enabled = current.Mode != maintenance.ModeNormal
	current.FeatureReady = c.featureReady != nil && current.BackendHealthy && c.featureReady(r.Context())
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(current)
		return
	}

	mode := desired.targetMode()
	switch mode {
	case maintenance.ModeNormal, maintenance.ModeFull, maintenance.ModeFeature:
	default:
		replyError(w, http.StatusBadRequest, "Mode maintenance tidak valid.")
		return
	}
	if manual && mode != maintenance.ModeFull {
		replyError(w, http.StatusConflict, "Sakelar manual VPS masih aktif. Matikan sakelar manual terlebih dahulu.")
		return
	}
	if mode == maintenance.ModeFeature && !current.FeatureReady {
		replyError(w, http.StatusConflict, "Backend belum siap untuk Maintenance Fitur.")
		return
	}
	if mode != maintenance.ModeFull && current.Enabled && !current.BackendHealthy {
		replyError(w, http.StatusConflict, "Backend belum merespons. Maintenance masih aktif.")
		return
	}
	if desired.AccountIDs != nil {
		ids, err := maintenance.NormalizeAccounts(*desired.AccountIDs)
		if err != nil {
			replyError(w, http.StatusBadRequest, err.Error())
			return
		}
		policy.AccountIDs = ids
		policy.AccountLabels = maintenance.AccountLabels(ids, desired.AccountLabels)
	}
	policy.Active = mode == maintenance.ModeFeature
	if policy.Active && len(policy.AccountIDs) == 0 {
		replyError(w, http.StatusBadRequest, "Tambahkan minimal satu akun penguji.")
		return
	}
	if err := c.apply(dir, mode, full, policy); err != nil {
		replyError(w, http.StatusInternalServerError, "Status maintenance gagal diubah. Periksa status terbaru.")
		return
	}
	current.Mode, current.Enabled = mode, mode != maintenance.ModeNormal
	current.AccountIDs, current.AccountLabels = policy.AccountIDs, policy.AccountLabels
	log.Printf("maintenance updated: mode=%s tester_count=%d", mode, len(policy.AccountIDs))
	_ = json.NewEncoder(w).Encode(current)
}

// Close public access first when entering full maintenance. Publish the feature
// allowlist before leaving full maintenance so there is no public access gap.
func (c *control) apply(dir, mode string, wasFull bool, policy maintenance.FeaturePolicy) error {
	wantFull := mode == maintenance.ModeFull
	if wantFull && !wasFull {
		if err := setFlag(c.flagPath, true); err != nil {
			return err
		}
	}
	if err := maintenance.WritePolicy(dir, policy); err != nil {
		return err
	}
	if !wantFull && wasFull {
		return setFlag(c.flagPath, false)
	}
	return nil
}

func flagExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && info.Mode().IsRegular(), err
}

func setFlag(path string, enabled bool) error {
	if !enabled {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	return file.Close()
}

func checkHealth(ctx context.Context, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	client := &http.Client{
		Transport:     &http.Transport{DialContext: (&net.Dialer{Timeout: time.Second}).DialContext},
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var health struct {
		Status string `json:"status"`
	}
	return res.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&health) == nil && health.Status == "ok"
}

func replyError(w http.ResponseWriter, status int, text string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": text})
}
