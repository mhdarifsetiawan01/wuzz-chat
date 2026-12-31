#!/usr/bin/env python3
"""Local operator tool. Never log DSNs, object paths, SQL errors or passphrases."""
import getpass
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import uuid
import warnings
import zipfile

import psycopg2
from psycopg2.extensions import parse_dsn

BACKEND = Path(__file__).resolve().parent.parent
TOOLS = Path("/usr/lib/postgresql")
SAFE = {"PATH": "/usr/bin:/bin", "LC_ALL": "C"}
FILES = ["public.dump", "media.json"] + [f"image-{i:02}" for i in range(1, 6)]
EXPECTED = {"r2": (4, 4284832), "supabase": (1, 1473700)}


class Stop(Exception):
    pass


def require(ok, message):
    if not ok:
        raise Stop(message)


def run(args, *, env=SAFE, secret=None, timeout=600):
    subprocess.run(args, env=env, cwd=BACKEND, input=secret or b"", check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=timeout)


def tools(major, server=False):
    names = ["initdb", "pg_ctl", "pg_restore"] if server else ["pg_dump", "pg_restore"]
    versions = sorted(int(d.name) for d in TOOLS.iterdir() if d.name.isdigit())
    for v in versions:
        folder = TOOLS / str(v) / "bin"
        if v >= major and all(os.access(folder / n, os.X_OK) for n in names):
            return folder
    raise Stop(f"Perlu PostgreSQL {'server lokal' if server else 'client'} versi {major} atau lebih baru.")


def connection():
    # Never pass a DSN on the command line or inherit unrelated PG* settings.
    dsn = os.environ.get("DATABASE_URL", "")
    require(dsn, "DATABASE_URL belum dimuat.")
    cfg = parse_dsn(dsn)
    require(cfg.get("host") and cfg.get("dbname") and cfg.get("user"), "Periksa konfigurasi koneksi.")
    require(cfg.get("port") != "6543", "Gunakan koneksi langsung atau session pooler untuk pg_dump.")
    require(cfg.get("sslmode") != "disable", "Gunakan TLS untuk koneksi sumber.")
    keys = {"host", "port", "user", "password", "dbname", "sslmode", "sslrootcert", "channel_binding", "application_name"}
    require(set(cfg) <= keys, "Ada opsi DSN yang belum didukung untuk backup.")
    if cfg.get("sslmode") not in ("verify-ca", "verify-full"):
        cfg["sslmode"] = "require"
    cfg.update(connect_timeout="12", options="-c default_transaction_read_only=on")
    env = dict(SAFE)
    for key, value in cfg.items():
        env[{"dbname": "PGDATABASE", "application_name": "PGAPPNAME"}.get(key, "PG" + key.upper())] = value
    conn = psycopg2.connect(**cfg)
    try:
        # Poolers may ignore startup options. Have psycopg2 start the
        # transaction with BEGIN READ ONLY before touching the catalog.
        conn.set_session(readonly=True, autocommit=False)
        with conn.cursor() as cur:
            cur.execute("SHOW transaction_read_only")
            require(cur.fetchone() == ("on",), "Transaksi preflight tidak baca-saja. Periksa koneksi sesi.")
            cur.execute("""SELECT to_regclass('public.feed_posts') IS NOT NULL,
                          to_regclass('feed_posts') = to_regclass('public.feed_posts'),
                          current_setting('server_version_num')::integer""")
            found, same_table, version = cur.fetchone()
            require(found, "Tabel public.feed_posts tidak ditemukan pada koneksi ini.")
            require(same_table, "Tabel Feed aktif berbeda dari public.feed_posts. Periksa search_path.")
            cur.execute("SELECT has_table_privilege('public.feed_posts', 'SELECT')")
            require(cur.fetchone() == (True,), "Izin SELECT tabel public.feed_posts tidak tersedia.")
        major = version // 10000
    finally:
        conn.close()
    return major, env


