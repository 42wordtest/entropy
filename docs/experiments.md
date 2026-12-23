# Measuring resilience

Run from the repository root with Python 3.10+ and the project Go toolchain. Each run writes a fresh directory under `results/`. Keep its three JSON files together. They contain start times in UTC and each request's correlation ID, outcome and relative start and completion times. The Markdown comparison uses nearest-rank p95 for all attempts, including fast failures. Check accepted throughput alongside latency. A low p95 during an outage can mean callers failed quickly.

## Isolated account outage

```sh
python3 -B -m unittest discover -s tests/experiments
python3 -B tests/experiments/local.py
```

This builds and starts the four binaries on temporary loopback ports with an in-memory ledger. It records five seconds of baseline, stops its only account process for seven seconds, restarts it, waits for readiness and measures another ten seconds. It checks every outage request returned HTTP 503 and no outage correlation ID reached the ledger log. It stops the child processes on exit. A skipped request invalidates the run. Repeated five-second circuit-breaker cooldowns can extend errors into the final window.

## Measuring a Kind fault

Run only on the dedicated lab with the gateway forwarding to port 8081, two healthy account replicas and the relevant controller installed. Start the forward in a separate terminal. Keep other load generators and experiments stopped.

```sh
make gateway
```

When ready to inject a real fault, choose a single manifest name from `experiments/`. One example is a delay on outgoing account traffic.

```sh
make experiment FAULT=network-delay
```

The manifest runner shares the `lab/entropy-run` ConfigMap lock with CLI measurements and cluster deletion. It acquires the lock before the baseline, checks ownership before injection and releases by UID after recovery. If removal fails, the lock stays in place. Inspect the experiment resource, confirm that the owner has stopped and verify cleanup before following the [lock recovery instructions](cli-run.md#interruption).

The Make target enables measurement and sends 10 requests/second with up to 32 simultaneous requests. It stops before fault creation on an unhealthy 30-second baseline. It measures 55 seconds after resource creation, collects status and events, removes the resource and measures a 30-second recovery window. The status captures the request to inject a fault. Verify effective injection using controller conditions, Hubble and the dashboard. In particular a pod replacement can complete near the start of the middle window. If interrupted, verify removal and manually delete the specific experiment if necessary.

Use the dashboard over the recorded UTC range to compare ready replicas, CPU throttling, restarts and memory. Inspect pod events and termination reasons before reporting OOMs. A Service port-forward uses a single gateway replica. Recovery in the report is measured from the first scheduled request of the final window to the first success of a final uninterrupted streak of at least five successful completions. It excludes time spent cleaning up. Measure Kubernetes replacement time separately using pod timestamps.

## Observations from 16 December 2026

The isolated four-process run used application revision `41abfad` on Linux with Go 1.25.0. The first run at 21:17:41 UTC missed seven scheduled requests after restoration, so it failed the workload check. The repeat at 21:18:11 UTC completed all 220 attempts.

| Window | Requests | Skipped | HTTP 503 | Accepted/s | p95 ms |
|---|---:|---:|---:|---:|---:|
| Before (5 s) | 50 | 0 | 0 | 10 | 6.940 |
| Account stopped (7 s) | 70 | 0 | 70 | 0 | 52.324 |
| Account ready again (10 s) | 100 | 0 | 35 | 6.5 | 7.958 |

No outage trace ID appeared in ledger logs. The first 35 calls after readiness returned HTTP 503. All 65 remaining calls succeeded, starting 3.503 seconds into that window. This delay is consistent with the payment service waiting for its circuit to permit another account lookup. These timings describe one loopback workload. The replicated Kind topology requires separate measurement.
