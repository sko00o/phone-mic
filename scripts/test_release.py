import unittest
from pathlib import Path
from release import safe, version, check_notices


class ReleaseTests(unittest.TestCase):
    def test_only_exact_version(self):
        v = (Path(__file__).resolve().parents[1]/"VERSION").read_text().strip()
        self.assertEqual(version("v"+v), v)
        for name in [v, "v1", "v"+v+"-rc", "v"+v+"/", "v"+v+"\n"]:
            with self.subTest(name=name), self.assertRaises(ValueError):
                version(name)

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
