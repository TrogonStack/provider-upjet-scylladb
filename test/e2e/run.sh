#!/usr/bin/env bash
set -euo pipefail

engine=${1:?expected cassandra or scylla}
case $engine in cassandra|scylla) ;; *) exit 2 ;; esac
auth_mode=${2:-certificate}
case $auth_mode in certificate|password|password-mtls) ;; *) exit 2 ;; esac
umask 077
: "${KIND:?Set KIND to the pinned kind binary}"
: "${KUBECTL:?Set KUBECTL to the pinned kubectl binary}"
: "${HELM:?Set HELM to the pinned Helm binary}"
: "${CROSSPLANE_CLI:?Set CROSSPLANE_CLI to the pinned Crossplane CLI}"
: "${E2E_PACKAGE:?Set E2E_PACKAGE to the built Crossplane package}"

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
python3 hack/terraform-source.py verify
[[ -f $E2E_PACKAGE ]]
mkdir -p .work _output/e2e
work=$(mktemp -d "$root/.work/e2e-$engine-$auth_mode.XXXXXX")
artifacts="$root/_output/e2e/$(basename "$work")"
mkdir -p "$artifacts"
chmod 700 "$work"
cluster="cql-e2e-$engine-$auth_mode-$$-$RANDOM"
registry="cql-registry-$cluster"
cluster_owned=false
registry_owned=false
fixture="$work/database"
fixtures=${E2E_FIXTURES:-$work/backend}
k=("$KUBECTL" --kubeconfig "$work/kubeconfig")

collect_diagnostics() {
    local secret_dirs=()
    local directory
    for directory in "$fixture/auth" "$fixture/tls" "$work/auth-check" "$work/managed-passwords"; do
        if [[ -d $directory ]]; then secret_dirs+=("$directory"); fi
    done
    if ! {
        "${k[@]}" get providers.pkg.crossplane.io,providerrevisions.pkg.crossplane.io -o wide || true
        "${k[@]}" get roles.access.scylladb.m.crossplane.io,grants.access.scylladb.m.crossplane.io,keyspacegrants.access.scylladb.m.crossplane.io,tablegrants.access.scylladb.m.crossplane.io,keyspaces.schema.scylladb.m.crossplane.io --all-namespaces -o json || true
        "${k[@]}" get roles.access.scylladb.crossplane.io,grants.access.scylladb.crossplane.io,keyspacegrants.access.scylladb.crossplane.io,tablegrants.access.scylladb.crossplane.io,keyspaces.schema.scylladb.crossplane.io -o json || true
        "${k[@]}" -n crossplane-system get deployments,pods -o wide || true
        "${k[@]}" get events --all-namespaces --field-selector type=Warning || true
        while IFS= read -r pod; do
            "${k[@]}" -n crossplane-system logs "$pod" --all-containers --tail=150 || true
        done < <("${k[@]}" -n crossplane-system get pods -o name 2>/dev/null)
        if [[ -f $fixture/container ]]; then docker logs --tail=150 "$(cat "$fixture/container")" 2>&1 || true; fi
    } 2>&1 | python3 test/e2e/redact.py "${secret_dirs[@]}" > "$artifacts/diagnostics.log"; then
        rm -f "$artifacts/diagnostics.log"
        echo 'Cannot safely collect diagnostics' >&2
        return 1
    fi
    cat "$artifacts/diagnostics.log"
}

