# Verification and evidence

## Choose the test by scope

For CLI pod replacement use [the run guide](../../../../docs/cli-run.md). The offline dry run makes no cluster requests. On a confirmed dedicated lab, check `./bin/entropy doctor` and stop external traffic. The CLI manages its own forward and measures the workload during a single Kubernetes deletion. Keep this separate from the Chaos Mesh manifest exercise.

Read saved measurements offline with [entropy report](../../../../docs/cli-report.md). A successful command confirms report generation only.

- Local logic and measurement tests use `make check coverage` and `python3 -B -m unittest discover -s tests/experiments`. Use Python 3.10+ for experiments. `make verify-charts` needs Helm, PyYAML, jsonschema and promtool. It checks rendered charts, selectors, Chaos schemas and expressions.
- `python3 -B tests/experiments/local.py` stops a child account process on loopback. `make database-recovery` stops a disposable PostgreSQL container. The database test also drops a committed ledger response on loopback and checks the gateway error, request count, stable replay ID and persisted row count. Both tests isolate the application from the personal cluster.
- On an authorized lab, `make smoke` checks payment, replay, invalid requests, readback, logs and metrics. `make k6` runs a temporary Job through gateway DNS at 10/s for 2 minutes. Gates are failures below 1%, p95 below 500 ms, checks above 99% and zero dropped iterations. Inspect Job logs and exit evidence under results/. For a single forwarded gateway use `make load ARGS="-port 8081 -rate 10 -duration 2m"`.
- For an authorized live fault follow [experiment instructions](../../../../docs/experiments.md). Verify two ready accounts, no competing tests or policies, controller health and gateway forward. Choose one [manifest](../../../../experiments) from pod-kill, network-delay, packet-loss, partition, dns, cpu-stress, memory-pressure or account-deny. With `make gateway` running, `make experiment FAULT=partition` generates its own 10/s traffic across 30/55/30 s windows. For external traffic use the script directly without --measure. Check removal even after interruption. The Cilium deny persists until removed. Exercise [zero trust](../../../../policies/zero-trust.yaml) separately and remove it before baselines.
- Keep the three JSON windows together. Record revision, UTC times, topology, skipped work, accepted throughput, errors, p95 including failures, replicas, restarts, CPU throttling and OOM evidence. Verify injection conditions and traffic effects independently. Correlate Hubble, logs and ledger outcomes. Recovery starts at the final window and requires a sustained streak of at least five successes. Cleanup time is excluded.

## Observations on 2026-12-16

**User lab** — Go loadgen via 8081 at 10/s for 120 s. Baseline and manual account pod deletion both accepted 1,200/1,200 with zero skips or errors. Whole-run p95 went from 3.012 to 3.415 ms and p99 from 4.238 to 5.016 ms. Replacement creation to Ready took about 1 s (20:53:20–21 UTC). This does not isolate retry effects or measure end-to-end outage time.

**Disposable four-node lab** — [PR #20](https://github.com/42wordtest/entropy/pull/20) reported 11 healthy scrapes and data from all ten Grafana panels. Chaos Mesh confirmed AllInjected for payment-to-account partition. One gateway forward, 10/s, zero skips.

| Window | Accepted | 503 | p95 ms |
|---|---:|---:|---:|
| Before (30 s) | 300 | 0 | 24.102 |
| Fault (55 s) | 6 | 544 | 2003.997 |
| Recovery (30 s) | 280 | 20 | 9.171 |

Sustained success started 2.011 s into recovery. Ledger logs contained all 586 accepted IDs and none of 564 failed IDs. Seven replicas stayed available in samples with no observed restarts, OOM or throttling. Separately, PostgreSQL pod replacement on retained storage preserved the keyed ID and one row in about 2 s. Storage loss remains untested.

**Isolated runs** — Account outage repeat produced 70/70 controlled 503s, no outage IDs in ledger logs and sustained success 3.503 s after readiness. The first run skipped seven requests and was invalid. [Docker database recovery](../../../../docs/database.md) took 0.38 s to first successful read including polling. These are individual observations under different workloads.

## Isolated verification on 2026-12-18

The [Sprint 1 branches](project-status.md) were combined locally on 0c70413 (9a9a8c7, b58eb3e, 59300ed and 41f8a7f). At 10 requests/s on loopback the baseline accepted 50/50. During the seven-second account outage all 70 requests returned 503 and none reached the ledger logs. The recovery window had 35 failures followed by 65 successes, sustained from 3.511 s. No requests were skipped. The disposable PostgreSQL test verified readiness failure with live process, recovery and a single stable row after losing a committed reply. The first successful read took 0.34 s including startup. These timings describe individual local runs.

Adding the decoder boundary test at 4651c7a brought the combined verification through `make check coverage` with 78.4% statement coverage. No live deployment was performed.

## CLI experiment verification on 2026-12-18

A disposable four-node Kind 0.33 lab with Kubernetes 1.36.4 and default Kind networking ran the services from 50c800f with the CLI from 709b731. A concurrent baseline was rejected and SIGTERM during the first baseline released the lock. A subsequent one-shot pod deletion accepted 300/300, 550/550 and 300/300 at 10/s through one gateway forward with zero skips. Respective p95 values were 53.292, 37.838 and 30.582 ms. The CLI observed a replacement with the same surviving peer after 1.590 s including API and polling time. No outage was observed. This exercise used neither Cilium nor Chaos Mesh.

## Helm bootstrap verification on 2026-12-25 UTC

Local revision `81ebd5f` passed Helm 4.3.3 client dry runs with fresh settings, a missing or stale Cilium index and a conflicting alias. The unwrapped command reproduced the missing-index failure. The chart CI check exercises this condition with a registered repository and no index.

On a disposable four-node Kind cluster with clean Helm settings, `make cluster-up` installed Cilium 1.20.5 and all four agents became ready. Rerunning `make cilium` kept release revision 1. Doctor, deployment with temporary service image tags, smoke and cluster status passed with four Ready nodes and seven ready application replicas. The Metrics API was unavailable. The test cluster and temporary tags were removed. This run did not exercise Chaos Mesh or the original affected VM.
