# Entropy

A chaos engineering lab for Kubernetes. Trace synthetic GBP payments with Cilium and Hubble, inject a controlled failure and measure how quickly the system recovers.

**Run on a dedicated Linux VM such as Boat** (start with 4 vCPUs and 8 GB RAM). This keeps the cluster and load generator off your workstation and makes the lab easy to discard. Docker Desktop on macOS also works. All four Kind nodes share one host, so the lab simulates worker failures on a single machine.

## Bootstrap

Requires Docker, Kind, kubectl, Helm, Go 1.22+, Make and curl. Run from the repository root on the cluster host. The tested combination uses Kind 0.33, Kubernetes 1.36.4 and Cilium 1.20.5.

```sh
kind create cluster --name chaos-lab --config kind.yaml \
  --image kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
kubectl config use-context kind-chaos-lab

helm repo add cilium https://helm.cilium.io/
helm repo update cilium
helm upgrade --install cilium cilium/cilium --version 1.20.5 \
  -n kube-system -f infrastructure/cilium/values.yaml
kubectl -n kube-system rollout status daemonset/cilium --timeout=300s
kubectl wait --for=condition=Ready nodes --all --timeout=300s
```

## Deploy and test

`make deploy` builds and loads all three images into Kind, applies the manifests and waits for each rollout. Bump the image tag in `k8s/` when changing a service. Run Go tests with `go test ./...`.

```sh
make deploy
kubectl -n default get pods -o wide
kubectl -n default port-forward svc/payment-service 8081:8080
```

In another shell on the same host, submit a £1 payment.

```sh
curl -sS http://localhost:8081/payments -H 'Content-Type: application/json' \
  -d '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
```

Payment checks the fixed £1,000 account balance, writes a ledger entry and returns `status: accepted` with an `entryId`. Balances never change. To verify the entry, forward `svc/ledger-service` on `8082:8080` and GET `http://localhost:8082/entries/<entryId>`.

Payment retries transient account lookup failures once after 50 ms within a two-second budget. **Never retry writes automatically.** A timed-out request may already have written an entry, so a retry can record the payment twice. The single ledger pod stores entries in memory and loses them on restart.

## Chaos experiment — terminate one account replica

**Hypothesis.** With two healthy account replicas, payments should continue while Kubernetes replaces one terminated replica.

Keep the payment port-forward running. Run a baseline, then repeat at the same rate and duration.

```sh
make load ARGS="-port 8081 -rate 10 -duration 2m"
```

In another shell, watch `kubectl --context kind-chaos-lab -n default get pods -l app=account-service -o wide -w`. With both replicas Ready, run this in a separate shell 30 seconds into the second run.

```sh
read -r -p "Account pod name: " ACCOUNT_POD
kubectl --context kind-chaos-lab -n default delete pod "$ACCOUNT_POD"
```

Record when both replicas are Ready again. Compare errors, throughput and p95/p99 latency across five-second windows before, during and after termination. Payment traffic may recover before the replacement is Ready. The port-forward targets one payment pod and adds latency.

## Observe network flows

To trace payment traffic to account and ledger, run on the cluster host in a separate shell.

```sh
kubectl -n kube-system port-forward svc/hubble-ui 12000:80
```

For a remote VM, tunnel from your workstation with `ssh -N -L 12000:127.0.0.1:12000 user@vm-address`. Open [Hubble](http://localhost:12000), select `default` and run the load again.

## Cleanup

Stop port-forwards with Ctrl-C. Run `kind delete cluster --name chaos-lab` to remove the cluster and its data. Stop the VM separately.
