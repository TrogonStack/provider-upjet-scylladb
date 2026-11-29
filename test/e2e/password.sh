#!/usr/bin/env bash
set -euo pipefail
umask 077

: "${TEST_KUBECONFIG:?Set the disposable cluster kubeconfig}"
: "${TEST_NAMESPACE:?Set the test namespace}"
: "${CQL_CONTAINER:?Set the fixture container}"
: "${CQL_ENGINE:?Set the database engine}"
: "${CQL_AUTH_MODE:?Set the password authentication mode}"
: "${FIXTURE_DIR:?Set the private database fixture directory}"
: "${FIXTURE_SCRIPT:?Set the pinned fixture script}"
: "${PASSWORD_SECRET:?Set the credential Secret name}"
: "${TLS_SECRET:?Set the TLS Secret name}"
case $CQL_AUTH_MODE in password|password-mtls) ;; *) exit 2 ;; esac

root=$(cd "$(dirname "$0")/../.." && pwd)
work="$FIXTURE_DIR/../auth-check"
mkdir -m 700 "$work"
cp "$FIXTURE_DIR/auth/password" "$work/old-password"
python3 -c 'import secrets,sys; sys.stdout.write(secrets.token_hex(32))' > "$work/wrong-password"
role="rotation$(date +%s)${RANDOM}"
group=access.scylladb.m.crossplane.io
k=("${KUBECTL:-kubectl}" --kubeconfig "$TEST_KUBECONFIG" --namespace "$TEST_NAMESPACE")
cql=(docker exec "$CQL_CONTAINER" cqlsh --ssl --cqlshrc=/tmp/cql-provider-cqlshrc localhost 9142)
auth_keyspace=system
if [[ $CQL_ENGINE == cassandra ]]; then auth_keyspace=system_auth; fi

cql() { "${cql[@]}" -e "$1"; }

replace_secret() {
    local name=$1
    shift
    local version
    version=$("${k[@]}" get secret "$name" -o jsonpath='{.metadata.resourceVersion}')
    "${k[@]}" create secret generic "$name" "$@" --dry-run=client -o json \
        | python3 -c 'import json,sys; obj=json.load(sys.stdin); obj["metadata"]["resourceVersion"]=sys.argv[1]; json.dump(obj,sys.stdout)' "$version" \
        | "${k[@]}" replace -f -
}

replace_password() {
    replace_secret "$PASSWORD_SECRET" --from-file="username=$FIXTURE_DIR/auth/username" --from-file="password=$1"
}

replace_ca() {
    local ca=$1
    local files=(--from-file="ca.crt=$ca")
    if [[ $CQL_AUTH_MODE == password-mtls ]]; then
        files+=(--from-file="tls.crt=$FIXTURE_DIR/tls/client.crt" --from-file="tls.key=$FIXTURE_DIR/tls/client.key")
    fi
    replace_secret "$TLS_SECRET" "${files[@]}"
}

reconcile() {
    "${k[@]}" annotate "roles.$group/$role" "crossplane.io/reconcile-requested-at=$(date +%s)-${RANDOM}" --overwrite
}

role_login() {
    cql "SELECT JSON can_login FROM $auth_keyspace.roles WHERE role = '$role';" | python3 -c '
import json,re,sys
text=sys.stdin.read()
rows=[json.loads(line.strip()) for line in text.splitlines() if line.lstrip().startswith("{")]
if not rows and not re.search(r"\(\s*0\s+rows?\s*\)",text):
    raise SystemExit("CQL query failed to produce a recognizable result")
print(str(rows[0]["can_login"]).lower() if rows else "absent")
'
}

wait_role() {
    local expected=$1 actual attempt
    for ((attempt=0; attempt<90; attempt++)); do
        actual=$(role_login) || return 1
        if [[ $actual == "$expected" ]]; then return 0; fi
        sleep 2
    done
    echo 'Managed role did not reach the expected database state' >&2
    return 1
}

