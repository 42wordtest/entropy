---
name: entropy
description: Resume development, review changes, operate the local Kubernetes chaos engineering lab or interpret resilience experiments in 42wordtest/entropy. Use for Entropy project status, planning, CI, deployment and handoff updates.
---

# Entropy

Focus development on chaos engineering. Use synthetic payments as traffic for measuring fault impact and recovery. Keep payment features and replay tests secondary to those experiments. Use synthetic data only. Determine the requested scope and inspect the checkout before acting. For status or planning, fetch origin/main and compare the current branch, merged PRs, open issues and CI. Prefer current implementation over historical notes. If remote access fails, date the available evidence and state the gap.

## Read only what the task needs

- [Project status](references/project-status.md) for merged work and deployment evidence.
- [Architecture](references/architecture.md) for service contracts, deadlines and state.
- [Development workflow](references/development-workflow.md) for parallel work, commits, PRs and CI.
- [Nova CI](../../../docs/nova-ci.md) for trusted main dispatch, capacity checks and temporary Boat workers.
- [Infrastructure](references/infrastructure.md) for provisioning, dashboards and delivery.
- [CLI experiment workflow](../../../docs/cli-run.md) for doctor, baseline, one-shot pod replacement, locking, verdicts and comparisons.
- [Testing](references/testing.md) for test selection, experiments and measured outcomes.
- [Known issues](references/known-issues.md) for past incidents and unresolved risks.
- [Roadmap](references/roadmap.md) for proposed priorities.
- [Decisions](references/decisions.md) for rationale and trade-offs.

Use isolated resources by default. Confirm authorization and target before live changes, fault injection, destructive operations or publishing. Never target work or production clusters. For live chaos verify scope, baseline, bounded duration and cleanup first. Stop if scope or recovery is uncertain. Verify removal and service recovery before another experiment.

## Maintain the handoff

For significant changes update the affected references alongside the work. Record decisions with rationale, close resolved risks and move delivered items out of proposals. Date evidence and distinguish implementation, deployment environment and verified outcomes. Include revision, workload, limitations and a durable PR or report link when available. Keep secrets, temporary host details and raw logs out of memory. Check relative links and run the skill-creator quick validator after skill edits.
