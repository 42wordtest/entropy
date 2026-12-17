# Troubleshooting and open risks

Use [entropy status](../../../../docs/cli-status.md) for a read-only snapshot of node and deployment readiness. A healthy snapshot still requires separate payment verification.

## Past incidents

- A restored host showed running Kind containers and matching kubeconfig and Docker ports, yet API requests reset. Kubelets looped with missing bootstrap configuration. Control-plane manifests, PKI and kubeconfigs were absent under /etc/kubernetes while /var retained old etcd state. The underlying cause was never proven. Run `make doctor`, inspect kubelet journals and static manifests before attempting repair. The user chose a fresh rebuild and verified a payment. Never infer permission to rebuild from that decision.
- For an empty Hubble page verify the cluster-side forward, workstation tunnel to a resolvable host, relay and UI. Select lab and generate traffic. The user restored access. The exact cause was unconfirmed.
- Chaos controllers crashed with “too many open files” despite healthy daemons. Check host inotify usage and limits. On a disposable host raising max_user_instances from 128 to 512 temporarily resolved this. Host-wide changes require authorization and restoration of the recorded original value. See [monitoring](../../../../docs/monitoring.md).

## Code review findings at 71a01bd

- Payment and ledger handlers decode once without checking EOF. Trailing input can pass. The payment HTTP client permits default redirects, risking unintended ledger POST replay. Reproduce with regression tests.
- Shared readiness returns 200 even during database failure. There is no graceful shutdown path. Rolling replacement can overlap independent memory stores and eventually loses old entries.
- The [runner](../../../../scripts/experiment.sh) records resource status but cannot guarantee effect or exclusivity. Abrupt termination can bypass cleanup. Check ownership before removing leftovers. Green probes and low latency can coexist with failed payments.
- CI uses default Kind networking, leaving the full Cilium and Chaos path outside routine PR verification. These findings are review observations, separate from GitHub issue status.
