#!/usr/bin/env bash
# Run as the existing deploy account on the VPS.
set -euo pipefail
umask 077
if [[ $EUID -eq 0 || ! -f "$HOME/wuzz-chat/backend/ops/collect-vps-status.py" ]]; then
    printf 'Jalankan sebagai akun deploy setelah checkout VPS diperbarui.\n' >&2
    exit 1
fi

install -d -m 0700 "$HOME/.wuzz-vps"
install -d -m 0755 "$HOME/.wuzz-vps/status"
systemctl is-active --quiet cron

cron_dir=$(mktemp -d)
trap 'rm -f "$cron_dir/old" "$cron_dir/new" "$cron_dir/error"; rmdir "$cron_dir"' EXIT
if ! LC_ALL=C crontab -l > "$cron_dir/old" 2> "$cron_dir/error"; then
    if ! grep -Fxq "no crontab for $(id -un)" "$cron_dir/error"; then
        cat "$cron_dir/error" >&2
        exit 1
    fi
fi

job='/usr/bin/flock -n "$HOME/.wuzz-vps/collect.lock" /usr/bin/python3 "$HOME/wuzz-chat/backend/ops/collect-vps-status.py" > "$HOME/.wuzz-vps/collect.log" 2>&1'
env -i HOME="$HOME" LOGNAME="$(id -un)" USER="$(id -un)" PATH=/usr/bin:/bin /bin/sh -c "$job"
awk '!/# wuzz-vps-status-collector$/' "$cron_dir/old" > "$cron_dir/new"
printf '*/2 * * * * %s # wuzz-vps-status-collector\n' "$job" >> "$cron_dir/new"
crontab "$cron_dir/new"
crontab -l | grep -F '# wuzz-vps-status-collector'
