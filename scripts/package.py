#!/usr/bin/env python3
"""Package only known release files. Never recurse through a build directory."""
import argparse
import gzip
import hashlib
from pathlib import Path
import struct
import subprocess
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
LINUX = ROOT / "linux"
WIN = ROOT / "windows"


def module_license(module):
    directory = subprocess.check_output(
        ["go", "list", "-m", "-f", "{{.Dir}}", module], cwd=ROOT, text=True
    ).strip()
    if not directory:
        raise ValueError(f"Run go mod download first ({module})")
    return Path(directory) / "LICENSE"


def check_file(src):
    if src.is_symlink() or not src.is_file() or src.stat().st_size == 0:
        raise ValueError(f"Missing or unsafe input: {src}")


def check_elf(src):
    check_file(src)
    with src.open("rb") as f:
        header = f.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or header[18:20] != b"\x3e\x00" or not src.stat().st_mode & 0o100:
        raise ValueError(f"Expected an x86_64 executable: {src}")


def check_pe(src):
    check_file(src)
    with src.open("rb") as f:
        data = f.read(64)
        f.seek(struct.unpack_from("<I", data, 60)[0])
        pe = f.read(96)
    if data[:2] != b"MZ" or pe[:6] != b"PE\0\0\x64\x86" or pe[24:26] != b"\x0b\x02" or pe[92:94] != b"\x02\0":
        raise ValueError(f"Expected a Windows x64 GUI executable: {src}")


def linux():
    files = {name: LINUX / name for name in (
        "使用说明.md", "install.sh", "phone-mic.service", "desktop/panel.py",
        "desktop/install.sh", "desktop/phone-mic.png", "desktop/phone-mic.desktop",
        "native/phone-mic-source",
    )}
    files.update({
        "VERSION": ROOT / "VERSION",
        "dist/phone-mic": LINUX / ".build/phone-mic",
        "dist/QR-LICENSE": module_license("github.com/skip2/go-qrcode"),
    })
    for key in ("dist/phone-mic", "native/phone-mic-source"):
        check_elf(files[key])
    dest = DIST / "PhoneMic-Linux-x86_64.tar.gz"
    with dest.open("wb") as stream, gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for name, src in sorted(files.items()):
                check_file(src)
                with src.open("rb") as f:
                    item = tarfile.TarInfo("PhoneMic-Linux/" + name)
                    item.size = src.stat().st_size
                    item.mode = 0o755 if src.stat().st_mode & 0o100 else 0o644
                    tar.addfile(item, f)
    with tarfile.open(dest, "r:gz") as tar:
        assert len(tar.getmembers()) == len(files)
        for name, src in files.items():
            assert tar.extractfile("PhoneMic-Linux/" + name).read() == src.read_bytes()
    return dest


def windows():
    files = {
        "PhoneMic.exe": WIN / ".build/PhoneMic.exe",
        "VERSION": ROOT / "VERSION",
        "README.txt": WIN / "README.txt",
        "licenses/go-qrcode.txt": module_license("github.com/skip2/go-qrcode"),
        "licenses/x-sys.txt": module_license("golang.org/x/sys"),
    }
    check_pe(files["PhoneMic.exe"])
    dest = DIST / "PhoneMic-Windows-x86_64.zip"
    with zipfile.ZipFile(dest, "w") as z:
        for name, src in sorted(files.items()):
            check_file(src)
            item = zipfile.ZipInfo("PhoneMic/" + name)
            item.create_system = 3
            item.external_attr = (0o100755 if name.endswith(".exe") else 0o100644) << 16
            z.writestr(item, src.read_bytes(), compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(dest) as z:
        assert z.testzip() is None
        for name, src in files.items():
            assert z.read("PhoneMic/" + name) == src.read_bytes()
    return dest


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("os", choices=["linux", "windows"])
    args = parser.parse_args()
    DIST.mkdir(exist_ok=True)
    path = linux() if args.os == "linux" else windows()
    print(hashlib.sha256(path.read_bytes()).hexdigest(), path.name)
