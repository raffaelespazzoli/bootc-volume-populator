SHELL := /bin/bash
export GOTOOLCHAIN := go1.27.3
# Match hack/dev-env.sh; callers may explicitly override cache locations.
BOOTC_CACHE_ROOT := $(if $(XDG_CACHE_HOME),$(XDG_CACHE_HOME),$(HOME)/.cache)/bootc-volume-populator
export GOPATH ?= $(BOOTC_CACHE_ROOT)/go
export GOMODCACHE ?= $(GOPATH)/pkg/mod
export GOCACHE ?= $(BOOTC_CACHE_ROOT)/go-build
GO_FILES := $(shell find api cmd internal test -name '*.go' -type f)
.PHONY: fmt fmt-check vet lint generate generate-check build images test test-prototype test-api test-integration helm-check helm-test test-credentials test-e2e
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
lint: vet
	@output="$$(./hack/tools.sh goimports -l $(GO_FILES))" || exit $$?; test -z "$$output" || { printf '%s\n' "$$output"; exit 1; }
build:
	go build ./cmd/...
# Product image: controller (multi-role Go binary). Converter workers use the
# public image-builder-cli pin with entrypoint from the chart ConfigMap.
# Fixture remains a kind-only test image under test/images/fixture.
CONTROLLER_IMAGE ?= localhost/bootc-volume-populator-controller:dev
images: build
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/bootc-volume-populator ./cmd/bootc-volume-populator
	podman build -f Dockerfile -t "$(CONTROLLER_IMAGE)" .
test:
	./hack/test-format-gates.sh
	go test -race -count=1 ./...
test-prototype:
	./test/prototype/converter-harness.sh
test-api:
	./test/integration/api.sh
test-e2e:
	go test -tags e2e -count=1 -timeout 30m -v ./test/e2e/...
test-integration:
	./test/integration/run.sh
helm-check:
	./test/helm/render.sh
helm-test:
	./test/helm/lifecycle.sh

test-credentials:
	./test/integration/credentials.sh

.PHONY: test-retries test-cleanup test-diagnostics
test-retries:
	./test/integration/retries.sh
test-cleanup:
	./test/integration/cleanup.sh
test-diagnostics:
	./test/integration/diagnostics.sh
