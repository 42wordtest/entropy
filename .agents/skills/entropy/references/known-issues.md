# Troubleshooting and open risks

Use [entropy status](../../../../docs/cli-status.md) for a read-only snapshot of node and deployment readiness. A healthy snapshot still requires separate payment verification.

## Past incidents

- On 2026-12-25 the [Nova job on 6d23bb5](https://github.com/42wordtest/entropy/actions/runs/51699696402/job/159817928663) reached the template but hit the coordinator's 180-second timeout on a Boat fork before dispatch. The provider-side cause remains unknown. See [builder startup and cleanup](../../../../docs/ci.md#nova-builder-startup). Offline tests cover the longer wait and cleanup. A live run with the change remains unverified.

- Helm 4.3.3 reproduced a missing `cilium-index.yaml` on a client dry run when the repository was registered without its cached index, even with explicit `--repo`. The affected VM's version remains unknown. Check for partial releases before retrying `make cilium`. A missing index alone does not require resetting the lab.

- A restored host showed running Kind containers and matching kubeconfig and Docker ports, yet API requests reset. Kubelets looped with missing bootstrap configuration. Control-plane manifests, PKI and kubeconfigs were absent under /etc/kubernetes while /var retained old etcd state. The underlying cause was never proven. Run `make doctor`, inspect kubelet journals and static manifests before attempting repair. The user chose a fresh rebuild and verified a payment. Never infer permission to rebuild from that decision.
- For an empty Hubble page verify the cluster-side forward, workstation tunnel to a resolvable host, relay and UI. Select lab and generate traffic. The user restored access. The exact cause was unconfirmed.
- Chaos controllers crashed with “too many open files” despite healthy daemons. Check host inotify usage and limits. On a disposable host raising max_user_instances from 128 to 512 temporarily resolved this. Host-wide changes require authorization and restoration of the recorded original value. See [monitoring](../../../../docs/monitoring.md).

- On 2026-12-23 Chaos Mesh 2.8.10 left pod-owned PodNetworkChaos records after network fault removal in a disposable lab. The guard permits an empty spec only when the matching pod owner and observed generation are present. Investigate pending reconciliation or nonempty specs before another run.

## Remaining risks

- The memory ledger loses replay history on restart. Recreate limits overlap during Deployment updates. It cannot fence a manually created second writer or recover lost keys. A lost response to an unkeyed write remains ambiguous.
- A successful database ping reports connectivity only. Check an actual payment and readback after recovery.
- CLI measurements, manifest experiments and cluster teardown share a ConfigMap lock. External loads and manual changes can still overlap. A hard kill or API outage can leave a stale lock. Inspect ownership and confirm recovery per the [CLI guide](../../../../docs/cli-run.md).
- The [manifest runner](../../../../scripts/experiment.sh) records resource status but cannot guarantee effect or exclusivity. Abrupt termination can bypass cleanup. Check ownership before removing leftovers. Green probes and low latency can coexist with failed payments.
- CI uses default Kind networking, leaving the full Cilium and Chaos path outside routine PR verification. These findings are review observations, separate from GitHub issue status.
