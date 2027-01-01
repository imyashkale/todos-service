IMAGE ?= todo
CONTAINER ?= todo
PORT ?= 8080
ENV ?= dev

# Everything that ends up in the image. Add new embedded files here.
SOURCES := Dockerfile .dockerignore go.mod go.sum index.html $(filter-out %_test.go,$(wildcard *.go))
# Changes only when the sources do, so deploy can tell if minikube already has the image.
TAG := $(shell shasum -a 256 $(SOURCES) | shasum -a 256 | cut -c1-12)

.PHONY: build up down logs deploy app monitoring uninstall uninstall-app uninstall-monitoring forward

build:
	docker build -t $(IMAGE) .

up: build
	docker run -d --rm --name $(CONTAINER) -p $(PORT):8080 \
		-e OTEL_EXPORTER_OTLP_ENDPOINT -e OTEL_EXPORTER_OTLP_HEADERS $(IMAGE)

down:
		-docker stop $(CONTAINER)

logs:
	docker logs -f $(CONTAINER)

# Install metrics-server, Loki, Tempo, Prometheus and Grafana from the local charts, using values/*/value-$(ENV).yaml.
# metrics-server gives "kubectl top" and HPAs their CPU and memory figures.
monitoring:
	helm --kube-context minikube upgrade --install metrics-server charts/metrics-server -n kube-system \
		-f values/metrics-server/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install loki charts/loki -f values/loki/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install tempo charts/tempo -f values/tempo/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install prometheus charts/prometheus -f values/prometheus/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install grafana charts/grafana -f values/grafana/value-$(ENV).yaml \
		--set-file dashboards.todo.todo.json=values/grafana/dashboards/todo.json

# Deploy everything: the monitoring stack and the todo app.
deploy: monitoring app

# Deploy only the todo app.
# Build and load the image only if minikube does not have one for the current sources.
app:
	@if minikube image ls | grep -q '/$(IMAGE):$(TAG)$$'; then \
		echo "Image $(IMAGE):$(TAG) is up to date, skipping build"; \
	else \
		docker build -t $(IMAGE):$(TAG) . && minikube image load $(IMAGE):$(TAG); \
	fi
	helm --kube-context minikube upgrade --install todo charts/todo -f values/todo/value-$(ENV).yaml \
		--set image=$(IMAGE):$(TAG)
	kubectl --context minikube -n todo rollout status deployment/todo --timeout=90s

# Uninstall everything: the todo app and the monitoring stack.
uninstall: uninstall-app uninstall-monitoring

# Uninstall only the todo app, including its namespace.
uninstall-app:
	helm --kube-context minikube uninstall todo --ignore-not-found

# Uninstall only the monitoring stack. Releases that are not installed are skipped.
uninstall-monitoring:
	helm --kube-context minikube uninstall grafana prometheus tempo loki --ignore-not-found
	helm --kube-context minikube uninstall metrics-server -n kube-system --ignore-not-found

# Forward the app, Loki, Tempo, Prometheus and Grafana from minikube until Ctrl+C.
# Service names in the table are clickable in terminals that support OSC 8 links.
forward:
	@row() { printf '| \033]8;;%s\033\\%s\033]8;;\033\\%*s | %-21s |\n' "$$2" "$$1" $$((11 - $${#1})) '' "$$2"; }; \
	printf '| %-11s | %-21s |\n' Service URL; \
	echo '| ----------- | --------------------- |'; \
	row 'Todo app' http://localhost:$(PORT); \
	row Grafana http://localhost:3000; \
	row Prometheus http://localhost:9090; \
	row 'Loki (API)' http://localhost:3100; \
	row 'Tempo (API)' http://localhost:3200; \
	echo 'Press Ctrl+C to stop.'; \
	trap 'kill $$(jobs -p) 2>/dev/null' EXIT INT TERM; \
	kubectl --context minikube -n todo port-forward svc/todo $(PORT):8080 >/dev/null & \
	kubectl --context minikube port-forward svc/loki 3100:3100 >/dev/null & \
	kubectl --context minikube port-forward svc/tempo 3200:3200 >/dev/null & \
	kubectl --context minikube port-forward svc/prometheus-server 9090:9090 >/dev/null & \
	kubectl --context minikube port-forward svc/grafana 3000:3000 >/dev/null & \
	wait
