IMAGE ?= todo
CONTAINER ?= todo
PORT ?= 8080

.PHONY: build up down logs deploy

build:
	docker build -t $(IMAGE) .

up: build
	docker run -d --rm --name $(CONTAINER) -p $(PORT):8080 \
		-e OTEL_EXPORTER_OTLP_ENDPOINT -e OTEL_EXPORTER_OTLP_HEADERS $(IMAGE)

down:
	-docker stop $(CONTAINER)

logs:
	docker logs -f $(CONTAINER)

deploy: build
	minikube image load --overwrite $(IMAGE):latest
	kubectl --context minikube apply -f k8s.yaml
	kubectl --context minikube rollout restart deployment/todo
	kubectl --context minikube rollout status deployment/todo --timeout=90s
