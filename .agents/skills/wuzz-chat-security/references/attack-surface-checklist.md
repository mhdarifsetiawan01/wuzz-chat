# WuzzChat 9-Domain Attack Surface Checklist

Use this checklist during defensive security audits and PR reviews. Always verify directly against current source code and cite exact file paths + line numbers.

## Domain 1: SSRF & Outbound Network
- [ ] `backend/internal/api/link_preview.go`: `safeDialContext` IP pinning, expanded IPv6 transition/reserved CIDRs (`::/96`, `::ffff:0:0/96`, `64:ff9b::/96`, `64:ff9b:1::/48`, `fec0::/10`, `2002::/16`, `2001::/32`, `100::/64`, `2001:db8::/32`), `CheckRedirect` validation (max 3), `io.LimitReader`, request `ctx`, exact YouTube hostname check, rate limit **before** DNS lookup, generic error messages, bounded URL length & cache key normalization.
- [ ] `backend/internal/api/notification_handler.go` + `backend/internal/push/push.go`: Web Push `endpoint` allowlist (`https://` + known push providers), `webpush.SendNotificationWithContext`, custom `HTTPClient` with `safeDialContext`, disabled redirects, explicit timeout, and bounded body read.
- [ ] `backend/internal/api/feed_media_verifier.go` & `backend/internal/storage/{r2,supabase}_storage.go`: URL origin enforcement when R2 is enabled, bounded Range GET reads, timeouts.
- [ ] `backend/internal/ai/provider.go`: API keys passed via headers (`x-goog-api-key`), NOT URL query strings; redacted transport errors; `io.LimitReader` on LLM responses.
- [ ] `backend/internal/notify/telegram.go`, `backend/internal/playbilling/client.go`: Token redaction, timeouts, bounded reads.
- [ ] `frontend/server.js`: Normalized proxy path gate (`/api/`, `/uploads/`), no `..` traversal, safe `proxy.on('error')` with `!res.headersSent`.

## Domain 2: Auth, Session, RBAC & B2B Gateway
- [ ] `backend/internal/auth/jwt.go` & `backend/internal/shared/config/config.go`: Startup fails closed if `JWT_SECRET` is missing, default placeholder, or `< 32` bytes; `ValidateToken` pins `HS256`, `WithExpirationRequired()`, and `WithIssuer("wuzz-chat")`.
- [ ] `backend/internal/auth/middleware.go`: Revocation check fails closed on DB error for privileged/sensitive routes; `?token=` query string rejected on REST endpoints.
- [ ] `backend/internal/authz/google_auth.go` & `backend/internal/api/auth_google_handler.go`: Linking Google (`POST /api/auth/me/google`) requires password step-up when `has_password == true`; `LinkToken` checks `!IsTokenRevoked`; single-use replay guard on fresh Google ID tokens for step-up re-auth.
- [ ] `backend/internal/authz/service.go` & `backend/internal/store/session_store.go`: `RevokeSession` checks `RowsAffected()`; `RefreshToken` atomically revokes old session first in a transaction; non-empty `device_id` enforced; `ChangePassword` calls `RevokeAllUserTokens` + kicks WS; device eviction revokes evicted device sessions.
- [ ] `backend/internal/store/token_store.go`, `moderation_users_store.go`, `account_eraser.go`: No unbounded stale `userRevocationsCache` bypassing admin session revocation or admin user deletion.
- [ ] `backend/internal/api/tenant_middleware.go`, `b2b_middleware.go`, `provisioning_handler.go`, `tenant/service.go`: Dummy bcrypt compare on missing/inactive `app_id`; rate limits on `/api/v1/auth/provision-token` & `/exchange`; no raw `err.Error()` on HTTP 500; JWT-over-header tenant pinning.
- [ ] `backend/internal/api/{role_labels,upload_settings,moderation}_handler.go`: Default-tenant check on global admin endpoints; `roleResolver` fails startup if DB store init fails.
- [ ] `backend/internal/api/chat_handler.go` (`/api/auth/public-key`, `/api/users/public-key`): Protected against unauthenticated enumeration & cross-tenant probing.

