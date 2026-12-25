#!/usr/bin/env python3
"""Create a source-only, disposable local P6 QA checkout. No .env, credentials or DB copies."""
from pathlib import Path
import shutil
import subprocess
ROOT = Path(__file__).resolve().parents[4]
QA = Path('/tmp/wuzz-follow-p6-qa')
QA.mkdir(exist_ok=True)
for source in (ROOT / 'backend').rglob('*'):
    if source.is_file() and (source.suffix in ('.go', '.yaml') or source.name in ('go.mod', 'go.sum')):
        target = QA / source.relative_to(ROOT)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
for name in ('app', 'lib', 'public'):
    shutil.copytree(ROOT / 'frontend' / name, QA / 'frontend' / name, dirs_exist_ok=True)
for name in ('package.json', 'package-lock.json', 'tsconfig.json', 'next-env.d.ts', 'next.config.ts', 'server.js'):
    shutil.copy2(ROOT / 'frontend' / name, QA / 'frontend' / name)
if not (QA / 'frontend/node_modules/next/package.json').exists():
    shutil.copytree(ROOT / 'frontend/node_modules', QA / 'frontend/node_modules', dirs_exist_ok=True, symlinks=True)
p = QA / 'frontend/lib/follows.ts'
p.write_text(p.read_text().replace('FOLLOW_CONTACT_ENABLED: boolean = false', 'FOLLOW_CONTACT_ENABLED: boolean = true'))
p = QA / 'backend/internal/app/wire.go'
s = p.read_text().replace('Ready: false', 'Ready: true').replace('ConfigureDMContactPolicy(false', 'ConfigureDMContactPolicy(true').replace('ConfigureContactPolicy(app.CallHandler.Service, false)', 'ConfigureContactPolicy(app.CallHandler.Service, true)').replace('addr := ":" + cfg.Port', 'addr := "127.0.0.1:" + cfg.Port')
p.write_text(s)
p = QA / 'frontend/server.js'
p.write_text(p.read_text().replace('server.listen(port,', "server.listen(port, '127.0.0.1',"))
print('QA sources prepared at', QA, '(gates enabled only in disposable copy)')
