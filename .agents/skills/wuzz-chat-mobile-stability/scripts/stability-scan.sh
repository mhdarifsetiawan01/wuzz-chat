#!/usr/bin/env bash
# Read-only mobile stability & anti-force-close baseline scan for wuzz-chat.
# Never modifies repository files.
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

echo "=== WuzzChat Mobile Stability & Anti-Force-Close Scan (Read-Only) ==="

# 1. RN Fabric Animated safety: conditional Animated.Value vs literal primitive in transform/opacity
CONDITIONAL_ANIM="$(node -e '
const fs = require("fs");
const path = require("path");
const root = path.resolve("mobile/src");
const findings = [];
function walk(dir) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(full);
    else if (/\.(ts|tsx)$/.test(ent.name)) {
      const src = fs.readFileSync(full, "utf8");
      if (!src.includes("Animated.Value")) continue;
      const lines = src.split(/\r?\n/);
      lines.forEach((line, i) => {
        if (/(scale|translateX|translateY|rotate|opacity)\s*:\s*[^,\n]*\?[^:\n]*:\s*-?\d/.test(line)) {
          findings.push(`${path.relative(process.cwd(), full)}:${i + 1}: ${line.trim()}`);
        }
      });
    }
  }
}
walk(root);
if (findings.length) console.log(findings.join("\n"));
')"
show_matches "No conditional Animated.Value vs primitive swap in styles" "$CONDITIONAL_ANIM" "fail"

# 2. RN Fabric Animated safety: unmemoized .interpolate() / Animated.multiply() in render scope
UNMEMOIZED_INTERP="$(node -e '
const fs = require("fs");
const path = require("path");
const root = path.resolve("mobile/src");
const findings = [];
function walk(dir) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(full);
    else if (/\.(ts|tsx)$/.test(ent.name)) {
      const src = fs.readFileSync(full, "utf8");
      if (!src.includes(".interpolate(")) continue;
      const lines = src.split(/\r?\n/);
      lines.forEach((line, i) => {
        if (!line.includes(".interpolate(")) return;
        const ctx = lines.slice(Math.max(0, i - 20), i + 1).join("\n");
        if (!/use(?:Ref|Memo)\s*\(/.test(ctx)) {
          findings.push(`${path.relative(process.cwd(), full)}:${i + 1}: ${line.trim()}`);
        }
      });
    }
  }
}
walk(root);
if (findings.length) console.log(findings.join("\n"));
')"
show_matches "All .interpolate() calls stabilized via useRef/useMemo" "$UNMEMOIZED_INTERP" "fail"

# 3. FlatList dynamic numColumns guard (must not toggle numColumns on same mounted instance)
DYNAMIC_NUM_COLS="$(node -e '
const fs = require("fs");
const path = require("path");
const root = path.resolve("mobile/src");
const findings = [];
function walk(dir) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(full);
    else if (/\.(ts|tsx)$/.test(ent.name)) {
      const src = fs.readFileSync(full, "utf8");
      if (!src.includes("numColumns")) continue;
      const lines = src.split(/\r?\n/);
      lines.forEach((line, i) => {
        const m = line.match(/numColumns=\{([^}]+)\}/);
        if (m && !/^\s*(\d+|[A-Z][A-Z0-9_]*)\s*$/.test(m[1])) {
          const ctx = lines.slice(Math.max(0, i - 6), Math.min(lines.length, i + 6)).join("\n");
          if (!/key=/.test(ctx)) {
            findings.push(`${path.relative(process.cwd(), full)}:${i + 1}: ${line.trim()}`);
          }
        }
      });
    }
  }
}
walk(root);
if (findings.length) console.log(findings.join("\n"));
')"
show_matches "No unkeyed dynamic FlatList numColumns mutation" "$DYNAMIC_NUM_COLS" "fail"