def private_dir():
    path = Path.home() / ".wuzz-feed-backups"
    path.mkdir(mode=0o700, exist_ok=True)
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and stat.S_IMODE(info.st_mode) == 0o700,
            "Direktori backup harus milik operator dengan mode 0700.")
    require(not path.resolve().is_relative_to(BACKEND.parent), "Simpan backup di luar repositori.")
    return path


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def media(stage):
    rows = json.loads((stage / "media.json").read_bytes())
    require(len(rows) == 5 and len({r["Post"] for r in rows}) == 5, "Jumlah postingan berubah.")
    for name, row in zip(FILES[2:], rows):
        file = stage / name
        require(row["File"] == name and row["Position"] == 0 and row["Provider"] in EXPECTED
                and file.stat().st_size == row["Bytes"] and digest(file) == row["SHA256"],
                "Integritas media gagal.")
    for provider, expected in EXPECTED.items():
        sizes = [r["Bytes"] for r in rows if r["Provider"] == provider]
        require((len(sizes), sum(sizes)) == expected, "Inventaris berubah. Periksa kembali kelima sumber.")
    return rows


def export(stage):
    env = {k: v for k, v in os.environ.items() if k in {
        "PATH", "HOME", "GOPATH", "GOCACHE", "GOMODCACHE", "DATABASE_URL", "R2_ACCOUNT_ID",
        "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET", "R2_PUBLIC_BASE_URL",
        "SUPABASE_URL", "SUPABASE_STORAGE_BUCKET"}}
    env.update(FEED_BACKUP_STAGE=str(stage), R2_FEED_BUCKET="wuzzchat-feed-private", GOPROXY="off")
    run(["go", "run", "./cmd/feedinventory", "backup-media"], env=env, timeout=660)
    media(stage)


def gpg(stage, src, dst, password, decrypt=False):
    home = stage / "gnupg"
    home.mkdir(mode=0o700, exist_ok=True)
    args = ["gpg", "--no-options", "--homedir", home, "--batch", "--no-symkey-cache",
            "--pinentry-mode", "loopback", "--passphrase-fd", "0", "--output", dst]
    args += ["--decrypt"] if decrypt else ["--symmetric", "--cipher-algo", "AES256", "--compress-algo", "none"]
    try:
        run(args + [src], secret=password + b"\n")
    finally:
        run(["gpgconf", "--homedir", home, "--kill", "gpg-agent"], timeout=15)


def pack(stage, archive, password, major):
    media(stage)
    manifest = {"version": 1, "pg": major, "sha256": {n: digest(stage/n) for n in FILES}}
    plain = stage / "bundle.zip"
    with zipfile.ZipFile(plain, "x") as bundle:
        for name in FILES:
            bundle.write(stage / name, name)
        bundle.writestr("checksums.json", json.dumps(manifest))
    gpg(stage, plain, archive, password)
    plain.unlink()


def unpack(stage, archive, password):
    plain = stage / "verified.zip"
    gpg(stage, archive, plain, password, decrypt=True)
    target = stage / "verified"
    target.mkdir(mode=0o700)
    with zipfile.ZipFile(plain) as bundle:
        require(bundle.namelist() == FILES + ["checksums.json"], "Isi arsip tidak sesuai.")
        info = json.loads(bundle.read("checksums.json"))
        require(info["version"] == 1, "Versi arsip tidak sesuai.")
        for name in FILES:
            with bundle.open(name) as src, (target / name).open("xb") as dst:
                shutil.copyfileobj(src, dst)
            require(digest(target / name) == info["sha256"][name], "Checksum arsip berbeda.")
    plain.unlink()
    media(target)
    pg = tools(int(info["pg"]))
    run([pg/"pg_restore", "--list", target/"public.dump"])
    run([pg/"pg_restore", "--file=/dev/null", target/"public.dump"])
    return target, int(info["pg"])


