# Proposed priorities

This is a planning backlog. Recheck main and open work before proposing a sprint. Prioritize repeatable fault injection, measured impact and recovery comparisons across revisions. Synthetic payments provide the workload.

1. **Trustworthy experiments.** Extend the CLI beyond one-shot pod replacement. Add fault-specific verification and verdicts for the other seven faults, a shared lock across Make and CLI, ownership-aware cleanup for persistent resources and continuous measurement through cleanup. Compare repeated runs with deployment digests and host capacity recorded.
2. **Observability.** Instrument retries, breaker state, bulkhead rejection and time spent recovering. Separate 4xx and 5xx, define steady-state thresholds and test alerts with promtool. Run chart verification in CI and check provisioned panel data and desired replica counts.
3. **Deployment consistency.** Review service accounts, disruption budgets and security contexts. Encode PostgreSQL and HPA profiles in Kustomize, align image tags and test reconciliation without losing configuration.

Later candidates include scheduled disposable Cilium and Chaos Mesh runs, worker stop versus drain, saturation and retry storms, progressive rollout and rollback, tracing with Tempo, logs with Loki, and database recovery under storage faults. Choose based on measured gaps.
