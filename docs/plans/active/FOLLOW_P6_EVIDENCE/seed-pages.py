#!/usr/bin/env python3
"""Add three non-login fixture followers for web pagination, only in the fixed QA SQLite DB."""
import sqlite3
import sys
import uuid
from datetime import datetime, timezone
c = sqlite3.connect('file:/tmp/wuzz-follow-p6-qa/fixture.db?mode=rw', uri=True, timeout=5)
actor = sys.argv[1]
row = c.execute('SELECT username FROM users WHERE id=?', (actor,)).fetchone()
if not row or not row[0].startswith('p6_alpha_'):
    raise SystemExit('Expected a P6 synthetic actor')
stamp = datetime.now(timezone.utc)
# Match modernc/sqlite's time.Time binding exactly; cursor SQL compares this column.
now = stamp.strftime('%Y-%m-%d %H:%M:%S.') + f'{stamp.microsecond:06d}'.rstrip('0') + ' +0000 UTC'
with c:
    for i in range(3):
        user = str(uuid.uuid4())
        c.execute("INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,is_private_account,created_at) VALUES(?,'default',?,?,?,'everyone','friends',FALSE,?)", (user, f'p6_page_{i}_{uuid.uuid4().hex[:8]}', f'Pagination fixture {i}', 'fixture-no-login', now))
        c.execute("INSERT INTO user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at) VALUES(?,'default',?,?,'accepted',?,?)", (str(uuid.uuid4()), user, actor, now, now))
print('Seeded three synthetic followers for P6 pagination')
