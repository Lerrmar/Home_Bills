import hashlib
import contextlib
import io
import os
import subprocess
import tempfile
from pathlib import Path
from unittest.mock import patch
import unittest
import privacy_guard as guard
from privacy_guard import inspect, path_rule

class PrivacyTests(unittest.TestCase):
    def test_paths(self):
        for p in ("docs/receipt.PDF", "fixture.db-wal", "secrets/a.txt", "foo/.env.local",
                  "foo/browsER-profiles/a.json", "data.db", "docs/new.ZIP", "x.pfx", "z.har",
                  "docs/backup.homebills", "docs/screenshots/unknown.bin", "connection.json"):
            with self.subTest(p=p):
                self.assertIsNotNone(path_rule(p))
        self.assertIsNone(path_rule("docs/audit/example.md"))
        self.assertIsNone(path_rule("scripts/privacy_guard.py"))

    def test_renamed_private_content(self):
        for data in (b"%PDF-1.7", b"SQLite format 3\0", b"PK\x03\x04", b"MZ" + b"\x00"*10,
                     b"\xff\xfe\x00", b"-----BEGIN " + b"PRIVATE KEY-----",
                     b"gh" + b"p_" + b"A"*35,
                     b"https://user:" + b"password@example.invalid",
                     b"access_" + b"token = '" + b"x"*15 + b"'",
                     b"Personal" + b"Acc=12345678901234567890",
                     b"C:" + b"\\Users\\Example\\notes.txt"):
            with self.subTest(kind=data[:2]):
                self.assertIsNotNone(inspect("notes.md", "100644", data, {}))
        self.assertIsNone(inspect("notes.md", "100644", b"synthetic test; PersonalAcc=00000000000000000000", {}))
        self.assertIsNotNone(inspect("docs/a.md", "120000", b"other", {}))

    def test_reviewed_binary_exact_path_and_hash(self):
        data = b"synthetic image"
        allowed = {"docs/example.png": [hashlib.sha256(data).hexdigest()]}
        self.assertIsNone(inspect("docs/example.png", "100644", data, allowed))
        self.assertEqual(inspect("docs/example.png", "100644", data+b"x", allowed), "unreviewed-binary")
        self.assertEqual(inspect("other.png", "100644", data, allowed), "unreviewed-binary")
        self.assertIsNotNone(inspect("docs/example.png", "100644", b"%PDF-1.7", allowed))

    def test_actual_git_staged_and_deleted_history(self):
        def git(*args):
            return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL).decode().strip()
        cwd = os.getcwd()
        with tempfile.TemporaryDirectory() as d:
            try:
                os.chdir(d)
                git("init", "-q")
                git("config", "user.name", "Synthetic")
                git("config", "user.email", "synthetic@example.invalid")
                Path("scripts").mkdir()
                Path(guard.MANIFEST).write_text("{}")
                Path("README.md").write_text("synthetic")
                git("add", ".")
                git("commit", "-qm", "base")
                base = git("rev-parse", "HEAD")
                secret = "gh" + "p_" + "Z"*35
                Path("README.md").write_text(secret)
                with contextlib.redirect_stdout(io.StringIO()):
                    self.assertTrue(guard.run(False, "HEAD"))  # worktree is not staged
                git("add", "README.md")
                output = io.StringIO()
                with contextlib.redirect_stdout(output):
                    self.assertFalse(guard.run(False, "HEAD"))
                self.assertNotIn(secret, output.getvalue())
                self.assertNotIn("README.md", output.getvalue())
                git("commit", "-qm", "synthetic bad commit")
                Path("README.md").write_text("synthetic again")
                git("add", "README.md")
                git("commit", "-qm", "removed test secret")
                with patch.object(guard, "BASE", base), contextlib.redirect_stdout(io.StringIO()):
                    self.assertFalse(guard.run(True, "HEAD"))
            finally:
                os.chdir(cwd)

if __name__ == "__main__":
    unittest.main()
