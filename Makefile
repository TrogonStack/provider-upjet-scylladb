PROJECT_NAME := provider-upjet-scylladb
PROJECT_REPO := github.com/TrogonStack/$(PROJECT_NAME)

export TERRAFORM_VERSION := 1.5.7
export TERRAFORM_PROVIDER_SOURCE := retailnext/scylladb
export TERRAFORM_PROVIDER_VERSION := 0.1.5
export TERRAFORM_PROVIDER_COMMIT := 891a2c8e352b07c25f7fcc02a72143408a0ba654
export TERRAFORM_DOCS_PATH := docs/resources
PLATFORMS ?= linux_amd64 linux_arm64

-include build/makelib/common.mk
-include build/makelib/output.mk

GO_SUBDIRS := apis cmd config internal
GO_STATIC_PACKAGES := $(PROJECT_REPO)/cmd/provider
GO_LDFLAGS += -X $(PROJECT_REPO)/internal/version.Version=$(VERSION)
GOLANGCILINT_VERSION := 2.15.0
-include build/makelib/golang.mk

CROSSPLANE_CLI_VERSION := v2.5.0
-include build/makelib/k8s_tools.mk

REGISTRY_ORGS := ghcr.io/trogonstack
IMAGES := $(PROJECT_NAME)
-include build/makelib/imagelight.mk

XPKG_REG_ORGS := ghcr.io/trogonstack
XPKG_REG_ORGS_NO_PROMOTE := $(XPKG_REG_ORGS)
XPKGS := $(PROJECT_NAME)
-include build/makelib/xpkg.mk

xpkg.build.$(PROJECT_NAME): do.build.images

submodules:
	git submodule update --init --recursive

IMAGE_FILES := cluster/images/$(PROJECT_NAME)
TERRAFORM_TOOLS := $(CACHE_DIR)/terraform/$(TERRAFORM_VERSION)-$(TERRAFORM_PROVIDER_VERSION)
TERRAFORM_HOME := $(TERRAFORM_TOOLS)/$(SAFEHOST_PLATFORM)
TERRAFORM := $(TERRAFORM_HOME)/bin/terraform
DOWNSTREAM_PATCHES := $(sort $(wildcard $(ROOT_DIR)/patches/retailnext-scylladb-v$(TERRAFORM_PROVIDER_VERSION)*.patch))
DOCS_CHECKOUT := $(WORK_DIR)/$(TERRAFORM_PROVIDER_SOURCE)

pull-docs:
	@if [ ! -d "$(DOCS_CHECKOUT)/.git" ]; then \
		mkdir -p "$(dir $(DOCS_CHECKOUT))" && git clone --quiet --depth 1 --branch "v$(TERRAFORM_PROVIDER_VERSION)" https://github.com/retailnext/terraform-provider-scylladb "$(DOCS_CHECKOUT)"; \
	fi
	@if [ "$$(git -C "$(DOCS_CHECKOUT)" rev-parse HEAD)" != "$(TERRAFORM_PROVIDER_COMMIT)" ]; then \
		git -C "$(DOCS_CHECKOUT)" fetch --depth 1 origin "$(TERRAFORM_PROVIDER_COMMIT)" && git -C "$(DOCS_CHECKOUT)" checkout --detach "$(TERRAFORM_PROVIDER_COMMIT)"; \
	fi

$(TERRAFORM_TOOLS)/%/.ready: Makefile hack/build-terraform.sh hack/prepare-terraform-source.sh hack/terraform-SHA256SUMS hack/terraform-LICENSE $(IMAGE_FILES)/terraformrc.hcl $(DOWNSTREAM_PATCHES) | pull-docs
	hack/build-terraform.sh "$(@D)" "$*" "$(DOCS_CHECKOUT)" $(DOWNSTREAM_PATCHES)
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

generate.init: config/schema.json pull-docs $(GOIMPORTS)

test-terraform-permissions: pull-docs
	@set -eu; work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
		hack/prepare-terraform-source.sh "$$work" "$(DOCS_CHECKOUT)" $(DOWNSTREAM_PATCHES); \
		cd "$$work"; \
		GOOS=$(HOSTOS) GOARCH=$(SAFEHOSTARCH) go test -mod=readonly ./scylladb -run '^Test(CassandraAuthoritativePermissions|ApplyAuthoritativeGrant)$$' -count=1

test-runtime:
	hack/test-image.sh "$(BUILD_REGISTRY)/$(PROJECT_NAME)-$(ARCH)"

run: terraform-tools
	PATH="$(TERRAFORM_HOME)/bin:$$PATH" TF_CLI_CONFIG_FILE="$(TERRAFORM_HOME)/terraformrc" go run ./cmd/provider

.PHONY: test-terraform-permissions test-runtime terraform-tools submodules pull-docs config/schema.json run
