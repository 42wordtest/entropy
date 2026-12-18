# Payment path

Entropy is a local Kubernetes chaos engineering lab for measuring how failures affect synthetic traffic and comparing resilience across revisions. All HTTP services listen on 8080 by default. See [services](../../../../services) and [manifests](../../../../k8s) for the implementation and internal Service DNS.

| Service | Default replicas | Contract |
|---|---:|---|
| gateway | 2 | POST /payments forwards once to payment-service with a 5 s timeout and redirects disabled. |
| payment-service | 2 | POST /payments validates GBP and available funds, checks account first, then submits one ledger write. Success returns 200 with an entryId. |
| account-service | 2 | GET /accounts/{id} returns a fixed £1,000. Payments never debit it. |
| ledger-service | 1 | POST /entries returns 201. GET /entries/{id} reads the record. |

Use `{"accountId":"demo","amountCents":100,"currency":"GBP","idempotencyKey":"payment-001"}` for a £1 payment. Use a fresh key for each distinct payment. The optional key is global within the store, up to 128 bytes. Replaying a matching payment returns the original ID. A different valid payload reaching the same key returns 409. Insufficient funds return 422 before a write. Replay still depends on account availability.

Both POST handlers require a single JSON object within 1 MiB including whitespace. Trailing input other than whitespace returns 400 before lookup or storage. The payment client refuses downstream redirects. A 502 can mean the ledger committed and its reply was lost. Replay the same keyed payload to resolve that ambiguity while the store retains its history.

[Account protection](../../../../services/payment-service/guard.go) is per payment process. A 16-slot bulkhead rejects excess lookups. The 2 s lookup budget includes a 1 s first attempt and a 50 ms pause before one eligible transient retry. Five consecutive counted failures open the circuit for 5 s. One probe tests recovery. Unavailable accounts can produce 503. Ledger failures can produce 502.

[Ledger storage](../../../../services/ledger-service/store.go) defaults to process memory. DATABASE_URL selects PostgreSQL with uniqueness enforced in the database. Ledger operations have 1.5 s deadlines.

[Shared telemetry](../../../../internal/telemetry/http.go) propagates X-Correlation-ID, generates missing or invalid IDs and emits JSON request logs. /metrics exposes request counts by status, duration and downstream latency. /health/live reports process health. In PostgreSQL mode the ledger also requires a successful ping within 500 ms for /health/ready. A failed, timed out or overlapping ping returns 503. All four services stop accepting connections on SIGTERM or interrupt and allow up to 10 seconds for active requests to finish. Probes and scrapes are excluded from request metrics.
