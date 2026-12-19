# Nova on Boat

GitHub hosts the coordinator. It downloads checksum-pinned [Nova](https://github.com/ch55secake/nova) and Boat clients. Pull requests run offline scheduler tests and verify downloads. The [Nova workflow](../.github/workflows/nova.yml) only requests the protected environment on trusted main. Hosted PR verification remains independent of Boat availability.

## One-time setup

1. Prepare a dedicated, credential-free Ubuntu Boat sandbox with Docker, Git, rsync and the Entropy tools. If available, use `bash scripts/ci/bootstrap.sh install` and `bash scripts/ci/bootstrap.sh check` from the [verification PR](https://github.com/42wordtest/entropy/pull/39). The builder sources `~/.local/share/entropy-ci/v1/env`. Leave no Kind clusters on the template. Fork a test copy to check the tools and Docker. Keep the template forkable and refresh it before its latest snapshot expires. A paid saved snapshot is optional.
2. Restrict the GitHub environment `nova-ci` to the branch `main`. Store the source sandbox ID as its variable `BOAT_TEMPLATE_ID`. Never use the personal development lab. Check `boat limits --all` for two available slots and review the cost before dispatch.
3. On an authenticated machine, create a short-lived [Boat CI key](https://docs.boat.dev/api-keys/scopes.md) and paste it at the hidden GitHub CLI prompt. Treat this key as sensitive. The CI preset can access existing sandboxes in its scope. Prefer a dedicated account for CI.

```sh
boat api-key create entropy-ci --preset ci --ttl 7d
gh secret set BOAT_API_KEY --env nova-ci -R 42wordtest/entropy
```

## Run and inspect

After the workflow lands on main, dispatch a batch and open the resulting run. Look for each task assignment and exit status. Check that the temporary sandboxes disappear from Boat.

```sh
gh workflow run nova.yml --ref main -R 42wordtest/entropy
gh run list --workflow nova.yml --limit 3 -R 42wordtest/entropy
boat list --all
```

The default batch runs `make check`, `make verify-charts`, `make coverage`, `make database-recovery` and the local account outage experiment. Add `-f resilience=true` to the dispatch after [four-node verification](https://github.com/42wordtest/entropy/pull/38) lands. Results stream to the job log. Remote files disappear with the workers.

After a successful manual run, optionally enable runs on pushes to main. Rotate the key before expiry. Disable automatic dispatch by setting the same repository variable to false. Revoke the key to withdraw access.

```sh
gh variable set NOVA_ON_MAIN --body true -R 42wordtest/entropy
```

## Scheduling and cleanup

Each batch forks two temporary sandboxes with `--no-env --no-snapshots` and a one-hour lifetime. The coordinator exchanges SSH public keys via Boat, pins host keys and registers the workers in a temporary Nova home. The SSH endpoint must be reachable from the coordinator. No permanent runner, Nova installation on the template or interactive Mac session is needed.

The scheduler rotates through eligible builders, skipping locked, unreachable or overloaded hosts. Each runs one job at a time. Require load below core count, two cores, 4 GiB available memory and 25 GiB free disk. Docker jobs also check Docker storage. Four-node replacement needs four cores and 6 GiB available memory. Tasks have 15 minutes from batch scheduling to start and 30 minutes each to finish. A dispatched failure fails the batch without retrying the fault. Each fresh pool begins a new rotation.

Cleanup deletes only forks with the random batch label printed in the log. On cancellation or API failure, inspect that label with `boat list --all`. The TTL limits orphan lifetime. A missing template requires refreshing the source and updating the variable.

For persistent dedicated Linux builders, configure matching SSH and Nova aliases on a single coordinator. Run from a clean trusted checkout. Reuse the same local state directory across invocations for locking and rotation.

```sh
nova builders add worker1 --max-jobs 1
nova builders add worker2 --max-jobs 1
python3 -B scripts/ci/schedule.py --builders worker1,worker2 \
  --state "$HOME/.local/state/entropy-ci" -- check charts coverage database outage
```
