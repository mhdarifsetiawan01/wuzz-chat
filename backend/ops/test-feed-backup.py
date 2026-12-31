"""Offline PostgreSQL + GnuPG rehearsal. Uses only fresh, socket-only clusters."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import psycopg2

spec = importlib.util.spec_from_file_location("feed_backup", Path(__file__).with_name("feed-backup.py"))
backup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(backup)


class Rehearsal(unittest.TestCase):
    def test_preflight_guards(self):
        for dsn in ("", "postgres://user@db.invalid:6543/db", "postgres://user@db.invalid/db?sslmode=disable"):
            with patch.dict(os.environ, {"DATABASE_URL": dsn}), patch.object(psycopg2, "connect") as connect:
                with self.assertRaises(backup.Stop):
                    backup.connection()
                connect.assert_not_called()
        with self.assertRaises(backup.Stop):
            backup.main(["rehearse", "../../outside"])

    @unittest.skipUnless(os.getenv("FEED_TEST_DOCKER17") == "1", "opt-in Docker local postgres:17")
    def test_docker17(self):
        self.run_roundtrip(True)

    def test_roundtrip(self):
        self.run_roundtrip(False)

    def run_roundtrip(self, docker):
        pg = backup.tools(16, server=True)
        with tempfile.TemporaryDirectory(prefix="wuzz-feed-", dir="/dev/shm") as tmp:
            root = Path(tmp)
            home = root / "operator"
            home.mkdir()
            with patch.dict(os.environ, {"HOME": str(home)}, clear=True):
                self.roundtrip(root, pg, docker)

    def roundtrip(self, root, pg, docker):
        db = root / "source"
        backup.run([pg/"initdb", "-D", db, "-U", "sample", "--auth-local=trust", "--auth-host=reject",
                    "--no-sync", "--no-locale", "--encoding=UTF8"])
        ctl = [pg/"pg_ctl", "-D", db, "-w"]
        backup.run(ctl + ["-l",root/"source.log","-o",f"-k {root} -c listen_addresses='' -p 5432","start"])
        password = os.urandom(32).hex().encode()
        try:
            os.environ["DATABASE_URL"] = f"host={root} port=5432 user=sample dbname=postgres"
            conn = psycopg2.connect(os.environ["DATABASE_URL"])
            try:
                with self.assertRaisesRegex(backup.Stop, "tidak ditemukan"):
                    backup.connection()
                with conn, conn.cursor() as cur:
                    cur.execute("""CREATE TABLE public.feed_posts(
                        id text PRIMARY KEY,tenant_id text,user_id text,media_urls text,post_type text);
                        CREATE TABLE public.messages(id serial PRIMARY KEY, body text);
                        INSERT INTO public.messages(body) VALUES ('data for rehearsal');
                        INSERT INTO public.feed_posts VALUES ('0','default','u','["official"]','announcement')""")
                    for i in range(1, 6):
                        cur.execute("INSERT INTO public.feed_posts VALUES (%s,'default','u',%s,'standard')",
                                    (str(i), json.dumps([f"https://example.invalid/{i}"])))
            finally:
                conn.close()
            connect = psycopg2.connect
            def pooler(**config):
                config.pop("options")
                return connect(**config)
            with patch.object(psycopg2, "connect", side_effect=pooler):
                major, env = backup.connection()
            self.assertEqual(str(major), pg.parent.name)
            self.assertEqual(env["PGOPTIONS"], "-c default_transaction_read_only=on")
            stage = root/"create"
            stage.mkdir()
            with patch.object(backup, "export", side_effect=self.fake_media):
                client = backup.tools(17) if docker else pg
                name = backup.create(stage,password,client,env)
        finally:
            backup.run(ctl + ["-m","fast","stop"])
        archive = backup.private_dir()/name
        self.assertEqual(archive.stat().st_mode & 0o777, 0o600)
        self.assertNotIn(b"example.invalid", archive.read_bytes())
        self.assertEqual(list(backup.private_dir().iterdir()), [archive])
        scratch = root/"restore"
        scratch.mkdir()
        target, major = backup.unpack(scratch,archive,password)
        if docker:
            self.assertEqual(major,17)
            self.assertIsNone(backup.restore_server(major))
        backup.rehearse(scratch,target,major)
        self.assertFalse((scratch/"cluster"/"postmaster.pid").exists())
        rows = json.loads((target/"media.json").read_text())
        rows[0]["Owner"] = "wrong"
        (target/"media.json").write_text(json.dumps(rows))
        mismatch = root/"mismatch"
        mismatch.mkdir()
        with self.assertRaisesRegex(backup.Stop, "Referensi"):
            backup.rehearse(mismatch,target,major)
        self.assertFalse((mismatch/"cluster"/"postmaster.pid").exists())
        (target/"image-01").write_bytes(b"broken")
        with self.assertRaises(backup.Stop):
            backup.media(target)
        bad = root/"wrong"
        bad.mkdir()
        with self.assertRaises(subprocess.CalledProcessError):
            backup.unpack(bad, archive, b"wrong password")
        archive.write_bytes(archive.read_bytes()[:-128])
        broken = root/"broken"
        broken.mkdir()
        with self.assertRaises(subprocess.CalledProcessError):
            backup.unpack(broken, archive, password)

    @staticmethod
    def fake_media(stage):
        rows = []
        for i in range(1,6):
            name = f"image-{i:02}"
            data = bytes([i]) * (1071208 if i < 5 else 1473700)
            (stage/name).write_bytes(data)
            rows.append(dict(Post=str(i), Tenant="default", Owner="u", Source=f"https://example.invalid/{i}",
                             Position=0, File=name, Provider="r2" if i < 5 else "supabase",
                             Bytes=len(data), SHA256=hashlib.sha256(data).hexdigest()))
        (stage/"media.json").write_text(json.dumps(rows))


if __name__ == "__main__":
    os.umask(0o077)
    unittest.main()
