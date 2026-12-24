import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]


class BootstrapTest(unittest.TestCase):
    def run_make(self, target, scenario, cluster="chaos-lab"):
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp) / "calls"
            personal = Path(tmp) / "repositories.yaml"
            personal.write_text("repositories: [{name: cilium, url: https://other.invalid}]")
            for name in ("kind", "kubectl", "helm", "docker"):
                tool = Path(tmp) / name
                tool.write_text("""#!/bin/bash
echo "${0##*/} $*" >> "$LOG"
if [[ ${0##*/} == helm ]]; then
  [[ $HELM_REPOSITORY_CONFIG != "$TMPDIR/repositories.yaml" &&
     $HELM_REPOSITORY_CACHE != "$TMPDIR/cache" &&
     ! -e $HELM_REPOSITORY_CONFIG && ! -e $HELM_REPOSITORY_CACHE ]] || exit 2
  touch "$HELM_REPOSITORY_CONFIG"
  mkdir "$HELM_REPOSITORY_CACHE" || exit 2
  if [[ $SCENARIO == download ]]; then exit 1; fi
fi
case "$*" in
  *'rollout status ds/cilium'*) if [[ $SCENARIO == unavailable ]]; then exit 1; fi ;;
  *'wait nodes --all'*) if [[ $SCENARIO == unready ]]; then exit 1; fi ;;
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
                       LOG=str(log), SCENARIO=scenario, TMPDIR=tmp,
                       HELM_REPOSITORY_CONFIG=str(personal),
                       HELM_REPOSITORY_CACHE=str(Path(tmp) / "cache"))
            result = subprocess.run(["make", target, "CLUSTER=" + cluster], cwd=ROOT, env=env, capture_output=True)
            self.assertFalse(any(path.is_dir() for path in Path(tmp).iterdir()))
            self.assertIn("other.invalid", personal.read_text())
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

    def test_chart_failure_stops_bootstrap(self):
        for target in ("cluster-up", "cilium"):
            code, calls = self.run_make(target, "download")
            self.assertNotEqual(code, 0)
            self.assertIn("install cilium cilium --repo https://helm.cilium.io/ --version 1.20.5", calls)
            self.assertNotIn("rollout status", calls)

    def test_deploy_requires_network_before_mutation(self):
        for cluster, scenario in (("chaos-lab", "unavailable"), ("chaos-lab", "unready"),
                                  ("entropy-ci", "unready")):
            with self.subTest(cluster=cluster, scenario=scenario):
                code, calls = self.run_make("deploy", scenario, cluster)
                self.assertNotEqual(code, 0)
                self.assertIn("--timeout=90s", calls)
                self.assertNotIn("apply ", calls)
                self.assertNotIn("docker ", calls)
        code, calls = self.run_make("deploy", "unavailable", "entropy-ci")
        self.assertEqual(code, 0)
        self.assertNotIn("cilium", calls)
        self.assertIn("--context kind-entropy-ci wait nodes --all", calls)
        self.assertIn("apply -f k8s/namespace.yaml", calls)

    def test_measured_fault_uses_lab_gateway(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "scripts").mkdir()
            (root / "scripts/experiment.sh").write_text('printf "%s\\n" "$@"\n')
            tool = root / "kubectl"
            tool.write_text('#!/bin/bash\necho "$*"\n')
            tool.chmod(0o755)
            output = subprocess.check_output(
                ["make", "-s", "-f", ROOT / "Makefile", "gateway", "experiment",
                 "FAULT=pod-kill", "CLUSTER=other"], cwd=root, text=True,
                env=dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"]))
            self.assertEqual(output.splitlines(), [
                "--context kind-chaos-lab -n lab port-forward svc/gateway 8081:8080",
                "pod-kill", "--measure"])
