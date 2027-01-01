#!/usr/bin/env python3
"""Offline privacy gate. Read Git objects (not working files), never print values or paths."""
import argparse
import hashlib
import json
import re
import subprocess
import sys
from pathlib import PurePosixPath

BASE = "8ba8142d032cadd3208a148476ad98255cdb9b27"  # privately audited history, including archive
MANIFEST = "scripts/privacy-binaries.json"
MAX_BLOB = 8 * 1024 * 1024
BLOCK_DIRS = {"data", "archive", "invoices", "receipts", "downloads", "backups",
              "browser-profiles", "profiles", "secrets", ".private-bills", ".ui-check",
              "homebills.browserprofiles", "node_modules", "__pycache__", "release-stage", "dist"}
BLOCK_SUFFIX = re.compile(r"\.(?:pdf|db(?:-[a-z]+)?|sqlite[3]?(?:-[a-z]+)?|homebills(?:-[a-z]+)?|"
                          r"zip|7z|rar|tar|gz|bz2|xz|zst|xlsx|xls|log|dump|bak|pem|key|pfx|p12|"
                          r"exe|msi|dmp|har|part|old)$", re.I)
TEXT_EXT = {".go", ".md", ".ts", ".sql", ".json", ".mjs", ".ps1", ".cjs", ".txt",
            ".css", ".py", ".yml", ".yaml", ".html", ".mod", ".sum", ".iss", ".sh", ".js"}
TEXT_NAMES = {".gitignore", ".githooks/pre-commit", ".githooks/pre-push", "LICENSE", "NOTICE"}
BINARY_EXT = {".jpg", ".jpeg", ".png", ".webp", ".ico", ".bmp", ".syso"}
PATTERNS = {
    "secret-token": re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|"
                               r"AKIA[A-Z0-9]{16}|ASIA[A-Z0-9]{16}|glpat-[A-Za-z0-9_-]{20,}|"
                               r"xox[baprs]-[A-Za-z0-9-]{15,}|sk-[A-Za-z0-9_-]{25,}|"
                               r"eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,})\b"),
    "private-key": re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH |DSA |ENCRYPTED )?PRIVATE KEY-----"),
    "credential-in-url": re.compile(r"https?://[^\s/@:'\"<>]+:[^\s/@'\"<>]+@", re.I),
    "signed-url": re.compile(r"[?&](?:sig|X-Amz-Signature|access_token|token)=[a-z0-9%_\-+=]{20,}", re.I),
    "local-user-path": re.compile(r"[A-Za-z]:[\\/](?:Users|Documents and Settings)[\\/][^\\/\s\"'<>]+", re.I),
    # Direct account identifiers only; all-zero/padded synthetic fixtures and shorter
    # fixture IDs are deliberately permitted. This is a heuristic, not PII detection.
    "account-number": re.compile(r"(?:PersonalAcc|persAcc|л/с|лицевой\s+сч[её]т)\s*[:=№]?\s*(?!0{5})\d{9,20}(?!\d)", re.I),
    "credential-literal": re.compile(r"""(?i)\b(?:password|passwd|client_secret|access_token|api_key|authorization)\s*[:=]\s*['"][^'"\r\n]{12,}['"]"""),
}
MAGIC = (b"%PDF-", b"SQLite format 3\0", b"PK\x03\x04", b"PK\x05\x06",
         b"7z\xbc\xaf\x27\x1c", b"Rar!\x1a\x07", b"\x1f\x8b", b"MZ")


def git(*args):
    return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL)


def path_rule(path):
    p = PurePosixPath(path)
    name = p.name.lower()
    parts = [x.lower() for x in p.parts]
    if (p.is_absolute() or ".." in parts or "\\" in path or
            any(x in BLOCK_DIRS for x in parts) or BLOCK_SUFFIX.search(name) or
            name == ".env" or name.startswith(".env.") and name != ".env.example" or
            name.startswith("homebills-research") or name in {"connection.json", "manager.lock", "login data", "cookies", "local state"}):
        return "forbidden-path"
    if p.suffix.lower() not in TEXT_EXT | BINARY_EXT and path not in TEXT_NAMES:
        return "unreviewed-file-type"
    return None


def inspect(path, mode, data, allowed):
    if mode not in ("100644", "100755"):
        return "non-regular-git-object"
    if rule := path_rule(path):
        return rule
    if len(data) > MAX_BLOB:
        return "oversized-blob"
    if any(data.startswith(magic) for magic in MAGIC):
        return "private-or-package-signature"
    if PurePosixPath(path).suffix.lower() in BINARY_EXT:
        if hashlib.sha256(data).hexdigest() not in allowed.get(path, []):
            return "unreviewed-binary"
        return None
    try:
        text = data.decode("utf-8-sig")
    except UnicodeError:
        return "unexpected-binary"
    if "\0" in text:
        return "unexpected-binary"
    for rule, pattern in PATTERNS.items():
        if pattern.search(text):
            return rule
    return None


