import fcntl
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "scripts/ci/schedule.py"


class ScheduleTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.state = self.root / "state"
        self.state.mkdir()
        self.tool("ssh", """
case "$5" in
    down) exit 255 ;;
    busy) echo '4 8.00 8000000 30000000' ;;
    small) echo '2 0.1 5000000 30000000' ;;
    lowmem) echo '8 0.1 1000000 30000000' ;;
    lowdisk) echo '8 0.1 8000000 3000000' ;;
    *) echo '8 0.1 8000000 30000000' ;;
esac
if grep -q 'docker info'; then
    case "$5" in
        nodocker) exit 1 ;;
        full) echo 1024 ;;
        *) echo 30000000 ;;
    esac
fi
""")
        self.tool("nova", """
echo "$*" >> calls
if [ "$3" = fail ]; then exit 5; fi
if [ -n "$PEER" ]; then
    touch "$3"
    for i in $(seq 1 50); do
        if [ -f first ] && [ -f second ]; then exit 0; fi
        sleep 0.05
    done
    exit 1
fi
""")

    def tool(self, name, body):
        path = self.root / name
        path.write_text("#!/bin/sh\n" + body)
        path.chmod(0o700)

    def invoke(self, builders, *tasks, peer=""):
        env = dict(os.environ, PATH=str(self.root) + os.pathsep + os.environ["PATH"], PEER=peer)
        return subprocess.run(
            [sys.executable, SCRIPT, "--builders", builders, "--state", self.state,
             "--wait", "2", "--", *tasks], env=env, cwd=self.root, timeout=6,
            capture_output=True, text=True)

    def test_round_robin_and_concurrency(self):
        result = self.invoke("first,second", "check", "charts", peer="1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("check -> first", result.stdout)
        self.assertIn("charts -> second", result.stdout)
        self.assertIn("database -> first", self.invoke("first,second", "database").stdout)
        self.assertIn("coverage -> second", self.invoke("first,second", "coverage").stdout)
        calls = (self.root / "calls").read_text()
        self.assertIn("run -b first --no-artifacts -- bash -c set -e; "
                      "source ~/.local/share/entropy-ci/v1/env; make database-recovery", calls)

    def test_exclusive_and_capacity(self):
        with (self.state / "held.lock").open("a") as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            pool = "held,down,busy,small,lowmem,lowdisk,nodocker,full,ready"
            result = self.invoke(pool, "resilience")
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("resilience -> ready", result.stdout)
        self.assertIn("outage -> held", self.invoke(pool, "outage").stdout)

    def test_no_retry_after_dispatch(self):
        result = self.invoke("fail,other", "database")
        self.assertEqual(result.returncode, 1)
        self.assertEqual(len((self.root / "calls").read_text().splitlines()), 1)

    def test_refuse_unknown_task_or_alias(self):
        for alias, task in (("x", "sh"), ("-x", "check"), ("a,a", "check"), ("a/../", "check")):
            self.assertEqual(self.invoke(alias, task).returncode, 2)
        self.assertFalse((self.root / "calls").exists())