def create(stage, password, pg, pg_env):
    export(stage)
    run([pg/"pg_dump", "--no-password", "--format=custom", "--schema=public", "--no-owner",
         "--no-acl", "--lock-wait-timeout=10s", "--file", stage/"public.dump"], env=pg_env)
    # Link only a fully decrypted and rechecked archive into the backup directory.
    home = private_dir()
    with tempfile.TemporaryDirectory(dir=home) as scratch:
        archive = Path(scratch) / "backup.gpg"
        pack(stage, archive, password, int(pg.parent.name))
        unpack(stage, archive, password)
        name = "feed-" + uuid.uuid4().hex + ".zip.gpg"
        os.link(archive, home / name)
    return name


DOCKER = ["docker", "--host", "unix:///var/run/docker.sock"]
FEED_QUERY = """SELECT json_build_array(id::text, tenant_id::text, user_id::text, media_urls::text)
    FROM public.feed_posts WHERE post_type <> 'announcement'
    AND media_urls IS NOT NULL AND media_urls::text NOT IN ('','[]') LIMIT 6"""


def restore_server(major):
    try:
        return tools(major, server=True)
    except Stop:
        if major != 17:
            raise
    try:
        run(DOCKER + ["image", "inspect", "postgres:17"], timeout=15)
    except (OSError, subprocess.SubprocessError):
        raise Stop("Perlu PostgreSQL 17 lokal atau akses Docker lokal dengan image postgres:17.") from None
    return None


def docker_rehearsal(dump):
    # Only the dump enters via stdin. No host mount, network, port or Docker log.
    # The image's declared PGDATA volume is explicitly replaced by tmpfs.
    script = """
        work=$(mktemp -d /var/lib/postgresql/data/check.XXXXXX)
        export PGHOST="$work" PGDATA="$work/data" PGUSER=restoretest PGDATABASE=postgres
        initdb -D "$PGDATA" -U "$PGUSER" --auth-local=trust --auth-host=reject --no-locale --encoding=UTF8 --no-sync </dev/null >/dev/null
        pg_ctl -w -l "$work/server.log" -o "-k $work -c listen_addresses=''" start </dev/null >/dev/null
        trap 'pg_ctl -w -m fast stop </dev/null >/dev/null' EXIT
        pg_restore --clean --if-exists --exit-on-error --no-password --no-owner --no-acl --no-tablespaces -d postgres >/dev/null
        psql -X -A -t -q -v ON_ERROR_STOP=1 -c "$1"
    """
    args = DOCKER + [
        "run", "--pull=never", "--rm", "-i", "--network=none", "--read-only",
        "--log-driver=none", "--user=postgres", "--cap-drop=ALL", "--security-opt=no-new-privileges",
        "--tmpfs", "/var/lib/postgresql/data:rw,noexec,nosuid,nodev,mode=1777",
        "--entrypoint", "/bin/sh", "postgres:17", "-ec", script, "restore", FEED_QUERY,
    ]
    with dump.open("rb") as source:
        out = subprocess.run(args, env=SAFE, stdin=source, stdout=subprocess.PIPE,
                             stderr=subprocess.DEVNULL, check=True, timeout=600)
    return [json.loads(line) for line in out.stdout.splitlines()]


def rehearse(stage, target, major):
    # No caller-supplied restore DSN or host. Trust only our own encrypted archives.
    pg = restore_server(major)
    if pg is None:
        rows = docker_rehearsal(target/"public.dump")
    else:
        rows = local_rehearsal(stage, target, pg)
    restored = {(p,t,u,tuple(json.loads(urls))) for p,t,u,urls in rows}
    expected = {(r["Post"],r["Tenant"],r["Owner"],(r["Source"],)) for r in media(target)}
    require(restored == expected, "Referensi database dan gambar berbeda.")


