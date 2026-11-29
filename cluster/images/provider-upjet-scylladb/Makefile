include ../../../build/makelib/common.mk
include ../../../build/makelib/imagelight.mk

img.build:
	@set -eu; work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
		cp Dockerfile terraformrc.hcl "$$work"; \
		mkdir -p "$$work/bin" "$$work/terraform"; \
		cp "$(OUTPUT_DIR)/bin/$(PLATFORM)/provider" "$$work/bin/provider"; \
		for part in bin provider-mirror licenses; do cp -R "$(TERRAFORM_TOOLS)/$(PLATFORM)/$$part" "$$work/terraform/"; done; \
		docker buildx build --load --platform "$(IMAGE_PLATFORMS)" \
			--build-arg "TERRAFORM_VERSION=$(TERRAFORM_VERSION)" \
			--build-arg "TERRAFORM_PROVIDER_SOURCE=$(TERRAFORM_PROVIDER_SOURCE)" \
			--build-arg "TERRAFORM_PROVIDER_VERSION=$(TERRAFORM_PROVIDER_VERSION)" \
			--tag "$(IMAGE)" "$$work"

# The runtime image ships inside the Crossplane package.
img.publish img.promote:
	@:
