import plistlib
import re
import unittest
from pathlib import Path
from release import BINARIES, DEMO, SOURCE, ROOT, safe, version, check_notices


class ReleaseTests(unittest.TestCase):
    def test_only_exact_version(self):
        v = (Path(__file__).resolve().parents[1]/"VERSION").read_text().strip()
        self.assertEqual(version("v"+v), v)
        for name in [v, "v1", "v"+v+"-rc", "v"+v+"/", "v"+v+"\n"]:
            with self.subTest(name=name), self.assertRaises(ValueError):
                version(name)

    def test_downloads_match_this_release(self):
        release = (ROOT / "VERSION").read_text().strip()
        base = "https://github.com/sko00o/phone-mic/releases/"
        notes = (ROOT / "docs/release.md").read_text(encoding="utf-8")
        downloads = [name for name in BINARIES if not name.endswith(".pkg")] + [DEMO]
        for name in downloads:
            self.assertIn(base + "download/v" + release + "/" + name, notes)
        for doc in ("README.md", "README.zh-CN.md"):
            body = (ROOT / doc).read_text(encoding="utf-8")
            for name in [*downloads, "SHA256SUMS"]:
                self.assertIn(base + "latest/download/" + name, body)
            self.assertIn(SOURCE, body)
            for target in re.findall(r"\]\(([^)#]+)", body):
                if "://" not in target:
                    self.assertTrue((ROOT / target).exists(), f"Broken link in {doc}: {target}")
        plist = plistlib.loads((ROOT / "native/Info.plist").read_bytes())
        self.assertEqual(plist["CFBundleShortVersionString"], release)
        self.assertEqual(plist["CFBundleVersion"], release)

    def test_distribution_must_include_license(self):
        root = Path(__file__).resolve().parents[1]
        check_notices(lambda name: (root / name).read_bytes(), "", ["licenses/x-sys-BSD.txt"])
        with self.assertRaises(ValueError):
            check_notices(lambda name: b"unexpected", "", [])

    def test_assets_are_private_by_default(self):
        safe("PhoneMic/web/app.js", b"safe")
        for bad in ("../jump", "a/.cache/test", "x/key.pem", "/etc/foo", "cert.cer", "a\\..\\b"):
            with self.subTest(name=bad), self.assertRaises(ValueError):
                safe(bad, b"")
        for material in (b"-----BEGIN " + b"PRIVATE KEY-----", b"ghp_" + b"0"*36):
            with self.assertRaises(ValueError):
                safe("README.md", material)


if __name__ == "__main__":
    unittest.main()
