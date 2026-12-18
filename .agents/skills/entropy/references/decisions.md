# Decisions and trade-offs

- Keep the system local and synthetic. Kind lets one Docker host exercise scheduling and network faults cheaply. Workers share a kernel and hardware, so node tests cannot establish physical redundancy.
- Disable Kindnet at creation and retain kube-proxy. Cilium supplies the datapath and Hubble provides flow evidence. Run isolation policies separately so baseline traffic has a known path.
- Bound account work per payment process to limit cascading latency. Retry transient reads within one budget. Avoid automatic write retries because a lost response can conceal a committed transaction. Correlation IDs trace attempts. Idempotency keys identify logical payments.
- Use one ledger replica and Recreate updates because separate memory stores cannot coordinate replay. Accept a planned availability gap even in PostgreSQL mode while both modes share a manifest. Choose PostgreSQL for durable replay across process replacement. A single local PVC still has a failure domain.
- Measure accepted throughput alongside latency, errors and infrastructure health. Fast rejections can improve p95 while availability collapses. Compare equivalent workloads and record the actual fault interval.
- Keep CI disposable and separate from the personal lab. Manual publication and reviewed digest promotions separate testing from release. Restrict Argo CD ownership to app Deployments and Services so a sync cannot install fault resources.
