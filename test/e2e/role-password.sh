#!/usr/bin/env bash
set -euo pipefail
umask 077

scope=${1:?expected namespaced or cluster}
purpose=${2:-application}
case $purpose in application|administrator) ;; *) exit 2 ;; esac
: "${TEST_KUBECONFIG:?Set the disposable cluster kubeconfig}"
: "${TEST_NAMESPACE:?Set the test namespace}"
: "${PROVIDER_CONFIG:?Set the provider configuration name}"
: "${CQL_CONTAINER:?Set the fixture container}"
: "${CQL_AUTH_MODE:?Set the authentication mode}"
: "${CQL_ENGINE:?Set the database engine}"
: "${FIXTURE_DIR:?Set the private fixture directory}"
case $CQL_AUTH_MODE in password|password-mtls) ;; *) exit 2 ;; esac

k=("${KUBECTL:-kubectl}" --kubeconfig "$TEST_KUBECONFIG")
case $scope in
    namespaced)
        group=access.scylladb.m.crossplane.io
        provider_ref="kind: ProviderConfig, name: $PROVIDER_CONFIG"
        password_ref="name: desired-password, key: password"
        output_ref="name: confirmed-password"
        k+=(--namespace "$TEST_NAMESPACE")
        ;;
    cluster)
        group=access.scylladb.crossplane.io
        provider_ref="name: $PROVIDER_CONFIG"
        password_ref="name: desired-password, namespace: $TEST_NAMESPACE, key: password"
        output_ref="name: confirmed-password, namespace: $TEST_NAMESPACE"
        ;;
    *) exit 2 ;;
esac

work="$FIXTURE_DIR/../managed-passwords/$scope-$purpose"
mkdir -p "$work"
chmod 700 "$work"
role="password${scope}${purpose}$(date +%s)${RANDOM}"
remote="/tmp/cql-managed-$role"
deployment=""
owned_config=""
superuser=false
policies='["*"]'
if [[ $purpose == administrator ]]; then
    superuser=true
    policies='["Observe", "Create", "Update", "LateInitialize"]'
fi
cql=(docker exec "$CQL_CONTAINER" cqlsh --ssl --cqlshrc=/tmp/cql-provider-cqlshrc localhost 9142)

python3 - "$work" "$role" "$superuser" <<'PYTHON'
from pathlib import Path
import secrets,sys
directory,role=Path(sys.argv[1]),sys.argv[2]
for name in ('original','first','second','third','recovery'):
    (directory/(name+'-password')).write_text(secrets.token_hex(24)+"'${literal}")
(directory/'username').write_text(role)
password=(directory/'original-password').read_text().replace("'","''")
(directory/'create-role.cql').write_text(f"CREATE ROLE {role} WITH LOGIN = true AND SUPERUSER = {sys.argv[3]} AND PASSWORD = '{password}';\n")
PYTHON

copy_private() {
    local owner group
    owner=$(docker exec "$CQL_CONTAINER" id -u)
    group=$(docker exec "$CQL_CONTAINER" id -g)
    python3 - "$1" "$2" "$owner" "$group" <<'PYTHON' | docker cp -a - "$CQL_CONTAINER:/"
from pathlib import Path
import sys,tarfile
source=Path(sys.argv[1])
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|') as archive:
    entry=archive.gettarinfo(str(source),arcname=sys.argv[2].lstrip('/'))
    entry.uid,entry.gid=int(sys.argv[3]),int(sys.argv[4])
    entry.uname=entry.gname=''
    entry.mode=0o600
    with source.open('rb') as contents:
        archive.addfile(entry,contents)
PYTHON
}

copy_private "$work/create-role.cql" "$remote-create.cql"
if ! "${cql[@]}" -f "$remote-create.cql" >/dev/null 2>&1; then
    echo 'Cannot create the disposable role for password adoption' >&2
    exit 1
fi

replace_desired() {
    "${k[@]}" --namespace "$TEST_NAMESPACE" create secret generic desired-password --from-file="password=$1" --dry-run=client -o yaml \
        | "${k[@]}" --namespace "$TEST_NAMESPACE" apply --server-side --field-manager=cql-e2e-passwords -f - >/dev/null
}

restart_with_desired() {
    deployment=$(python3 "$(dirname "$0")/runtime-deployment.py" "${KUBECTL:-kubectl}" "$TEST_KUBECONFIG")
    [[ -n $deployment && $deployment != *$'\n'* ]] || { echo 'Expected exactly one owned provider deployment' >&2; return 1; }
    "${k[@]}" patch deploymentruntimeconfigs.pkg.crossplane.io/cql-e2e --type=merge -p '{"spec":{"deploymentTemplate":{"spec":{"replicas":0}}}}' >/dev/null
    "${k[@]}" --namespace crossplane-system wait "$deployment" --for=jsonpath='{.spec.replicas}'=0 --timeout=120s
    "${k[@]}" --namespace crossplane-system wait pods -l pkg.crossplane.io/provider=provider-upjet-scylladb --for=delete --timeout=120s
    if [[ ${2:-} == drop-confirmed ]]; then
        "${k[@]}" --namespace "$TEST_NAMESPACE" delete secret confirmed-password >/dev/null
    fi
    replace_desired "$1"
    "${k[@]}" patch deploymentruntimeconfigs.pkg.crossplane.io/cql-e2e --type=merge -p '{"spec":{"deploymentTemplate":{"spec":{"replicas":1}}}}' >/dev/null
    "${k[@]}" --namespace crossplane-system wait "$deployment" --for=jsonpath='{.spec.replicas}'=1 --timeout=120s
    "${k[@]}" --namespace crossplane-system rollout status "$deployment" --timeout=180s
    deployment=""

}

