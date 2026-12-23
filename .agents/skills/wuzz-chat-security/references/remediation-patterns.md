# WuzzChat Defensive Remediation Patterns

Canonical fix patterns tailored to WuzzChat's Go backend, Next.js frontend/proxy, and Expo React Native mobile app.

## 1. Fail-Closed `JWT_SECRET` & Strict Validation (`backend/internal/auth/jwt.go`)
```go
// Call once at startup from app bootstrap using validated config.
func InitJWTSecret(secret string, allowDevFallback bool) error {
	if secret == "" || secret == "wuzz-chat-super-secret-key-2026" || secret == "your_super_secret_jwt_key_wuzz_chat_2026" {
		if !allowDevFallback {
			return errors.New("JWT_SECRET wajib disetel di lingkungan non-dev")
		}
		return nil
	}
	if len(secret) < 32 && !allowDevFallback {
		return errors.New("JWT_SECRET minimal 32 byte (256-bit)")
	}
	jwtSecret = []byte(secret)
	return nil
}

// In ValidateToken:
token, err := jwt.ParseWithClaims(
	tokenString,
	claims,
	func(t *jwt.Token) (any, error) { return jwtSecret, nil },
	jwt.WithValidMethods([]string{"HS256"}),
	jwt.WithExpirationRequired(),
	jwt.WithIssuer("wuzz-chat"),
)
```

## 2. Expanded SSRF CIDR Blocklist & Safe Web Push HTTP Client
Add these IPv6 transition/reserved blocks to `extraBlockedNets` in `backend/internal/api/link_preview.go` (and share the dialer with `backend/internal/push/push.go`):
```go
var extraBlockedCIDRs = []string{
	// IPv4 reserved / special
	"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
	// IPv6 transition / reserved / site-local
	"::/96", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48",
	"fec0::/10", "2002::/16", "2001::/32", "100::/64", "2001:db8::/32",
}
```
For Web Push (`push.go`):
- Validate `endpoint` scheme is `https` and host matches an explicit allowlist (`fcm.googleapis.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`, `*.push.apple.com`).
- Call `webpush.SendNotificationWithContext(ctx, payload, sSubscription, &webpush.Options{HTTPClient: safePushClient, ...})` where `safePushClient` has `Timeout: 10 * time.Second`, `Transport: &http.Transport{DialContext: safeDialContext}`, and `CheckRedirect` returning `http.ErrUseLastResponse`.

## 3. WebSocket `/ws` Revocation & `device_id` Binding (`backend/internal/ws/handler.go`)
- Always verify `auth.GetTokenChecker()` before `upgrader.Upgrade` (fail closed on DB errors).
- When `claims.DeviceID != ""`, enforce `deviceID == claims.DeviceID` (reject overrides) and never auto-register or rebind a `devices` row owned by another `user_id`.
- Extract token using the exact same precedence helper across `SuspensionMiddleware`, `LinkFreezeMiddleware`, and `ws.Handler` (reject conflicting header vs query tokens).
- Preferred long-term pattern: issue a 30s single-use WS ticket via `POST /api/ws-ticket` instead of passing 30-day JWTs in `?token=`.

## 4. Trusted-Proxy IP Extraction & Bounded Rate Limiter (`backend/internal/shared/ratelimit/ratelimit.go`)
```go
func GetClientIP(r *http.Request, trustedCIDRs []*net.IPNet, header string) string {
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if isTrustedProxy(remoteIP, trustedCIDRs) && header != "" {
		if candidate := firstValidIP(r.Header.Get(header)); candidate != "" {
			return candidate
		}
	}
	return remoteIP.String()
}
```
- Bound `IPRateLimiter.requests` (e.g., max 10,000 keys with oldest-entry eviction) to prevent header-rotation OOM.

