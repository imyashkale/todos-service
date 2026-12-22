IMAGE ?= todo
CONTAINER ?= todo
PORT ?= 8080
ENV ?= dev

.PHONY: build up down logs deploy monitoring forward

build:
	docker build -t $(IMAGE) .

up: build
	docker run -d --rm --name $(CONTAINER) -p $(PORT):8080 \
		-e OTEL_EXPORTER_OTLP_ENDPOINT -e OTEL_EXPORTER_OTLP_HEADERS $(IMAGE)

down:
	-docker stop $(CONTAINER)

logs:
	docker logs -f $(CONTAINER)

# Install Loki, Prometheus and Grafana from the local charts, using values/*/value-$(ENV).yaml.
monitoring:
	helm --kube-context minikube upgrade --install loki charts/loki -f values/loki/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install prometheus charts/prometheus -f values/prometheus/value-$(ENV).yaml
	helm --kube-context minikube upgrade --install grafana charts/grafana -f values/grafana/value-$(ENV).yaml \
		--set-file dashboards.todo.todo.json=values/grafana/dashboards/todo.json

deploy: build monitoring
	minikube image load --overwrite $(IMAGE):latest
	helm --kube-context minikube upgrade --install todo charts/todo -f values/todo/value-$(ENV).yaml
	kubectl --context minikube rollout restart deployment/todo
	kubectl --context minikube rollout status deployment/todo --timeout=90s

# Forward the app, Loki, Prometheus and Grafana from minikube until Ctrl+C.
forward:
	@trap 'kill $$(jobs -p) 2>/dev/null' EXIT INT TERM; \
	kubectl --context minikube port-forward svc/todo $(PORT):8080 & \
	kubectl --context minikube port-forward svc/loki 3100:3100 & \
	kubectl --context minikube port-forward svc/prometheus-server 9090:9090 & \
	kubectl --context minikube port-forward svc/grafana 3000:3000 & \
	wait
