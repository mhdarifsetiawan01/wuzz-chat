#!/usr/bin/env python3
"""Publish a bounded, sanitized VPS status snapshot for the admin API."""

from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
import time


HOME = Path.home()
STATE = HOME / ".wuzz-vps"
STATUS = STATE / "status" / "status.json"
BACKUPS = HOME / "wuzz-follow-prod" / "backups"
CACHE_LOG = HOME / ".local" / "state" / "wuzz-build-cache" / "prune.log"
DOCKER = "/usr/bin/docker"
BACKUP_IMAGE = "postgres:18-alpine"


def run(*argv, timeout=8, capture=True):
    return subprocess.run(
        argv, stdout=subprocess.PIPE if capture else subprocess.DEVNULL,
        stderr=subprocess.DEVNULL, text=True, timeout=timeout, check=False,
    )


def stamp(epoch):
    return datetime.fromtimestamp(epoch, timezone.utc).isoformat(timespec="seconds")


def cpu_ticks():
    with open("/proc/stat", encoding="ascii") as proc:
        fields = proc.readline().split()
    values = [int(field) for field in fields[1:9]]
    return sum(values), values[3] + values[4]


def resources():
    first_total, first_idle = cpu_ticks()
    time.sleep(0.5)
    total, idle = cpu_ticks()
    ticks = total - first_total
    if ticks <= 0:
        raise ValueError("CPU counters did not advance")
    cpu = round(min(100, max(0, 100 * (1 - (idle - first_idle) / ticks))), 1)

    fields = {}
    with open("/proc/meminfo", encoding="ascii") as proc:
        for line in proc:
            field, value = line.split(":", 1)
            if field in ("MemTotal", "MemAvailable"):
                fields[field] = int(value.split()[0]) * 1024
    memory = {"total_bytes": fields["MemTotal"], "available_bytes": fields["MemAvailable"]}
    filesystem = os.statvfs("/")
    disk = {
        "total_bytes": filesystem.f_blocks * filesystem.f_frsize,
        "available_bytes": filesystem.f_bavail * filesystem.f_frsize,
    }
    return cpu, memory, disk


def container_status(name):
    result = run(
        DOCKER, "inspect", "--type=container", "--format",
        "{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}running{{end}}", name,
    )
    if result.returncode:
        return "unknown"
    state, _, health = result.stdout.strip().partition("|")
    if state in ("created", "restarting"):
        return "starting"
    if state != "running":
        return "stopped"
    return health if health in ("healthy", "starting", "unhealthy", "running") else "unknown"


def nginx_status():
    result = run("/usr/bin/systemctl", "is-active", "nginx")
    return {
        "active": "running", "activating": "starting", "failed": "unhealthy",
        "inactive": "stopped", "deactivating": "stopped",
    }.get(result.stdout.strip(), "unknown")


def docker_bytes(size):
    match = re.fullmatch(r"(\d+(?:\.\d+)?)(B|kB|MB|GB|TB|PB)", size)
    if match is None:
        raise ValueError("Unexpected Docker size")
    multiplier = 1000 ** ("B", "kB", "MB", "GB", "TB", "PB").index(match[2])
    return round(float(match[1]) * multiplier)


def docker_usage():
    result = run(DOCKER, "system", "df", "--format", "{{.Type}}|{{.Size}}|{{.Reclaimable}}")
    if result.returncode:
        return {}
    fields = {
        "Images": "images", "Containers": "containers",
        "Local Volumes": "volumes", "Build Cache": "build_cache",
    }
    usage = {}
    for row in result.stdout.splitlines():
        columns = row.split("|")
        if len(columns) != 3 or columns[0] not in fields:
            continue
        name, used, reclaimable = columns
        try:
            usage[fields[name]] = {
                "used_bytes": docker_bytes(used),
                "reclaimable_bytes": docker_bytes(reclaimable.split()[0]),
            }
        except (ValueError, IndexError):
            continue
    return usage


