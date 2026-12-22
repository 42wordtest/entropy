import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest


INSTALLER = Path(__file__).resolve().parents[2] / "scripts/install-k9s.sh"


class InstallK9sTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.home = Path(temporary.name)
        self.binary = self.home / ".local/bin/k9s"
        self.stub("uname", 'if [ "$1" = -s ]; then echo Darwin; else echo arm64; fi')
        self.stub("curl", """
while [ "$1" != -o ]; do
    url=$1
    shift
done
echo "$url" > "$HOME/url"
cp "$HOME/archive" "$2"
""")
        source = self.home / "k9s"
        source.write_text("new version")
        with tarfile.open(self.home / "archive", "w:gz") as archive:
            archive.add(source, arcname="k9s")

    def stub(self, name, body):
        path = self.home / name
        path.write_text("#!/bin/sh\nset -eu\n" + body + "\n")
        path.chmod(0o755)

    def install(self):
        env = dict(os.environ, HOME=str(self.home), PATH=f"{self.home}:{os.environ['PATH']}")
        env.pop("K9S_BIN_DIR", None)
        return subprocess.run([INSTALLER], env=env, capture_output=True, text=True)

    def test_installs_matching_release(self):
        self.stub("sha256sum", "echo 5a4c07e8c3192791ff0a84b1a61741ae3991830bf01b5d4753d0427af147a3ed")
        result = self.install()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.home / "url").read_text().strip(),
                         "https://github.com/derailed/k9s/releases/download/v0.60.0/k9s_Darwin_arm64.tar.gz")
        self.assertEqual(self.binary.read_text(), "new version")
        self.assertTrue(os.access(self.binary, os.X_OK))

    def test_rejects_bad_checksum_without_replacing_existing_binary(self):
        self.binary.parent.mkdir(parents=True)
        self.binary.write_text("old version")
        result = self.install()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("SHA-256 mismatch", result.stderr)
        self.assertEqual(self.binary.read_text(), "old version")
        self.assertEqual(list(self.binary.parent.iterdir()), [self.binary])

    def test_unsupported_platform_skips_download(self):
        self.stub("uname", "echo unknown")
        result = self.install()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Unsupported K9s platform", result.stderr)
        self.assertFalse((self.home / "url").exists())
