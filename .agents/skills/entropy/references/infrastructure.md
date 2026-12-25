# Dedicated lab operations

Use the [Makefile](../../../../Makefile) from the repository root on the Docker host. Install Docker, Kind, kubectl, Helm, Make, Bash, curl, jq and Go per [go.mod](../../../../go.mod). Kind 0.33 was tested. Check Docker access, available resources and `kind get clusters`. Before mutating an existing lab confirm the intended host, context `kind-chaos-lab`, namespace and authorization. Several installers hardcode that context regardless of CLUSTER.

1. `make cluster-up` uses [kind.yaml](../../../../kind.yaml) with one control plane and three workers, Kubernetes 1.36.4, default CNI off and kube-proxy retained. It installs Cilium 1.20.5 if absent, Kubernetes IPAM, Hubble relay and UI. Use `make cilium` to run only the networking step on an existing chaos-lab cluster. Both paths reject Kindnet and leave an existing Cilium DaemonSet in place. The [Helm wrapper](../../../../scripts/helm.sh) isolates repository config and indexes for each command. Existing aliases and missing indexes need no repair. Run `make doctor` for read-only diagnostics.
2. `make deploy` checks the Cilium rollout on chaos-lab and node readiness on every target, allowing 90 seconds per check. It then creates lab, builds the four images from the repository root using manifest tags, loads them and waits for rollouts. Bump affected tags when changing code. Pause traffic before ledger updates, including GitOps promotions. Recreate stops the old revision first and memory entries disappear. Wait for rollout completion, reconnect forwards and smoke test before resuming. `make smoke` needs ports 18081 and 18082 and writes test payments.
3. For observability run `make monitoring` (kube-prometheus-stack 96.4.0), then `make hubble-metrics` after operator readiness. This reuses Cilium values and may interrupt traffic. For authorized chaos work install privileged Chaos Mesh 2.8.10 via `make chaos` (containerd socket inside Kind). Wait two scrape intervals, then run `make verify-monitoring`. See [verification](../../../../docs/monitoring.md).
4. For local access run `make gateway` for port 8081. Substitute namespace, service and ports below. On a remote VM tunnel the same loopback ports to the workstation. Keep dashboard credentials local and use short-lived namespace-scoped Chaos access.

For interactive inspection on the lab host use [K9s](../../../../README.md#watch-pods-and-logs-with-k9s). Install once with `make install-k9s` if needed. Prefer `make k9s-readonly` during experiments. The [launcher](../../../../cmd/entropy/tui.go) gets a temporary admin kubeconfig directly from Kind. Read-only mode limits the UI only. Use `make k9s` for authorized manual changes outside measured runs. The [session plugins](../../../../cmd/entropy/plugins.go) accept lab pod or deployment rows. `Shift+D` checks readiness, `Shift+T` previews the plan and `Shift+H` shows local history. Writable sessions offer `Shift+B` baseline, `Shift+X` guarded account pod replacement and [`Shift+W` delay, `Shift+L` packet loss and `Shift+C` CPU stress](../../../../docs/cli-run.md#chaos-mesh-faults) after confirmation. Delay, packet loss and CPU stress require Chaos Mesh. The highlighted row does not select the victim. Use a second read-only terminal to watch pods during the run.

| Namespace | Service | Local to Service |
|---|---|---|
| lab | ledger-service | 8082:8080 |
| kube-system | hubble-ui | 12000:80 |
| monitoring | monitoring-grafana | 3000:80 |
| monitoring | monitoring-kube-prometheus-prometheus | 9090:9090 |
| chaos-mesh | chaos-dashboard | 2333:2333 |

Inspect fault scope, duration and cleanup guidance offline with [entropy experiments](../../../../docs/cli-experiments.md). Its catalog reflects the CLI build and cannot confirm live injection.

## Optional changes with side effects

- Pause traffic before `make postgres`. Switching discards memory entries. Keep the generated Secret and 1 GiB PVC together. PostgreSQL 17 uses an internal unencrypted lab connection. Smoke test again.
- `make autoscaling` installs Metrics Server with kubelet TLS verification skipped and an account CPU HPA (2–6 pods at 70% of requests). Remove the HPA and restore two replicas before fixed-size tests.
- `make gitops` after image preload enrolls [gitops/lab](../../../../gitops/lab) on main. Automatic sync is enabled with pruning and self-healing disabled. Reconcile HPA and database drift before sync. For authorized amd64 releases, publish manually from main, review `python3 scripts/gitops-release.py digests.txt` output with `kubectl kustomize gitops/lab`, and submit an overlay PR. Revert that promotion for rollback. Avoid local deploy over promoted images. See [GitOps](../../../../docs/gitops.md).
- Use `make cluster-status` for readiness and optional resource usage. Confirm backups and explicit teardown scope before [down or reset](../../../../README.md#cleanup). The [lifecycle commands](../../../../cmd/entropy/cluster.go) require a matching local four-node Kind cluster and the shared experiment lock. If necessary they create the lab namespace for locking after confirmation. A reset rebuilds the base services only. Never infer teardown permission from an unhealthy status.
