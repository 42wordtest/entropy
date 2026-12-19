# Verification

The [CI workflow](../.github/workflows/go.yml) runs on pull requests, pushes to main and manual dispatch. The protected **Lint and test** job requires every matrix entry, the Go vulnerability scan, PostgreSQL and disposable Kind integration to succeed. A cancelled or skipped dependency blocks the gate. Check the individual jobs for failures. The matrix continues collecting independent results when one job fails.

## Disposable Boat host

Use a regular user with Docker access on an isolated x86-64 Ubuntu machine. From the repository root, install once and check after refreshing the host.

```sh
bash scripts/ci/bootstrap.sh install
source "$HOME/.local/share/entropy-ci/v1/env"
bash scripts/ci/bootstrap.sh check
```

Installation uses sudo for missing apt packages and verifies downloaded tool archives against [SHA-256 pins](../scripts/ci/tools.lock). It keeps the tools under the current user's home directory. Check mode reports versions and checks Docker connectivity without installing packages. Neither mode creates a cluster. Use only a trusted checkout for setup.

## Reproduce a matrix entry

Run `bash scripts/ci/quality.sh NAME` with a value from the first column. Use a clean checkout. Some checks require network access to download Go modules, charts or container images.

| Name | Scope |
|---|---|
| workflows, shell | Actionlint and ShellCheck on tracked scripts |
| images, secrets | Hadolint on service Dockerfiles and Gitleaks on the checkout |
| kubernetes, gitops | Selected service, image and probe policies plus Kustomize promotion and rejection tests |
| charts | Render pinned charts, validate supported fault manifests against CRDs and check PromQL with promtool |
| experiments | Python experiment tooling and bootstrap tests |
| static | Staticcheck, ineffassign and unused via golangci-lint |
| stable | Tidy diff, formatting, dependency verification, vet, builds and race tests on stable Go |
| coverage | Test with the Go version from go.mod, require at least 75% statement coverage and retain text and HTML |
| cli | Check the binary revision, manifest catalog and offline pod-kill plan |
| account | Stop an isolated account process, verify controlled failures and sustained recovery, then read the result through the CLI |
| database | Stop and restart a temporary PostgreSQL container under the payment stack |

Local checks use the Go version on PATH. Hosted jobs select their own toolchains. Coverage and account outage artifacts are retained for seven days. Treat skipped load iterations as invalid evidence. For troubleshooting, use the [experiment guide](experiments.md) and [monitoring guide](monitoring.md).

## Integration and release

GitHub-hosted CI checks reachable Go vulnerabilities and concurrent writes against a disposable PostgreSQL service. The Kind job validates resources against a real API, deploys to a single-node cluster, runs smoke and k6 checks and saves diagnostics, Trivy findings and CycloneDX reports. Kind uses default networking here. Live Cilium and Chaos Mesh behaviour requires separate verification.

Manual dispatch can request an additional account pod replacement. Only explicit publication from main after successful checks grants a separate job package write access. See [delivery](gitops.md). No personal lab credentials are required.
