#!/usr/bin/env bash
set -euo pipefail

scope=${1:?expected namespaced or cluster}
: "${TEST_KUBECONFIG:?Set TEST_KUBECONFIG to the disposable cluster kubeconfig}"
: "${TEST_NAMESPACE:?Set TEST_NAMESPACE to the test namespace}"
: "${PROVIDER_CONFIG:?Set PROVIDER_CONFIG to the test ProviderConfig}"
: "${KEYSPACE:?Set KEYSPACE to a disposable existing keyspace}"
: "${CQL_CONTAINER:?Set CQL_CONTAINER to the database fixture container}"
: "${CQL_ENGINE:?Set CQL_ENGINE to cassandra or scylla}"
[[ $KEYSPACE =~ ^[a-z][a-z0-9_]*$ ]] || { echo 'Expected a lowercase CQL keyspace name' >&2; exit 1; }

k=("${KUBECTL:-kubectl}" --kubeconfig "$TEST_KUBECONFIG")
case $scope in
    namespaced)
        group=access.scylladb.m.crossplane.io
        provider_ref="kind: ProviderConfig, name: $PROVIDER_CONFIG"
        k+=(--namespace "$TEST_NAMESPACE")
        ;;
    cluster)
        group=access.scylladb.crossplane.io
        provider_ref="name: $PROVIDER_CONFIG"
        ;;
    *) echo "Unknown resource scope: $scope" >&2; exit 2 ;;
esac

cql_command=(docker exec "$CQL_CONTAINER" cqlsh --ssl --cqlshrc=/tmp/cql-provider-cqlshrc)
case $CQL_ENGINE in
    cassandra) auth_keyspace=system_auth; cql_command+=(-u certificate -p ignored) ;;
    scylla) auth_keyspace=system ;;
    *) echo "Unknown database engine: $CQL_ENGINE" >&2; exit 2 ;;
esac
cql_command+=(localhost 9142)

run="e2e${scope}$(date +%s)${RANDOM}"
role="${run}role"
extra_role="${run}extra"
owned_keyspace="${run}ks"
label="crossplane-cql-e2e=$run"

cql() { "${cql_command[@]}" -e "$1"; }

json_rows() {
    cql "$1" | python3 -c '
import json,re,sys
text=sys.stdin.read()
rows=[json.loads(line.strip()) for line in text.splitlines() if line.lstrip().startswith("{")]
if not rows and not re.search(r"\(\s*0\s+rows?\s*\)", text):
    raise SystemExit("CQL query did not return a recognizable result")
print(json.dumps(rows))
'
}

permissions() {
    local rows
    rows=$(json_rows "SELECT JSON permissions FROM $auth_keyspace.role_permissions WHERE role = '$1' AND resource = '$2';") || return 1
    python3 -c 'import json,sys; rows=json.load(sys.stdin); print(" ".join(sorted(rows[0].get("permissions") or [])) if rows else "")' <<<"$rows"
}

wait_permissions() {
    local role_name=$1 resource=$2 expected=$3 actual attempt
    for ((attempt=0; attempt<120; attempt++)); do
        actual=$(permissions "$role_name" "$resource") || return 1
        if [[ $actual == "$expected" ]]; then return 0; fi
        sleep 2
    done
    echo "Expected [$expected] for $role_name on $resource, got [$actual]" >&2
    return 1
}

wait_role() {
    local expected=$1 rows actual attempt
    for ((attempt=0; attempt<120; attempt++)); do
        rows=$(json_rows "SELECT JSON can_login, is_superuser FROM $auth_keyspace.roles WHERE role = '$role';") || return 1
        actual=$(python3 -c 'import json,sys; rows=json.load(sys.stdin); print(str(rows[0]["can_login"]).lower()+" "+str(rows[0]["is_superuser"]).lower() if rows else "absent")' <<<"$rows")
        if [[ $actual == "$expected" ]]; then return 0; fi
        sleep 2
    done
    echo "Expected role $role state [$expected], got [$actual]" >&2
    return 1
}

create_resource() {
    local kind=$1 name=$2 external_name=$3 parameters=$4
    {
        cat <<YAML
apiVersion: $group/v1alpha1
kind: $kind
metadata:
  name: $name
  labels:
    crossplane-cql-e2e: $run
YAML
        if [[ -n $external_name ]]; then
            printf '  annotations:\n    crossplane.io/external-name: "%s"\n' "$external_name"
        fi
        cat <<YAML
spec:
  providerConfigRef: {$provider_ref}
  forProvider:
$parameters
YAML
    } | "${k[@]}" create -f -
}

request_reconcile() {
    "${k[@]}" annotate "$1.$group/$2" "crossplane.io/reconcile-requested-at=$(date +%s)-${RANDOM}" --overwrite
}

