# Evidence through 2026-12-21 UTC

[Entropy](https://github.com/42wordtest/entropy) main at `0446095` passed [CI](https://github.com/42wordtest/entropy/actions/runs/50697539854). GitHub showed no open issues and three pending Dependabot Go builder updates (#21–23). Refresh before planning.

## Implemented on main

[Merge history](https://github.com/42wordtest/entropy/pulls?q=is%3Apr+is%3Amerged) in development stages

- #1 Kind topology, #2 Cilium and Hubble, #3 local and VM setup, #4 synthetic accounts, #5 account deployment.
- #6 Go CI, #7 Dependabot, #8 payments, #9 memory ledger, #10 setup documentation, #11 Kind deployment target, #12 Go load generator, #13 bounded account retry.
- #14 gateway, lab namespace and HTTP telemetry. #15 disposable Kind regression, diagnostics and smoke tests.
- #16 Prometheus, Grafana, Hubble metrics, k6 Jobs, fault manifests and network isolation. #17 account protection, idempotency and optional PostgreSQL.
- #18 cluster bootstrap, HPA, scanning, manual image publishing and isolated resilience runs. #19 Prometheus Go client 1.25.0 and Go 1.26.0 minimum.
- [#20](https://github.com/42wordtest/entropy/pull/20) added monitoring verification, measured experiments, database outage testing and optional Argo CD releases.
- #24 updated the payment-service builder image. #25 added the repository-local Entropy skill.
- #26–29 added the Entropy CLI, read-only status, offline experiment catalog and saved measurement reports.

## Merged lab changes

- [#30](https://github.com/42wordtest/entropy/pull/30) replaces the single ledger during Deployment updates.
- [#31](https://github.com/42wordtest/entropy/pull/31) enforces one bounded JSON value and refuses redirects.
- [#32](https://github.com/42wordtest/entropy/pull/32) tests explicit replay after a lost ledger response.
- [#33](https://github.com/42wordtest/entropy/pull/33) drains active requests and probes PostgreSQL readiness.
- [#34](https://github.com/42wordtest/entropy/pull/34) updated the operating guides and project handoff.
- [#35](https://github.com/42wordtest/entropy/pull/35) added standalone Cilium setup and Make targets for measured manifest experiments.
- [#36](https://github.com/42wordtest/entropy/pull/36) and [#37](https://github.com/42wordtest/entropy/pull/37) delivered the [guarded CLI pod replacement workflow](../../../../docs/cli-run.md), forwarding, baseline measurement, history and comparisons.

## CI work at handoff

Merged [four-node verification](https://github.com/42wordtest/entropy/pull/38), [expanded hosted checks](https://github.com/42wordtest/entropy/pull/39) and [Nova scheduling](https://github.com/42wordtest/entropy/pull/40). The [manual Boat run](https://github.com/42wordtest/entropy/actions/runs/50697653456/job/156439106273) passed the coordinator tests and login step, then failed before workload dispatch. Cleanup masked the original error. [#41](https://github.com/42wordtest/entropy/pull/41) exposed [HTTP 401 on template lookup](https://github.com/42wordtest/entropy/actions/runs/50699289010/job/156444270060) at `2581a71`. With Boat CLI 1.0.161 and a local test endpoint, the step following login sent no authorization header. Scope `BOAT_API_KEY` to the main-only pool step and keep it out of the Nova subprocess environment. A live run must still verify provisioning, SSH, scheduling and teardown. Keep automatic dispatch opt-in.

## Deployment and verification scope

The user rebuilt the four-node lab, submitted a payment with a matching correlation ID, observed Hubble, and saw seven app and four Hubble scrapes UP. Chaos controllers initially failed. The user later reported recovery and showed the dashboard in lab. A complete repeat of live verification on that host was not recorded.

A separate disposable lab verified the dashboard, partition, PostgreSQL replacement and Argo CD sync against PR head `fe8c294` with preloaded images. It was torn down. See [measurements](testing.md). Personal lab revision, current health, PostgreSQL, HPA, published image delivery and GitOps enrollment remain unconfirmed. See [proposals](roadmap.md) for future work.
