#!/usr/bin/env bash
# Run against a disposable database using an already configured namespaced provider.
set -euo pipefail

: "${KUBECONFIG:?Set KUBECONFIG to the test cluster}"
: "${NAMESPACE:?Set NAMESPACE to the ProviderConfig namespace}"
: "${PROVIDER_CONFIG:?Set PROVIDER_CONFIG to the namespaced ProviderConfig name}"
: "${KEYSPACE:?Set KEYSPACE to an existing test keyspace}"
: "${CQL_HOST:?Set CQL_HOST to the database host}"
: "${CQL_PORT:?Set CQL_PORT to the TLS port}"
: "${CQLSHRC:?Set CQLSHRC to the cqlsh TLS configuration file}"
[[ $KEYSPACE =~ ^[a-z][a-z0-9_]*$ ]] || { echo 'Expected a lowercase CQL keyspace name' >&2; exit 1; }

group=access.scylladb.m.crossplane.io
name="smoke$(date +%s)${RANDOM}"
k=(kubectl --namespace "$NAMESPACE")
cql=("${CQLSH:-cqlsh}" --cqlshrc="$CQLSHRC" --ssl "$CQL_HOST" "$CQL_PORT")

cleanup() {
    "${k[@]}" delete "grants.$group" "$name" --ignore-not-found --timeout=60s
    "${k[@]}" delete "roles.$group" "$name" --ignore-not-found --timeout=60s
}

has_privilege() {
    local result
    result=$("${cql[@]}" -e "LIST $1 ON KEYSPACE $KEYSPACE OF $name NORECURSIVE;") || return 1
    grep -Eq "[|][[:space:]]*$1[[:space:]]*$" <<<"$result"
}

cat <<YAML | "${k[@]}" create -f -
apiVersion: $group/v1alpha1
kind: Role
metadata:
  name: $name
spec:
  providerConfigRef: {kind: ProviderConfig, name: $PROVIDER_CONFIG}
  forProvider: {canLogin: false, isSuperuser: false}
YAML
trap cleanup EXIT
"${k[@]}" wait "roles.$group/$name" --for=condition=Ready --timeout=120s
cat <<YAML | "${k[@]}" create -f -
apiVersion: $group/v1alpha1
kind: Grant
metadata:
  name: $name
spec:
  providerConfigRef: {kind: ProviderConfig, name: $PROVIDER_CONFIG}
  forProvider:
    roleNameRef: {name: $name}
    resourceType: KEYSPACE
    keyspace: $KEYSPACE
    privilege: SELECT
YAML
"${k[@]}" wait "grants.$group/$name" --for=condition=Ready --timeout=120s
has_privilege SELECT
"${cql[@]}" -e "GRANT MODIFY ON KEYSPACE $KEYSPACE TO $name; REVOKE SELECT ON KEYSPACE $KEYSPACE FROM $name;"
"${k[@]}" annotate "grants.$group/$name" "crossplane.io/reconcile-requested-at=$(date +%s)" --overwrite
for ((attempt=0; attempt<60; attempt++)); do
    if has_privilege SELECT; then break; fi
    sleep 2
done
has_privilege SELECT
"${k[@]}" delete "grants.$group/$name" --timeout=120s
# Check the query succeeded before asserting that the managed privilege is absent.
remaining=$("${cql[@]}" -e "LIST ALL PERMISSIONS ON KEYSPACE $KEYSPACE OF $name NORECURSIVE;")
grep -Eq '[|][[:space:]]*MODIFY[[:space:]]*$' <<<"$remaining"
if grep -Eq '[|][[:space:]]*SELECT[[:space:]]*$' <<<"$remaining"; then
    echo 'Deleted Grant still present in CQL' >&2
    exit 1
fi
echo 'Verified creation, drift correction, and deletion of the individual grant'
