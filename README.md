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

## Deploy the services

With `chaos-lab` running and all nodes ready, run from the repository root on the cluster machine:

```sh
kubectl config current-context # should be kind-chaos-lab
for service in account-service ledger-service payment-service; do
  case "$service" in
    payment-service) tag=v2 ;;
    *) tag=v1 ;;
  esac
  docker build -f "services/$service/Dockerfile" -t "$service:$tag" . || break
  kind load docker-image "$service:$tag" --name chaos-lab || break
  kubectl apply -f "k8s/$service.yaml" || break
  kubectl rollout status "deployment/$service" || break
done
kubectl get pods -o wide
```

The tags must match the images in the manifests. After changing a service, use a new tag in both the build command and its manifest before redeploying; reusing a tag may leave Kubernetes running an older image.

## Test a payment

On the cluster machine, leave this running:

```sh
kubectl port-forward service/payment-service 8081:8080
```

In another terminal on that machine:

```sh
curl -X POST http://localhost:8081/payments -H 'Content-Type: application/json' \
  -d '{"accountId":"demo","amountCents":100,"currency":"GBP"}'
```

The response includes `entryId`. To inspect it, run `kubectl port-forward service/ledger-service 8082:8080` in another terminal, then request `http://localhost:8082/entries/<entryId>` from the cluster machine.

Accounts have a fixed synthetic £1,000 balance; payments do not deduct funds. The single-replica ledger loses entries on restart, and duplicate requests can create duplicate entries, so do not retry writes automatically. Run Go tests with `go test ./...`.
