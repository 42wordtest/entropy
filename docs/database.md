# PostgreSQL outage and payment recovery

Run `make database-recovery` from the repository root with Python 3.9+, Go and a local Docker Engine. The check builds all four services and starts them on loopback. It reads the pinned PostgreSQL image from the lab manifest and creates a separate container with its own data volume and random password. It ignores any existing ledger database URL. It never uses kubectl.

The test submits payments through the gateway and checks ledger reads and PostgreSQL row counts independently. Only the test container is stopped. The same volume and application processes remain in place through restart. The script removes its temporary binaries, processes, container and anonymous volume on normal completion or assertion failure. It exits nonzero on any failed expectation.

| Phase | Expected behavior |
| --- | --- |
| Before stop | A keyed payment succeeds and creates one row. |
| Database stopped | Ledger readiness and reads return 503 while liveness stays at 200. A second keyed payment returns 502 from the gateway. |
| After start | Readiness returns 200. The pre-outage entry still matches. There is exactly one row before replay. |
| Replay | The original key and payload return the original ID. A changed amount returns 409. The table still holds one row. |
| New payment | Resubmitting the failed second payment creates a distinct ID and brings the total to two rows. |
| Lost acknowledgement | A proxy drops the first ledger 201 after commit. The gateway returns 502. An explicit replay of the same keyed payment returns the committed ID and leaves one row for that key. |

The proxy runs on loopback with a second payment service and gateway. It counts POST attempts and compares both ledger responses with the ID read directly from PostgreSQL. There must be exactly one attempt before the caller replays the payment. This models a lost reply after commit. It leaves the database running throughout that phase.

A local run on 2026-12-16 with PostgreSQL 17.12 passed the original outage and recovery checks. The first successful ledger read completed 0.38 seconds after invoking `docker start`. This elapsed time includes database startup, readiness polling and the row-count query. It measures one controlled restart. Kubernetes rescheduling, storage loss and failures during an in-flight commit require separate experiments.

## Resilience and optional persistence

Submit one JSON object per payment or ledger write. The 1 MiB request limit includes trailing whitespace. Extra values and trailing garbage return HTTP 400. The payment service refuses redirects from account and ledger services.

Each payment replica admits up to 16 concurrent account lookups including their retries. Five consecutive failed lookups open its circuit for five seconds. The next caller probes the account service while others receive HTTP 503. A successful probe closes the circuit. The ledger write is never automatically retried.

Add a unique `idempotencyKey` of up to 128 bytes to a payment body when a client may replay a request. Identical accepted requests with the same key return the original entry ID. Reusing the key with a different valid amount or account returns HTTP 409. Unkeyed payments are independent. Keys are global to this synthetic ledger. In memory they last only until that ledger process exits. A 502 can occur after the ledger has committed. If the original payment had a key and the store still retains it, retry with the same payload and key. An unkeyed retry can create another entry.

The single ledger replica uses `Recreate` for Deployment updates. Kubernetes stops the old revision before starting its replacement so two independent memory stores cannot accept the same key during a rollout. Keep one replica and pause traffic before updating the ledger. **Every memory-ledger restart loses entries and replay keys.** PostgreSQL preserves committed rows across ledger restarts, but the shared manifest still leaves a gap in availability. Wait for rollout completion, reconnect port-forwards and run `make smoke` before resuming traffic.

After deploying the new images, run `make postgres` on the dedicated lab host to create a generated Secret, a 1 GiB volume and a single PostgreSQL StatefulSet. Pause traffic first. The switch replaces the ledger pod without migrating memory entries. This lab uses an internal unencrypted connection. Keep the Secret and PVC together. Cluster deletion can destroy both.

Run `make smoke` after switching. The keyed replay test exercises the gateway, payment and ledger services. To check persistence, record a new entry ID, run `kubectl --context kind-chaos-lab -n lab rollout restart deployment/ledger-service`, wait for the rollout, reconnect the ledger port-forward and retrieve the original ID. To return to an empty in-memory process, run `kubectl --context kind-chaos-lab -n lab set env deployment/ledger-service DATABASE_URL-`. This preserves the database volume.
