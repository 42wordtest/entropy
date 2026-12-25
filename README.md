# Entropy

Entropy is a Kubernetes chaos engineering lab. Inject one fault at a time, observe the impact on traffic and measure how long recovery takes. Four small Go services generate a synthetic payment workload so you can follow a request through the gateway, payment, account and ledger services.

## 1. Start the lab

Use a dedicated Docker host, never a work or production cluster. Start with 4 vCPUs and 8 GB RAM and allow extra capacity for monitoring. All four Kind nodes share one host. Run Make from the repository root on that host.

Install Docker, Kind, kubectl, Helm, Make, Bash, curl, jq, Go 1.26+ and Python 3.10+. Check `kind get clusters` first. Setup and fault injection target `chaos-lab` with context `kind-chaos-lab`.

```sh
make cluster-up
make doctor
make deploy
make smoke
make cluster-status
```

`make cluster-up` creates one control plane and three workers if the cluster is absent. It installs Cilium with Hubble relay and UI, then waits for the Cilium agents and nodes. The tested versions are Kind 0.33, Kubernetes 1.36.4 and Cilium 1.20.5.

`make doctor` checks the Docker containers and Kubernetes API. `make deploy` waits up to 90 seconds each for the lab Cilium rollout and node readiness before creating the namespace. It then builds the four images, loads them into Kind and waits for seven replicas in the `lab` namespace. `make smoke` sends synthetic requests and checks responses, logs and metrics using local ports 18081 and 18082.

### Manage the lab

| Make target | CLI equivalent | Effect |
|---|---|---|
| `make cluster-up` | `./bin/entropy cluster up` | Create Kind if absent and set up Cilium |
| `make cluster-status` | `./bin/entropy cluster status` | Check readiness and show node and lab pod CPU and memory when the Metrics API is available |
| `make cluster-down` | `./bin/entropy cluster down` | Permanently delete the entire cluster |
| `make cluster-reset` | `./bin/entropy cluster reset` | Delete the cluster, recreate Kind and Cilium, then redeploy the four services |