assert_reconciliation_blocked() {
    local attempt synced
    for ((attempt=0; attempt<3; attempt++)); do
        [[ $(role_login) == true ]] || { echo 'Invalid credentials repaired external drift' >&2; return 1; }
        synced=$("${k[@]}" get "roles.$group/$role" -o 'jsonpath={.status.conditions[?(@.type=="Synced")].status}')
        [[ $synced == False ]] || { echo 'Invalid credentials did not keep reconciliation failed' >&2; return 1; }
        sleep 2
    done
}

assert_no_leaks() {
    {
        "${k[@]}" get "roles.$group/$role" -o json
        while IFS= read -r pod; do
            "${k[@]}" --namespace crossplane-system logs "$pod" --all-containers --tail=500
        done < <("${k[@]}" --namespace crossplane-system get pods -o name | grep '^pod/provider-upjet-scylladb-')
    } | python3 -c '
from pathlib import Path
import sys
sys.path.insert(0,sys.argv[1])
from redact import redact
contents=sys.stdin.buffer.read()
try:
    cleaned=redact(contents,[Path(path) for path in sys.argv[2:]])
except (OSError,ValueError):
    raise SystemExit("Cannot verify credential non-disclosure") from None
if contents != cleaned:
    raise SystemExit("Credential appeared in resource status or provider logs")
' "$root/test/e2e" "$FIXTURE_DIR/auth" "$FIXTURE_DIR/tls" "$work"
}

cleanup() {
    local result=$?
    trap - EXIT
    set +e
    replace_password "$FIXTURE_DIR/auth/password" >/dev/null || result=1
    replace_ca "$FIXTURE_DIR/tls/ca.crt" >/dev/null || result=1
    "${k[@]}" delete "roles.$group/$role" --ignore-not-found --timeout=90s || result=1
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cat <<YAML | "${k[@]}" create -f -
apiVersion: $group/v1alpha1
kind: Role
metadata:
  name: $role
spec:
  providerConfigRef: {kind: ClusterProviderConfig, name: shared-database}
  forProvider: {canLogin: false, isSuperuser: false}
YAML
"${k[@]}" wait "roles.$group/$role" --for=condition=Ready --timeout=180s
wait_role false

replace_password "$work/wrong-password"
reconcile
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced=False --timeout=180s
cql "ALTER ROLE $role WITH LOGIN = true;"
reconcile
assert_reconciliation_blocked
assert_no_leaks
replace_password "$FIXTURE_DIR/auth/password"
reconcile
wait_role false
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced --timeout=180s

tls_version=$("${k[@]}" get secret "$TLS_SECRET" -o jsonpath='{.metadata.resourceVersion}')
"$FIXTURE_SCRIPT" rotate-password "$CQL_ENGINE" "$FIXTURE_DIR"
reconcile
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced=False --timeout=180s
cql "ALTER ROLE $role WITH LOGIN = true;"
reconcile
assert_reconciliation_blocked
replace_password "$FIXTURE_DIR/auth/password"
reconcile
wait_role false
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced --timeout=180s
[[ $("${k[@]}" get secret "$TLS_SECRET" -o jsonpath='{.metadata.resourceVersion}') == "$tls_version" ]]
assert_no_leaks

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=untrusted-test-ca \
    -keyout "$work/untrusted.key" -out "$work/untrusted.crt" 2>/dev/null
replace_ca "$work/untrusted.crt"
reconcile
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced=False --timeout=180s
cql "ALTER ROLE $role WITH LOGIN = true;"
reconcile
assert_reconciliation_blocked
replace_ca "$FIXTURE_DIR/tls/ca.crt"
reconcile
wait_role false
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced --timeout=180s
assert_no_leaks

"${k[@]}" delete "roles.$group/$role" --timeout=180s
wait_role absent
echo "Verified password failure recovery, Secret rotation, and CA verification for $CQL_ENGINE/$CQL_AUTH_MODE"
