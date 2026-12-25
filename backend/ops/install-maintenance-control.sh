#!/usr/bin/env bash
# VPS operator entry point. Run from the prepared directory with sudo.
set +x
set -euo pipefail
umask 077

if [[ $EUID != 0 || $# -gt 1 ]]; then
    printf 'Penggunaan: sudo bash install-maintenance-control.sh [accounts.json]\n' >&2
    exit 2
fi

here=$(cd -- "$(dirname -- "$0")" && pwd -P)
binary="$here/wuzz-maintenance-control"
unit="$here/wuzz-maintenance-control.service"
vhost=/etc/nginx/sites-available/wuzz
chmod_mode=$(stat -c '%a' "$vhost")
credential=/etc/wuzz-maintenance-control.token
if [[ ! -x $binary || ! -f $unit ]]; then
    printf 'Binary atau unit maintenance belum tersedia di direktori installer.\n' >&2
    exit 1
fi
if [[ -e /etc/nginx/wuzz-chat-maintenance.enabled || -e /var/lib/wuzz-maintenance/enabled ]]; then
    printf 'Matikan maintenance penuh sebelum memasang layanan kontrol.\n' >&2
    exit 1
fi

if ! getent passwd wuzz-maintenance >/dev/null; then
    useradd --system --user-group --no-create-home --shell /usr/sbin/nologin wuzz-maintenance
fi
if [[ ! -s $credential ]]; then
    openssl rand -hex 32 > "$credential"
fi
chown root:root "$credential"
chmod 0600 "$credential"
install -m 0755 "$binary" /usr/local/bin/wuzz-maintenance-control
install -m 0644 "$unit" /etc/systemd/system/wuzz-maintenance-control.service
systemctl daemon-reload
systemctl enable wuzz-maintenance-control
systemctl restart wuzz-maintenance-control

backup_dir=$(mktemp -d /etc/nginx/wuzz-maintenance-backup.XXXXXX)
cp -p -- "$vhost" "$backup_dir/wuzz"
cp -p -- "$vhost" "$backup_dir/new-config"
python3 - "$backup_dir/new-config" <<'PYTHON'
from pathlib import Path
import sys

target = Path(sys.argv[1])
text = target.read_text()
anchor = "    server_name chat-api.wuzzhub.id;\n\n    client_max_body_size 25m;\n"
if text.count(anchor) != 1:
    raise SystemExit("Vhost API berbeda dari pola yang diharapkan. Konfigurasi aktif belum diubah.")
if "    location = /internal/maintenance/ready {" not in text:
    text = text.replace(anchor, anchor + """
    location = /internal/maintenance/ready {
        return 404;
    }
""", 1)
location = """    location = /api/ops/maintenance {
        client_max_body_size 8k;
        proxy_connect_timeout 2s;
        proxy_read_timeout 8s;
        proxy_pass http://127.0.0.1:18089;
    }
"""
previous = location.replace("8k", "1k")
if previous in text:
    text = text.replace(previous, location, 1)
if "    location = /api/ops/maintenance {" not in text:
    text = text.replace(anchor, anchor + "\n" + location, 1)
manual = """        if (-f /etc/nginx/wuzz-chat-maintenance.enabled) {
            return 503;
        }
"""
if text.count(manual) != 1:
    raise SystemExit("Flag maintenance manual tidak ditemukan. Konfigurasi aktif belum diubah.")
if "        if (-f /var/lib/wuzz-maintenance/enabled)" not in text:
    text = text.replace(manual, manual + """        if (-f /var/lib/wuzz-maintenance/enabled) {
            return 503;
        }
""", 1)
target.write_text(text)
PYTHON
install -m "$chmod_mode" "$backup_dir/new-config" "$vhost"
if ! nginx -t || ! systemctl reload nginx; then
    cp -p -- "$backup_dir/wuzz" "$vhost"
    nginx -t && systemctl reload nginx || true
    printf 'Konfigurasi Nginx awal dipulihkan. Backup: %s\n' "$backup_dir" >&2
    exit 1
fi

python3 - "$credential" "${1:-}" <<'PYTHON'
import json
from pathlib import Path
import sys
import time
from urllib.request import Request, urlopen
from urllib.error import URLError
from uuid import UUID

url = "http://127.0.0.1:18089/api/ops/maintenance"
token = Path(sys.argv[1]).read_text().strip()
headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}

def request(values=None):
    body = None if values is None else json.dumps(values).encode()
    query = Request(url, data=body, headers=headers, method="GET" if body is None else "PUT")
    with urlopen(query, timeout=9) as response:
        return json.load(response)

for attempt in range(8):
    try:
        status = request()
        break
    except URLError:
        if attempt == 7:
            raise SystemExit("Layanan kontrol belum dapat dibuka.")
        time.sleep(1)
if sys.argv[2]:
    if status["mode"] != "normal":
        raise SystemExit("Daftar awal hanya dipasang saat mode Normal.")
    seed = json.loads(Path(sys.argv[2]).read_text())
    if not isinstance(seed, dict) or not seed:
        raise SystemExit("Daftar awal belum berisi akun.")
    labels = dict(status.get("account_labels") or {})
    labels.update({str(UUID(uid)): username for username, uid in seed.items()})
    ids = list(dict.fromkeys([*status["account_ids"], *(str(UUID(uid)) for uid in seed.values())]))
    status = request({"mode": "normal", "account_ids": ids, "account_labels": labels})
    print("Akun whitelist awal tersimpan:", ", ".join(sorted(seed)))
print("Mode:", status["mode"], "| Siap Maintenance Fitur:", status["feature_ready"])
PYTHON
printf 'Backup konfigurasi Nginx: %s\n' "$backup_dir"
