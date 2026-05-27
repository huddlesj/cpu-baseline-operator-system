IMAGE ?= quay.io/jk308/cpu-baseline-operator:latest

.PHONY: test
test:
	go test ./...

.PHONY: build
build:
	go build -o bin/manager ./cmd/manager

.PHONY: docker-build
docker-build:
	docker build -t $(IMAGE) .

.PHONY: docker-push
docker-push:
	docker push $(IMAGE)

.PHONY: install
install:
	kubectl apply -f config/crd/bases

.PHONY: deploy
deploy:
	kubectl apply -f config/rbac
	kubectl apply -f config/manager
