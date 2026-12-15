SERVICES := account-service ledger-service payment-service gateway
CLUSTER := chaos-lab
KUBECTL := kubectl --context kind-$(CLUSTER) --namespace lab

.PHONY: deploy
deploy:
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