login() {
    python3 - "$work" "$1" "$CQL_AUTH_MODE" "$remote" <<'PYTHON'
from pathlib import Path
import sys
directory,password_file,mode,remote=Path(sys.argv[1]),Path(sys.argv[2]),sys.argv[3],sys.argv[4]
username=(directory/'username').read_text()
password=password_file.read_text()
credentials=''.join(f'[{section}]\nusername={username}\npassword={password}\n\n' for section in ('PlainTextAuthProvider','plain_text_auth'))
(directory/'login.credentials').write_text(credentials)
configuration='[ssl]\nvalidate=true\ncertfile=/cql-test-tls/ca.crt\n'
if mode == 'password-mtls':
    configuration+='usercert=/cql-test-tls/client.crt\nuserkey=/cql-test-tls/client.key\n'
configuration+=f'\n[authentication]\ncredentials={remote}-credentials\n'
(directory/'login.cqlshrc').write_text(configuration)
PYTHON
    copy_private "$work/login.credentials" "$remote-credentials"
    copy_private "$work/login.cqlshrc" "$remote-cqlshrc"
    docker exec "$CQL_CONTAINER" cqlsh --ssl --cqlshrc="$remote-cqlshrc" localhost 9142 \
        -e 'SELECT release_version FROM system.local;' >/dev/null 2>&1
}

wait_password() {
    local desired=$1 previous=$2 attempt
    for ((attempt=0; attempt<90; attempt++)); do
        if login "$desired" && ! login "$previous"; then return 0; fi
        sleep 2
    done
    echo 'The database did not accept only the desired managed-role password' >&2
    return 1
}

wait_confirmed() {
    local expected=$1 attempt
    for ((attempt=0; attempt<90; attempt++)); do
        if "${k[@]}" --namespace "$TEST_NAMESPACE" get secret confirmed-password -o json 2>/dev/null | python3 -c '
import base64,json,sys
from pathlib import Path
try:
    data=json.load(sys.stdin)["data"]
    expected=Path(sys.argv[1]).read_bytes()
    valid=all(base64.b64decode(data[key]) == expected for key in ("password","attribute.password"))
except (KeyError,ValueError):
    raise SystemExit(1) from None
raise SystemExit(0 if valid else 1)
' "$expected" && "${k[@]}" get "roles.$group/$role" -o json | python3 -c '
import base64,json,sys
try:
    role=json.load(sys.stdin)
    private=json.loads(role["metadata"]["annotations"]["upjet.crossplane.io/provider-meta"])
    marker=json.loads(base64.b64decode(private["role_password_applied_v1"]))
except (KeyError,TypeError,ValueError):
    raise SystemExit(1) from None
raise SystemExit(0 if marker is True else 1)
'; then return 0; fi
        sleep 2
    done
    echo 'The connection Secret did not retain the confirmed password' >&2
    return 1
}

assert_no_leaks() {
    {
        "${k[@]}" get "roles.$group/$role" -o json
        while IFS= read -r pod; do
            "${k[@]}" --namespace crossplane-system logs "$pod" --all-containers --tail=500
        done < <("${k[@]}" --namespace crossplane-system get pods -l pkg.crossplane.io/provider=provider-upjet-scylladb -o name)
    } | python3 -c '
from pathlib import Path
import sys
sys.path.insert(0,sys.argv[1])
from redact import redact
contents=sys.stdin.buffer.read()
if redact(contents,[Path(sys.argv[2])], include_usernames=False) != contents:
    raise SystemExit("Managed password appeared in resource status or provider logs")
' "$(dirname "$0")" "$work"
}

