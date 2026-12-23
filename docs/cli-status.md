# Lab readiness

Run these commands with kubectl installed and the `kind-chaos-lab` context configured.

```sh
entropy status
entropy status --json
```

The command reads Nodes and Deployments using the pinned lab context without switching the current context. It allows eight seconds per API request within a twenty-second overall deadline. It sends no payments.

Use `make cluster-status` or `entropy cluster status` for the same readiness checks plus `kubectl top` for nodes and lab pods. The metrics queries share an additional twenty-second deadline. Missing usage data produces a warning and preserves the readiness exit code. The JSON format of `entropy status --json` is unchanged.

A healthy snapshot requires all four nodes to report Ready. The `lab` namespace must contain gateway, payment-service, account-service and ledger-service Deployments. Each must have a positive desired replica count and at least that many Ready replicas. Desired counts follow the current Deployment specs, including HPA changes.

| Exit | Meaning |
|---|---|
| 0 | All readiness checks passed. |
| 1 | Unhealthy snapshot or failure collecting data. Check stderr. |
| 2 | Invalid arguments. |

With `--json`, a complete snapshot writes one object to stdout with `context`, `namespace`, `healthy`, `expectedNodes`, `nodes` and `deployments`. A missing Deployment has `present: false`. An unhealthy snapshot still produces JSON. A failed query produces no snapshot.

Ready pods can still reject payments during an outage. Use `make doctor` on the cluster host to investigate an unreachable API. On an authorized lab use `make smoke` to verify the payment path separately.
