# Entropy

A chaos engineering lab for Kubernetes. Trace synthetic GBP payments with Cilium and Hubble, inject a controlled failure and measure how quickly the system recovers.

**Run on a dedicated Linux VM such as Boat** (start with 4 vCPUs and 8 GB RAM). This keeps the cluster and load generator off your workstation and makes the lab easy to discard. Docker Desktop on macOS also works. All four Kind nodes share one host, so the lab simulates worker failures on a single machine.

## Entropy CLI

From the repository root with Go 1.26.0 or later, build the local CLI and inspect the commands available in this checkout.

```sh
go build -o ./bin/entropy ./cmd/entropy
./bin/entropy --help
./bin/entropy version
```

Use `go install ./cmd/entropy` to install on your Go binary path. Help and version work without a running cluster. Use `entropy help <command>` for syntax. Exit codes are 0 for success, 1 for an operational failure and 2 for incorrect usage. Diagnostics go to stderr.

## Bootstrap

Requires Docker, Kind, kubectl, Helm, Go 1.26.0+, Make and curl. Run from the repository root on the cluster host. The tested combination uses Kind 0.33, Kubernetes 1.36.4 and Cilium 1.20.5.

```sh
kind create cluster --name chaos-lab --config kind.yaml \
  --image kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
kubectl config use-context kind-chaos-lab

helm repo add cilium https://helm.cilium.io/
helm repo update cilium
helm upgrade --install cilium cilium/cilium --version 1.20.5 \
  -n kube-system -f infrastructure/cilium/values.yaml
kubectl -n kube-system rollout status daemonset/cilium --timeout=300s
kubectl wait --for=condition=Ready nodes --all --timeout=300s
```

## Deploy and test

`make deploy` creates the `lab` namespace, builds and loads all four images into Kind, applies the manifests and waits for each rollout. Bump the image tag in `k8s/` when changing a service. Run Go tests with `go test ./...`.

```sh
make deploy
kubectl -n lab get pods -o wide
kubectl -n lab port-forward svc/gateway 8081:8080
```

In another shell on the same host, submit a £1 payment.

```sh
curl -sS http://localhost:8081/payments -H 'Content-Type: application/json' \
  -d '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
```

The gateway forwards each POST once to payment-service with a five-second timeout. Payment checks the fixed £1,000 account balance, writes a ledger entry and returns `status: accepted` with an `entryId`. Balances never change. To verify the entry, forward `svc/ledger-service` on `8082:8080` and GET `http://localhost:8082/entries/<entryId>`.

Payment retries transient account lookup failures once after 50 ms within a two-second budget. **Never retry writes automatically.** An unkeyed request may have committed before a timeout, so replaying it can record the payment twice. The default ledger pod stores entries in memory and loses them on restart.

Existing deployments in `default` remain separate. The new lab starts with an empty ledger.

## Trace a payment

With the gateway port-forward running, submit a payment and follow its ID across the four services.

```sh
curl -i http://localhost:8081/payments -H 'Content-Type: application/json' \
  -H 'X-Correlation-ID: demo-123' \
  -d '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
kubectl --context kind-chaos-lab -n lab logs -l 'app in (gateway,payment-service,account-service,ledger-service)' --max-log-requests=10 --tail=100 | grep demo-123
curl -sS http://localhost:8081/metrics
```

Each service returns a generated ID if the supplied ID is missing or invalid. JSON request logs include the ID, route, HTTP status and duration. All four services expose `/health/live`, `/health/ready` and Prometheus metrics at `/metrics`. In PostgreSQL mode the ledger allows 500 ms for a readiness ping. A failed, busy or timed-out check returns 503 while liveness stays independent. On SIGTERM or interrupt, each service drains active requests for up to 10 seconds. Probes and scrapes are excluded from application metrics. Use a separate port-forward for each service to inspect its own metrics after sending traffic.

- `lab_http_requests_total` counts requests by route and status. Filter with `status=~"[45].."` for errors.
- `lab_http_request_duration_seconds` records latency by route.
- `lab_downstream_duration_seconds` records each outbound attempt by target, including account retries.

For local processes, `HTTP_ADDR` overrides the default listen address of `:8080`. Set `PAYMENT_SERVICE_URL` on the gateway and `ACCOUNT_SERVICE_URL` and `LEDGER_SERVICE_URL` on payment-service to override Kubernetes DNS.

## Chaos experiment — terminate one account replica

**Hypothesis.** With two healthy account replicas, payments should continue while Kubernetes replaces one terminated replica.

Keep the gateway port-forward running. Run a baseline, then repeat at the same rate and duration.

```sh
make load ARGS="-port 8081 -rate 10 -duration 2m"
```

In another shell, watch `kubectl --context kind-chaos-lab -n lab get pods -l app=account-service -o wide -w`. With both replicas Ready, run this in a separate shell 30 seconds into the second run.

```sh
read -r -p "Account pod name: " ACCOUNT_POD
kubectl --context kind-chaos-lab -n lab delete pod "$ACCOUNT_POD"
```

