import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]


class BootstrapTest(unittest.TestCase):
    def run_make(self, target, scenario):
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "calls"
            for name in ("kind", "kubectl", "helm"):
                tool = Path(tmp) / name
                tool.write_text("""#!/bin/bash
echo "${0##*/} $*" >> "$LOG"
case "$*" in
  'get clusters') if [[ $SCENARIO != missing ]]; then echo chaos-lab; fi ;;
  *'get ds kindnet '*) if [[ $SCENARIO == kindnet ]]; then echo daemonset/kindnet; fi ;;
  *'get ds cilium '*)
    case $SCENARIO in
      installed) echo daemonset/cilium ;;
      forbidden) exit 1 ;;
    esac ;;
esac
""")
                tool.chmod(0o755)
            env = dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"],
                       LOG=str(log), SCENARIO=scenario)
            result = subprocess.run(["make", target], cwd=ROOT, env=env, capture_output=True)
            return result.returncode, log.read_text()

    def test_refuses_missing_cluster_kindnet_and_failed_lookup(self):
        for scenario in ("missing", "kindnet", "forbidden"):
            with self.subTest(scenario=scenario):
                code, calls = self.run_make("cilium", scenario)
                self.assertNotEqual(code, 0)
                self.assertNotIn("kind create", calls)
                self.assertNotIn("helm ", calls)

    def test_install_and_recheck(self):
        for target, scenario in (("cluster-up", "missing"), ("cilium", "empty"),
                                 ("cilium", "installed")):
            with self.subTest(target=target, scenario=scenario):
                code, calls = self.run_make(target, scenario)
                self.assertEqual(code, 0)
                self.assertEqual("kind create" in calls, scenario == "missing")
                self.assertEqual("helm --kube-context kind-chaos-lab install cilium" in calls,
                                 scenario != "installed")
                self.assertIn("rollout status ds/cilium", calls)
                self.assertIn("wait nodes --all", calls)