## Domain 3: WebSocket, WebRTC & LiveKit
- [ ] `backend/internal/app/router.go` & `backend/internal/ws/handler.go`: `/ws` enforces JWT revocation checks; `device_id` bound to `claims.DeviceID`; no auto-registration or cross-user `device_id` overwrite.
- [ ] `backend/internal/api/suspension_middleware.go` & `link_freeze_middleware.go`: Token extraction precedence matches `ws.Handler` identically; re-check suspension/freeze before WS upgrade.
- [ ] `backend/internal/ws/client.go` & `hub.go`: Per-connection rate limit on `join`, `receipt`, `reaction`, and malformed frames; `isAuthorizedForRoom` fail-closed; `MediaURL` scheme/origin allowlist + `MediaType` enum + `FileSize >= 0`; WebRTC signaling restricted to `dm_` rooms with SDP size cap.
- [ ] `backend/internal/ws/live_events.go`: Paid live chat/gift/stage events isolated from non-ticketed and kicked group members.
- [ ] `backend/internal/live/{service,stage_service,livekit_provider}.go`: `JoinLive` checks `!IsMutedByHost` (fail closed); stage `accept` re-checks membership, ban & ticket; `PauseLive` enforces paused-slot quota; partial unique index on active live per group; webhook enforces `WithExpirationRequired()` + event-ID replay dedup.
- [ ] `backend/internal/api/ice_handler.go`: JWT auth, per-user rate limit, short TURN TTL, `Cache-Control: no-store`.

## Domain 4: Financial & Monetization Integrity
- [ ] `backend/internal/store/stars*.go`: Append-only `star_ledger`, unique `idempotency_key`, atomic non-negative wallet `UPDATE`, deterministic lock ordering, `StarValueMinor` sane upper bound.
- [ ] `backend/internal/playbilling/{client,service,token}.go`: `ListVoided` uses REST query param `token` (not `pageSelection.token`) + duplicate-page loop guard + alert on `Truncated`; `obfuscatedExternalAccountId` matches account hash; `token_hash` dedup PK; active LiveKit participant evicted on ticket void.
- [ ] `backend/internal/group/invite_service.go` & `api/group_invite_handler.go`: High-entropy tokens, uniform not-found errors, paid-group bypass blocked across all join paths, transactional link reset, rate limits.

## Domain 5: Uploads, Media & Storage
- [ ] `backend/internal/api/upload_security.go` & `media_handler.go`: Strict extension allowlist (blocks `.xht`, `.xhtm`, `.rdf`, `.svg`, `.html`, `.xml`, etc.); unconditional `CSP: default-src 'none'; sandbox` + `nosniff` on `/uploads/`; default `Content-Disposition: attachment` for non-safe-inline types; handle `Read`/`Seek` errors; fail closed on `userStore == nil` in ACK.
- [ ] Quota & size integrity: Atomic quota reservation (no TOCTOU race); `ThumbSize` included for `purpose=video`; Supabase direct upload size enforced or disallowed without signed `Content-Length`.
- [ ] `backend/internal/api/upload_security.go` & `storage/local_storage.go`: No directory listing, `subFolder`/`TenantID` validated against separators, symlink checks (`EvalSymlinks`/`Lstat`).
- [ ] `backend/internal/api/upload_security.go` (`validateFeedImage`): ISO BMFF major brand verified for `.heic`/`.heif`.

## Domain 6: Injection & LLM Prompt Injection
- [ ] `backend/internal/store/*.go`: All queries parameterized; `escapeLike` + `ESCAPE '\'` + length cap on `SearchMessages`, `SearchUsersWithContext`, `SearchPublicGroups`.
- [ ] Entire `backend/`: Check for any `os/exec` / `exec.Command` introduction (currently zero).
- [ ] `backend/internal/ai/{service,provider,processor}.go`: Randomized per-request boundary tags in `BuildUserPrompt`; strip `\r\n`/control chars from `ForumTitle`/`GroupTitle`/`Nickname`/`Content`; rune-safe truncation; hard length limits + deduplicated max 3 `EvidenceMessageIDs` in `ParseStructuredOutput`.
- [ ] `frontend/` & `mobile/`: Zero `dangerouslySetInnerHTML`, `innerHTML`, `eval(`, `new Function`, or unhardened `WebView`.

