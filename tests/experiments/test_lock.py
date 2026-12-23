import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "experiment.sh"


class ExperimentLockTest(unittest.TestCase):
    def simulate(self, scenario):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name, body in {
                "kind": "echo chaos-lab",
                "python3": """
echo "$3" >> calls
if [[ $3 == "$SCENARIO" ]]; then exit 9; fi
""",
                "kubectl": """
[[ $1 == --context && $2 == kind-chaos-lab && $3 == -n && $4 == lab ]]
shift 4
case "$*" in
  "create configmap entropy-run --from-literal=run=pod-kill-"*" -o jsonpath={.metadata.uid}")
    echo acquire >> calls
    if [[ $SCENARIO == busy ]]; then exit 1; fi
    echo first-uid ;;
  "get configmap entropy-run -o jsonpath={.metadata.uid}")
    if [[ $SCENARIO == replaced ]]; then echo other-uid; else echo first-uid; fi ;;
  "get deploy account-service "*) echo 2 ;;
  "get pods "*|"get events "*|"get -f "*) ;;
  "create -f experiments/pod-kill.yaml")
    echo create >> calls
    if [[ $SCENARIO == interrupt ]]; then kill -TERM "$PPID"; fi
    if [[ $SCENARIO == exists ]]; then exit 1; fi ;;
  "delete -f experiments/pod-kill.yaml "*)
    echo remove >> calls
    if [[ $SCENARIO == stuck ]]; then exit 1; fi ;;
  "delete --raw /api/v1/namespaces/lab/configmaps/entropy-run -f -")
    echo release >> calls
    cat > body
    if [[ $SCENARIO == replaced ]]; then exit 1; fi ;;
  *) exit 98 ;;
esac
""",
            }.items():
                tool = root / name
                tool.write_text("#!/bin/bash\nset -eu\n" + body + "\n")
                tool.chmod(0o755)
            result = subprocess.run(
                ["bash", SCRIPT, "pod-kill", "--measure"], cwd=root, capture_output=True,
                env=dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"], SCENARIO=scenario))
            calls = (root / "calls").read_text().split()
            if "release" in calls:
                self.assertEqual(json.loads((root / "body").read_text())["preconditions"],
                                 {"uid": "first-uid"})
            return result.returncode, calls

    def test_lock_covers_all_windows(self):
        calls = ["acquire", "before", "create", "during", "remove", "after", "release"]
        self.assertEqual(self.simulate("success"), (0, calls))
        self.assertEqual(self.simulate("during"), (9, calls))
        self.assertEqual(self.simulate("after"), (9, calls))

    def test_no_injection_or_unowned_cleanup(self):
        self.assertEqual(self.simulate("busy"), (1, ["acquire"]))
        self.assertEqual(self.simulate("before"), (9, ["acquire", "before", "release"]))
        self.assertEqual(self.simulate("replaced"), (1, ["acquire", "before", "release"]))
        self.assertEqual(self.simulate("exists"), (1, ["acquire", "before", "create", "release"]))

    def test_cleanup_on_interrupt_and_failed_removal(self):
        self.assertEqual(self.simulate("interrupt"),
                         (130, ["acquire", "before", "create", "remove", "release"]))
        self.assertEqual(self.simulate("stuck"),
                         (1, ["acquire", "before", "create", "during", "remove"]))
