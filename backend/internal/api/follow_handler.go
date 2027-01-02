package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

// Ready is set at startup from the persistent P7 cutover seal, together with DM/call enforcement.
type FollowHandler struct {
	Service *connection.FollowService
	Ready   bool
	Limiter *ratelimit.IPRateLimiter
}

func followError(w http.ResponseWriter, err error) {
	code, status := "CONTACT_POLICY_UNAVAILABLE", http.StatusServiceUnavailable
	switch {
	case errors.Is(err, connection.ErrInvalidFollow):
		code, status = "INVALID_ARGUMENT", 400
	case errors.Is(err, connection.ErrConnectionNotFound):
		code, status = "NOT_FOUND", 404
	case errors.Is(err, connection.ErrForbidden), errors.Is(err, connection.ErrContactRestricted):
		code, status = "CONTACT_RESTRICTED", 403
	case errors.Is(err, connection.ErrFollowStale):
		code, status = "FOLLOW_REQUEST_STALE", 409
	case errors.Is(err, connection.ErrCooldownActive):
		code, status = "FOLLOW_COOLDOWN", 429
	case errors.Is(err, connection.ErrRateLimitExceeded), errors.Is(err, connection.ErrDailyLimitExceeded), errors.Is(err, connection.ErrMaxPendingExceeded):
		code, status = "RATE_LIMITED", 429
	}
	if status == 429 {
		retryAfter := 60
		var retry *connection.FollowRetryError
		if errors.As(err, &retry) && retry.Seconds > 0 {
			retryAfter = retry.Seconds
		}
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	message := "Kontak tidak tersedia"
	if status != 403 && status != 503 {
		message = code
	}
	writeConnectionJSON(w, status, map[string]string{"error": message, "code": code})
}

func decodeFollowBody(w http.ResponseWriter, r *http.Request, out any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return connection.ErrInvalidFollow
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return connection.ErrInvalidFollow
	}
	return nil
}

