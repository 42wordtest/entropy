# Verifying monitoring and Chaos Mesh

Run these commands from the repository root. Both modes return a nonzero exit code on failure. Neither mode creates faults or installs resources.

## Before deployment

Install Helm, Python 3 with PyYAML and jsonschema, and Prometheus promtool. Run the static check with the following command.

```sh
bash scripts/verify-monitoring.sh static
```

This renders the pinned Prometheus stack, Cilium and Chaos Mesh charts for Kubernetes 1.36.4. It checks the ServiceMonitor labels and service ports, validates the Chaos Mesh resources against the chart CRDs and checks the dashboard expressions with promtool. For offline use, set `CHART_DIR` to a directory with unpacked `kube-prometheus-stack`, `cilium` and `chaos-mesh` chart directories. Keep chart versions aligned with the installers. The Cilium deny policy is outside the Chaos Mesh schemas.

## After deployment

With the four services deployed and the monitoring, hubble-metrics and chaos targets installed, allow at least two scrape intervals. Use kubectl and jq on the cluster host.

```sh
bash scripts/verify-monitoring.sh live
```

The check targets only `kind-chaos-lab`. It verifies node readiness, Grafana and operator rollouts, dashboard ConfigMap contents, active Prometheus scrape health for each lab pod and Cilium agent, and Chaos Mesh rollouts and CRDs. The Prometheus request uses the Kubernetes Service proxy. A forbidden response means the caller needs proxy access to check targets. No web ports are exposed.

A missing scrape identifies a pod and scrape pool. Check the ServiceMonitor selector and endpoint ports first. A failed scrape includes the last Prometheus error. During rollouts, wait for the new pods to register and rerun. Healthy targets can still yield empty panels if there is no traffic. Inspect the dashboard under load separately. These checks do not establish that faults actually affect traffic.

If several controllers repeatedly exit with `too many open files`, check the Linux Docker host with `sysctl fs.inotify.max_user_instances fs.inotify.max_user_watches`. The four-node verification VM exhausted its per-user instance allowance at 128. Temporarily raising it to 512 with `sudo sysctl -w fs.inotify.max_user_instances=512` allowed the controllers to recover. Record your original value first and restore it after teardown. This setting affects the whole Docker host.