Record when both replicas are Ready again. Compare errors, throughput and p95/p99 latency across five-second windows before, during and after termination. Payment traffic may recover before the replacement is Ready. The port-forward targets one gateway pod and adds latency.

## Observe network flows

To trace payment traffic to account and ledger, run on the cluster host in a separate shell.

```sh
kubectl -n kube-system port-forward svc/hubble-ui 12000:80
```

For a remote VM, tunnel from your workstation with `ssh -N -L 12000:127.0.0.1:12000 user@vm-address`. Open [Hubble](http://localhost:12000), select `lab` and run the load again.

## Cleanup

Stop port-forwards with Ctrl-C. Run `kind delete cluster --name chaos-lab` to remove the cluster and its data. Stop the VM separately.

## Continuous integration

Every pull request and push to main runs four checks on GitHub-hosted runners.

- `make check coverage` verifies formatting and dependencies, builds the binaries, runs the race detector and writes HTML and text coverage reports. CI also checks module tidiness and shell scripts.
- govulncheck checks for reachable vulnerabilities using the stable Go toolchain.
- A disposable PostgreSQL service checks concurrent keyed writes and conflicts with the race detector enabled.
- A disposable single-node Kind cluster uses default networking for quick application checks. CI validates the manifests against the API, builds and loads all four images, deploys seven replicas, runs diagnostics and smoke tests, and uploads pod status, events and logs. Trivy scans for secrets and fixable high or critical image vulnerabilities and records a CycloneDX software bill of materials per image in the diagnostics artifact. The Kind action removes the cluster when the job ends. The separate four-node lab exercises Cilium and Hubble.

On the cluster host, run `make doctor` for read-only checks of the Kind nodes and API, including missing kubelet configuration and control-plane manifests. Run `make smoke` after deployment with Bash, jq, curl and free local ports 18081 and 18082. This submits one accepted synthetic payment plus invalid requests and checks ledger readback, logs and Prometheus metrics. Use `CLUSTER=name` to target another Kind lab.

## Monitoring and resilience exercises

These targets are opt-in. The installers and fault script target only `kind-chaos-lab`. Start with ready nodes and deployed services. Allow extra CPU and memory for the monitoring stack.

### Metrics and dashboards

1. Run `make monitoring` to install kube-prometheus-stack and provision the **Entropy · Payment resilience** dashboard. Run `make hubble-metrics` after the operator is ready. This upgrades the installed Cilium release in place using its current chart version and existing values. A rollout may interrupt traffic.
2. Forward Grafana and Prometheus in separate shells.
   ```sh
   kubectl --context kind-chaos-lab -n monitoring port-forward svc/monitoring-grafana 3000:80
   kubectl --context kind-chaos-lab -n monitoring port-forward svc/monitoring-kube-prometheus-prometheus 9090:9090
   ```
3. Open http://localhost:9090/targets and verify the lab endpoints and Hubble agents are up. Get the local Grafana admin password with `kubectl --context kind-chaos-lab -n monitoring get secret monitoring-grafana -o jsonpath='{.data.admin-password}' | base64 -d`. Open http://localhost:3000 and search for Entropy. On a remote VM, also tunnel these ports to your workstation.
4. Send traffic and allow two or more scrapes. The dashboard uses two-minute rates. Hubble drops cover the whole cluster. Use the Hubble UI to identify affected paths. A missing series can mean no traffic or an unavailable scrape target.

### In-cluster baseline

Run `make k6` after deployment. A temporary ConfigMap and Job send ten synthetic GBP payments per second for two minutes through gateway DNS. No local port-forward is required. Set `DURATION=15s` for the short CI run. The same script runs locally with `k6 run tests/payments.js` through port 8081. The thresholds are below 1% failed requests, p95 below 500 ms, above 99% accepted checks and zero dropped iterations. The Job fails when a threshold is missed. Inspect `results/payments-*/` for logs, Job conditions and container exit codes. The script deletes its Job and ConfigMap on exit.

### Optional fault injection

Install privileged Chaos Mesh components only in the dedicated lab with `make chaos`. Run a baseline first. During a separate two-minute k6 run, wait for the Job to start and run one command 30 seconds into traffic, for example `bash scripts/experiment.sh pod-kill`. Keep the shell open for cleanup. The script records pod listings, resource status and events under results. Verify injection in the resource status and dashboard. Compare latency, error rate, throughput, ready replicas, restarts, CPU and recovery time with the baseline. A failed threshold during an intentional outage is useful evidence.

| Argument | Scope |
|---|---|
| pod-kill | One account replica |
| network-delay | Two seconds on outgoing account traffic |
| packet-loss | 20% outgoing account packet loss |
| cpu-stress | Two CPU workers on one account replica |
| memory-pressure | 300 MB on one account replica. Check status and events for OOM evidence |
| account-deny | Cilium denies payment-to-account ingress. Verify dropped flows and absence of ledger calls for rejected requests |

Run account-deny separately from network faults and other policies. Its broad allow is specific to this isolated exercise. It persists until deletion. If the shell is forcibly stopped, remove the selected resource with `kubectl --context kind-chaos-lab -n lab delete -f experiments/account-deny.yaml --ignore-not-found`, substituting the chosen file. Never apply the entire experiments directory.

### Network isolation exercise

Apply `kubectl --context kind-chaos-lab apply -f policies/zero-trust.yaml` separately. The policies default to denying both directions, then allow DNS to CoreDNS, the k6 payment path and monitoring ingress to application port 8080. Monitoring can access all HTTP routes on that port. Verify `make k6` succeeds and check Hubble for forbidden paths from unrelated pods. Remove the policies with `kubectl --context kind-chaos-lab delete -f policies/zero-trust.yaml` before baseline runs.

## Resilience and optional persistence

Submit one JSON object per payment or ledger write. The 1 MiB request limit includes trailing whitespace. Extra values and trailing garbage return HTTP 400. The payment service refuses redirects from account and ledger services.

Each payment replica admits up to 16 concurrent account lookups including their retries. Five consecutive failed lookups open its circuit for five seconds. The next caller probes the account service while others receive HTTP 503. A successful probe closes the circuit. The ledger write is never automatically retried.

Add a unique `idempotencyKey` of up to 128 bytes to a payment body when a client may replay a request. Identical accepted requests with the same key return the original entry ID. Reusing the key with a different valid amount or account returns HTTP 409. Unkeyed payments are independent. Keys are global to this synthetic ledger. In memory they last only until that ledger process exits. A 502 can occur after the ledger has committed. If the original payment had a key and the store still retains it, retry with the same payload and key. An unkeyed retry can create another entry. See the [database recovery test](docs/database.md).

The single ledger replica uses `Recreate` for Deployment updates. Kubernetes stops the old revision before starting its replacement so two independent memory stores cannot accept the same key during a rollout. Keep one replica and pause traffic before updating the ledger. **Every memory-ledger restart loses entries and replay keys.** PostgreSQL preserves committed rows across ledger restarts, but the shared manifest still leaves a gap in availability. Wait for rollout completion, reconnect port-forwards and run `make smoke` before resuming traffic.

After deploying the new images, run `make postgres` on the dedicated lab host to create a generated Secret, a 1 GiB volume and a single PostgreSQL StatefulSet. Pause traffic first. The switch replaces the ledger pod without migrating memory entries. This lab uses an internal unencrypted connection. Keep the Secret and PVC together. Cluster deletion can destroy both.

Run `make smoke` after switching. The keyed replay test exercises the gateway, payment and ledger services. To check persistence, record a new entry ID, run `kubectl --context kind-chaos-lab -n lab rollout restart deployment/ledger-service`, wait for the rollout, reconnect the ledger port-forward and retrieve the original ID. To return to an empty in-memory process, run `kubectl --context kind-chaos-lab -n lab set env deployment/ledger-service DATABASE_URL-`. This preserves the database volume.

## Setup, scaling and delivery

- `make cluster-up` creates the four-node lab when absent, checks API health and installs Cilium if missing. It never deletes a cluster. Use `make doctor` if a VM restore left partial state, then `make deploy` and `make smoke` after recovery.
- `make autoscaling` installs Metrics Server and a CPU HPA on account-service (2–6 pods at 70% of requested CPU). It skips kubelet certificate verification for this isolated Kind lab. Watch `kubectl --context kind-chaos-lab -n lab get hpa -w`. Remove the HPA with `kubectl --context kind-chaos-lab delete -f infrastructure/account-hpa.yaml` and restore two replicas before using the fixed-replica smoke checks.
- Two additional isolated Chaos Mesh exercises are `dns` (account DNS errors from payment pods) and `partition` (bidirectional payment/account partition). Existing pooled connections may bypass DNS faults. Confirm the effect with logs and Hubble.

In GitHub Actions, choose **CI → Run workflow**. Normal runs deploy to a new disposable Kind cluster with its own lab namespace. Select **Replace one account pod** to repeat the 15-second k6 workload and delete one account pod after the runner starts. The diagnostics artifact includes timestamped pod state, gateway metrics, k6 logs and exit status. The workflow never connects to the home cluster.

To publish from main, explicitly select **Publish tested Linux amd64 images**. After all checks pass, a separate job pushes the four tested images to `ghcr.io/<owner>/entropy/<service>:sha-<full commit>` and records digests in the run summary. Publishing is off by default. Local `make deploy` continues to build native images. For local rollback, check out a known good commit and deploy its versioned images. Replacing the default ledger discards its in-memory data.

## Verification and delivery guides

- [Verify monitoring and Chaos Mesh](docs/monitoring.md) with `make verify-charts` offline using cached charts or `make verify-monitoring` on a running lab.
- [Compare baseline, disruption and recovery](docs/experiments.md) with fixed-rate traffic and per-request evidence.
- [Validate database recovery](docs/database.md) with `make database-recovery` on an isolated PostgreSQL container. CI also runs this exercise.
- [Enable GitOps](docs/gitops.md) with `make gitops` after the GitOps configuration is on main. This opts the lab into automatic application sync from Git.
