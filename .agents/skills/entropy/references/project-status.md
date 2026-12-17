# Evidence through 2026-12-17 UTC

[Entropy](https://github.com/42wordtest/entropy) main at `271b107` passed [CI](https://github.com/42wordtest/entropy/actions/runs/50182780132). GitHub showed no open issues and three open Dependabot Go builder image PRs #21–23. Refresh before planning. Open PRs are excluded from this snapshot.

## Implemented on main

[Merge history](https://github.com/42wordtest/entropy/pulls?q=is%3Apr+is%3Amerged) in development stages

- #1 Kind topology, #2 Cilium and Hubble, #3 local and VM setup, #4 synthetic accounts, #5 account deployment.
- #6 Go CI, #7 Dependabot, #8 payments, #9 memory ledger, #10 setup documentation, #11 Kind deployment target, #12 Go load generator, #13 bounded account retry.
- #14 gateway, lab namespace and HTTP telemetry. #15 disposable Kind regression, diagnostics and smoke tests.
- #16 Prometheus, Grafana, Hubble metrics, k6 Jobs, fault manifests and network isolation. #17 account protection, idempotency and optional PostgreSQL.
- #18 cluster bootstrap, HPA, scanning, manual image publishing and isolated resilience runs. #19 Prometheus Go client 1.25.0 and Go 1.26.0 minimum.
- [#20](https://github.com/42wordtest/entropy/pull/20) added monitoring verification, measured experiments, database outage testing and optional Argo CD releases.
- #24 updated the payment-service builder image. #25 added the repository-local Entropy skill.

## Deployment and verification scope

The user rebuilt the four-node lab, submitted a payment with a matching correlation ID, observed Hubble, and saw seven app and four Hubble scrapes UP. Chaos controllers initially failed. The user later reported recovery and showed the dashboard in lab. A complete repeat of live verification on that host was not recorded.

A separate disposable lab verified the dashboard, partition, PostgreSQL replacement and Argo CD sync against PR head `fe8c294` with preloaded images. It was torn down. See [measurements](testing.md). Personal lab revision, current health, PostgreSQL, HPA, published image delivery and GitOps enrollment remain unconfirmed. See [proposals](roadmap.md) for future work.
