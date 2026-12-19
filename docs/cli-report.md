# Read a saved experiment

Use the directory from a [CLI run](cli-run.md) or [measured manifest experiment](experiments.md) containing
`before.json`, `during.json` and `after.json`. A CLI baseline uses `before.json` and `metadata.json` only. Completed CLI runs show their recorded verdict in text mode.

```sh
entropy report "$run_dir"
entropy report --json "$run_dir" | jq '.during.outcomes, .after.recovered_at_s'
```

The command reads local summaries offline. JSON output maps each window name to its
summary and omits request rows. A zero exit code means the report was generated.
Verify fault injection separately. Any skipped requests invalidate comparison at
the scheduled rate.

Read p95 alongside accepted requests per second because p95 includes failures.
Empty windows show unknown latency and error rate. Recovery uses the first completion
in the final streak of at least five successes in the after window, measured from
that window's start. Cleanup time is excluded. A null recovery value means sustained
success was unconfirmed.
