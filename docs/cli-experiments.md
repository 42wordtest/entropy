# Browse experiments offline

```sh
entropy experiments
entropy experiments account-deny
entropy experiments --json partition
entropy experiments --json
```

The catalog ships in the binary. It needs no checkout, cluster or credentials and never creates or removes resources. Use a binary built from the same commit as the [manifests](../experiments) you plan to inspect.

The list shows scope and configured duration in the lab namespace. Select a manifest name without its extension for risk and cleanup guidance. JSON output always contains an array, even when filtered to one entry. Unknown names fail with a usage error.

Duration describes the manifest. Actual injection and recovery require separate verification. The Cilium deny policy persists until deleted. See [measuring resilience](experiments.md) for controlled testing.
