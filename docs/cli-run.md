# Measure account pod replacement

Run `make cli` on the Docker host. Use the resulting `./bin/entropy` binary from a writable directory. All results are relative to that directory. The CLI needs Kind and kubectl on PATH. Use a dedicated `chaos-lab` with four ready nodes and the four Entropy deployments in `lab`. Do not run these commands against work or production infrastructure.

## Plan and check

```sh
./bin/entropy run pod-kill --dry-run
./bin/entropy doctor
```

The offline plan does no I/O against Kubernetes. The read-only doctor compares the API server, CA and node names with local Kind, checks the deployments and verifies two ready account pods controlled by one ReplicaSet. It rejects a busy lock, Jobs, HPAs, standard network policies and discovered Cilium policies or Chaos Mesh faults, workflows and schedules in the lab namespace. Stop external load and verify that no other experiment is active. The guard cannot see every external traffic source or cluster-wide policy. Keep kubeconfig and the lab configuration unchanged throughout a run.

## Run

```sh
./bin/entropy run pod-kill
```

This is a real one-shot Kubernetes pod deletion, scoped by name and UID. Kubernetes terminates the pod normally. The CLI does not create a Chaos Mesh object. The [manifest runner](experiments.md) uses PodChaos and has different timing. Keep those results separate.

1. Acquire the `entropy-run` ConfigMap lock in `lab`. Open a loopback gateway forward on an ephemeral port. The workload reaches one gateway pod.
2. Require 300 accepted requests over 30 seconds. A failed baseline stops injection. Use `./bin/entropy baseline` to run only this phase.
3. Recheck the lock, conflicts, deployment images, replica counts and pod identities. Start 55 seconds of traffic and request deletion of one account pod. Poll for up to 60 seconds for the other pod to survive and a new ready UID to appear under the same ReplicaSet. The observation includes API and polling time.
4. Send traffic for a further 30 seconds. Check that the replacement pair is still ready, the lab is stable and no conflicting resources appeared. Stop forwarding and release only the lock with the original UID.

Each window schedules 10 requests/s with up to 32 in flight and a six-second timeout. There are no redirects or automatic write retries. A window drains in-flight requests before the next phase. The middle window includes injection and verification activity. Its length does not represent outage duration. The overall run context expires after three minutes, with a separate 20-second cleanup budget.

| Verdict | Meaning |
|---|---|
| PASS | Replacement verified and all 1,150 scheduled requests accepted. A standalone baseline requires 300/300. |
| FAIL | Replacement verified and workload complete, but at least one request failed during or after replacement. |
| INCONCLUSIVE | A failed baseline, missed schedule, incomplete verification, interruption or operational error prevents a reliable verdict. |

Exit codes are 0 for a passing run, 1 for a failure or inconclusive result and 2 for incorrect usage. Progress and the evidence path go to stderr. A doctor failure before evidence collection exits with a diagnostic.

## Inspect evidence

```sh
./bin/entropy history
./bin/entropy report "$run_dir"
./bin/entropy report --json "$run_dir"
./bin/entropy compare "$first_dir" "$second_dir"
```

Set the directory variables to paths from history. Each run saves `metadata.json` with the CLI build revision when available, UTC times, image references, topology, pod identities and verdict. An image tag alone cannot prove which application commit ran. Measurements use the [existing format](cli-report.md). A standalone baseline has only `before.json`. History lists CLI runs, including unfinished ones. Compare requires two verified pod-kill runs with matching rate, phase lengths, node and replica counts and no skipped work. Check resource limits, placement and host load separately.

## Interruption

Ctrl-C or SIGTERM cancels traffic and triggers cleanup. A deletion already accepted by Kubernetes cannot be undone. Verify that both account replicas are ready and run `make smoke` before continuing. A hard kill or API outage may leave the lock in place. Inspect it with `kubectl --context kind-chaos-lab -n lab get configmap entropy-run -o yaml`. Match `data.run` with the local evidence directory and confirm the owner has stopped. Only remove a confirmed abandoned lock. The CLI never takes one over automatically.
