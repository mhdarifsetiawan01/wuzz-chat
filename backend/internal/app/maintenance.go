package app

import (
	"net/http"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/maintenance"
)

// maintenanceMiddleware sits outside route auth so public API routes are paused too.
// Only credentials and explicitly scoped operator/provider routes can proceed during feature maintenance.
func (a *Application) maintenanceMiddleware(next http.Handler) http.Handler {
	if a.Maintenance.Dir == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if r.Method == http.MethodOptions || path == "/health" || path == "/internal/maintenance/ready" {
			next.ServeHTTP(w, r)
			return
		}
		mode := a.Maintenance.Mode()
		if mode == maintenance.ModeNormal {
			next.ServeHTTP(w, r)
			return
		}
		if mode == maintenance.ModeFeature {
			switch {
			case r.Method == http.MethodPost && (path == "/api/auth/login" ||
				path == "/api/auth/google" || path == "/api/auth/logout" || path == "/api/webhooks/livekit"):
				next.ServeHTTP(w, r)
				return
			case r.Method == http.MethodGet && path == api.VersionInfoPath:
				next.ServeHTTP(w, r)
				return
			}
			token, conflict := auth.ExtractRequestToken(r)
			if token == "" && !conflict && r.Header.Get("Authorization") == "" && r.Method == http.MethodGet &&
				path == "/api/config" && r.URL.Query().Get("maintenance_probe") == "login" {
				// This returns public configuration only, to leave the login screen available for testers.
				next.ServeHTTP(w, r)
				return
			}
			if !conflict && token != "" {
				claims, err := auth.ValidateToken(token)
				// The operator handlers still verify the current role after this gate.
				operatorLookup := r.Method == http.MethodGet &&
					(path == "/api/admin/staff/lookup" || path == api.VPSStatusPath || path == api.StorageStatusPath)
				if err == nil && claims.UserID != "" && (operatorLookup || a.Maintenance.Allows(claims.UserID)) {
					revocation, err := auth.CheckClaimsRevocation(claims)
					if err == nil && revocation == auth.NotRevoked {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
		}
		a.CorsValidator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			maintenance.Respond(w, mode)
		})).ServeHTTP(w, r)
	})
}
