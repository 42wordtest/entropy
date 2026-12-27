import io
import os
import subprocess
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
        self.template = {"sandbox": {"id": "bx_base"}}

    def test_pool(self):
        self.boat.side_effect = [self.template] + [{"event": "ready", "id": "bx_" + i} for i in "12"] + [{}]
        pool.batch("bx_base", 3, ["check", "charts"])
        info, first, second, cleanup = self.boat.call_args_list
        self.assertEqual(info.args, ("info", "bx_base"))
        label = first.args[-1]
        self.assertEqual(first.args, ("fork", "bx_base", "--no-env", "--no-snapshots",
                                      "--wait", "--ttl", "3600", "--label", label))
        self.assertEqual(first, second)
        self.assertEqual(cleanup.args, ("delete", "--yes", "--label", label))
        root, aliases, tasks = self.dispatch.call_args.args
        self.assertEqual(aliases, ["entropy-1", "entropy-2"])
        self.assertFalse(root.exists())

    def test_partial_setup_still_cleans_up(self):
        self.boat.side_effect = [self.template, {"event": "ready", "id": "bx_1"}, RuntimeError("quota"), {}]
        with self.assertRaisesRegex(RuntimeError, "quota"):
            pool.batch("bx_base", 2, ["check", "coverage"])
        self.assertEqual(self.boat.call_args.args[0], "delete")
        self.dispatch.assert_not_called()

    def test_reject_template_and_unready(self):
        for event, box in [("ready", "bx_base"), ("creating", "bx_2"), ("ready", "-v")]:
            self.boat.side_effect = [self.template, {"event": event, "id": box}, {}]
            with self.assertRaises(RuntimeError):
                pool.batch("bx_base", 1, ["check"])
        self.configure_host.assert_not_called()

    def test_dirty_checkout(self):
        self.check_output.return_value = b"?? private"
        with self.assertRaises(ValueError):
            pool.batch("bx_base", 1, ["check"])
        self.boat.assert_not_called()

    def test_inaccessible_template_does_not_create_or_delete(self):
        self.boat.side_effect = RuntimeError("forbidden")
        with self.assertRaisesRegex(RuntimeError, "forbidden"):
            pool.batch("bx_base", 2, ["check", "charts"])
        self.boat.assert_called_once_with("info", "bx_base")

    def test_cleanup_does_not_mask_fork_failure(self):
        self.boat.side_effect = [self.template, RuntimeError("fork rejected"), RuntimeError("delete rejected")]
        with patch("sys.stderr", new_callable=io.StringIO) as stderr:
            with self.assertRaisesRegex(RuntimeError, "fork rejected"):
                pool.batch("bx_base", 1, ["check"])
        self.assertIn("delete rejected", stderr.getvalue())
        self.dispatch.assert_not_called()

    def test_cleanup_fails_after_success(self):
        self.boat.side_effect = [self.template, {"event": "ready", "id": "bx_1"}, {"failures": ["bx_1"]}]
        with self.assertRaisesRegex(RuntimeError, "sandbox deletion failures"):
            pool.batch("bx_base", 1, ["check"])
        self.dispatch.assert_called_once()

    def test_isolated_home(self):
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, BOAT_API_KEY="test"):
            env = pool.environment(Path(tmp))
            self.assertNotIn("BOAT_API_KEY", env)
            self.assertEqual(env["HOME"], tmp)
            self.assertTrue(os.access(Path(tmp) / "ssh", os.X_OK))


class StartupTests(unittest.TestCase):
    @patch("boat_pool.subprocess.check_output", return_value=b"")
    @patch("boat_pool.configure_host")
    @patch("boat_pool.dispatch")
    @patch("boat_pool.subprocess.run")
    def test_slow_start_and_timeout_cleanup(self, run, dispatch, configure, checkout):
        def simulate(cmd, *, timeout, **kwargs):
            operation = cmd[3]
            if operation == "fork":
                if delay > timeout:
                    raise subprocess.TimeoutExpired(cmd, timeout, output=b"private")
                output = '{"event":"created"}\n{"event":"ready","id":"bx_1"}'
            else:
                self.assertEqual(timeout, 180)
                output = '{"sandbox":{"id":"bx_base"}}' if operation == "info" else '{}'
            return subprocess.CompletedProcess(cmd, 0, output, "")

        run.side_effect = simulate
        for delay in (240, 601):
            with self.subTest(delay=delay):
                run.reset_mock()
                dispatch.reset_mock()
                configure.reset_mock()
                if delay == 240:
                    pool.batch("bx_base", 1, ["check"])
                    configure.assert_called_once()
                    dispatch.assert_called_once()
                else:
                    with self.assertRaisesRegex(RuntimeError, "^boat fork timed out after 600s$"):
                        pool.batch("bx_base", 1, ["check"])
                    configure.assert_not_called()
                    dispatch.assert_not_called()
                commands = [call.args[0][3:] for call in run.call_args_list]
                self.assertEqual([cmd[0] for cmd in commands], ["info", "fork", "delete"])
                self.assertEqual(commands[-1], ["delete", "--yes", "--label", commands[1][-1]])

    @patch("boat_pool.subprocess.run")
    @patch("boat_pool.time.monotonic", return_value=1000)
    def test_dispatch_reserves_cleanup_time(self, clock, run):
        with tempfile.TemporaryDirectory() as tmp:
            args = Path(tmp), ["entropy-1"], ["check"]
            pool.dispatch(*args, deadline=1000 + pool.WORK_BUDGET)
            self.assertEqual(run.call_args.kwargs["timeout"], 2700)
            pool.dispatch(*args, deadline=pool.WORK_BUDGET)
            self.assertEqual(run.call_args.kwargs["timeout"], 2000)
            with self.assertRaisesRegex(RuntimeError, "exhausted"):
                pool.dispatch(*args, deadline=1000)


class ErrorTests(unittest.TestCase):
    @patch("boat_pool.subprocess.run")
    def test_only_structured_error_fields_are_logged(self, run):
        event = '{"event":"error","status":403,"code":"insufficient_scope","error":"private"}'
        for stdout, stderr in [('{"event":"created"}\n' + event, ""), ("", event)]:
            run.return_value = subprocess.CompletedProcess([], 1, stdout, stderr)
            with self.assertRaises(RuntimeError) as failure:
                pool.boat("fork", "private")
            self.assertEqual(str(failure.exception), "boat fork failed (exit 1, insufficient_scope, HTTP 403)")

    def test_no_raw_output(self):
        result = subprocess.CompletedProcess([], 1, 'private\n{"event":"error","code":"::private"}', 'private')
        self.assertEqual(pool.failure_detail(result), "no structured error code")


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
