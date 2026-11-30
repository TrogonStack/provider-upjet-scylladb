PROJECT_NAME := provider-upjet-scylladb
PROJECT_REPO := github.com/TrogonStack/$(PROJECT_NAME)

export TERRAFORM_VERSION := 1.5.7
export TERRAFORM_PROVIDER_SOURCE := trogonstack/scylladb
export TERRAFORM_PROVIDER_VERSION := 0.2.0
TERRAFORM_PROVIDER_COMMIT := $(shell cat upstream/REVISION)
PLATFORMS ?= linux_amd64 linux_arm64

-include build/makelib/common.mk
-include build/makelib/output.mk

GO_SUBDIRS := apis cmd config internal
GO_STATIC_PACKAGES := $(PROJECT_REPO)/cmd/provider
GO_LDFLAGS += -X $(PROJECT_REPO)/internal/version.Version=$(VERSION)
GOLANGCILINT_VERSION := 2.15.0
-include build/makelib/golang.mk

CROSSPLANE_CLI_VERSION := v2.5.0
USE_HELM := true
-include build/makelib/k8s_tools.mk

REGISTRY_ORGS :=
IMAGES := $(PROJECT_NAME)
-include build/makelib/imagelight.mk

# The generic publisher derives its registry basename from the build name; release.yaml
# owns the canonical Crossplane and package-native distribution mappings.
XPKG_REG_ORGS :=
XPKG_REG_ORGS_NO_PROMOTE :=
XPKGS := $(PROJECT_NAME)
-include build/makelib/xpkg.mk

xpkg.build.$(PROJECT_NAME): do.build.images

submodules:
	git submodule update --init --recursive

IMAGE_FILES := cluster/images/$(PROJECT_NAME)
TERRAFORM_TOOLS := $(CACHE_DIR)/terraform/$(TERRAFORM_VERSION)-$(TERRAFORM_PROVIDER_VERSION)-$(TERRAFORM_PROVIDER_COMMIT)
TERRAFORM_HOME := $(TERRAFORM_TOOLS)/$(SAFEHOST_PLATFORM)
TERRAFORM := $(TERRAFORM_HOME)/bin/terraform
TERRAFORM_SOURCE := $(ROOT_DIR)/upstream/terraform-provider-scylladb

verify-terraform-source:
	python3 hack/terraform-source.py verify

$(TERRAFORM_TOOLS)/%/.ready: Makefile hack/build-terraform.sh hack/terraform-SHA256SUMS hack/terraform-LICENSE $(IMAGE_FILES)/terraformrc.hcl upstream/REVISION upstream/SHA256SUMS | verify-terraform-source
	hack/build-terraform.sh "$(@D)" "$*" "$(TERRAFORM_SOURCE)"
	sed 's|/terraform/provider-mirror|$(@D)/provider-mirror|' $(IMAGE_FILES)/terraformrc.hcl > "$(@D)/terraformrc"
	touch "$@"

terraform-tools: $(TERRAFORM_HOME)/.ready

do.build.image.$(PROJECT_NAME): $(TERRAFORM_TOOLS)/$(PLATFORM)/.ready
export TERRAFORM_TOOLS

config/schema.json: terraform-tools
	@mkdir -p "$(WORK_DIR)"
	@set -eu; work=$$(mktemp -d "$(WORK_DIR)/schema.XXXXXX"); trap 'rm -rf "$$work"' EXIT; \
		printf '%s\n' '{"terraform":{"required_providers":{"scylladb":{"source":"$(TERRAFORM_PROVIDER_SOURCE)","version":"$(TERRAFORM_PROVIDER_VERSION)"}}}}' > "$$work/main.tf.json"; \
		export TF_CLI_CONFIG_FILE="$(TERRAFORM_HOME)/terraformrc"; \
		$(TERRAFORM) -chdir="$$work" init -input=false >/dev/null; \
		$(TERRAFORM) -chdir="$$work" providers schema -json > "$$work/schema.json"; \
		cp "$$work/schema.json" "$@"

GOIMPORTS := $(TOOLS_HOST_DIR)/goimports
export PATH := $(TOOLS_HOST_DIR):$(PATH)

$(GOIMPORTS): go.mod
	@mkdir -p "$(TOOLS_HOST_DIR)"
	GOOS=$(HOSTOS) GOARCH=$(SAFEHOSTARCH) go build -o "$@" golang.org/x/tools/cmd/goimports

generate.init: config/schema.json $(GOIMPORTS)

test-terraform-contract: terraform-tools
	TEST_TERRAFORM="$(TERRAFORM)" TF_CLI_CONFIG_FILE="$(TERRAFORM_HOME)/terraformrc" go test ./internal/clients -run '^TestTerraformWireContract$$' -count=1

test-runtime:
	hack/test-image.sh "$(BUILD_REGISTRY)/$(PROJECT_NAME)-$(ARCH)"

run: terraform-tools
	PATH="$(TERRAFORM_HOME)/bin:$$PATH" TF_CLI_CONFIG_FILE="$(TERRAFORM_HOME)/terraformrc" go run ./cmd/provider

.PHONY: test-terraform-contract test-runtime terraform-tools submodules verify-terraform-source config/schema.json run

E2E_ENGINE ?= scylla
E2E_AUTH_MODE ?= certificate

test-e2e: build $(KIND) $(KUBECTL) $(HELM) $(CROSSPLANE_CLI)
	KIND="$(KIND)" KUBECTL="$(KUBECTL)" HELM="$(HELM)" CROSSPLANE_CLI="$(CROSSPLANE_CLI)" \
		E2E_PACKAGE="$(XPKG_OUTPUT_DIR)/$(PLATFORM)/$(PROJECT_NAME)-$(VERSION).xpkg" \
		test/e2e/run.sh "$(E2E_ENGINE)" "$(E2E_AUTH_MODE)"

.PHONY: test-e2e

.PHONY: release-tools
release-tools: $(CROSSPLANE_CLI)
	@test -x "$(CROSSPLANE_CLI)" || { echo "Crossplane CLI is unavailable; run 'make submodules' and retry." >&2; exit 1; }

.PHONY: release-smoke
release-smoke: $(KIND) $(KUBECTL) $(HELM)
	KIND="$(KIND)" KUBECTL="$(KUBECTL)" HELM="$(HELM)" hack/release-smoke.sh "$(RELEASE_PACKAGE)" "$(RELEASE_VERSION)"

.PHONY: test-package-push
test-package-push: $(CROSSPLANE_CLI)
	python3 -B hack/release.py test-package-push "$(XPKG_OUTPUT_DIR)/$(PLATFORM)/$(PROJECT_NAME)-$(VERSION).xpkg" --crossplane "$(CROSSPLANE_CLI)"

export RELEASE_TAG

publish.artifacts: dispatch.release

.PHONY: dispatch.release
dispatch.release:
	python3 -B hack/release.py dispatch