cleanup() {
    local result=$?
    trap - EXIT
    set +e
    if (( result != 0 )) && [[ -f $work/kubeconfig ]]; then collect_diagnostics || result=1; fi
    if [[ $cluster_owned == true ]]; then "$KIND" delete cluster --name "$cluster" --kubeconfig "$work/kubeconfig" || result=1; fi
    if [[ -f $fixture/container || -f $fixture/network ]]; then "$fixtures/test/integration/fixture.sh" stop "$engine" "$fixture" || result=1; fi
    if [[ $registry_owned == true ]] && docker container inspect "$registry" >/dev/null 2>&1; then
        if [[ $(docker inspect --format '{{index .Config.Labels "crossplane-cql-e2e"}}' "$registry") == "$cluster" ]]; then
            docker rm -fv "$registry" >/dev/null || result=1
        else
            echo 'Refusing to remove a registry without this test ownership label' >&2
            result=1
        fi
    fi
    rm -rf "$work"
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

revision=$(cat upstream/REVISION)
if [[ -z ${E2E_FIXTURES:-} ]]; then
    git init -q "$fixtures"
    git -C "$fixtures" remote add origin https://github.com/TrogonStack/terraform-provider-scylladb
    git -C "$fixtures" fetch --depth=1 origin "$revision"
    git -C "$fixtures" checkout -q --detach FETCH_HEAD
fi
python3 - "$fixtures" "$revision" <<'PYTHON'
import subprocess,sys
from pathlib import Path
checkout, revision = sys.argv[1:]
path = "test/integration/fixture.sh"
expected = subprocess.check_output(["git", "-C", checkout, "show", revision + ":" + path])
if (Path(checkout) / path).read_bytes() != expected:
    raise SystemExit("Database fixtures must match the pinned Terraform provider revision")
PYTHON

if "$KIND" get clusters 2>/dev/null | grep -Fxq "$cluster"; then
    echo 'Refusing to reuse an existing kind cluster' >&2
    exit 1
fi
cluster_owned=true
"$KIND" create cluster --name "$cluster" --kubeconfig "$work/kubeconfig" --wait 180s \
    --image kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5

registry_owned=true
docker run -d --name "$registry" --label "crossplane-cql-e2e=$cluster" \
    --network kind -p 127.0.0.1::5000 \
    registry:3.1.2@sha256:82f6ff4a7f982960c8aa51617fea3aabc485df6e55cce80d22deb1de36f1bc3c >/dev/null
registry_ip=$(docker inspect --format '{{(index .NetworkSettings.Networks "kind").IPAddress}}' "$registry")
python3 - "$registry_ip" <<'PYTHON'
import ipaddress,sys
address = ipaddress.ip_address(sys.argv[1])
if not any(address in ipaddress.ip_network(net) for net in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")):
    raise SystemExit("Expected a private Docker network address for the disposable registry")
PYTHON
registry_port=$(docker port "$registry" 5000/tcp)
registry_port=${registry_port##*:}
while IFS= read -r node; do
    docker exec "$node" mkdir -p "/etc/containerd/certs.d/$registry_ip:5000"
    printf 'server = "http://%s:5000"\n[host."http://%s:5000"]\n  capabilities = ["pull", "resolve"]\n' "$registry_ip" "$registry_ip" \
        | docker exec -i "$node" tee "/etc/containerd/certs.d/$registry_ip:5000/hosts.toml" >/dev/null
done < <("$KIND" get nodes --name "$cluster")
registry_ready=false
for ((attempt=0; attempt<30; attempt++)); do
    if curl -fsS --max-time 2 "http://127.0.0.1:$registry_port/v2/" >/dev/null 2>&1; then
        registry_ready=true
        break
    fi
    sleep 1
done
[[ $registry_ready == true ]] || { echo 'Disposable registry did not become ready' >&2; exit 1; }
"$CROSSPLANE_CLI" xpkg push --package-files "$E2E_PACKAGE" "localhost:$registry_port/provider-upjet-scylladb:v0.0.0-e2e"

"$HELM" --kubeconfig "$work/kubeconfig" upgrade --install crossplane crossplane \
    --repo https://charts.crossplane.io/stable --version 2.5.0 \
    --namespace crossplane-system --create-namespace --wait --timeout 5m
cat <<YAML | "${k[@]}" apply -f -
apiVersion: pkg.crossplane.io/v1beta1
kind: DeploymentRuntimeConfig
metadata:
  name: cql-e2e
spec:
  deploymentTemplate:
    spec:
      selector: {}
      template:
        spec:
          containers:
            - name: package-runtime
              args: ["--poll=2s"]
---
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-upjet-scylladb
spec:
  package: $registry_ip:5000/provider-upjet-scylladb:v0.0.0-e2e
  packagePullPolicy: IfNotPresent
  runtimeConfigRef:
    name: cql-e2e
YAML
"${k[@]}" wait providers.pkg.crossplane.io/provider-upjet-scylladb --for=condition=Installed --timeout=240s
"${k[@]}" wait providers.pkg.crossplane.io/provider-upjet-scylladb --for=condition=Healthy --timeout=240s

"$fixtures/test/integration/fixture.sh" start "$engine" "$fixture" "$auth_mode"
container=$(cat "$fixture/container")
docker network connect kind "$container"
database_ip=$(docker inspect --format '{{(index .NetworkSettings.Networks "kind").IPAddress}}' "$container")
"${k[@]}" create namespace cql-tests
cat <<YAML | "${k[@]}" apply -f -
apiVersion: v1
kind: Service
metadata:
  name: $engine
  namespace: cql-tests
spec:
  ports:
    - name: cql
      port: 9142
      targetPort: 9142
---
apiVersion: discovery.k8s.io/v1
kind: EndpointSlice
metadata:
  name: $engine
  namespace: cql-tests
  labels:
    kubernetes.io/service-name: $engine
addressType: IPv4
ports:
  - name: cql
    port: 9142
    protocol: TCP
endpoints:
  - addresses: ["$database_ip"]
YAML
tls_files=(--from-file="ca.crt=$fixture/tls/ca.crt")
if [[ $auth_mode != password ]]; then
    tls_files+=(--from-file="tls.crt=$fixture/tls/client.crt" --from-file="tls.key=$fixture/tls/client.key")
fi
"${k[@]}" --namespace cql-tests create secret generic database-client-tls "${tls_files[@]}"
password_ref=""
cluster_password_ref=""
mode=Certificate
namespaced_auth_mode=""
if [[ $auth_mode != certificate ]]; then
    mode=Password
    namespaced_auth_mode="  authMode: Password"
    "${k[@]}" --namespace cql-tests create secret generic database-login \
        --from-file="username=$fixture/auth/username" --from-file="password=$fixture/auth/password"
    password_ref='  passwordSecretRef: {name: database-login}'
    cluster_password_ref='  passwordSecretRef: {name: database-login, namespace: cql-tests}'
fi
auth_keyspace=system
cql=(docker exec "$container" cqlsh --ssl --cqlshrc=/tmp/cql-provider-cqlshrc)
if [[ $engine == cassandra ]]; then
    auth_keyspace=system_auth
    if [[ $auth_mode == certificate ]]; then cql+=(-u certificate -p ignored); fi
fi
"${cql[@]}" localhost 9142 -e "CREATE KEYSPACE e2e_access WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1};"
cat <<YAML | "${k[@]}" apply -f -
apiVersion: scylladb.m.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: database
  namespace: cql-tests
spec:
  host: $engine.cql-tests.svc:9142
  systemAuthKeyspace: $auth_keyspace
$namespaced_auth_mode
  credentials:
    source: Secret
    secretRef:
      name: database-client-tls
$password_ref
---
apiVersion: scylladb.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: database
spec:
  host: $engine.cql-tests.svc:9142
  systemAuthKeyspace: $auth_keyspace
  authMode: $mode
  credentials:
    source: Secret
    secretRef:
      name: database-client-tls
      namespace: cql-tests
$cluster_password_ref
---
apiVersion: scylladb.m.crossplane.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: shared-database
spec:
  host: $engine.cql-tests.svc:9142
  systemAuthKeyspace: $auth_keyspace
  authMode: $mode
  credentials:
    source: Secret
    secretRef:
      name: database-client-tls
      namespace: cql-tests
$cluster_password_ref
YAML
for scope in namespaced cluster; do
    TEST_KUBECONFIG="$work/kubeconfig" TEST_NAMESPACE=cql-tests PROVIDER_CONFIG=database \
        KEYSPACE=e2e_access CQL_CONTAINER="$container" CQL_ENGINE="$engine" CQL_AUTH_MODE="$auth_mode" KUBECTL="$KUBECTL" \
        test/e2e/lifecycle.sh "$scope"
    TEST_KUBECONFIG="$work/kubeconfig" TEST_NAMESPACE=cql-tests PROVIDER_CONFIG=database \
        CQL_CONTAINER="$container" CQL_ENGINE="$engine" CQL_AUTH_MODE="$auth_mode" KUBECTL="$KUBECTL" \
        test/e2e/keyspace.sh "$scope"
done
if [[ $auth_mode != certificate ]]; then
    TEST_KUBECONFIG="$work/kubeconfig" TEST_NAMESPACE=cql-tests CQL_CONTAINER="$container" \
        CQL_ENGINE="$engine" CQL_AUTH_MODE="$auth_mode" KUBECTL="$KUBECTL" \
        FIXTURE_DIR="$fixture" FIXTURE_SCRIPT="$fixtures/test/integration/fixture.sh" \
        PASSWORD_SECRET=database-login TLS_SECRET=database-client-tls test/e2e/password.sh
    for scope in namespaced cluster; do
        TEST_KUBECONFIG="$work/kubeconfig" TEST_NAMESPACE=cql-tests PROVIDER_CONFIG=database \
            CQL_CONTAINER="$container" CQL_ENGINE="$engine" CQL_AUTH_MODE="$auth_mode" KUBECTL="$KUBECTL" FIXTURE_DIR="$fixture" \
            test/e2e/role-password.sh "$scope"
    done
    for scope in namespaced cluster; do
        TEST_KUBECONFIG="$work/kubeconfig" TEST_NAMESPACE=cql-tests PROVIDER_CONFIG=database \
            CQL_CONTAINER="$container" CQL_ENGINE="$engine" CQL_AUTH_MODE="$auth_mode" KUBECTL="$KUBECTL" FIXTURE_DIR="$fixture" \
            test/e2e/role-password.sh "$scope" administrator
    done
fi
echo "Installed Crossplane package passed lifecycle acceptance against $engine/$auth_mode"
