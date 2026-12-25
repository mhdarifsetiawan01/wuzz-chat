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
)

const (
	endpoint       = "/api/ops/maintenance"
	flagPath       = "/var/lib/wuzz-maintenance/enabled"
	manualFlagPath = "/etc/nginx/wuzz-chat-maintenance.enabled"
	healthURL      = "http://127.0.0.1:8080/health"
)

type status struct {
	Enabled        bool `json:"enabled"`
	ManualOverride bool `json:"manual_override"`
	BackendHealthy bool `json:"backend_healthy"`
}

type control struct {
	mu             sync.Mutex
	key            string
	flagPath       string
	manualFlagPath string
	backendHealthy func(context.Context) bool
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

	var desired *bool
	if r.Method == http.MethodPut {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			replyError(w, http.StatusUnsupportedMediaType, "Gunakan JSON.")
			return
		}
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || input.Enabled == nil || dec.Decode(new(any)) != io.EOF {
			replyError(w, http.StatusBadRequest, "Status maintenance tidak valid.")
			return
		}
		desired = input.Enabled
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	manual, manualErr := flagExists(c.manualFlagPath)
	enabled, flagErr := flagExists(c.flagPath)
	if manualErr != nil || flagErr != nil {
		replyError(w, http.StatusInternalServerError, "Status maintenance gagal diperiksa.")
		return
	}
	current := status{Enabled: enabled || manual, ManualOverride: manual, BackendHealthy: c.backendHealthy(r.Context())}
	if desired == nil || *desired == current.Enabled {
		_ = json.NewEncoder(w).Encode(current)
		return
	}
	if !*desired && manual {
		replyError(w, http.StatusConflict, "Sakelar manual VPS masih aktif. Matikan sakelar manual terlebih dahulu.")
		return
	}
	if !*desired && !current.BackendHealthy {
		replyError(w, http.StatusConflict, "Backend belum merespons. Maintenance masih aktif.")
		return
	}
	if err := setFlag(c.flagPath, *desired); err != nil {
		replyError(w, http.StatusInternalServerError, "Status maintenance gagal diubah.")
		return
	}
	current.Enabled = *desired
	log.Printf("maintenance changed: enabled=%t", current.Enabled)
	_ = json.NewEncoder(w).Encode(current)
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
