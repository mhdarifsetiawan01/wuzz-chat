---
name: wuzz-chat-security
description: >-
  Project-specific defensive security runbook and audit skill for the wuzz-chat
  monorepo (Go backend, Next.js web/admin, Expo React Native mobile). Use when
  auditing security, reviewing PRs/features touching auth, sessions, WebSocket,
  WebRTC/LiveKit, Stars Wallet/Escrow, Play Billing, SSRF/outbound HTTP, media
  uploads, AI Memory prompts, E2EE key transfer, CORS/rate limits, or infra.
---

> 🎯 **Skill Indicator**: `[SKILL USED: wuzz-chat-security]`

# WuzzChat Security Runbook & Audit Skill

This workspace skill defines **project-specific** defensive security guardrails and audit procedures for `wuzz-chat`. It complements the global `security-and-hardening` skill — never duplicate general OWASP theory here; focus strictly on WuzzChat's actual architecture and attack surface.

## 1. Trust Boundaries & High-Value Assets

| Boundary | Components | High-Value Assets |
| :--- | :--- | :--- |
| **HTTP/REST & B2B Gateway** | `backend/internal/app/router.go`, `auth/`, `authz/`, `tenant/`, `api/` | Session JWTs, `wuzz_admin` / moderator actions, B2B tenant isolation, user PII |
| **Realtime (WS / WebRTC / LiveKit)** | `backend/internal/ws/`, `api/ice_handler.go`, `internal/live/` | Room confidentiality, signaling integrity, TURN credentials, paid-live gating |
| **Outbound Network (SSRF Surface)** | `link_preview.go`, `notification_handler.go`, `push/push.go`, `feed_media_verifier.go`, `ai/provider.go`, `notify/telegram.go`, `playbilling/client.go`, `frontend/server.js` | Internal VPS services, cloud metadata (`169.254.169.254`), `GEMINI_API_KEY`, Telegram bot token |
| **Media Storage & Serving** | `api/media_handler.go`, `api/upload_security.go`, `storage/{r2,supabase,local}_storage.go` | API origin XSS isolation (`/uploads/`), daily storage quota, R2 bucket integrity |
| **Financial & Monetization Ledger** | `store/stars*.go`, `playbilling/`, `live/monetization_service.go`, `group/invite_service.go` | `star_wallets`, `star_ledger`, `star_escrows`, creator payouts, paid-group access |
| **Client Storage & Execution** | `frontend/` (`localStorage`, `sessionStorage`, `IndexedDB`, `CacheStorage`, `sw.js`), `mobile/` (`SecureStore`, deep links, Android manifest) | E2EE private keys (ECDH P-256), admin/user JWTs, decrypted message cache |

## 2. Mandatory Security Guardrails (Every Feature / PR)

1. **Secrets & Startup**
   - Fail closed on startup if `JWT_SECRET` is missing, a known placeholder, or `< 32` bytes (outside explicit dev/test mode).
   - Never pass API keys in URL query strings (use headers such as `x-goog-api-key`); always redact secrets from `*url.Error` and API errors before logging or storing.
   - Never read, log, or commit `.env*`, service-account JSONs, keystores, or raw VPS IPs.

2. **Auth, Sessions & WebSocket**
   - Enforce `CheckRevocation` / token blacklist checks on **both** REST (`auth.RequireJWT`) and `/ws` upgrades — fail closed on DB lookup errors for sensitive routes.
   - Bind `device_id` strictly to `claims.DeviceID`; never auto-register or rebind another user's `device_id` during a WS handshake.
   - Unify token extraction precedence across `SuspensionMiddleware`, `LinkFreezeMiddleware`, and `ws.Handler`.
   - Require current password step-up before linking OAuth (`POST /api/auth/me/google`) to an account with `has_password = true`.
   - Revoke all user tokens (`RevokeAllUserTokens`), deactivate evicted device sessions, and kick WS clients on password change, device eviction, and admin revocation; always verify `RowsAffected()` on ownership-scoped `UPDATE`/`DELETE`.
   - Check default-tenant isolation (`claims.TenantID == "" || "default"`) on all global admin endpoints.

3. **SSRF & Outbound HTTP**
   - Every server-side HTTP request influenced by user input (including Link Preview **and** Web Push `endpoint`) MUST use `safeDialContext` IP pinning, block all private/loopback/link-local/metadata/CGNAT/IPv6 transition CIDRs, enforce `CheckRedirect` re-validation (or disable redirects), set an explicit timeout, and cap response bodies with `io.LimitReader`.
   - Validate Web Push endpoints as `https://` against an explicit push-provider allowlist.
   - Rate limit before performing DNS lookups on cache misses; never expose raw `err.Error()` DNS/dial failures.

