FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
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