Use `make cli` before invoking the CLI directly. Run from the repository root. For down and reset, read the [cleanup instructions](#cleanup) first.

### Cilium on an existing cluster

If the dedicated cluster already exists with the default CNI disabled, run just the networking step.

```sh
make cilium
```

This installs Cilium when absent using the [lab values](infrastructure/cilium/values.yaml). If the Cilium DaemonSet exists, the command waits for readiness without upgrading it. It refuses a missing cluster or detected Kindnet. Skip this step after a successful `make cluster-up`.

Both setup commands fetch the pinned chart with temporary Helm repository settings. No manual `helm repo add` or `helm repo update` is needed. If a previous attempt failed with a missing `cilium-index.yaml`, check `helm --kube-context kind-chaos-lab list -n kube-system --all` for a partial release. If Cilium is absent, run `make cilium && make doctor && make deploy && make smoke && make cluster-status`. Inspect any failed release before retrying. Keep the existing cluster.

### Watch pods and logs with K9s

On the lab host, open a second terminal after deployment. If the lab runs on a VM, SSH into that VM first.

```sh
make install-k9s
make k9s-readonly
```

The optional installer verifies the SHA-256 digest and installs [K9s](https://github.com/derailed/k9s) v0.60.0 to `~/.local/bin/k9s` on Linux or macOS (amd64 and arm64). Skip installation if K9s is already on your PATH. The launcher checks PATH first.

K9s opens the `lab` pods on `kind-chaos-lab`. Select a pod and press `l` for logs, `p` for previous logs or `d` to describe it. Press Esc to return. Use `:deploy` to check replicas and images, `:events` for events, `?` for help and `:q` to quit.

**For manual changes**, run `make k9s`. Ctrl+D opens the delete prompt for the selected resource. Manual changes bypass Entropy's experiment lock and measurements. Avoid them during experiments. Deleting a pod managed by a Deployment normally triggers a replacement and can lose in-memory data.

Both targets build the CLI and run `./bin/entropy tui` with or without `--readonly`. Each session gets temporary settings and admin credentials from `kind get kubeconfig --name chaos-lab`. Read-only mode limits K9s controls. The credentials still grant cluster-wide access and you can switch namespaces. Session files are removed on exit.

### Run experiments from K9s

Highlight any `lab` row in the pods or deployments view. Press `?` for shortcuts. Hold Shift and press the letter shown below. These shortcuts work without function keys, including over SSH.

| Key | Action | Available in read-only mode |
|---|---|---|
| `Shift+D` | Check lab readiness and conflicts | Yes |
| `Shift+T` | Preview the pod replacement plan | Yes |
| `Shift+H` | List local runs and verdicts | Yes |
| `Shift+B` | Send 30 seconds of baseline traffic | No |
| `Shift+X` | Measure traffic while replacing one account pod | No |
| `Shift+W` | Delay outbound traffic from all account pods by 2 seconds | No |
| `Shift+L` | Drop 20% of outbound packets from all account pods | No |
| `Shift+C` | Stress one account pod with two CPU workers at 100% load | No |

All five live actions require confirmation. **`Shift+X` deletes one account-service pod chosen by the runner.** The highlighted row only identifies the namespace. Stop other traffic and experiments first. The [CLI safeguards and verdicts](docs/cli-run.md) apply.

Delay, packet loss and CPU stress require Chaos Mesh. Install it once with `make chaos` on the dedicated lab. The [measured Chaos Mesh runs](docs/cli-run.md#chaos-mesh-faults) use an automatic gateway forward and save controller evidence with the traffic report. Preview a fault offline with `./bin/entropy run network-delay --dry-run`.

Watch progress and recovery in the terminal, then press Enter to return to K9s. To follow pods and logs during the run, open `make k9s-readonly` in another terminal. Results stay in `results/` under the directory you launched from.

## 2. Run the first experiment with the CLI

**Hypothesis** — With two ready account replicas, traffic should continue while Kubernetes replaces one pod. Run the CLI from the lab host. Stop other load generators and experiments first.

```sh
make cli
./bin/entropy doctor
./bin/entropy run pod-kill --dry-run
```

The dry run prints an offline plan. The next command **deletes one account pod** in the dedicated lab. It opens its own gateway forward, measures a healthy baseline, injects the fault, checks replacement and recovery, and prints a report. It works without Chaos Mesh.

```sh
./bin/entropy run pod-kill
./bin/entropy history
```

Expect about two minutes at 10 synthetic requests per second. The three windows are 30 seconds before the fault, 55 seconds covering replacement and 30 seconds after. Run `./bin/entropy baseline` for traffic alone. See [running experiments](docs/cli-run.md) for verdicts, safety checks, saved reports and comparisons.

## 3. Optional in-cluster baseline and monitoring

`make k6` runs a separate two-minute baseline through gateway DNS at 10 requests/s. Check `results/payments-*/` for logs and exit status. Thresholds are fewer than 1% failed requests, p95 below 500 ms, more than 99% accepted checks and zero dropped iterations. The CLI uses one forwarded gateway replica, so compare like traffic paths.

Install the monitoring stack and privileged Chaos Mesh components only on the dedicated lab. The Hubble metrics upgrade may interrupt traffic. Wait for rollout completion and at least two scrape intervals before verification.

```sh
make monitoring
make hubble-metrics
make chaos
```

```sh
make verify-monitoring
make smoke
```

Use the [monitoring guide](docs/monitoring.md) to open Hubble, Grafana and Prometheus. Watch accepted throughput, HTTP errors, latency, restarts and dropped flows. Healthy pods can still be serving failed requests.

## 4. Explore other faults

`./bin/entropy experiments` lists all eight faults. The CLI supports `pod-kill`, `network-delay`, `packet-loss` and `cpu-stress`. Use the manifest runner for the remaining faults. Both runners hold the same experiment lock through recovery. Stop external traffic and manual changes before starting either one.

With monitoring verified, two account replicas ready and no competing policies, start `make gateway` in a separate terminal. In another terminal, choose one fault. This example partitions payment and account pods.

```sh
make experiment FAULT=partition
```

| FAULT | What to observe |
|---|---|
| `pod-kill` | Account pod replacement time and failed requests |
| `partition` | Loss of connectivity between payment and account pods |
| `network-delay` | Account latency, timeouts and circuit breaker behaviour |
| `packet-loss` | Outgoing account packet loss and request failures |
| `dns` | Account lookup failures and effects of existing connections |
| `cpu-stress` | CPU throttling and tail latency |
| `memory-pressure` | Memory usage, restarts and OOM events |
| `account-deny` | Cilium policy drops on the payment-to-account path |

Keep the terminal open through cleanup. Never apply the entire `experiments/` directory. If interrupted, check ownership and remove only the resource from your run. The Cilium deny policy persists until removed. Verify removal and run `make smoke` before starting another experiment.

## 5. Interpret the results

The runner prints the evidence directory under `results/`. Check `status.yaml`, events and Hubble flows for evidence that the fault took effect. Compare accepted requests per second and errors alongside p95. Fast failures can lower p95. Skipped requests invalidate a fixed-rate comparison.

Keep `before.json`, `during.json` and `after.json` together. Recovery is measured from the start of the final window to the first success in a final streak of at least five successes. Cleanup time is excluded. See the [experiment guide](docs/experiments.md) for measurement details and example results.

## Other useful commands

| Command | Purpose |
|---|---|
| `make load ARGS="-port 8081 -rate 10 -duration 2m"` | Generate traffic through `make gateway` without injecting a fault |
| `make check coverage` | Build and run Go checks, race tests and coverage |
| `make verify-charts` | Check rendered charts, fault schemas and dashboard queries |
| `make database-recovery` | Stop and restore an isolated PostgreSQL container |
| `make autoscaling` | Install Metrics Server and account autoscaling for a separate scaling exercise |
| `make postgres` | Switch the lab to [persistent storage](docs/database.md) after pausing traffic. This discards in-memory entries |
| `make gitops` | Opt into [Argo CD delivery](docs/gitops.md) |

Build the optional CLI with `make cli`. Use `./bin/entropy --help` to explore [lab status](docs/cli-status.md), the [fault catalog](docs/cli-experiments.md) and [saved reports](docs/cli-report.md).

When changing service code, bump the corresponding image tags in `k8s/` before deploying. Pause traffic for ledger updates. Replacing the default ledger loses its in-memory data. Restore two fixed account replicas before repeating baseline checks.

## Cleanup

**Down and reset permanently delete all namespaces and cluster data.** Back up anything you need, close K9s, stop port-forwards and external workloads, and verify the Docker host. Check the four displayed container IDs before typing `down chaos-lab` or `reset chaos-lab` at the matching prompt. Any other answer cancels.

These commands require a local Docker socket, a reachable four-node Kind lab and a matching `kind-chaos-lab` context. They refuse a busy experiment lock and the same [conflicts as the CLI runner](docs/cli-run.md), including Jobs, autoscalers and network policies in `lab`. Resolve conflicts first. If the API is unreachable, use `make doctor` to diagnose it. There is no force option.

Reset restores the base services. Reinstall optional components separately. If setup or deployment fails after deletion, inspect `kind get clusters` and `make doctor` before resuming with `make cluster-up` and `make deploy`. Run `make smoke` after rebuilding. Local results and the VM remain in place.