def entries(ref=None):
    raw = git("ls-tree", "-r", "-z", ref) if ref else git("ls-files", "--stage", "-z")
    for line in raw.split(b"\0"):
        if not line:
            continue
        meta, path = line.split(b"\t", 1)
        fields = meta.decode("ascii").split()
        if ref:
            mode, kind, oid = fields
        else:
            mode, oid, stage = fields
            if stage != "0":
                raise ValueError("unmerged index")
            kind = "blob" if mode not in ("160000", "040000") else "other"
        yield path.decode("utf-8"), mode, kind, oid


class Blobs:
    def __enter__(self):
        self.p = subprocess.Popen(["git", "cat-file", "--batch"], stdin=subprocess.PIPE,
                                  stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        return self

    def read(self, oid):
        self.p.stdin.write(oid.encode("ascii") + b"\n")
        self.p.stdin.flush()
        h = self.p.stdout.readline().split()
        if len(h) != 3 or h[1] != b"blob":
            raise ValueError("invalid Git object")
        size = int(h[2])
        if size > MAX_BLOB:
            # Do not materialize arbitrarily large blobs; stop before publication.
            raise ValueError("oversized Git object")
        data = self.p.stdout.read(size)
        if len(data) != size or self.p.stdout.read(1) != b"\n":
            raise ValueError("incomplete Git object")
        return data

    def __exit__(self, *_):
        self.p.stdin.close()
        self.p.terminate()
        self.p.wait()
        self.p.stdout.close()


def load_manifest(items, blobs):
    found = [x for x in items if x[0] == MANIFEST and x[1] == "100644" and x[2] == "blob"]
    if len(found) != 1:
        raise ValueError("missing reviewed binary manifest")
    manifest = json.loads(blobs.read(found[0][3]))
    if not isinstance(manifest, dict):
        raise ValueError("invalid manifest")
    for path, hashes in manifest.items():
        if path_rule(path) or PurePosixPath(path).suffix.lower() not in BINARY_EXT or not isinstance(hashes, list) or not hashes or not all(isinstance(h, str) and re.fullmatch(r"[a-f0-9]{64}", h) for h in hashes):
            raise ValueError("invalid manifest entry")
    return manifest


def run(history, ref, show_paths=False):
    items = list(entries(ref if history else None))
    if history:
        # Fixed audited ancestor prevents a shallow checkout or rewritten history from passing.
        subprocess.run(["git", "merge-base", "--is-ancestor", BASE, ref], check=True,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        refs = git("rev-list", ref, "--not", BASE).decode("ascii").split()
    else:
        refs = []
    failures, seen = [], set()
    with Blobs() as blobs:
        allowed = load_manifest(items, blobs)
        for snapshot in [items] + [entries(r) for r in refs]:
            for path, mode, kind, oid in snapshot:
                key = (path, mode, kind, oid)
                if key in seen:
                    continue
                seen.add(key)
                rule = path_rule(path)
                if kind != "blob" or mode not in ("100644", "100755"):
                    rule = "non-regular-git-object"
                if not rule:
                    rule = inspect(path, mode, blobs.read(oid), allowed)
                if rule:
                    failures.append((rule, path))
    for rule, path in failures:
        # No raw file names, strings, hashes of receipts or secret values in CI.
        # Local --show-paths is explicit, never used in CI or hooks.
        label = path if show_paths else hashlib.sha256(path.encode()).hexdigest()[:12]
        print(f"BLOCK {rule} file-id={label}")
    print(f"Privacy gate: {len(seen)} path/object pairs, {len(refs)} post-audit commits, {len(failures)} blocked")
    return not failures


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--index", action="store_true")
    mode.add_argument("--history", action="store_true")
    parser.add_argument("--ref", default="HEAD")
    parser.add_argument("--show-paths", action="store_true", help="local only; may reveal private filenames")
    args = parser.parse_args()
    if args.show_paths and __import__("os").environ.get("GITHUB_ACTIONS"):
        parser.error("--show-paths forbidden in CI")
    try:
        return 0 if run(args.history, args.ref, args.show_paths) else 1
    except (OSError, ValueError, subprocess.SubprocessError, UnicodeError):
        print("BLOCK privacy gate could not verify Git objects or audited ancestor")
        return 1


if __name__ == "__main__":
    sys.exit(main())