func (h *FollowHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeConnectionError(w, 401, "Unauthorized")
		return
	}
	if h == nil || !h.Ready || h.Service == nil {
		followError(w, connection.ErrContactUnavailable)
		return
	}
	actor := claims.UserID
	if h.Limiter != nil && !h.Limiter.Allow(tenantshared.MustFromContext(r.Context()).TenantID()+":"+actor) {
		followError(w, connection.ErrRateLimitExceeded)
		return
	}
	var out any
	var err error
	path := strings.TrimPrefix(r.URL.Path, "/api/follows/")
	switch {
	case r.URL.Path == "/api/auth/me/contact-privacy":
		if r.Method != http.MethodGet && r.Method != http.MethodPatch {
			w.WriteHeader(405)
			return
		}
		var patch *connection.PrivacyPatch
		if r.Method == http.MethodPatch {
			// Explicit null must be rejected, including null for the entire object.
			var raw map[string]json.RawMessage
			if err = decodeFollowBody(w, r, &raw); err == nil {
				if raw == nil {
					err = connection.ErrInvalidFollow
				}
				for key, value := range raw {
					if string(value) == "null" || (key != "is_private_account" && key != "dm_privacy" && key != "call_privacy") {
						err = connection.ErrInvalidFollow
					}
				}
				if err == nil {
					b, _ := json.Marshal(raw)
					patch = &connection.PrivacyPatch{}
					if json.Unmarshal(b, patch) != nil {
						err = connection.ErrInvalidFollow
					}
				}
			}
		}
		if err == nil {
			out, err = h.Service.Privacy(r.Context(), actor, patch)
		}
	case path == "followers" || path == "following" || path == "requests":
		if r.Method != http.MethodGet {
			w.WriteHeader(405)
			return
		}
		kind := path
		if path == "requests" {
			kind = r.URL.Query().Get("direction")
			if kind != "incoming" && kind != "outgoing" {
				err = connection.ErrInvalidFollow
			}
		}
		// Lists are always owned by the session. Reject misleading owner selectors.
		for key := range r.URL.Query() {
			if key != "direction" && key != "cursor" && key != "limit" {
				err = connection.ErrInvalidFollow
			}
		}
		limit := 0
		if text := r.URL.Query().Get("limit"); text != "" {
			parsed, parseErr := strconv.Atoi(text)
			if parseErr != nil || parsed < 1 {
				err = connection.ErrInvalidFollow
			} else {
				limit = parsed
			}
		}
		if err == nil {
			out, err = h.Service.List(r.Context(), actor, kind, r.URL.Query().Get("cursor"), limit)
		}
	case strings.HasPrefix(path, "followers/"):
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		follower := strings.TrimPrefix(path, "followers/")
		query, parseErr := url.ParseQuery(r.URL.RawQuery)
		if parseErr != nil || len(query) != 1 || len(query["follow_id"]) != 1 || strings.Contains(follower, "/") || r.ContentLength != 0 {
			err = connection.ErrInvalidFollow
		} else if err = h.Service.RemoveFollower(r.Context(), actor, follower, query.Get("follow_id")); err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	case strings.HasPrefix(path, "requests/"):
		if r.Method != http.MethodPatch {
			w.WriteHeader(405)
			return
		}
		var body struct {
			Decision string `json:"decision"`
		}
		if err = decodeFollowBody(w, r, &body); err == nil {
			out, err = h.Service.Review(r.Context(), actor, strings.TrimPrefix(path, "requests/"), body.Decision)
		}
	case strings.HasPrefix(path, "status/"):
		if r.Method != http.MethodGet {
			w.WriteHeader(405)
			return
		}
		out, err = h.Service.Status(r.Context(), actor, strings.TrimPrefix(path, "status/"))
	default:
		if path == "" || strings.Contains(path, "/") {
			w.WriteHeader(404)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var body map[string]any
			if err = decodeFollowBody(w, r, &body); err == nil {
				if body == nil || len(body) != 0 {
					err = connection.ErrInvalidFollow
				}
			}
			if err == nil {
				out, err = h.Service.Mutate(r.Context(), actor, path, "follow")
			}
		case http.MethodDelete:
			_, err = h.Service.Mutate(r.Context(), actor, path, "unfollow")
			if err == nil {
				w.WriteHeader(204)
				return
			}
		default:
			w.WriteHeader(405)
			return
		}
	}
	if err != nil {
		followError(w, err)
		return
	}
	writeConnectionJSON(w, 200, out)
}

// profileCounts applies the profile audience before writing the identity payload.
func (h *FollowHandler) profileCounts(w http.ResponseWriter, r *http.Request, actor, target string, profile any) bool {
	if h == nil || !h.Ready {
		return false
	}
	w.Header().Set("Cache-Control", "private, no-store")
	counts, err := h.Service.Counts(r.Context(), actor, target)
	if err != nil {
		followError(w, err)
		return true
	}
	b, err := json.Marshal(profile)
	if err != nil {
		followError(w, err)
		return true
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil {
		followError(w, connection.ErrContactUnavailable)
		return true
	}
	fields["is_private_account"], _ = json.Marshal(counts.Private)
	delete(fields, "follower_count")
	delete(fields, "following_count")
	if !counts.Blocked {
		fields["follower_count"], _ = json.Marshal(counts.Followers)
		if counts.Following != nil || r.URL.Query().Get("social") == "1" {
			fields["following_count"], _ = json.Marshal(counts.FollowingTotal)
		}
	}
	if actor != target {
		delete(fields, "active_device_id")
	}
	if !counts.CanViewProfile {
		for _, key := range []string{"bio", "metadata", "status_message", "role", "created_at", "last_seen"} {
			delete(fields, key)
		}
	}
	if r.URL.Query().Get("social") == "1" {
		fields["social_profile_access"], _ = json.Marshal(counts.CanViewProfile)
	}
	writeConnectionJSON(w, 200, fields)
	return true
}
