#!/usr/bin/env bash
# Read-only static security baseline scan for wuzz-chat.
# Never modifies repository files and never prints secret contents.
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
cd "$REPO_ROOT"

PASS=0
WARN=0
FAIL=0

ok()   { printf '[PASS] %s\n' "$1"; PASS=$((PASS + 1)); }
warn() { printf '[WARN] %s\n' "$1"; WARN=$((WARN + 1)); }
fail() { printf '[FAIL] %s\n' "$1"; FAIL=$((FAIL + 1)); }

show_matches() {
  local label="$1"
  local output="$2"
  local level="${3:-warn}"
  if [[ -n "$output" ]]; then
    if [[ "$level" == "fail" ]]; then fail "$label"; else warn "$label"; fi
    printf '%s\n' "$output" | head -n 20
  else
    ok "$label"
  fi
}

echo "=== WuzzChat Security Baseline Scan (Read-Only) ==="

# 1. Tracked sensitive files (names only, never contents)
SENSITIVE_TRACKED="$(git ls-files | grep -E '(^|/)\.env($|\.)|service-account|8250b30f7e75|\.jks$|\.pem$|\.key$|keystore|google-services\.json$' | grep -v '\.example$' || true)"
show_matches "No sensitive/credential files tracked in git" "$SENSITIVE_TRACKED" "warn"

# 2. Hardcoded fallback JWT secrets or raw IPv4 comments in backend/internal
HARDCODED_JWT="$(grep -rnE 'wuzz-chat-super-secret|your_super_secret_jwt_key' backend/internal/ --exclude='*_test.go' || true)"
show_matches "No hardcoded fallback JWT secret in backend/internal" "$HARDCODED_JWT" "fail"

# 3. Command execution surface (os/exec)
EXEC_MATCHES="$(grep -rnE 'os/exec|exec\.Command' backend/internal/ --exclude='*_test.go' || true)"
show_matches "No os/exec or exec.Command in backend/internal" "$EXEC_MATCHES" "fail"

# 4. Unguarded webpush.SendNotification or ?key= API key URL params
WEBPUSH_MATCHES="$(grep -rnE 'webpush\.SendNotification\(' backend/internal/ --exclude='*_test.go' || true)"
show_matches "No unguarded webpush.SendNotification( without context/custom HTTPClient" "$WEBPUSH_MATCHES" "warn"

API_KEY_QUERY="$(grep -rnE '\?key=%s|\?key=' backend/internal/ --exclude='*_test.go' || true)"
show_matches "No API key passed via URL ?key= query string" "$API_KEY_QUERY" "warn"

# 5. Dangerous Web/Mobile JS sinks
# OfficialMediaPlayer.tsx is explicitly allowlisted ONLY for hardened YouTube-nocookie embed
# when incognito + allowFileAccess={false} + originWhitelist are present and onMessage is absent.
JS_SINKS="$(grep -rnE 'dangerouslySetInnerHTML|\.innerHTML\s*=|\beval\(|new Function\(|<WebView\b' frontend/app frontend/lib mobile/src 2>/dev/null | grep -v 'mobile/src/components/feed/OfficialMediaPlayer.tsx:.*<WebView' || true)"
if [[ -f mobile/src/components/feed/OfficialMediaPlayer.tsx ]]; then
  if ! grep -q 'allowFileAccess={false}' mobile/src/components/feed/OfficialMediaPlayer.tsx \
     || ! grep -q 'incognito' mobile/src/components/feed/OfficialMediaPlayer.tsx \
     || ! grep -q 'originWhitelist=' mobile/src/components/feed/OfficialMediaPlayer.tsx \
     || grep -q 'onMessage=' mobile/src/components/feed/OfficialMediaPlayer.tsx; then
    JS_SINKS="${JS_SINKS}"$'\n'"mobile/src/components/feed/OfficialMediaPlayer.tsx: WebView sandbox guard weakened"
  fi
fi
show_matches "No dangerous JS DOM/eval/WebView sinks" "$JS_SINKS" "fail"

# 6. Raw Linking.openURL outside mobile/src/utils/linkUtils.ts
RAW_LINKING="$(grep -rnE 'Linking\.openURL\(' mobile/src --exclude='linkUtils.ts' 2>/dev/null || true)"
show_matches "No raw Linking.openURL outside linkUtils.ts" "$RAW_LINKING" "warn"

# 7. Proxy logging of req.url in frontend/server.js
SERVER_URL_LOG="$(grep -nE 'console\.(log|info|warn|error).*req\.url' frontend/server.js 2>/dev/null || true)"
show_matches "No raw req.url logging in frontend/server.js" "$SERVER_URL_LOG" "warn"

# 8. Weak same-origin fetch check in frontend/app/chat/MessageBubble.tsx
WEAK_ORIGIN="$(grep -nE "startsWith\('/'\)|startsWith\(window\.location\.origin\)" frontend/app/chat/MessageBubble.tsx 2>/dev/null || true)"
show_matches "No weak startsWith origin check in MessageBubble.tsx" "$WEAK_ORIGIN" "warn"

# 9. backend/.dockerignore presence
if [[ -f backend/.dockerignore ]]; then
  ok "backend/.dockerignore exists"
else
  warn "backend/.dockerignore is missing"
fi

# 10. Go vet (offline-safe)
if command -v go >/dev/null 2>&1 && [[ -d backend ]]; then
  if (cd backend && go vet ./...); then
    ok "backend go vet ./... passed"
  else
    fail "backend go vet ./... failed"
  fi
else
  warn "go binary not available; skipped go vet"
fi

# 11. Optional govulncheck if installed
if command -v govulncheck >/dev/null 2>&1 && [[ -d backend ]]; then
  if (cd backend && govulncheck ./...); then
    ok "backend govulncheck ./... passed"
  else
    warn "backend govulncheck reported findings"
  fi
else
  echo "[INFO] govulncheck not installed; skipping dependency CVE check"
fi

echo "=== Summary: PASS=$PASS WARN=$WARN FAIL=$FAIL ==="
if [[ $FAIL -gt 0 ]]; then
  exit 1
fi
