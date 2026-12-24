# Working with the maintainer

Prefer concise progress updates and concrete commands with expected results when teaching a test. When asked for proposals, give priorities, risks and acceptance criteria and wait for approval before implementation.

## Parallel work

- Check `git status -sb`, `git worktree list`, `git fetch origin main` and the relevant diff first. Preserve existing work. For independent tasks prefer parallel agents when authorized, one branch and worktree per agent from current origin/main. Example `git worktree add -b docs/topic ../entropy-topic origin/main`.
- Assign disjoint files and tests. Give shared integration files and handoff updates one owner. Reconcile dependencies before final verification. Worktrees still share Docker, ports and clusters.
- Use small meaningful commits and focused PRs. Include evidence, behavior changes, untested paths and rollback implications. Inspect `git diff --check origin/main...HEAD` and changed files before publishing. Verify PR checks at the current head and follow failures through to diagnosis. Leave merging to the maintainer unless instructed otherwise.

## Entropy CLI

Build with `make cli` to stamp the checkout revision. Keep lab identity checks, UID preconditions and the existing window JSON format when extending the runner. For [Chaos Mesh actions](../../../../cmd/entropy/chaos.go) test admission, injection status, interruption and lock retention on uncertain removal. Rebuild the CLI after editing embedded manifests. Run `./bin/entropy --help` to discover commands in this revision. Each subcommand registers in its own Go file under [cmd/entropy](../../../../cmd/entropy). Keep stdout suitable for pipelines, send diagnostics to stderr and test usage errors separately from operational failures.

## CI and release

[CI workflow](../../../../.github/workflows/go.yml) runs for PRs, pushes to main and manual dispatch. Reproduce relevant checks locally.

- Go module tidiness, formatting, verification, vet, build, race tests, coverage, actionlint, ShellCheck, Python measurement tests and govulncheck.
- Disposable single-node Kind entropy-ci with strict server validation, GitOps rendering tests, deploy, doctor, smoke and 15 s k6. Trivy scans secrets and images and generates CycloneDX reports. Inspect diagnostics on failure.
- PostgreSQL concurrent replay and isolated outage recovery. Manual resilience input adds account pod replacement. Only explicit main publication pushes tested amd64 images to GHCR.
- [Nova](../../../../.github/workflows/nova.yml) verifies scheduling on hosted PR runners. Real batches need the main-only nova-ci environment and a live CI key. Keep automatic billing opt-in. Test with `python3 -B -m unittest discover -s tests/ci`.
- Keep untrusted PR code off personal runners. Use separate disposable infrastructure for full networking tests. Distinguish skipped optional jobs from passing checks.
