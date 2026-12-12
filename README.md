# Entropy

A Kubernetes experimentation platform for distributed systems, network observability and chaos engineering.

Choose a setup, then follow the shared steps. The four Kind nodes run on one machine.

## Local setup (macOS)

```sh
brew install --cask docker
brew install kind kubectl helm gh
```

Open Docker Desktop and wait for it to start. Allocate 6–8 GB RAM and four CPUs if available. Continue in your Mac's terminal.

## VM setup (Linux)

Start with a dedicated VM with around 4 vCPUs and 8 GB RAM. Connect and check Docker:

```sh
ssh <username>@<vm-address>
docker info
```

If needed, install [Docker](https://docs.docker.com/engine/install/), [Kind](https://kind.sigs.k8s.io/docs/user/quick-start/#installation), [kubectl](https://kubernetes.io/docs/tasks/tools/install-kubectl-linux/), [Helm](https://helm.sh/docs/intro/install/) and [GitHub CLI](https://cli.github.com/). Continue inside the VM.

## Create the cluster

Run these commands on the machine hosting the cluster. Authenticate with a GitHub account that can access the private repository:

```sh
gh auth login
gh repo clone 42wordtest/entropy
cd entropy
kind create cluster --name chaos-lab --config kind.yaml
kubectl config use-context kind-chaos-lab
kubectl get nodes
```

Nodes stay `NotReady` until Cilium is installed.

## Install Cilium and Hubble

Confirm the context is `kind-chaos-lab`, then install:

```sh
kubectl config current-context
helm repo add cilium https://helm.cilium.io/
helm repo update
helm upgrade --install cilium cilium/cilium --version 1.20.5 \
  --namespace kube-system -f infrastructure/cilium/values.yaml
kubectl -n kube-system rollout status daemonset/cilium --timeout=300s
kubectl wait --for=condition=Ready nodes --all --timeout=300s
kubectl -n kube-system rollout status deployment/hubble-relay --timeout=300s
kubectl -n kube-system rollout status deployment/hubble-ui --timeout=300s
```

## Open Hubble

On the cluster machine, leave this running:

```sh
kubectl -n kube-system port-forward svc/hubble-ui 12000:80
```

For a VM, also run this in a second terminal on your Mac:

```sh
ssh -L 12000:127.0.0.1:12000 <username>@<vm-address>
```

Open [localhost:12000](http://localhost:12000). Press Ctrl-C in the forwarding terminals when finished.

## Cleanup

On the cluster machine, delete the cluster and its data:

```sh
kind delete cluster --name chaos-lab
```

For a VM, stop it separately through your provider to manage charges.

## Account service

Requires Go 1.22 or later. Run locally or inside the VM:

```sh
go run ./services/account-service
```

In another terminal, try `curl http://localhost:8080/accounts/demo`. Every account receives the same synthetic £1,000 balance; no money or account data is stored. Run tests with `go test ./...`.

### Deploy to Kind

With `chaos-lab` running and its nodes ready, build and load the image from the repository root:

```sh
kubectl config current-context # should be kind-chaos-lab
docker build -f services/account-service/Dockerfile -t account-service:v1 .
kind load docker-image account-service:v1 --name chaos-lab
kubectl apply -f k8s/account-service.yaml
kubectl rollout status deployment/account-service
kubectl get pods -o wide
```

To test, leave this running in one terminal on the cluster machine:

```sh
kubectl port-forward service/account-service 8080:8080
```

From another terminal on the same machine, run `curl http://localhost:8080/accounts/demo`. The deployment prefers to spread its two replicas across nodes. After changing the code, use a new image tag and update the manifest before rebuilding and loading it.

## Payment service

The payment service checks the account service and records an in-memory ledger entry before accepting a synthetic payment. Balances are not deducted. The ledger has one replica and loses its entries on restart; duplicate requests can create duplicate entries, so do not retry writes automatically.

Payment v3 retries the account GET once after 50 ms for timeouts, connection failures or HTTP 502, 503 or 504. The first attempt has one second. Both attempts and the delay share a two-second limit. Invalid account data and failed ledger writes are never retried.

```sh
docker build -f services/ledger-service/Dockerfile -t ledger-service:v1 .
kind load docker-image ledger-service:v1 --name chaos-lab
kubectl apply -f k8s/ledger-service.yaml
kubectl rollout status deployment/ledger-service

docker build -f services/payment-service/Dockerfile -t payment-service:v3 .
kind load docker-image payment-service:v3 --name chaos-lab
kubectl apply -f k8s/payment-service.yaml
kubectl rollout status deployment/payment-service
kubectl port-forward service/payment-service 8081:8080
```

With the account service deployed and the port-forward running, test from another terminal on the cluster machine:

```sh
curl -X POST http://localhost:8081/payments -H 'Content-Type: application/json' \
  -d '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
```

The response includes `entryId`. To inspect it, forward the ledger service with `kubectl port-forward service/ledger-service 8082:8080` and request `http://localhost:8082/entries/<entryId>`.

## Measure payment traffic

With the payment port-forward running, use another terminal on the same machine.
`make load` sends five synthetic £1 payments per second for 30 seconds to port 8081.
Each accepted payment creates a ledger entry. For a different port or workload, run

```sh
make load ARGS="-port 8083 -rate 10 -duration 1m"
```

Compare the five-second reports before, during and after a disruption. Each shows
completed requests, acceptance and error rates, throughput and p50/p95/p99 latency
including failures and port-forward overhead. A success requires HTTP 200, status
`accepted` and an entry ID. At 32 outstanding requests the generator skips new
payments and counts them separately. Ctrl-C stops new payments and waits for
pending responses (five-second timeout, no retries). A timeout can still leave a
ledger entry. A port-forward targets one payment pod.
