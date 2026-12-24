SERVICES := account-service ledger-service payment-service gateway
CLUSTER := chaos-lab
KUBECTL := kubectl --context kind-$(CLUSTER) --namespace lab

.PHONY: deploy
deploy:
ifeq ($(CLUSTER),chaos-lab)
	kubectl --context kind-chaos-lab -n kube-system rollout status ds/cilium --timeout=90s || \
		{ echo "Run make doctor to inspect the lab and make cilium to set up networking." >&2; exit 1; }
endif
	kubectl --context kind-$(CLUSTER) wait nodes --all --for=condition=Ready --timeout=90s
	$(KUBECTL) apply -f k8s/namespace.yaml
	@set -eu; \
	for svc in $(SERVICES); do \
		manifest="k8s/$$svc.yaml"; \
		image=$$(awk '$$1 == "image:" {print $$2; exit}' "$$manifest"); \
		echo "Deploying $$image"; \
		docker build -f "services/$$svc/Dockerfile" -t "$$image" .; \
		kind load docker-image "$$image" --name $(CLUSTER); \
		$(KUBECTL) apply -f "$$manifest"; \
		$(KUBECTL) rollout status "deployment/$$svc" --timeout=300s; \
	done

.PHONY: load
load:
	go run ./cmd/loadgen $(ARGS)

.PHONY: check coverage smoke doctor
check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go mod verify
	go vet ./...
	go build ./...
	go test -race -count=1 ./...

coverage:
	go test -covermode=atomic -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	go tool cover -html=coverage.out -o coverage.html

smoke:
	bash tests/smoke.sh kind-$(CLUSTER)

doctor:
	bash scripts/doctor.sh $(CLUSTER)

.PHONY: monitoring hubble-metrics chaos
monitoring hubble-metrics chaos:
	bash scripts/install.sh $@

.PHONY: k6
k6:
	bash tests/k6.sh kind-$(CLUSTER)

.PHONY: postgres
postgres:
	bash scripts/postgres.sh

.PHONY: cluster-up cilium autoscaling
cluster-up:
	bash scripts/cluster-up.sh

cilium:
	bash scripts/cluster-up.sh cilium

autoscaling:
	bash scripts/install.sh autoscaling

.PHONY: gitops
gitops:
	bash scripts/gitops.sh

.PHONY: verify-monitoring verify-charts database-recovery
verify-monitoring:
	bash scripts/verify-monitoring.sh live

verify-charts:
	bash scripts/verify-monitoring.sh static

database-recovery:
	python3 tests/database/outage.py

.PHONY: gateway experiment
gateway:
	kubectl --context kind-chaos-lab -n lab port-forward svc/gateway 8081:8080

experiment:
	bash scripts/experiment.sh "$$FAULT" --measure

.PHONY: cli
cli:
	go build -ldflags "-X main.buildRevision=$$(git rev-parse --verify HEAD 2>/dev/null)" -o ./bin/entropy ./cmd/entropy

.PHONY: install-k9s k9s k9s-readonly
install-k9s:
	bash scripts/install-k9s.sh

k9s: cli
	./bin/entropy tui

k9s-readonly: cli
	./bin/entropy tui --readonly

.PHONY: cluster-status cluster-down cluster-reset
cluster-status cluster-down cluster-reset: cli
	./bin/entropy cluster $(patsubst cluster-%,%,$@)
