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

The nodes will remain NotReady until a network plugin is installed. The configuration disables Kind's default CNI in preparation for installing Cilium in a later step.

To remove the cluster and its local data:

```sh
kind delete cluster --name chaos-lab
```
