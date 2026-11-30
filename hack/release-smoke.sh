#!/usr/bin/env bash
set -euo pipefail

package=${1:?expected an immutable public package reference}
version=${2:?expected its release version}
[[ "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || {
  echo 'Expected an unprefixed stable release version' >&2
  exit 2
}
[[ "$package" =~ ^xpkg\.upbound\.io/trogonstack/provider-upjet-scylladb@sha256:[a-f0-9]{64}$ ]] || {
  echo 'Expected the published Upbound package digest' >&2
  exit 2
}
cluster="provider-release-${GITHUB_RUN_ID:-$$}-${GITHUB_RUN_ATTEMPT:-1}"
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/provider-smoke.XXXXXX")
created=false
cleanup() {
  status=$?
  if [[ "$created" == true ]]; then "$KIND" delete cluster --name "$cluster"; fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT

if "$KIND" get clusters | grep -Fxq "$cluster"; then
  echo 'Refusing to reuse an existing test cluster' >&2
  exit 1
fi
"$KIND" create cluster --name "$cluster" --kubeconfig "$work/kubeconfig" --wait 120s
created=true
export KUBECONFIG="$work/kubeconfig"
"$HELM" upgrade --install crossplane crossplane --repo https://charts.crossplane.io/stable \
  --version 2.5.0 --namespace crossplane-system --create-namespace --wait --timeout 5m
"$KUBECTL" apply -f - <<YAML
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-upjet-scylladb
  labels:
    app.kubernetes.io/version: "$version"
spec:
  package: $package
YAML
"$KUBECTL" wait provider.pkg.crossplane.io/provider-upjet-scylladb --for=condition=Installed --timeout=3m
"$KUBECTL" wait provider.pkg.crossplane.io/provider-upjet-scylladb --for=condition=Healthy --timeout=5m
