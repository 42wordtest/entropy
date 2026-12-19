import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/ci"))
import boat_pool as pool


class BoatTests(unittest.TestCase):
    def setUp(self):
        for name in ("boat", "configure_host", "dispatch", "subprocess.check_output"):
            mock = patch("boat_pool." + name)
            setattr(self, name.split(".")[-1], mock.start())
            self.addCleanup(mock.stop)
        self.check_output.return_value = b""

    def test_pool(self):
        self.boat.side_effect = [{"event": "ready", "id": "bx_" + i} for i in "12"] + [{}]
        pool.batch("bx_base", 3, ["check", "charts"])
        first, second, cleanup = self.boat.call_args_list
        label = first.args[-1]
        self.assertEqual(first.args, ("fork", "bx_base", "--no-env", "--no-snapshots",
                                      "--wait", "--ttl", "3600", "--label", label))
        self.assertEqual(first, second)
        self.assertEqual(cleanup.args, ("delete", "--yes", "--label", label))
        root, aliases, tasks = self.dispatch.call_args.args
        self.assertEqual(aliases, ["entropy-1", "entropy-2"])
        self.assertFalse(root.exists())

    def test_partial_setup_still_cleans_up(self):
        self.boat.side_effect = [{"event": "ready", "id": "bx_1"}, RuntimeError("quota"), {}]
        with self.assertRaisesRegex(RuntimeError, "quota"):
            pool.batch("bx_base", 2, ["check", "coverage"])
        self.assertEqual(self.boat.call_args.args[0], "delete")
        self.dispatch.assert_not_called()

    def test_reject_template_and_unready(self):
        for event, box in [("ready", "bx_base"), ("creating", "bx_2"), ("ready", "-v")]:
            self.boat.side_effect = [{"event": event, "id": box}, {}]
            with self.assertRaises(RuntimeError):
                pool.batch("bx_base", 1, ["check"])
        self.configure_host.assert_not_called()

    def test_dirty_checkout(self):
        self.check_output.return_value = b"?? private"
        with self.assertRaises(ValueError):
            pool.batch("bx_base", 1, ["check"])
        self.boat.assert_not_called()

    def test_isolated_home(self):
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, BOAT_API_KEY="test"):
            env = pool.environment(Path(tmp))
            self.assertNotIn("BOAT_API_KEY", env)
            self.assertEqual(env["HOME"], tmp)
            self.assertTrue(os.access(Path(tmp) / "ssh", os.X_OK))


class HostTests(unittest.TestCase):
    @patch("boat_pool.boat")
    def test_host_key_pinning(self, boat):
        boat.side_effect = [{"sandbox": {"sshEndpoint": "192.0.2.1:2222"}},
                            {"success": True, "stdout": "ssh-ed25519 YWJj user"}]
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            pool.configure_host(root, "first", "bx_1")
            self.assertIn("Port 2222", (root / "config").read_text())
            self.assertIn("StrictHostKeyChecking yes", (root / "config").read_text())
            self.assertEqual((root / "known_hosts").read_text(), "first ssh-ed25519 YWJj\n")
