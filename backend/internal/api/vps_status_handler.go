package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const VPSStatusPath = "/api/admin/vps-status"

const (
	vpsStatusFile = "status.json"
	maxVPSStatus  = 32 * 1024
	maxVPSHistory = 60
	vpsStaleAfter = 5 * time.Minute
)

var vpsRevision = regexp.MustCompile("^[a-f0-9]{12}$")

type vpsUsage struct {
	TotalBytes     uint64 `json:"total_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
}

type vpsSample struct {
	At     time.Time `json:"at"`
	CPU    float64   `json:"cpu_percent"`
	Memory float64   `json:"memory_percent"`
}

type vpsBuildCache struct {
	UsedBytes   uint64     `json:"used_bytes"`
	TargetBytes uint64     `json:"target_bytes"`
	LastPruneAt *time.Time `json:"last_prune_at,omitempty"`
}

type vpsServices struct {
	Backend string `json:"backend"`
	Nginx   string `json:"nginx"`
	Coturn  string `json:"coturn"`
}

type vpsBackup struct {
	CreatedAt time.Time `json:"created_at"`
	SizeBytes uint64    `json:"size_bytes"`
	Archive   string    `json:"archive"`
}

type vpsSnapshot struct {
	CollectedAt time.Time        `json:"collected_at"`
	Disk        vpsUsage         `json:"disk"`
	Memory      vpsUsage         `json:"memory"`
	History     []vpsSample      `json:"history"`
	Docker      *dockerDiskUsage `json:"docker,omitempty"`
	BuildCache  *vpsBuildCache   `json:"build_cache,omitempty"`
	Services    vpsServices      `json:"services"`
	Backup      *vpsBackup       `json:"backup,omitempty"`
	Revision    string           `json:"checkout_revision,omitempty"`
}

// VPSStatusHandler serves an allowlisted host snapshot. The container reads the
// snapshot through a read-only mount and needs no access to the Docker socket.
type VPSStatusHandler struct {
	dir      string
	roles    authz.RoleLookup
	mode     func() string
	minBuild int
}

func NewVPSStatusHandler(dir string, roles authz.RoleLookup, mode func() string, minBuild int) *VPSStatusHandler {
	return &VPSStatusHandler{dir: dir, roles: roles, mode: mode, minBuild: minBuild}
}

func (h *VPSStatusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !requireAdminDiagnostics(w, r, h.roles) {
		return
	}

	now := time.Now()
	snapshot := readVPSSnapshot(h.dir, now)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Snapshot        *vpsSnapshot `json:"snapshot"`
		Stale           bool         `json:"stale"`
		MaintenanceMode string       `json:"maintenance_mode"`
		MinMobileBuild  int          `json:"min_mobile_build"`
	}{
		Snapshot: snapshot, Stale: snapshot != nil && now.Sub(snapshot.CollectedAt) > vpsStaleAfter,
		MaintenanceMode: h.mode(), MinMobileBuild: h.minBuild,
	})
}

// requireAdminDiagnostics rechecks the current role and revocation on each read.
func requireAdminDiagnostics(w http.ResponseWriter, r *http.Request, roles authz.RoleLookup) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeRoleLabelError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Gunakan GET")
		return false
	}

	header := r.Header.Values("Authorization")
	if len(header) != 1 || !strings.HasPrefix(header[0], "Bearer ") || r.URL.Query().Has("token") {
		writeRoleLabelError(w, http.StatusUnauthorized, "unauthorized", "Sesi admin diperlukan")
		return false
	}
	claims, err := auth.ValidateToken(strings.TrimSpace(strings.TrimPrefix(header[0], "Bearer ")))
	if err != nil || claims.UserID == "" || claims.ID == "" || claims.IssuedAt == nil || claims.ExpiresAt == nil {
		writeRoleLabelError(w, http.StatusUnauthorized, "unauthorized", "Sesi admin tidak valid")
		return false
	}
	if !store.IsAdmin(claims.SystemRole) || claims.TenantID != "" && claims.TenantID != "default" {
		writeRoleLabelError(w, http.StatusForbidden, "admin_only", "Halaman ini khusus Admin Utama")
		return false
	}
	if auth.GetTokenChecker() == nil || roles == nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "auth_unavailable", "Akses admin belum dapat diverifikasi")
		return false
	}
	revocation, err := auth.CheckClaimsRevocation(claims)
	if err != nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "auth_unavailable", "Akses admin belum dapat diverifikasi")
		return false
	}
	if revocation != auth.NotRevoked {
		writeRoleLabelError(w, http.StatusUnauthorized, "unauthorized", "Sesi admin sudah berakhir")
		return false
	}
	role, err := roles.SystemRoleOf(r.Context(), claims.UserID)
	if err != nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "auth_unavailable", "Akses admin belum dapat diverifikasi")
		return false
	}
	if !store.IsAdmin(role) {
		writeRoleLabelError(w, http.StatusForbidden, "admin_only", "Halaman ini khusus Admin Utama")
		return false
	}

	return true
}

func readVPSSnapshot(dir string, now time.Time) *vpsSnapshot {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	info, err := root.Lstat(vpsStatusFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxVPSStatus {
		return nil
	}
	file, err := root.Open(vpsStatusFile)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxVPSStatus+1))
	if err != nil || len(data) > maxVPSStatus {
		return nil
	}
	var s vpsSnapshot
	if json.Unmarshal(data, &s) != nil || s.CollectedAt.IsZero() || s.CollectedAt.After(now.Add(time.Minute)) ||
		s.Disk.TotalBytes == 0 || s.Disk.AvailableBytes > s.Disk.TotalBytes ||
		s.Memory.TotalBytes == 0 || s.Memory.AvailableBytes > s.Memory.TotalBytes ||
		len(s.History) == 0 || len(s.History) > maxVPSHistory {
		return nil
	}
	for i, sample := range s.History {
		if sample.At.IsZero() || sample.At.After(s.CollectedAt) || sample.CPU < 0 || sample.CPU > 100 ||
			sample.Memory < 0 || sample.Memory > 100 || i > 0 && !sample.At.After(s.History[i-1].At) {
			return nil
		}
	}
	for _, service := range []*string{&s.Services.Backend, &s.Services.Nginx, &s.Services.Coturn} {
		switch *service {
		case "healthy", "running", "starting", "unhealthy", "stopped":
		default:
			*service = "unknown"
		}
	}
	if s.Backup != nil {
		if s.Backup.CreatedAt.IsZero() || s.Backup.CreatedAt.After(s.CollectedAt) || s.Backup.SizeBytes == 0 {
			s.Backup = nil
		} else {
			switch s.Backup.Archive {
			case "readable", "unreadable":
			default:
				s.Backup.Archive = "unknown"
			}
		}
	}
	if !vpsRevision.MatchString(s.Revision) {
		s.Revision = ""
	}
	return &s
}
