# Entropy

A Kubernetes experimentation platform for distributed systems, network observability and chaos engineering.

## Local cluster

Install [Docker](https://docs.docker.com/get-docker/), [Kind](https://kind.sigs.k8s.io/docs/user/quick-start/#installation) and [kubectl](https://kubernetes.io/docs/tasks/tools/), then start Docker. If available, allocate roughly 6–8 GB of memory and four CPUs to Docker.

Create the cluster and select its context:

```sh
kind create cluster --name chaos-lab --config kind.yaml
kubectl config use-context kind-chaos-lab
kubectl get nodes
```

The nodes remain NotReady until Cilium is installed. The configuration disables Kind's default CNI and keeps kube-proxy enabled.

## Cilium and Hubble

Install [Helm](https://helm.sh/docs/intro/install/) and confirm the active context is `kind-chaos-lab` before installing into this dedicated local cluster:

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

Open Hubble UI locally:

```sh
kubectl -n kube-system port-forward svc/hubble-ui 12000:80
```

Visit <http://localhost:12000>; press Ctrl-C to stop forwarding. There may be little application traffic to see until services are deployed. See the [Cilium Kind guide](https://docs.cilium.io/en/stable/installation/kind/) for compatibility and troubleshooting.

To remove the cluster and its local data:

```sh
kind delete cluster --name chaos-lab
```
