IMAGE ?= todo
CONTAINER ?= todo
PORT ?= 8080

# The Kubernetes targets always use this minikube profile, whatever the current context is.
MINIKUBE_PROFILE ?= minikube
TODO_CHART ?= ../helmcharts/todo
HELM = helm --kube-context $(MINIKUBE_PROFILE)
KUBECTL = kubectl --context $(MINIKUBE_PROFILE)

.PHONY: build up down logs observability-up observability-down deploy grafana

build:
	docker build -t $(IMAGE) .

up: build
	docker run -d --rm --name $(CONTAINER) -p $(PORT):8080 \
		-e OTEL_EXPORTER_OTLP_ENDPOINT \
		-e OTEL_EXPORTER_OTLP_LOGS_ENDPOINT \
		-e OTEL_EXPORTER_OTLP_HEADERS \
		$(IMAGE)

down:
	-docker stop $(CONTAINER)

logs:
	docker logs -f $(CONTAINER)

observability-up:
	$(HELM) upgrade --install prometheus prometheus-community/prometheus --version 31.3.1 \
		-n monitoring --create-namespace -f observability/prometheus-values.yaml --wait --timeout 10m
	$(HELM) upgrade --install loki grafana-community/loki --version 22.6.0 \
		-n monitoring -f observability/loki-values.yaml --wait --timeout 10m
	$(HELM) upgrade --install grafana grafana-community/grafana --version 15.5.1 \
		-n monitoring -f observability/grafana-values.yaml \
		--set-file dashboards.default.todo.json=observability/dashboards/todo.json \
		--wait --timeout 10m

observability-down:
	-$(HELM) uninstall grafana loki prometheus -n monitoring

# The restart picks up a rebuilt image that kept the same tag.
deploy: build
	minikube -p $(MINIKUBE_PROFILE) image load todo:latest
	$(HELM) upgrade --install todo $(TODO_CHART) -n default -f observability/todo-values.yaml
	$(KUBECTL) rollout restart deployment/todo -n default
	$(KUBECTL) rollout status deployment/todo -n default --timeout 2m

grafana:
	@echo "http://localhost:3000  user: admin  password: $$($(KUBECTL) get secret grafana -n monitoring -o jsonpath='{.data.admin-password}' | base64 -d)"
	$(KUBECTL) port-forward -n monitoring svc/grafana 3000:80
