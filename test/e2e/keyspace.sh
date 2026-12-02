#!/usr/bin/env bash
set -euo pipefail

scope=${1:?expected namespaced or cluster}
: "${TEST_KUBECONFIG:?Set the disposable cluster kubeconfig}"
: "${TEST_NAMESPACE:?Set the test namespace}"
: "${PROVIDER_CONFIG:?Set the provider configuration name}"
: "${CQL_CONTAINER:?Set the fixture container}"
: "${CQL_ENGINE:?Set the database engine}"
k=("${KUBECTL:-kubectl}" --kubeconfig "$TEST_KUBECONFIG")
case $scope in
    namespaced)
        group=schema.scylladb.m.crossplane.io
        provider_ref="kind: ProviderConfig, name: $PROVIDER_CONFIG"
        k+=(--namespace "$TEST_NAMESPACE")
        ;;
    cluster)
        group=schema.scylladb.crossplane.io
        provider_ref="name: $PROVIDER_CONFIG"
        ;;
    *) exit 2 ;;
esac
tablets=""
if [[ $CQL_ENGINE == scylla ]]; then tablets='    tablets: {enabled: false}'; fi
cql=(docker exec "$CQL_CONTAINER" cqlsh --ssl --cqlshrc=/tmp/cql-provider-cqlshrc)
if [[ $CQL_ENGINE == cassandra && ${CQL_AUTH_MODE:-certificate} == certificate ]]; then cql+=(-u certificate -p ignored); fi
cql+=(localhost 9142)
name="keyspace${scope}$(date +%s)${RANDOM}"
orphan="${name}orphan"

state() {
    "${cql[@]}" -e "SELECT JSON durable_writes FROM system_schema.keyspaces WHERE keyspace_name = '$1';" | python3 -c '
import json,re,sys
text=sys.stdin.read()
rows=[json.loads(line.strip()) for line in text.splitlines() if line.lstrip().startswith("{")]
if not rows and not re.search(r"\(\s*0\s+rows?\s*\)",text):
    raise SystemExit("Keyspace query did not return a recognizable result")
print(str(rows[0]["durable_writes"]).lower() if rows else "absent")
'
}

wait_state() {
    local keyspace=$1 expected=$2 attempt
    for ((attempt=0; attempt<90; attempt++)); do
        if [[ $(state "$keyspace") == "$expected" ]]; then return 0; fi
        sleep 2
    done
    echo 'Keyspace did not reach the expected database state' >&2
    return 1
}

create() {
    local keyspace=$1 policies=$2 protection=""
    if [[ ${3:-} == false ]]; then protection='    deletionProtection: false'; fi
    cat <<YAML | "${k[@]}" create -f -
apiVersion: $group/v1alpha1
kind: Keyspace
metadata:
  name: $keyspace
  annotations:
    crossplane.io/external-name: $keyspace
spec:
  providerConfigRef: {$provider_ref}
  managementPolicies: $policies
  forProvider:
    replication:
      class: SimpleStrategy
      replicationFactor: 1
$protection
$tablets
YAML
}

cleanup() {
    local result=$?
    trap - EXIT
    set +e
    for keyspace in "$name" "$orphan"; do
        "${k[@]}" patch "keyspaces.$group/$keyspace" --type=merge -p '{"spec":{"managementPolicies":["Observe"]}}' >/dev/null 2>&1 || true
        "${k[@]}" delete "keyspaces.$group/$keyspace" --ignore-not-found --timeout=90s >/dev/null || result=1
        "${cql[@]}" -e "DROP KEYSPACE IF EXISTS $keyspace;" >/dev/null || result=1
    done
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

create "$name" '["*"]'
"${k[@]}" wait "keyspaces.$group/$name" --for=condition=Ready --timeout=180s
wait_state "$name" true
"${k[@]}" patch "keyspaces.$group/$name" --type=merge -p '{"spec":{"forProvider":{"durableWrites":false}}}' >/dev/null
wait_state "$name" false
"${cql[@]}" -e "ALTER KEYSPACE $name WITH durable_writes = true;" >/dev/null
"${k[@]}" annotate "keyspaces.$group/$name" "crossplane.io/reconcile-requested-at=$(date +%s)-${RANDOM}" --overwrite >/dev/null
wait_state "$name" false

"${k[@]}" delete "keyspaces.$group/$name" --wait=false >/dev/null
"${k[@]}" wait "keyspaces.$group/$name" --for=condition=Synced=False --timeout=180s
[[ $(state "$name") == false ]] || { echo 'Deletion protection did not preserve the keyspace' >&2; exit 1; }
"${k[@]}" patch "keyspaces.$group/$name" --type=merge -p '{"spec":{"managementPolicies":["Observe"]}}' >/dev/null
"${k[@]}" wait "keyspaces.$group/$name" --for=delete --timeout=180s
[[ $(state "$name") == false ]] || { echo 'Orphaning the protected keyspace removed its database schema' >&2; exit 1; }
create "$name" '["*"]' false
"${k[@]}" wait "keyspaces.$group/$name" --for=condition=Ready --timeout=180s
"${k[@]}" wait "keyspaces.$group/$name" --for=jsonpath='{.status.atProvider.deletionProtection}'=false --timeout=180s
"${k[@]}" delete "keyspaces.$group/$name" --timeout=180s >/dev/null
wait_state "$name" absent

create "$orphan" '["Observe", "Create", "Update", "LateInitialize"]'
"${k[@]}" wait "keyspaces.$group/$orphan" --for=condition=Ready --timeout=180s
wait_state "$orphan" true
"${k[@]}" delete "keyspaces.$group/$orphan" --timeout=180s >/dev/null
[[ $(state "$orphan") == true ]] || { echo 'A management policy without Delete removed the keyspace' >&2; exit 1; }
echo "Verified Keyspace creation, update, drift repair and both deletion guards for $CQL_ENGINE/$scope"