# 4. AndroidManifest.xml safety invariants
MANIFEST="mobile/android/app/src/main/AndroidManifest.xml"
MANIFEST_ISSUES=""
if [[ -f "$MANIFEST" ]]; then
  if grep -q 'windowSoftInputMode="adjustPan"' "$MANIFEST"; then
    MANIFEST_ISSUES="${MANIFEST_ISSUES}"$'\n'"$MANIFEST: windowSoftInputMode uses adjustPan (must be adjustResize)"
  fi
  if ! grep -q 'windowSoftInputMode="adjustResize"' "$MANIFEST"; then
    MANIFEST_ISSUES="${MANIFEST_ISSUES}"$'\n'"$MANIFEST: missing windowSoftInputMode=\"adjustResize\""
  fi
  if grep -E 'android\.permission\.BLUETOOTH"' "$MANIFEST" | grep -qv 'maxSdkVersion="30"'; then
    MANIFEST_ISSUES="${MANIFEST_ISSUES}"$'\n'"$MANIFEST: BLUETOOTH permission missing maxSdkVersion=\"30\""
  fi
  if grep -E 'android\.permission\.BLUETOOTH_ADMIN"' "$MANIFEST" | grep -qv 'maxSdkVersion="30"'; then
    MANIFEST_ISSUES="${MANIFEST_ISSUES}"$'\n'"$MANIFEST: BLUETOOTH_ADMIN permission missing maxSdkVersion=\"30\""
  fi
  if ! grep -q 'android:allowBackup="false"' "$MANIFEST"; then
    MANIFEST_ISSUES="${MANIFEST_ISSUES}"$'\n'"$MANIFEST: missing android:allowBackup=\"false\""
  fi
else
  MANIFEST_ISSUES="$MANIFEST: file not found"
fi
MANIFEST_ISSUES="$(printf '%s' "$MANIFEST_ISSUES" | sed '/^$/d')"
show_matches "AndroidManifest.xml keyboard, Bluetooth & backup invariants" "$MANIFEST_ISSUES" "fail"

# 5. Android <Modal> missing statusBarTranslucent (warning)
MODAL_NO_TRANSLUCENT="$(node -e '
const fs = require("fs");
const path = require("path");
const root = path.resolve("mobile/src");
const findings = [];
function walk(dir) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(full);
    else if (/\.tsx$/.test(ent.name)) {
      const src = fs.readFileSync(full, "utf8");
      const re = /<Modal\b(?:[^>"\x27]|"[^"]*"|\x27[^\x27]*\x27)*>/g;
      let m;
      while ((m = re.exec(src)) !== null) {
        const lineStart = src.lastIndexOf("\n", m.index) + 1;
        const linePrefix = src.slice(lineStart, m.index).trim();
        if (linePrefix.startsWith("//") || linePrefix.startsWith("*")) continue;
        if (!m[0].includes("statusBarTranslucent")) {
          const line = src.slice(0, m.index).split(/\r?\n/).length;
          findings.push(`${path.relative(process.cwd(), full)}:${line}: <Modal> without statusBarTranslucent`);
        }
      }
    }
  }
}
walk(root);
if (findings.length) console.log(findings.join("\n"));
')"
show_matches "All <Modal> components include statusBarTranslucent" "$MODAL_NO_TRANSLUCENT" "warn"

# 6. Hard unit regression guard for Animated Fabric safety
if [[ -f mobile/scripts/test/animated-fabric-safety.test.js ]]; then
  if node mobile/scripts/test/animated-fabric-safety.test.js >/dev/null 2>&1; then
    ok "animated-fabric-safety.test.js passed"
  else
    fail "animated-fabric-safety.test.js failed"
  fi
else
  fail "mobile/scripts/test/animated-fabric-safety.test.js is missing"
fi

# 7. TypeScript strict check (offline-safe)
if command -v npx >/dev/null 2>&1 && [[ -d mobile ]]; then
  if (cd mobile && npx tsc --noEmit); then
    ok "mobile npx tsc --noEmit passed"
  else
    fail "mobile npx tsc --noEmit failed"
  fi
else
  warn "npx not available; skipped mobile tsc check"
fi

echo "=== Summary: PASS=$PASS WARN=$WARN FAIL=$FAIL ==="
if [[ $FAIL -gt 0 ]]; then
  exit 1
fi
