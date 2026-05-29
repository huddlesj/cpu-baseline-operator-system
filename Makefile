VERSION ?= 0.1.0
IMAGE ?= quay.io/redhat/cpu-baseline-operator:v$(VERSION)
BUNDLE_IMG ?= quay.io/redhat/cpu-baseline-operator-bundle:v$(VERSION)
CATALOG_IMG ?= quay.io/redhat/cpu-baseline-operator-catalog:v$(VERSION)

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

.PHONY: podman-build
podman-build:
	podman build -t $(IMAGE) .

.PHONY: podman-push
podman-push:
	podman push $(IMAGE)

.PHONY: bundle
bundle:
	cp config/crd/bases/virt.redhat.com_cpubaselinepolicies.yaml bundle/manifests/virt.redhat.com_cpubaselinepolicies.yaml

.PHONY: bundle-build
bundle-build: bundle
	podman build -f bundle.Dockerfile -t $(BUNDLE_IMG) .

.PHONY: bundle-push
bundle-push:
	podman push $(BUNDLE_IMG)

.PHONY: catalog-build
catalog-build:
	podman build -f catalog.Dockerfile -t $(CATALOG_IMG) .

.PHONY: catalog-push
catalog-push:
	podman push $(CATALOG_IMG)

.PHONY: install
install:
	kubectl apply -f config/crd/bases

.PHONY: deploy
deploy:
	kubectl apply -f config/rbac
	kubectl apply -f config/manager
