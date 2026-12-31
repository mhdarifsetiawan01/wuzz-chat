#!/usr/bin/env bash
# Operator only. Keep credentials out of argv, shell history and environment.
set +x
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -gt 1 || ( $# -eq 1 && "$1" != "--test-private" ) ]]; then
    echo "Pemakaian: bash backend/ops/check-feed-access.sh [--test-private]" >&2
    exit 2
fi
if [[ ! -t 0 ]]; then
    echo "Gunakan terminal interaktif." >&2
    exit 2
fi
if [[ $# -eq 1 ]]; then
    echo "Uji privat akan membuat satu objek sintetis lalu menghapus objek uji itu saja."
else
    echo "Uji baca-saja. Hanya dua permintaan daftar dengan awalan acak."
fi
unset feed_check_account feed_check_key feed_check_secret
IFS= read -r -s -p "Cloudflare Account ID (32 karakter): " feed_check_account
printf '\n'
IFS= read -r -s -p "Access Key ID baru: " feed_check_key
printf '\n'
IFS= read -r -s -p "Secret Access Key baru: " feed_check_secret
printf '\n'
printf '%s\n' "$feed_check_account" "$feed_check_key" "$feed_check_secret" | go run ./cmd/feedaccess "$@"
