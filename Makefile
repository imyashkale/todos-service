IMAGE ?= todo
CONTAINER ?= todo
PORT ?= 8080

.PHONY: build up down logs

build:
	docker build -t $(IMAGE) .

up: build
	docker run -d --rm --name $(CONTAINER) -p $(PORT):8080 $(IMAGE)

down:
	-docker stop $(CONTAINER)

logs:
	docker logs -f $(CONTAINER)
