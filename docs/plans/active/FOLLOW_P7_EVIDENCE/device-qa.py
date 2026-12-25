#!/usr/bin/env python3
"""Prepare/start only the disposable P7 localhost fixture; never copy .env or DBs."""
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[4]
QA = Path('/tmp/wuzz-follow-p7-device')
PRIVATE = QA / 'private.json'

def env():
    values = json.loads(PRIVATE.read_text())
    return {**{k: os.environ[k] for k in ('PATH', 'HOME', 'USER', 'LANG', 'GOPATH', 'GOROOT', 'GOMODCACHE', 'GOTOOLCHAIN') if k in os.environ},
            'GOCACHE': '/tmp/wuzz-follow-p0-go-cache',
            'P7_QA_PASSWORD': values['password'], 'P7_QA_JWT': values['jwt']}

action = sys.argv[1]
if action == 'prepare':
    QA.mkdir(exist_ok=True)
    if (QA / 'fixture.db').exists():
        raise SystemExit('Fixture already exists; use serve. Never replace active data.')
    for source in (ROOT / 'backend').rglob('*'):
        if source.is_file() and (source.suffix in ('.go', '.yaml') or source.name in ('go.mod', 'go.sum')):
            target = QA / 'backend' / source.relative_to(ROOT / 'backend')
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(source, target)
    cmd = QA / 'backend/cmd/p7device'
    cmd.mkdir(parents=True, exist_ok=True)
    shutil.copy2(Path(__file__).with_name('device-runner.go'), cmd / 'main.go')
    if not PRIVATE.exists():
        with open(PRIVATE, 'x', opener=lambda p, flags: os.open(p, flags, 0o600)) as f:
            json.dump({'password': secrets.token_hex(16), 'jwt': secrets.token_hex(32)}, f)
    subprocess.run(['go', 'build', '-buildvcs=false', '-o', str(QA / 'qa-server'), './cmd/p7device'], cwd=QA / 'backend', env=env(), check=True)
    with (QA / 'fixture-init.log').open('w') as log:
        subprocess.run([str(QA / 'qa-server'), 'init'], cwd=QA, env=env(), stdout=log, stderr=subprocess.STDOUT, check=True)
    print('Prepared source-only P7 fixture with certified pause/backfill/seal; credentials remain private in /tmp')
elif action == 'serve':
    child_env = env()
    if '--recovery' in sys.argv:
        child_env['P7_QA_RECOVERY'] = 'true'
    os.chdir(QA)
    os.execve(str(QA / 'qa-server'), [str(QA / 'qa-server'), 'serve'], child_env)
else:
    raise SystemExit('prepare or serve [--recovery]')
