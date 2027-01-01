#!/usr/bin/env python3
"""Verify exact portable and installed payload; no unexpected files, paths or printed contents."""
import argparse
import hashlib
import re
import stat
import struct
import sys
import zipfile
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from privacy_guard import MAGIC, PATTERNS

MAX_PACKAGE = 100 * 1024 * 1024
BASE = {"HomeBills.exe", "README.md", "SHA256SUMS.txt"}
LICENSE = re.compile(r"licenses/[A-Za-z0-9._-]*(?:LICENSE|COPYING|NOTICE)[A-Za-z0-9._-]*", re.I)


def require(condition):
    if not condition:
        raise ValueError("unexpected payload")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def validate_pe(data, amd64=False):
    require(len(data) > 64 and data[:2] == b"MZ")
    off = struct.unpack_from("<I", data, 60)[0]
    require(off + 6 <= len(data) and data[off:off+4] == b"PE\0\0")
    if amd64:
        require(struct.unpack_from("<H", data, off+4)[0] == 0x8664)


def regular_files(root):
    require(root.is_dir() and not root.is_symlink())
    result = {}
    for p in root.rglob("*"):
        require(not p.is_symlink())
        if p.is_dir():
            continue
        require(p.is_file() and p.stat().st_size <= MAX_PACKAGE)
        name = p.relative_to(root).as_posix()
        require(name.casefold() not in {n.casefold() for n in result})
        result[name] = p.read_bytes()
    require(sum(map(len, result.values())) <= MAX_PACKAGE)
    return result


def verify_manifest(manifest, files):
    lines = manifest.decode("ascii").splitlines()
    found = {}
    for line in lines:
        match = re.fullmatch(r"([a-f0-9]{64})  ([A-Za-z0-9._-]+)", line)
        require(match is not None)
        value, name = match.groups()
        require(name not in found)
        found[name] = value
    require(found == {name: digest(data) for name, data in files.items()})


def validate_stage(files):
    require(BASE <= files.keys() and any(LICENSE.fullmatch(x) for x in files))
    for name, data in files.items():
        require(name in BASE or LICENSE.fullmatch(name))
        if name == "HomeBills.exe":
            validate_pe(data, amd64=True)
        else:
            require(not any(data.startswith(magic) for magic in MAGIC) and b"\0" not in data)
            text = data.decode("utf-8-sig")
            require(not any(p.search(text) for p in PATTERNS.values()))
    verify_manifest(files["SHA256SUMS.txt"], {"HomeBills.exe": files["HomeBills.exe"]})


def verify_zip(zip_path, expected):
    require(zip_path.stat().st_size <= MAX_PACKAGE)
    with zipfile.ZipFile(zip_path) as z:
        found = {}
        folded = set()
        for i in z.infolist():
            n = i.filename
            is_link = stat.S_ISLNK(i.external_attr >> 16)
            require(not is_link and not i.flag_bits & 1 and i.file_size <= MAX_PACKAGE)
            if i.is_dir():
                require(n == "licenses/" and n.casefold() not in folded)
                folded.add(n.casefold())
                continue
            require(n in expected and n.casefold() not in folded)
            require(i.file_size == len(expected[n]))
            folded.add(n.casefold())
            found[n] = z.read(i)
        require(found == expected)


def verify_release(stage, out, version):
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?", version) is not None)
    files = regular_files(stage)
    validate_stage(files)
    artifacts = regular_files(out)
    portable = f"HomeBills-{version}-win64.zip"
    setup = f"HomeBills-{version}-setup-win64.exe"
    require(artifacts.keys() == {portable, setup, "SHA256SUMS.txt"})
    verify_manifest(artifacts["SHA256SUMS.txt"], {portable: artifacts[portable], setup: artifacts[setup]})
    verify_zip(out / portable, files)
    validate_pe(artifacts[setup])
    print(f"PASS: exact ZIP payload ({len(files)} files), AMD64 application, installer PE, all SHA-256 manifests")


def verify_installed(stage, target):
    expected = regular_files(stage)
    validate_stage(expected)
    expected.pop("SHA256SUMS.txt")
    installed = regular_files(target)
    extra = installed.keys() - expected.keys()
    require(extra <= {"unins000.exe", "unins000.dat", "unins000.msg"} and
            {"unins000.exe", "unins000.dat"} <= extra)
    validate_pe(installed["unins000.exe"])
    require({n: installed.get(n) for n in expected} == expected)
    print(f"PASS: exact installed payload ({len(expected)} files), only expected Inno uninstall metadata")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--stage", type=Path, default=Path("build/release-stage"))
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--installed", type=Path)
    mode.add_argument("--version")
    parser.add_argument("--out", type=Path, default=Path("build/release"))
    a = parser.parse_args()
    try:
        if a.installed:
            verify_installed(a.stage, a.installed)
        else:
            verify_release(a.stage, a.out, a.version)
    except (OSError, ValueError, UnicodeError, zipfile.BadZipFile, struct.error, RuntimeError):
        print("BLOCK: packaging integrity or privacy validation failed (details suppressed)")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
