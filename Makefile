SHELL := /bin/bash
export GOTOOLCHAIN := go1.27.3
# Match hack/dev-env.sh; callers may explicitly override cache locations.
BOOTC_CACHE_ROOT := $(if $(XDG_CACHE_HOME),$(XDG_CACHE_HOME),$(HOME)/.cache)/bootc-volume-populator
export GOPATH ?= $(BOOTC_CACHE_ROOT)/go
export GOMODCACHE ?= $(GOPATH)/pkg/mod
export GOCACHE ?= $(BOOTC_CACHE_ROOT)/go-build
GO_FILES := $(shell find api cmd internal -name '*.go' -type f)
.PHONY: fmt fmt-check vet lint generate generate-check build test test-prototype test-api test-integration helm-check helm-test test-credentials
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
lint: vet
	@output="$$(./hack/tools.sh goimports -l $(GO_FILES))" || exit $$?; test -z "$$output" || { printf '%s\n' "$$output"; exit 1; }
build:
	go build ./cmd/...
test: test-prototype
	./hack/test-format-gates.sh
	go test -race -count=1 ./...
test-prototype:
	./test/prototype/converter-harness.sh
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s test/prototype/story18 -p 'test_*.py'
test-api:
	./test/integration/api.sh
test-integration:
	./test/integration/run.sh
helm-check:
	./test/helm/render.sh
helm-test:
	./test/helm/lifecycle.sh

test-credentials:
	./test/integration/credentials.sh

# Explicit target acceptance; requires pinned values, fresh request/evidence and etl7 access.
.PHONY: test-story14
test-story14:
	./test/prototype/story14/run.sh

.PHONY: test-story15
test-story15:
	python3 test/prototype/story15/matrix.py --values "$${BOOTC_STORY15_VALUES:?}" --prefix "$${BOOTC_STORY15_PREFIX:?}" --evidence "$${BOOTC_STORY15_EVIDENCE:?}"

.PHONY: test-story113
test-story113:
	python3 test/prototype/story113/matrix.py --values "$${BOOTC_STORY113_VALUES:?}" --prefix "$${BOOTC_STORY113_PREFIX:?}" --evidence "$${BOOTC_STORY113_EVIDENCE:?}"

.PHONY: test-retries test-story16
test-retries:
	./test/integration/retries.sh
test-story16:
	python3 test/prototype/story16/retries.py --values "$${BOOTC_STORY16_VALUES:?}" --prefix "$${BOOTC_STORY16_PREFIX:?}" --evidence "$${BOOTC_STORY16_EVIDENCE:?}" --cases "$${BOOTC_STORY16_CASES:-block-immediate,filesystem-immediate,block-wffc,filesystem-wffc,interrupted-reset}"

.PHONY: test-cleanup test-story17
test-cleanup:
	./test/integration/cleanup.sh
test-story17:
	python3 test/prototype/story17/cleanup.py --values "$${BOOTC_STORY17_VALUES:?}" --vm-values "$${BOOTC_STORY17_VM_VALUES:?}" --prefix "$${BOOTC_STORY17_PREFIX:?}" --evidence "$${BOOTC_STORY17_EVIDENCE:?}"

.PHONY: test-diagnostics test-story18
test-diagnostics:
	./test/integration/diagnostics.sh
test-story18:
	python3 test/prototype/story18/diagnostics.py --values "$${BOOTC_STORY18_VALUES:?}" --vm-values "$${BOOTC_STORY18_VM_VALUES:?}" --prefix "$${BOOTC_STORY18_PREFIX:?}" --evidence "$${BOOTC_STORY18_EVIDENCE:?}"
