# PostgreSQL outage and payment recovery

Run `python3 tests/database/outage.py` from the repository root with Python 3.9+, Go and a local Docker Engine. The check builds all four services and starts them on loopback. It reads the pinned PostgreSQL image from the lab manifest and creates a separate container with its own data volume and random password. It ignores any existing ledger database URL. It never uses kubectl.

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
