# Disposable resilience CI

The [Resilience workflow](../.github/workflows/resilience.yml) exercises the real CLI against a fresh four-node Kind cluster on a GitHub-hosted Ubuntu runner. It runs on pull requests touching the workflow, its script or the core injection, guard and traffic code. It also runs every Monday at 04:27 UTC. Use **Actions → Resilience → Run workflow** to request a run on demand.

The default profile uses Kind networking. The optional **deep** input uses Cilium instead, installs the Hubble and application monitoring stack and starts privileged Chaos Mesh components. It waits for the [monitoring checks](monitoring.md) before the smoke test. To include this profile on the weekly run, set the repository variable `ENTROPY_DEEP_RESILIENCE` to `true`. Leave it unset for the lighter profile. Both profiles inject exactly one Kubernetes pod deletion through the CLI. The deep checks cover controller readiness and scrape targets. They do not prove Chaos Mesh fault injection.

## Dedicated disposable worker

Reserve a clean Linux Docker host for the entire job. Use a fresh trusted checkout on an exclusive Boat Nova worker. Keep pull request code on GitHub-hosted runners. Never run this script on a personal Kubernetes host. It builds and tags images on the local daemon and requires free loopback ports 18081 and 18082.

Install Bash, GNU coreutils, Docker, Make, Git, Go per go.mod, jq, curl, Kind 0.33 and kubectl 1.36.4. The deep profile also requires Helm and spare capacity for monitoring. From the repository root, run one profile at a time.

```sh
bash scripts/ci/resilience.sh
```

For the deep profile append `--deep`. On an external worker use a job timeout that allows cleanup. GitHub allows 40 minutes plus 90 seconds for cancellation handling.

The CLI requires the literal cluster name `chaos-lab`. The script rejects existing Kind clusters, creates its own temporary kubeconfig and marks all nodes with a unique read-only directory mount. On exit it removes only Docker node IDs bearing that mount and the expected cluster label, including partial creation failures. A hard kill or failed Docker daemon can prevent cleanup. Discard the worker if this happens. Never delete a cluster based on the name alone.

## Evidence

After deployment and smoke checks, the script runs `entropy doctor`, [the pod replacement experiment](cli-run.md), then `entropy doctor` again to verify readiness and lock release. It requires a verified replacement, a PASS verdict, 300, 550 and 300 accepted requests across the three windows and zero skips. Any failure or inconclusive verdict fails the job.

Look in `results/resilience-*/` for the CLI log, per-run metadata and measurements, JSON report and available node, pod and event diagnostics. The workflow retains these artifacts for seven days even on failed runs. Early setup failures can have only partial evidence. Compare results only across equivalent profiles, worker resources and workloads.
