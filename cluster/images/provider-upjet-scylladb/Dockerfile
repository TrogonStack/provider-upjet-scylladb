FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
ARG TERRAFORM_VERSION
ARG TERRAFORM_PROVIDER_SOURCE
ARG TERRAFORM_PROVIDER_VERSION
RUN apk add --no-cache ca-certificates
COPY terraform/bin/terraform /usr/local/bin/terraform
COPY terraform/provider-mirror /terraform/provider-mirror
COPY terraform/licenses /usr/share/licenses
COPY terraformrc.hcl /terraform/terraformrc
COPY bin/provider /usr/local/bin/provider
ENV TF_CLI_CONFIG_FILE=/terraform/terraformrc \
    TERRAFORM_VERSION=${TERRAFORM_VERSION} \
    TERRAFORM_PROVIDER_SOURCE=${TERRAFORM_PROVIDER_SOURCE} \
    TERRAFORM_PROVIDER_VERSION=${TERRAFORM_PROVIDER_VERSION}
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/provider"]
