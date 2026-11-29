#!/bin/sh
set -eu

schema=$(mktemp)
trap 'rm -f "$schema"' EXIT
docker run --rm -i --network none --entrypoint sh "$1" > "$schema" <<'CHECK'
set -eu
cd /tmp
printf '{"terraform":{"required_providers":{"scylladb":{"source":"%s","version":"%s"}}}}\n' \
    "$TERRAFORM_PROVIDER_SOURCE" "$TERRAFORM_PROVIDER_VERSION" > main.tf.json
terraform init -input=false >/dev/null
terraform providers schema -json
CHECK
cmp "$schema" config/schema.json