4. **Uploads & Media Serving**
   - Use strict extension **allowlists** (never denylists); map unknown extensions to `.bin` + `application/octet-stream`.
   - Serve `/uploads/` with unconditional `Content-Security-Policy: default-src 'none'; sandbox` and `X-Content-Type-Options: nosniff`, defaulting to `Content-Disposition: attachment`.
   - Reserve upload quotas atomically before signing/uploading (include `ThumbSize` for videos); validate magic bytes (incl. ISO BMFF major brand for HEIC/HEIF) and URL schemes/origins on `media_url` & `avatar_url`.

5. **Financial, Live & Realtime Integrity**
   - Guard balance/slot/ticket/refresh/transfer mutations inside DB transactions with `SELECT ... FOR UPDATE`, partial unique indexes, `RowsAffected() == 1`, and idempotency keys.
   - In Live Streaming: check `!IsMutedByHost` in `JoinLive`, re-verify membership/ban/ticket on stage `accept`, isolate live chat/gift/stage broadcasts to ticket-checked rooms, enforce paused-slot caps on `PauseLive`, and evict active LiveKit participants on voided Play purchases.
   - Throttle database-heavy WS frames (`join`, `receipt`, `reaction`) per connection.

6. **Injection & AI Memory Safety**
   - Keep all SQL parameterized; escape `%`, `_`, `\` via `escapeLike` + `ESCAPE '\'` on every `LIKE`/`ILIKE` query.
   - Avoid `os/exec` unless strictly necessary with fixed argv and sanitized inputs.
   - Wrap untrusted forum content in randomized per-request delimiters, strip control chars / `\r\n` from metadata/content, truncate by runes, and enforce hard length + deduplicated evidence limits (max 3/decision) on LLM output.

7. **Web & Mobile Clients**
   - Never log `req.url` or query strings containing tokens (`frontend/server.js`). Prefer short-lived WS tickets over `?token=`.
   - Validate same-origin fetch targets with `new URL(target, window.location.origin)` (never `.startsWith('/')` or `.startsWith(origin)`).
   - Validate `?redirect=` targets and Service Worker `notificationclick` URLs strictly to same origin.
   - Maintain strict CSP & HSTS on web; isolate/protect `/admin` tokens (prefer `HttpOnly; Secure; SameSite=Strict` cookies on a dedicated subdomain).
   - On mobile, route all user/external links through `safeOpenUrl()`, allowlist server update URLs, validate deep-link URLs with `new URL()` + regex allowlists, and keep `android:allowBackup="false"` for release builds.

8. **Proxy, CORS & Rate Limiting**
   - Trust forwarding IP headers (`CF-Connecting-IP`, `X-Forwarded-For`, etc.) **only** when `r.RemoteAddr` falls within `TRUSTED_PROXY_CIDRS`; bound `IPRateLimiter` map size.
   - Apply `http.MaxBytesReader` consistently across JSON handlers and cap JSONB fields (e.g., `users.metadata`).
   - Fail closed on CORS when `CORS_ALLOWED_ORIGINS` is unset in non-dev; never use shared PaaS wildcards (`*.vercel.app`).
   - Gate `/api/docs` and `/api/openapi.yaml` behind an opt-in flag or admin auth; pin external docs scripts with SRI.

## 3. How to Run a WuzzChat Security Audit

1. **Automated Read-Only Baseline Scan**: Run from repo root:
   ```bash
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```
2. **Deep Manual Audit (9 Domains)**: Follow [attack-surface-checklist.md](./references/attack-surface-checklist.md) line by line against current code (read large files with `StartLine`/`EndLine`).
3. **Apply Standard Fixes**: Reference [remediation-patterns.md](./references/remediation-patterns.md) when proposing or implementing patches so fixes match repository conventions.
4. **Verify Before Declaring Safe**: After any security fix, run targeted Go tests (`go test ./...`), `go vet ./...`, frontend `npx tsc --noEmit && npm run build`, and mobile `npx tsc --noEmit && npm run test:unit`.

## 4. Reporting & Safety Rules

- **Verified Evidence Only**: Every finding must cite exact file path, line numbers, and observed code behavior — never speculate.
- **Severity Rubric**: Classify findings as `Critical`, `High`, `Medium`, `Low`, or `Info` with concrete impact and defensive remediation.
- **Defensive Only**: Never write offensive exploit scripts or weaponized payloads.
- **No Unsolicited Changes**: During audit-only requests, do not edit application code, commit, push, or deploy.
