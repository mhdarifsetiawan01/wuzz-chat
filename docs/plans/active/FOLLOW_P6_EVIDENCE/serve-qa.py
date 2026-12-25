#!/usr/bin/env python3
"""Start only disposable loopback P6 services; run fuser -k 18086/tcp 3048/tcp 9228/tcp after testing."""
import os, secrets, subprocess
from pathlib import Path
root=Path('/tmp/wuzz-follow-p6-qa')
base={k:os.environ[k] for k in ('PATH','HOME','USER','LANG') if k in os.environ}
services=[
 ('backend', [str(root/'backend/qa-server')], root/'backend', dict(PORT='18086',JWT_SECRET=secrets.token_hex(32),DB_DRIVER='sqlite',SQLITE_DB_PATH=str(root/'fixture.db')+'?_pragma=busy_timeout(5000)',CORS_ALLOWED_ORIGINS='http://127.0.0.1:3048',CONNECTION_PAGE_MAX_LIMIT='2',CONNECTION_PAGE_DEFAULT_LIMIT='2',MEMORY_WORKER_ENABLED='false')),
 ('web',['node','server.js'],root/'frontend',dict(PORT='3048',NODE_ENV='production',BACKEND_API_URL='http://127.0.0.1:18086',BACKEND_URL='http://127.0.0.1:18086',NEXT_PUBLIC_WEB_PAUSED='false')),
 ('chrome',['/usr/bin/google-chrome','--headless=new','--no-sandbox','--disable-dev-shm-usage','--remote-debugging-address=127.0.0.1','--remote-debugging-port=9228','--user-data-dir=/tmp/wuzz-p6-chrome','--no-first-run','--no-default-browser-check','--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream','--autoplay-policy=no-user-gesture-required','--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1','about:blank'],root,{})]
for name,args,cwd,env in services:
 with open('/tmp/wuzz-p6-'+name+'.log','w') as log:
  p=subprocess.Popen(args,cwd=cwd,env={**base,**env},stdout=log,stderr=subprocess.STDOUT,start_new_session=True)
  print(name,'started PID',p.pid)