def newest_backup(previous):
    candidates = []
    for path in BACKUPS.glob("wuzzchat-*.dump"):
        if not re.fullmatch(r"wuzzchat-(online|offline)-[A-Za-z0-9-]+\.dump", path.name):
            continue
        info = path.lstat()
        if stat.S_ISREG(info.st_mode) and info.st_size > 0:
            candidates.append((info.st_mtime_ns, info.st_size, path))
    if not candidates:
        return None
    mtime, size, path = max(candidates)
    created = stamp(mtime / 1_000_000_000)
    result = {"created_at": created, "size_bytes": size, "archive": "unknown"}
    if previous and previous.get("created_at") == created and previous.get("size_bytes") == size:
        if previous.get("archive") in ("readable", "unreadable"):
            result["archive"] = previous["archive"]
            return result

    check = run(
        DOCKER, "run", "--rm", "--pull=never", "--network=none", "--read-only",
        "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=64m", "--pids-limit=32",
        "--user", f"{os.getuid()}:{os.getgid()}",
        "--mount", f"type=bind,src={path},dst=/backup.dump,readonly",
        "--entrypoint", "pg_restore", BACKUP_IMAGE, "--list", "/backup.dump",
        timeout=12, capture=False,
    )
    if check.returncode in (0, 1):
        result["archive"] = "readable" if check.returncode == 0 else "unreadable"
    return result


def optional(probe, fallback=None):
    try:
        return probe()
    except (OSError, ValueError, KeyError, subprocess.SubprocessError):
        return fallback


def previous_snapshot():
    try:
        if STATUS.stat().st_size <= 32 * 1024:
            snapshot = json.loads(STATUS.read_text())
            if isinstance(snapshot, dict):
                return snapshot
    except (OSError, ValueError):
        pass
    return {}


def publish(snapshot):
    with tempfile.NamedTemporaryFile(mode="w", dir=STATUS.parent, delete=False) as temp:
        try:
            json.dump(snapshot, temp, separators=(",", ":"))
            temp.flush()
            os.fchmod(temp.fileno(), 0o644)
            os.replace(temp.name, STATUS)
        finally:
            Path(temp.name).unlink(missing_ok=True)


def main():
    cpu, memory, disk = resources()
    previous = previous_snapshot()
    data = {
        "disk": disk,
        "memory": memory,
        "services": {
            "backend": optional(lambda: container_status("wuzz-backend"), "unknown"),
            "nginx": optional(nginx_status, "unknown"),
            "coturn": optional(lambda: container_status("wuzz-coturn"), "unknown"),
        },
    }
    docker = optional(docker_usage, {})
    if docker:
        data["docker"] = docker
    if "build_cache" in docker:
        cache = {"used_bytes": docker["build_cache"]["used_bytes"], "target_bytes": 8_000_000_000}
        if CACHE_LOG.is_file():
            cache["last_prune_at"] = optional(lambda: stamp(CACHE_LOG.stat().st_mtime))
        data["build_cache"] = cache
    backup = optional(lambda: newest_backup(previous.get("backup")))
    if backup:
        data["backup"] = backup
    revision = optional(lambda: run("/usr/bin/git", "-C", str(HOME / "wuzz-chat"), "rev-parse", "HEAD"))
    if revision and revision.returncode == 0 and re.fullmatch(r"[a-f0-9]{40}\n", revision.stdout):
        data["checkout_revision"] = revision.stdout[:12]

    now = datetime.now(timezone.utc)
    collected = now.isoformat(timespec="seconds")
    earliest = (now - timedelta(hours=2)).isoformat(timespec="seconds")
    history = [
        point for point in previous.get("history", [])
        if isinstance(point, dict) and isinstance(point.get("at"), str)
        and earliest <= point["at"] < collected
    ]
    history.append({
        "at": collected,
        "cpu_percent": cpu,
        "memory_percent": round(100 * (1 - memory["available_bytes"] / memory["total_bytes"]), 1),
    })
    publish({**data, "collected_at": collected, "history": history[-60:]})


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError):
        raise SystemExit("Gagal memperbarui snapshot VPS.")
