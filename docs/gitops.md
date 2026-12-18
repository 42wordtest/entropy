# Keeping the lab in sync with Git

This opt-in path uses Argo CD inside the dedicated Kind cluster. It needs outbound access to GitHub. No runner or inbound connection to your VM is required. After merging this feature, start with a clean checkout of main. Run `make cluster-up`, then `make deploy` to preload local images on all four nodes. Run `make gitops` once to install Argo CD and enroll the lab.

The Application tracks `gitops/lab` on main. Its project permits Deployments and Services only in lab. Argo CD syncs changes from Git with automatic pruning and continuous self-healing disabled. The namespace, database, network policies, monitoring and fault resources remain separately managed. An active HPA or a manual database patch can cause drift. Pause automated sync before changing those settings or represent them in the overlay. A ledger rollout loses in-memory data. A cluster deletion destroys the local controller and may destroy its data volumes.

Check the deployed revision and health.

```sh
kubectl --context kind-chaos-lab -n argocd get application entropy
make smoke
```

## Promote a published build

The initial overlay uses the tags in k8s. A code change alone cannot update those images. For repeatable promotions, run the manual CI publish option on main, then download the release-digests artifact. The published images require amd64 nodes and pull access to the four GHCR packages. Configure a namespace image pull secret for private packages outside Git.

```sh
python3 scripts/gitops-release.py /path/to/digests.txt
kubectl kustomize gitops/lab
git diff -- gitops/lab/Kustomization
```

Submit only the overlay change through review. Once merged, the lab pulls exactly those digests. Revert the promotion commit to roll back to the previous image set. Replacing the default ledger discards its in-memory state. Avoid running `make deploy` over a promoted release because it applies the local tags directly.

To stop tracking Git while leaving the workloads running, delete the Application created here. It has no resource-deletion finalizer.

```sh
kubectl --context kind-chaos-lab -n argocd delete application entropy --cascade=orphan
```

## CI and manual delivery

In GitHub Actions, choose **CI → Run workflow**. Normal runs deploy to a new disposable Kind cluster with its own lab namespace. Select **Replace one account pod** to repeat the 15-second k6 workload and delete one account pod after the runner starts. The diagnostics artifact includes timestamped pod state, gateway metrics, k6 logs and exit status. The workflow never connects to the home cluster.

To publish from main, explicitly select **Publish tested Linux amd64 images**. After all checks pass, a separate job pushes the four tested images to `ghcr.io/<owner>/entropy/<service>:sha-<full commit>` and records digests in the run summary. Publishing is off by default. Local `make deploy` continues to build native images. For local rollback, check out a known good commit and deploy its versioned images. Replacing the default ledger discards its in-memory data.