## Domain 7: E2EE & Cryptography
- [ ] `backend/internal/api/transfer_handler.go` & `store/transfer_store.go`: CSPRNG server-generated (or high-entropy validated) `session_token`; uniform `404` for unauthorized/not-found (no existence oracle); `req.DeviceID` validated against `claims.DeviceID` / owned devices; atomic single-use consume + wipe.
- [ ] `frontend/lib/crypto/*` & `frontend/public/sw.js`: Public/private keypair correspondence check on Web transfer import; clear `/__e2ee_identity` in `CacheStorage` on logout (or scope by `userId`); avoid `Math.random()` fallback; warn on unexpected plaintext messages in E2EE DM rooms.
- [ ] `mobile/src/services/{crypto,keyTransfer,secureStorage}.ts`: SecureStore only (no `AsyncStorage` for secrets), serialized write locks, memory cache zeroing on logout/4001/reset.

## Domain 8: API Gateway, CORS, Rate Limiting & Headers
- [ ] `backend/internal/shared/ratelimit/ratelimit.go`: Forwarding IP headers trusted ONLY from `TRUSTED_PROXY_CIDRS`; bounded key map size; rate limits on `/api/users/search`, `/api/users/profile`, `/api/auth/refresh`, `/api/auth/sessions/`, `/api/notifications/subscribe`, `/api/v1/auth/*`.
- [ ] `backend/internal/shared/cors/cors.go`: Fail-closed when `CORS_ALLOWED_ORIGINS` is unset in production; no `filepath.Match` shared PaaS wildcards (`*.vercel.app`); reject `Origin: null`.
- [ ] `backend/internal/app/router.go` & `api/openapi_handler.go`: Global `http.MaxBytesReader` on JSON endpoints; bounded `users.metadata`; global HTTP security headers (`nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `HSTS`, `Cache-Control: no-store` on auth); `/api/docs` & `/api/openapi.yaml` gated in production + pinned Scalar SRI.
- [ ] `frontend/next.config.ts` & `frontend/server.js`: CSP & HSTS headers configured; remove deprecated `X-XSS-Protection: 1; mode=block`; ensure `/uploads/*` & `/api/*` proxies preserve security headers; never log `req.url` with query strings; guard `proxy.on('error')` with `!res.headersSent`.
- [ ] `frontend/app/chat/MessageBubble.tsx`, `frontend/app/login/page.tsx`, `frontend/app/register/page.tsx`, `frontend/public/sw.js`: Safe `new URL()` same-origin checks; safe `?redirect=` validation (reject `//` and `/\`); SW `notificationclick` origin guard.
- [ ] `frontend/lib/admin-api.ts`: Plan/verify isolation of `/admin` JWT (HttpOnly cookie / dedicated subdomain) to minimize shared-origin XSS blast radius.

## Domain 9: Supply Chain, Mobile Native & Infra
- [ ] `backend/Dockerfile` & `backend/docker-compose.yml`: `backend/.dockerignore` present; pinned base image versions/digests; `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, `read_only: true`, resource limits, `HEALTHCHECK`.
- [ ] `mobile/app.json`, `mobile/plugins/*`, `mobile/android/`: `android:allowBackup="false"` on release; `usesCleartextTraffic` debug-only; R8 enabled; fail-closed release signing; `safeOpenUrl()` used everywhere (incl. `UserProfileScreen.tsx`); allowlist update URLs in `UpdateBanner`/`ForceUpdateModal`/`SettingsScreen`; strict `new URL()` + regex allowlist in `App.tsx` deep-link parsing.
- [ ] Dependencies & Git hygiene: Zero secrets/keystores tracked in `git ls-files`; API key restrictions verified for `mobile/google-services.json`; replace unmaintained `http-proxy` in `frontend/package.json`; run `go vet ./...` / `govulncheck ./...`.
