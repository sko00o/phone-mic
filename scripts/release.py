#!/usr/bin/env python3
"""Check the release as a set, then generate the exact sources and checksums."""
import hashlib
import plistlib
import re
import shutil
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
DEMO = "PhoneMic-Demo.mp4"
SOURCE = "PhoneMic-Source.tar.gz"
BINARIES = [LINUX, MAC, PKG, WINDOWS]
ARTIFACTS = [*BINARIES, DEMO, SOURCE]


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


def check_notices(read, prefix, names):
    for name in ["LICENSE", "NOTICE.md", "licenses/Go-BSD.txt", *names]:
        require(read(prefix + name) == (ROOT / name).read_bytes(), "Wrong packaged license: " + name)


def verify_binaries(value):
    for filename in BINARIES:
        p = DEST / filename
        require(p.is_file() and not p.is_symlink() and p.stat().st_size > 100000, "Missing " + filename)
    # Apple's ditto emits UTF-8 filenames without setting the ZIP UTF-8 flag.
    with zipfile.ZipFile(DEST / MAC, metadata_encoding="utf-8") as mac:
        prefix = "Phone Mic.app/Contents/"
        check_notices(mac.read, prefix + "Resources/", ["licenses/x-sys-BSD.txt"])
        for doc in ("Mac.txt", "使用说明.txt"):
            require(mac.read(prefix + "Resources/" + doc) == (ROOT / ("docs/Mac.txt" if doc == "Mac.txt" else doc)).read_bytes(), "Missing Mac guide")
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
        check_notices(win.read, "PhoneMic/", ["licenses/go-qrcode-MIT.txt", "licenses/x-sys-BSD.txt"])
        for doc in ("README.txt", "使用说明.txt"):
            require(win.read("PhoneMic/" + doc) == (ROOT / "windows" / doc).read_bytes(), "Missing Windows guide")
        for f in win.infolist():
            safe(f.filename, win.read(f))
    with tarfile.open(DEST / LINUX, "r:gz") as linux:
        check_notices(lambda path: linux.extractfile(path).read(), "PhoneMic-Linux/", ["licenses/go-qrcode-MIT.txt"])
        for doc in ("README.md", "使用说明.md"):
            require(linux.extractfile("PhoneMic-Linux/" + doc).read() == (ROOT / "linux" / doc).read_bytes(), "Missing Linux guide")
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
        require({"LICENSE", "NOTICE.md", "docs/media/demo.mp4", "docs/media/preview.png", "VERSION", "go.mod", "go.sum", "web/app.js", "web/output.js", "driver/upstream/LICENSE",
                 "driver/upstream/BlackHole.c", "driver/hal.patch", "native/PhoneMic.swift", "linux/native/source.c",
                 "internal/update/release.pub", "internal/update/feed.go", "cmd/sign-update/main.go", "driver/VERSION",
                 "docs/index.html", "docs/site.css", "docs/site.js", "panel_windows.go", "internal/wave/winmm_windows.go", ".github/workflows/ci.yml"} <= names,
                "Incomplete source archive")


def main(tag):
    value = version(tag)
    verify_binaries(value)
    source_archive()
    demo = ROOT / "docs/media/demo.mp4"
    require(not demo.is_symlink() and demo.read_bytes()[4:8] == b"ftyp", "Invalid demo")
    shutil.copyfile(demo, DEST / DEMO)
    digest = "".join(f"{hashlib.sha256((DEST / file).read_bytes()).hexdigest()}  {file}\n" for file in ARTIFACTS)
    (DEST / "SHA256SUMS").write_text(digest, encoding="ascii")
    print(digest, end="")


if __name__ == "__main__":
    main(sys.argv[1])
