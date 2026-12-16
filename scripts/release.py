#!/usr/bin/env python3
"""Check the release as a set, then generate the exact sources and checksums."""
import hashlib
import plistlib
import re
import subprocess
import sys
import tarfile
import zipfile
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
DEST = ROOT / "dist"
MAC = "PhoneMic-macOS-universal.zip"
PKG = "PhoneMic-Driver.pkg"
LINUX = "PhoneMic-Linux-x86_64.tar.gz"
WINDOWS = "PhoneMic-Windows-x86_64.zip"
SOURCE = "PhoneMic-Source.tar.gz"
ARTIFACTS = [LINUX, MAC, PKG, WINDOWS, SOURCE]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def version(tag):
    value = (ROOT / "VERSION").read_text(encoding="ascii").strip()
    require(re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", value),
            "VERSION must be a stable x.y.z release")
    require(tag == "v" + value, "Tag does not match VERSION")
    return value


def safe(name, data):
    path = PurePosixPath(name)
    require(not path.is_absolute() and ".." not in path.parts and "\\" not in name, "Invalid path")
    require(not set(path.parts).intersection({".git", ".cache", "node_modules", ".build", "dist-private", "__pycache__"}),
            f"Local data in {name}")
    require(path.suffix.lower() not in {".pem", ".key", ".p12", ".pfx", ".cer", ".env", ".log"},
            f"Unexpected private file {name}")
    require(not re.search(rb"-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----|/(?:Users|home)/[A-Za-z0-9_-]+/(?:\.[A-Za-z0-9_-]+|Desktop|Projects|Documents|Downloads)/|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}", data),
            f"Private material or workstation path found in {name}")


def verify_binaries(value):
    for filename in ARTIFACTS[:-1]:
        p = DEST / filename
        require(p.is_file() and not p.is_symlink() and p.stat().st_size > 100000, "Missing " + filename)
    with zipfile.ZipFile(DEST / MAC) as mac:
        prefix = "Phone Mic.app/Contents/"
        for f in mac.infolist():
            require(f.filename.startswith("Phone Mic.app/"), "Unexpected macOS file")
            safe(f.filename, mac.read(f))
        require(mac.read(prefix + "Resources/" + PKG) == (DEST / PKG).read_bytes(),
                "The packaged driver differs from the standalone driver")
        require(plistlib.loads(mac.read(prefix + "Info.plist"))["CFBundleShortVersionString"] == value,
                "macOS version mismatch")
        require(mac.read(prefix + "MacOS/PhoneMic")[:4] in (b"\xca\xfe\xba\xbe", b"\xca\xfe\xba\xbf"), "Expected universal Mach-O")
    with zipfile.ZipFile(DEST / WINDOWS) as win:
        require(win.read("PhoneMic/VERSION").decode().strip() == value, "Windows version mismatch")
        require(win.read("PhoneMic/PhoneMic.exe")[:2] == b"MZ", "Missing Windows executable")
        for f in win.infolist():
            safe(f.filename, win.read(f))
    with tarfile.open(DEST / LINUX, "r:gz") as linux:
        for f in linux:
            require(f.isfile() and f.name.startswith("PhoneMic-Linux/"), "Unexpected Linux file")
            safe(f.name, linux.extractfile(f).read())
        for n in ("install.sh", "desktop/install.sh", "native/phone-mic-source", "dist/phone-mic"):
            require(linux.getmember("PhoneMic-Linux/" + n).mode & 0o111, "Missing execute bit")
        require(linux.extractfile("PhoneMic-Linux/VERSION").read().decode().strip() == value, "Linux version mismatch")


def source_archive():
    p = DEST / SOURCE
    subprocess.run(["git", "archive", "--format=tar.gz", "--prefix=PhoneMic/", "-o", str(p), "HEAD"],
                   check=True, cwd=ROOT)
    with tarfile.open(p, "r:gz") as source:
        names = set()
        for f in source:
            if f.isdir():
                continue
            require(f.isfile() and f.name.startswith("PhoneMic/") and not f.name.startswith("PhoneMic/dist/"),
                    "Unexpected source archive member")
            safe(f.name, source.extractfile(f).read())
            names.add(f.name[9:])
        require({"VERSION", "go.mod", "go.sum", "web/app.js", "web/output.js", "driver/upstream/LICENSE",
                 "driver/upstream/BlackHole.c", "driver/hal.patch", "native/PhoneMic.swift", "linux/native/source.c",
                 "panel_windows.go", "internal/wave/winmm_windows.go", ".github/workflows/ci.yml"} <= names,
                "Incomplete source archive")


def main(tag):
    value = version(tag)
    verify_binaries(value)
    source_archive()
    digest = "".join(f"{hashlib.sha256((DEST / file).read_bytes()).hexdigest()}  {file}\n" for file in ARTIFACTS)
    (DEST / "SHA256SUMS").write_text(digest, encoding="ascii")
    print(digest, end="")


if __name__ == "__main__":
    main(sys.argv[1])