cleanup() {
    local result=$?
    trap - EXIT
    set +e
    if (( result != 0 )); then
        echo "Lifecycle failed for $CQL_ENGINE/$scope; managed resource conditions:" >&2
        "${k[@]}" get "roles.$group,grants.$group,keyspacegrants.$group,tablegrants.$group" --selector "$label" \
            -o 'jsonpath={range .items[*]}{.kind}{" "}{.metadata.name}{": "}{.status.conditions}{"\n"}{end}' >&2
    fi
    "${k[@]}" delete "grants.$group,tablegrants.$group,keyspacegrants.$group" --selector "$label" --ignore-not-found --timeout=90s || result=1
    "${k[@]}" delete "roles.$group" --selector "$label" --ignore-not-found --timeout=90s || result=1
    cql "DROP ROLE IF EXISTS $extra_role;" >/dev/null || result=1
    cql "DROP KEYSPACE IF EXISTS $owned_keyspace;" >/dev/null || result=1
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

create_resource Role "$role" "$role" '    canLogin: false
    isSuperuser: false'
"${k[@]}" wait "roles.$group/$role" --for=condition=Ready --timeout=180s
wait_role 'false false'
cql "ALTER ROLE $role WITH LOGIN = true;"
request_reconcile roles "$role"
wait_role 'false false'

grant="${run}grant"
create_resource Grant "$grant" '' "    roleNameRef: {name: $role}
    resourceType: KEYSPACE
    keyspace: $KEYSPACE
    privilege: SELECT"
"${k[@]}" wait "grants.$group/$grant" --for=condition=Ready --timeout=180s
wait_permissions "$role" "data/$KEYSPACE" SELECT
cql "GRANT MODIFY ON KEYSPACE $KEYSPACE TO $role;"
cql "REVOKE SELECT ON KEYSPACE $KEYSPACE FROM $role;"
request_reconcile grants "$grant"
wait_permissions "$role" "data/$KEYSPACE" 'MODIFY SELECT'
"${k[@]}" delete "grants.$group/$grant" --timeout=180s
wait_permissions "$role" "data/$KEYSPACE" MODIFY

cql "CREATE ROLE $extra_role WITH LOGIN = false AND SUPERUSER = false;"
cql "CREATE KEYSPACE $owned_keyspace WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1};"
cql "CREATE TABLE $owned_keyspace.items (id int PRIMARY KEY);"

for target in keyspace table; do
    if [[ $target == keyspace ]]; then
        kind=KeyspaceGrants
        resource_type=keyspacegrants
        resource="data/$owned_keyspace"
        clause="KEYSPACE $owned_keyspace"
        external_name=$owned_keyspace
        parameters="    grant:
      - roleRef: {name: $role}
        privileges: [SELECT]"
    else
        kind=TableGrants
        resource_type=tablegrants
        resource="data/$owned_keyspace/items"
        clause="TABLE $owned_keyspace.items"
        external_name=items
        parameters="    keyspace: $owned_keyspace
    grant:
      - roleRef: {name: $role}
        privileges: [SELECT]"
    fi
    name="${run}${target}"
    cql "GRANT MODIFY ON $clause TO $role;"
    cql "GRANT SELECT ON $clause TO $extra_role;"
    create_resource "$kind" "$name" "$external_name" "$parameters"
    "${k[@]}" wait "$resource_type.$group/$name" --for=condition=Ready --timeout=180s
    wait_permissions "$role" "$resource" SELECT
    wait_permissions "$extra_role" "$resource" ''
    cql "GRANT MODIFY ON $clause TO $role;"
    cql "REVOKE SELECT ON $clause FROM $role;"
    cql "GRANT MODIFY ON $clause TO $extra_role;"
    request_reconcile "$resource_type" "$name"
    wait_permissions "$role" "$resource" SELECT
    wait_permissions "$extra_role" "$resource" ''
    "${k[@]}" delete "$resource_type.$group/$name" --timeout=180s
    wait_permissions "$role" "$resource" ''
    wait_permissions "$extra_role" "$resource" ''
    if [[ $target == keyspace ]]; then
        backing=$(json_rows "SELECT JSON keyspace_name FROM system_schema.keyspaces WHERE keyspace_name = '$owned_keyspace';")
        python3 -c 'import json,sys; assert json.load(sys.stdin)==[{"keyspace_name":sys.argv[1]}], "Backing keyspace was deleted"' "$owned_keyspace" <<<"$backing"
    else
        backing=$(json_rows "SELECT JSON keyspace_name, table_name FROM system_schema.tables WHERE keyspace_name = '$owned_keyspace' AND table_name = 'items';")
        python3 -c 'import json,sys; assert json.load(sys.stdin)==[{"keyspace_name":sys.argv[1],"table_name":"items"}], "Backing table was deleted"' "$owned_keyspace" <<<"$backing"
    fi
done

"${k[@]}" delete "roles.$group/$role" --timeout=180s
wait_role absent
echo "Verified Role, Grant, KeyspaceGrants and TableGrants lifecycle and drift repair for $CQL_ENGINE/$scope"
