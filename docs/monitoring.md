# Verifying monitoring and Chaos Mesh

Run these commands from the repository root. Both modes return a nonzero exit code on failure. Neither mode creates faults or installs resources.

## Before deployment

Install Helm, Python 3 with PyYAML and jsonschema, and Prometheus promtool. Run the static check with the following command.

```sh
make verify-charts
```

This renders the pinned Prometheus stack, Cilium and Chaos Mesh charts for Kubernetes 1.36.4. It checks the ServiceMonitor labels and service ports, validates the Chaos Mesh resources against the chart CRDs and checks the dashboard expressions with promtool. For offline use, set `CHART_DIR` to a directory with unpacked `kube-prometheus-stack`, `cilium` and `chaos-mesh` chart directories. Keep chart versions aligned with the installers. The Cilium deny policy is outside the Chaos Mesh schemas.

## After deployment

With the four services deployed and the monitoring, hubble-metrics and chaos targets installed, allow at least two scrape intervals. Use kubectl and jq on the cluster host.

```sh
make verify-monitoring
```

The check targets only `kind-chaos-lab`. It verifies node readiness, Grafana and operator rollouts, dashboard ConfigMap contents, active Prometheus scrape health for each lab pod and Cilium agent, and Chaos Mesh rollouts and CRDs. The Prometheus request uses the Kubernetes Service proxy. A forbidden response means the caller needs proxy access to check targets. No web ports are exposed.

A missing scrape identifies a pod and scrape pool. Check the ServiceMonitor selector and endpoint ports first. A failed scrape includes the last Prometheus error. During rollouts, wait for the new pods to register and rerun. Healthy targets can still yield empty panels if there is no traffic. Inspect the dashboard under load separately. These checks do not establish that faults actually affect traffic.

If several controllers repeatedly exit with `too many open files`, check the Linux Docker host with `sysctl fs.inotify.max_user_instances fs.inotify.max_user_watches`. The four-node verification VM exhausted its per-user instance allowance at 128. Temporarily raising it to 512 with `sudo sysctl -w fs.inotify.max_user_instances=512` allowed the controllers to recover. Record your original value first and restore it after teardown. This setting affects the whole Docker host.

## Trace a payment

With `make gateway` running, submit a payment and follow its ID across the four services.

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

## Observe network flows

To trace payment traffic to account and ledger, run on the cluster host in a separate shell.

```sh
kubectl --context kind-chaos-lab -n kube-system port-forward svc/hubble-ui 12000:80
```

For a remote VM, tunnel from your workstation with `ssh -N -L 12000:127.0.0.1:12000 user@vm-address`. Open [Hubble](http://localhost:12000), select `lab` and run the load again.

### Metrics and dashboards

1. Run `make monitoring` to install kube-prometheus-stack and provision the **Entropy · Payment resilience** dashboard. Run `make hubble-metrics` after the operator is ready. This upgrades the installed Cilium release in place using its current chart version and existing values. A rollout may interrupt traffic.
2. Forward Grafana and Prometheus in separate shells.
   ```sh
   kubectl --context kind-chaos-lab -n monitoring port-forward svc/monitoring-grafana 3000:80
   kubectl --context kind-chaos-lab -n monitoring port-forward svc/monitoring-kube-prometheus-prometheus 9090:9090
   ```
3. Open http://localhost:9090/targets and verify the lab endpoints and Hubble agents are up. Get the local Grafana admin password with `kubectl --context kind-chaos-lab -n monitoring get secret monitoring-grafana -o jsonpath='{.data.admin-password}' | base64 -d`. Open http://localhost:3000 and search for Entropy. On a remote VM, also tunnel these ports to your workstation.
4. Send traffic and allow two or more scrapes. The dashboard uses two-minute rates. Hubble drops cover the whole cluster. Use the Hubble UI to identify affected paths. A missing series can mean no traffic or an unavailable scrape target.

### Network isolation exercise

Apply `kubectl --context kind-chaos-lab apply -f policies/zero-trust.yaml` separately. The policies default to denying both directions, then allow DNS to CoreDNS, the k6 payment path and monitoring ingress to application port 8080. Monitoring can access all HTTP routes on that port. Verify `make k6` succeeds and check Hubble for forbidden paths from unrelated pods. Remove the policies with `kubectl --context kind-chaos-lab delete -f policies/zero-trust.yaml` before baseline runs.