cleanup() {
    local result=$?
    trap - EXIT
    set +e
    if [[ -n $deployment ]]; then "${k[@]}" patch deploymentruntimeconfigs.pkg.crossplane.io/cql-e2e --type=merge -p '{"spec":{"deploymentTemplate":{"spec":{"replicas":1}}}}' >/dev/null || result=1; fi
    "${k[@]}" delete "roles.$group/$role" --ignore-not-found --timeout=90s >/dev/null || result=1
    if [[ -n $owned_config ]]; then
        "${k[@]}" delete "providerconfigs.${group#access.}/$owned_config" --ignore-not-found >/dev/null || result=1
    fi
    "${cql[@]}" -e "DROP ROLE IF EXISTS $role;" >/dev/null 2>&1 || result=1
    "${k[@]}" --namespace "$TEST_NAMESPACE" delete secret desired-password confirmed-password --ignore-not-found >/dev/null || result=1
    docker exec "$CQL_CONTAINER" rm -f "$remote-create.cql" "$remote-credentials" "$remote-cqlshrc" >/dev/null 2>&1 || result=1
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

replace_desired "$work/first-password"
if [[ $purpose == administrator ]]; then
    "${k[@]}" --namespace "$TEST_NAMESPACE" create secret generic confirmed-password --type=connection.crossplane.io/v1alpha1 \
        --from-file="username=$work/username" --from-file="password=$work/original-password" >/dev/null
    owned_config="managed-$role"
    "${k[@]}" get "providerconfigs.${group#access.}/$PROVIDER_CONFIG" -o json | python3 -c '
import json,sys
obj=json.load(sys.stdin)
namespace=obj["metadata"].get("namespace")
obj["metadata"]={"name":sys.argv[1]}
current={"name":"confirmed-password"}
candidate={"name":"desired-password","key":"password"}
if namespace:
    obj["metadata"]["namespace"]=namespace
else:
    current["namespace"]=candidate["namespace"]=sys.argv[2]
obj.pop("status",None)
obj["spec"]["passwordSecretRef"]=current
obj["spec"]["rotationPasswordSecretRef"]=candidate
json.dump(obj,sys.stdout)
' "$owned_config" "$TEST_NAMESPACE" | "${k[@]}" create -f - >/dev/null
    provider_ref="name: $owned_config"
    if [[ $scope == namespaced ]]; then provider_ref="kind: ProviderConfig, $provider_ref"; fi
fi
cat <<YAML | "${k[@]}" create -f -
apiVersion: $group/v1alpha1
kind: Role
metadata:
  name: $role
  annotations:
    crossplane.io/external-name: $role
spec:
  providerConfigRef: {$provider_ref}
  managementPolicies: $policies
  writeConnectionSecretToRef: {$output_ref}
  forProvider:
    canLogin: true
    isSuperuser: $superuser
    passwordSecretRef: {$password_ref}
YAML
wait_password "$work/first-password" "$work/original-password"
wait_confirmed "$work/first-password"
"${k[@]}" wait "roles.$group/$role" --for=condition=Synced --timeout=180s

"${k[@]}" get "roles.$group/$role" -o json | python3 -c '
import hashlib,json,sys
from pathlib import Path
obj=json.load(sys.stdin)
inputs={"spec":obj["spec"],"generation":obj["metadata"]["generation"],"annotations":obj["metadata"].get("annotations",{})}
Path(sys.argv[1]).write_text(hashlib.sha256(json.dumps(inputs,sort_keys=True).encode()).hexdigest())
' "$work/role-inputs.sha256"
replace_desired "$work/second-password"

wait_password "$work/second-password" "$work/first-password"
wait_confirmed "$work/second-password"
"${k[@]}" get "roles.$group/$role" -o json | python3 -c '
import hashlib,json,sys
from pathlib import Path
obj=json.load(sys.stdin)
inputs={"spec":obj["spec"],"generation":obj["metadata"]["generation"],"annotations":obj["metadata"].get("annotations",{})}
if hashlib.sha256(json.dumps(inputs,sort_keys=True).encode()).hexdigest() != Path(sys.argv[1]).read_text():
    raise SystemExit("Secret-only rotation changed Role spec or metadata")
' "$work/role-inputs.sha256"
assert_no_leaks

restart_with_desired "$work/third-password"
wait_password "$work/third-password" "$work/second-password"
wait_confirmed "$work/third-password"
assert_no_leaks
if [[ $purpose == application ]]; then
    restart_with_desired "$work/recovery-password" drop-confirmed
    wait_password "$work/recovery-password" "$work/third-password"
    wait_confirmed "$work/recovery-password"
    assert_no_leaks
fi
if [[ $purpose == administrator ]]; then
    python3 - "$work" "$role" <<'PYTHON'
from pathlib import Path
import sys
directory,role=Path(sys.argv[1]),sys.argv[2]
password=(directory/'recovery-password').read_text().replace("'","''")
(directory/'recover-role.cql').write_text(f"ALTER ROLE {role} WITH PASSWORD = '{password}';\n")
PYTHON
    bash "$(dirname "$0")/password-change-barrier.sh" "$CQL_ENGINE"
    copy_private "$work/recover-role.cql" "$remote-create.cql"
    if ! "${cql[@]}" -f "$remote-create.cql" >/dev/null 2>&1; then
        echo 'Cannot model interrupted administrator credential publication' >&2
        exit 1
    fi

    "${k[@]}" wait "roles.$group/$role" --for=condition=Synced=False --timeout=180s
    wait_confirmed "$work/third-password"
    replace_desired "$work/recovery-password"

    wait_password "$work/recovery-password" "$work/third-password"
    wait_confirmed "$work/recovery-password"
    "${k[@]}" wait "roles.$group/$role" --for=condition=Synced --timeout=180s
    assert_no_leaks
fi
echo "Verified $purpose role adoption, Secret-only password rotation and restart recovery for $scope/$CQL_AUTH_MODE"