def local_rehearsal(stage, target, pg):
    data = stage / "cluster"
    run([pg/"initdb", "-D", data, "-U", "restoretest", "--auth-local=trust", "--auth-host=reject",
         "--no-locale", "--encoding=UTF8", "--no-sync"])
    ctl = [pg/"pg_ctl", "-D", data, "-w"]
    try:
        run(ctl + ["-l", stage/"local.log", "-o", f"-k {stage} -c listen_addresses='' -p 5432", "start"])
        # A schema-scoped dump includes CREATE SCHEMA public. Replace the empty
        # template schema only inside this fresh, socket-only cluster.
        run([pg/"pg_restore", "--clean", "--if-exists", "--exit-on-error", "--no-password", "--no-owner", "--no-acl",
             "--no-tablespaces", "-h", stage, "-p", "5432", "-U", "restoretest", "-d", "postgres", target/"public.dump"])
        # Explicit socket and no inherited PG* options for the restored database.
        conn = psycopg2.connect(host=str(stage), port=5432, dbname="postgres", user="restoretest", sslmode="disable")
        try:
            with conn.cursor() as cur:
                cur.execute(FEED_QUERY)
                return [row[0] for row in cur.fetchall()]
        finally:
            conn.close()
    finally:
        if (data / "postmaster.pid").exists():
            run(ctl + ["-m", "fast", "stop"])


def main(args):
    os.umask(0o077)
    # Never fall back to an echoed password, even if the controlling tty fails.
    warnings.simplefilter("error", getpass.GetPassWarning)
    for key in list(os.environ):
        if key.startswith("PG"):
            del os.environ[key]
    require(args in (["preflight"], ["create"]) or
            (len(args)==2 and args[0]=="rehearse" and re.fullmatch(r"feed-[0-9a-f]{32}\.zip\.gpg", args[1])),
            "Gunakan preflight, create atau rehearse NAMA_ARSIP.")
    require(os.geteuid() != 0 and all(shutil.which(c, path=SAFE["PATH"]) for c in ("gpg", "gpgconf")),
            "Gunakan akun biasa dengan GnuPG.")
    require(subprocess.check_output(["stat","-f","-c","%T","/dev/shm"],env=SAFE).strip()==b"tmpfs", "Perlu tmpfs di /dev/shm.")
    if args[0] != "rehearse":
        if os.environ.get("FEED_BACKUP_PROMPT_DSN") == "1":
            require(sys.stdin.isatty(), "Gunakan terminal pribadi.")
            os.environ["DATABASE_URL"] = getpass.getpass("URL PostgreSQL sesi (tersembunyi): ")
        major, pg_env = connection()
        print(f"PASS PostgreSQL={major} schema=public read_only=on", flush=True)
        pg = tools(major)
        print(f"PASS pg_dump={pg.parent.name}", flush=True)
        if args[0] == "preflight":
            server = restore_server(int(pg.parent.name))
            print("PASS restore=Docker-local-postgres:17" if server is None else "PASS restore=PostgreSQL-local")
            return
    require(sys.stdin.isatty(), "Masukkan frasa sandi dari terminal pribadi.")
    password = getpass.getpass("Frasa sandi backup (tersembunyi): ").encode()
    require(len(password) >= 16 and not any(c in password for c in (b"\r", b"\n", b"\x00")),
            "Gunakan frasa sandi panjang minimal 16 byte.")
    with tempfile.TemporaryDirectory(prefix="wuzz-feed-", dir="/dev/shm") as tmp:
        stage = Path(tmp)
        if args[0] == "create":
            require(password == getpass.getpass("Ulangi frasa sandi: ").encode(), "Frasa sandi berbeda.")
            name = create(stage, password, pg, pg_env)
            print("PASS arsip terenkripsi, dump terbaca, Images=5 Bytes=5758532")
            print("Nama lokal (simpan sendiri):", name)
        else:
            archive = private_dir() / args[1]
            require(not archive.is_symlink() and archive.is_file(), "Arsip tidak ditemukan.")
            target, major = unpack(stage, archive, password)
            rehearse(stage, target, major)
            print("PASS restore lokal schema=public Posts=5 Images=5 Bytes=5758532")


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except Stop as e:
        sys.exit(str(e))
    except (Exception, KeyboardInterrupt):
        sys.exit("Proses gagal. Periksa koneksi sesi, alat PostgreSQL, ruang tmpfs, inventaris, arsip dan frasa sandi. Jangan lanjut migrasi.")
