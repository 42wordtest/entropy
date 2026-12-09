# Entropy

A Kubernetes experimentation platform for distributed systems, network observability and chaos engineering.

Choose one setup below, then follow the shared cluster instructions. Kind runs four Kubernetes nodes as containers on one machine; those nodes share its resources and failure domain.

## Option 1: Local setup (macOS)

Install [Docker Desktop](https://docs.docker.com/desktop/setup/install/mac-install/), [Kind](https://kind.sigs.k8s.io/docs/user/quick-start/#installation), [kubectl](https://kubernetes.io/docs/tasks/tools/) and [Helm](https://helm.sh/docs/intro/install/). With Homebrew:

```sh
brew install --cask docker
brew install kind kubectl helm
```

Open Docker Desktop and wait for it to start. If available, allocate roughly 6–8 GB of memory and four CPUs to Docker. In a terminal on your Mac, check Docker and clone the repository:

```sh
docker info
gh auth login
gh repo clone 42wordtest/entropy
cd entropy
```

The repository is private, so [GitHub CLI](https://cli.github.com/) must be installed and authenticated with an account that has access. Alternatively, use an authenticated Git setup. Continue to **Create the cluster** on your Mac.

## Option 2: Cloud VM (Boat example)

A Linux VM with Docker, around 4 vCPUs and 8 GB RAM is a starting point. Kind's nodes share this one VM. This setup has not yet been validated end-to-end on Boat; provider and kernel compatibility can affect Cilium and network experiments.

On your Mac, install and sign in to the [Boat CLI](https://docs.boat.dev/quickstart), open a new terminal, and start a sandbox:

```sh
boat new
boat ssh <sandbox-id>
```

Replace `<sandbox-id>` with the ID printed by `boat new`. The remaining commands in this section and the shared cluster instructions run **inside the VM**. Boat provides Docker; verify it with `docker info`. Install [Kind for Linux](https://kind.sigs.k8s.io/docs/user/quick-start/#installation), [kubectl for Linux](https://kubernetes.io/docs/tasks/tools/install-kubectl-linux/) and [Helm for Linux](https://helm.sh/docs/intro/install/) in the VM. Then check the tools and clone the private repository:

```sh
docker info
kind version
kubectl version --client
helm version
gh auth login
gh repo clone 42wordtest/entropy
cd entropy
```

Use GitHub CLI's interactive login with an account that can access the repository; don't share credentials. If the sandbox already has an authenticated checkout, use that instead. Continue to **Create the cluster** inside the VM.

When finished, type `exit` to leave the VM, then run `boat stop <sandbox-id>` **on your Mac**. To return later, use `boat resume <sandbox-id>` and `boat ssh <sandbox-id>`. Boat may auto-stop a sandbox; its disk is retained temporarily, but running processes do not survive a stop. Check cluster readiness after resuming and see [Boat's documentation](https://docs.boat.dev/quickstart) for current retention and billing details.

## Create the cluster

Run these commands in the `entropy` directory: on your Mac for the local setup, or inside the VM for the cloud setup.

Create the cluster and select its context:

```sh
kind create cluster --name chaos-lab --config kind.yaml
kubectl config use-context kind-chaos-lab
kubectl get nodes
```

The nodes remain NotReady until Cilium is installed. The configuration disables Kind's default CNI and keeps kube-proxy enabled.

## Cilium and Hubble

Confirm the active context is `kind-chaos-lab` before installing into this dedicated lab cluster:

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

Run this on the machine hosting Kind and leave it running:

```sh
kubectl -n kube-system port-forward svc/hubble-ui 12000:80
```

For the local setup, visit <http://localhost:12000> on your Mac. For Boat, open a **second terminal on your Mac** and forward the VM's loopback port, using your sandbox ID:

```sh
boat forward <sandbox-id> --remote 12000
```

Then visit <http://localhost:12000> on your Mac. Leave both forwarding commands running while using Hubble; press Ctrl-C in each terminal to stop them. For other VM providers, use a loopback-bound SSH tunnel. Avoid exposing the dashboard publicly. There may be little application traffic to see until services are deployed. See the [Cilium Kind guide](https://docs.cilium.io/en/stable/installation/kind/) for compatibility and troubleshooting.

## Remove the cluster

On the machine hosting Kind, remove the cluster and its local data:

```sh
kind delete cluster --name chaos-lab
```

For a VM, deleting the Kind cluster does not stop or delete the VM; manage its lifecycle with your provider.
