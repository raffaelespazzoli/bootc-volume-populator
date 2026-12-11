SHELL := /bin/bash
export GOTOOLCHAIN := go1.27.3
# Match hack/dev-env.sh; callers may explicitly override cache locations.
BOOTC_CACHE_ROOT := $(if $(XDG_CACHE_HOME),$(XDG_CACHE_HOME),$(HOME)/.cache)/bootc-volume-populator
export GOPATH ?= $(BOOTC_CACHE_ROOT)/go
export GOMODCACHE ?= $(GOPATH)/pkg/mod
export GOCACHE ?= $(BOOTC_CACHE_ROOT)/go-build
GO_FILES := $(shell find api cmd internal test -name '*.go' -type f)
.PHONY: fmt fmt-check vet lint generate generate-check build images test test-e2e helm-check
fmt:
	gofmt -w $(GO_FILES)
	./hack/tools.sh goimports -w $(GO_FILES)
fmt-check:
	@output="$$(gofmt -l $(GO_FILES))" || exit $$?; test -z "$$output" || { printf '%s\n' "$$output"; exit 1; }
	@output="$$(./hack/tools.sh goimports -l $(GO_FILES))" || exit $$?; test -z "$$output" || { printf '%s\n' "$$output"; exit 1; }
generate:
	./hack/tools.sh controller-gen object paths=./api/... crd rbac:roleName=bootc-volume-populator paths=./... output:crd:artifacts:config=config/crd/bases output:rbac:artifacts:config=config/rbac
	mkdir -p charts/bootc-volume-populator/crds
	cp config/crd/bases/*.yaml charts/bootc-volume-populator/crds/
generate-check:
	./hack/generate-check.sh
vet:
	go vet ./...
	go vet -tags e2e ./test/e2e/...
	go vet -tags helm ./test/helm/...
lint: vet
	@output="$$(./hack/tools.sh goimports -l $(GO_FILES))" || exit $$?; test -z "$$output" || { printf '%s\n' "$$output"; exit 1; }
build:
	go build ./cmd/...
# Product image: controller (multi-role Go binary). Converter workers use the
# public image-builder-cli pin with entrypoint from the chart ConfigMap.
# Fixture remains a kind-only test image under test/images/fixture.
CONTROLLER_IMAGE ?= localhost/bootc-volume-populator-controller:dev
CONTAINER_TOOL ?= podman
images: build
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/bootc-volume-populator ./cmd/bootc-volume-populator
	$(CONTAINER_TOOL) build --platform linux/amd64 -f Dockerfile -t "$(CONTROLLER_IMAGE)" .
test:
	./hack/test-format-gates.sh
	go test -race -count=1 ./...
# Kind integration suite (simulated fixture worker); select tests with E2E_RUN=<regexp>.
E2E_RUN ?= .
test-e2e:
	go test -tags e2e -count=1 -timeout 90m -v -run '$(E2E_RUN)' ./test/e2e/...
# Chart lint/render assertions; requires the helm CLI on PATH.
helm-check:
	go test -tags helm -count=1 ./test/helm/...
