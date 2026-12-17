# Proposed priorities

This is a planning backlog. Recheck main and open work before proposing a sprint. The long-term goal is repeatable detection of resilience regressions between application versions.

1. **Payment correctness.** Reject trailing JSON and prevent redirected ledger writes. Add graceful shutdown, bounded database readiness and safe memory-ledger replacement. Simulate a lost acknowledgement after commit and prove keyed replay yields one row and a stable ID.
2. **Trustworthy experiments.** Add mutually exclusive runs, ownership-aware cleanup and a bounded watchdog. Verify fault effect, classify pass, fail or inconclusive per fault, sustain traffic through cleanup and verify payments after replacement. Compare identical workloads across versions.
3. **Observability.** Instrument retries, breaker state, bulkhead rejection and idempotency. Separate 4xx and 5xx, define payment SLOs and test alerts with promtool. Run chart verification in CI and check provisioned panel data and desired replica counts.
4. **Deployment consistency.** Review service accounts, disruption budgets and security contexts. Encode PostgreSQL and HPA profiles in Kustomize, align image tags and test reconciliation without losing configuration.

Later candidates include scheduled disposable Cilium and Chaos Mesh runs, worker stop versus drain, saturation and retry storms, progressive rollout and rollback, tracing with Tempo, logs with Loki, database backup and restore, and a double-entry ledger. Choose based on measured gaps.