## 5. Uploads Strict Allowlist & Unconditional Sandbox Headers (`backend/internal/api/upload_security.go`)
- Replace `blockedUploadExts` denylist with an explicit safe extension allowlist; unknown extensions become `.bin` + `application/octet-stream`.
- Apply `Content-Security-Policy: default-src 'none'; sandbox` and `X-Content-Type-Options: nosniff` to **every** `/uploads/` response unconditionally.
- Default `Content-Disposition: attachment` for everything except an explicit passive media allowlist (`.jpg`, `.jpeg`, `.png`, `.webp`, `.gif`, `.mp4`, `.webm`, `.mp3`, `.ogg`, `.m4a`, `.wav`).

## 6. Atomic Ownership, Refresh & Quota Guards
- **Session revocation**: check `res.RowsAffected() == 1` before inserting into `revoked_tokens`.
- **Token refresh**: `UPDATE sessions SET is_revoked = TRUE WHERE id = $1 AND user_id = $2 AND is_revoked = FALSE` inside a transaction (`RowsAffected == 1`) *before* inserting the replacement session.
- **Upload quota**: reserve ticket inside a per-user locked transaction (`pg_advisory_xact_lock`) including `ThumbSize` for videos, rolling back/deleting if signing or upload fails.
- **Live sessions**: partial unique index on `live_sessions(group_id) WHERE status = 'live' AND ended_at IS NULL`, plus paused-slot check inside `PauseLive`.
- **Play Billing voided pagination**: use `q.Set("token", pageToken)` (not `pageSelection.token`), guard against duplicate `nextPageToken`, and evict revoked `(live_id, user_id)` participants from LiveKit.

## 7. AI Memory Prompt Safety (`backend/internal/ai/`)
- Send Gemini key via header `req.Header.Set("x-goog-api-key", g.apiKey)` (never `?key=`).
- Wrap untrusted discussion transcripts in a randomized per-request tag (e.g., `<discussion_data_${hex}>`) and strip `\r`/`\n`/control chars from titles and nicknames.
- Truncate by runes (`[]rune`), enforce max lengths on `Summary`/`Decisions`/`JourneyLite`, deduplicate `EvidenceMessageIDs`, and cap at `3` per decision.

## 8. Web & Proxy Safe URL / Logging Patterns
- **`frontend/server.js`**: log only `new URL(req.url, 'http://localhost').pathname` (never `req.url`), guard `proxy.on('error')` with `!res.headersSent && !res.writableEnded`, and reject `..` path segments.
- **`frontend/app/chat/MessageBubble.tsx`**:
```ts
const parsed = new URL(targetUrl, window.location.origin)
const isSafeInternal =
  parsed.origin === window.location.origin &&
  (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
  parsed.pathname.startsWith('/uploads/')
```
- **Safe redirect (`login/page.tsx`, `register/page.tsx`, `sw.js`)**:
```ts
export function getSafeInternalPath(raw: string | null, fallback = '/chat'): string {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//') || raw.startsWith('/\\')) {
    return fallback
  }
  try {
    const parsed = new URL(raw, window.location.origin)
    return parsed.origin === window.location.origin ? `${parsed.pathname}${parsed.search}${parsed.hash}` : fallback
  } catch {
    return fallback
  }
}
```

## 9. Mobile Safe Links & Container Hygiene
- Route profile links through `safeOpenUrl()` (`mobile/src/utils/linkUtils.ts`).
- Allowlist app update/download URLs (`https://play.google.com/...`, `https://chat.wuzzhub.id/...`, `market://details?id=com.wuzzchat.mobile`).
- Parse deep links with `new URL()` and strict regex allowlists (`^[a-zA-Z0-9_.-]{3,30}$`, `^(grp|sub|dm)_[a-zA-Z0-9_-]+$`).
- Add `backend/.dockerignore` excluding `.env*`, `*.db*`, `service-account*.json`, `.git`, and `*_test.go`; pin Docker base images; set `android:allowBackup="false"` on release Android builds.
