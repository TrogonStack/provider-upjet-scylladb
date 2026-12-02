# Crossplane provider for ScyllaDB

Manage keyspaces, CQL roles, passwords and permissions on an existing ScyllaDB or Apache Cassandra cluster through Crossplane. The provider uses Upjet and the TrogonStack ScyllaDB Terraform provider. The database operator runs the cluster; application migrations retain ownership of table definitions and data.

## Install a released package

The canonical GHCR path is `crossplane/<source-repository>/<package-metadata-name>`.
Both the repository namespace and this provider's full package name are `provider-upjet-scylladb`:

```text
ghcr.io/trogonstack/crossplane/provider-upjet-scylladb/provider-upjet-scylladb:0.1.0
xpkg.upbound.io/trogonstack/provider-upjet-scylladb:0.1.0
```

Pin `spec.package` to the selected registry digest and record the release separately:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-upjet-scylladb
  labels:
    app.kubernetes.io/version: "0.1.0"
spec:
  package: xpkg.upbound.io/trogonstack/provider-upjet-scylladb@sha256:<verified-digest>
```

Replace the placeholder with the verified publication digest. These references describe the
publishing contract; availability and verification are established by a successful release run.
See [publishing packages](docs/how-to/publish.md) for the release and verification process.

## Connect to a database

Use a TLS CQL endpoint whose server certificate matches `spec.host`. Every authentication mode verifies the server against the Secret's `ca.crt`; plaintext connections and skipped certificate verification are not supported.

`spec.authMode` selects `Certificate` or `Password`. Existing configurations that omit it keep certificate authentication. The referenced Secret must contain:

| Mode | Required Secret keys | Optional Secret keys |
| --- | --- | --- |
| `Certificate` | `ca.crt`, `tls.crt`, `tls.key` | |
| `Password` | `ca.crt`, `username`, `password` | `tls.crt` and `tls.key` together |

For certificate authentication, the client certificate must map to a database role with permission to inspect and manage the requested objects. For password authentication, the server must support password login. A TLS client certificate can also be supplied when the server requires mutual TLS independently of its CQL authentication method. A failed login does not switch authentication modes.

1. Provision the credential Secret. Keep credential values in Secrets, rather than ProviderConfigs or managed resource manifests.
1. Set `spec.host`, `spec.authMode`, and the Secret reference in a [namespaced ProviderConfig](examples/namespaced/providerconfig/providerconfig.yaml) or [password ProviderConfig](examples/namespaced/providerconfig/password-providerconfig.yaml). A namespaced configuration can only read Secrets in its own namespace.
1. Apply the [Role](examples/namespaced/access/role.yaml) and [Grant](examples/namespaced/access/grant.yaml) examples for an existing keyspace. Change the namespace and keyspace to match your database.

Use `spec.passwordSecretRef` when a separate Secret supplies `username` and `password`; `credentials.secretRef` then supplies only the CA and any TLS client certificate. Without `passwordSecretRef`, password mode reads all credential keys from `credentials.secretRef`. An explicitly selected password Secret is authoritative: missing or invalid values fail rather than falling back to another Secret.

[ClusterProviderConfig](examples/namespaced/providerconfig/password-clusterproviderconfig.yaml) and [cluster-scoped ProviderConfig](examples/cluster/providerconfig/password-providerconfig.yaml) references require explicit Secret namespaces. Restrict who can create or reference configurations that use a shared database identity.

ScyllaDB uses `system` as the default authorization keyspace. Set `spec.systemAuthKeyspace: system_auth` for Apache Cassandra. Cassandra certificate authentication additionally requires a native certificate-to-role mapping.

The controller reads Secrets on reconciliation. ProviderConfig login credentials reach Terraform through private file paths. New Secret versions create immutable bundles so an in-flight operation can finish with its original credentials. Managed Role passwords use a separate desired Secret and confirmed connection Secret; changing the desired Secret rotates the database password. See [provisioning database resources](docs/how-to/provision-database.md) for adoption, deletion protection and explicit administrator credential handover.

## Resource ownership

| Kind | Database effect |
| --- | --- |
| `Role` | Manages login and superuser flags and an optional password. The external name is the CQL role name. |
| `Keyspace` | Creates and updates replication, durable writes and supported tablet configuration. Deletion protection defaults to true. |
| `Grant` | Manages an individual privilege for a role on the specified resource. |
| `KeyspaceGrants` | Reconciles all direct grants on an existing keyspace. The external name identifies the keyspace. |
| `TableGrants` | Reconciles all direct grants on an existing table. The external name identifies the table within `spec.forProvider.keyspace`. |

Choose one owner for each permission. Applying an authoritative grants resource revokes permissions omitted from its spec. Deleting it revokes the direct grants on its target. Overlapping an individual Grant with an authoritative resource can cause the controllers to undo each other's work.

Namespaced access resources use `access.scylladb.m.crossplane.io/v1alpha1`; Keyspace uses `schema.scylladb.m.crossplane.io/v1alpha1`. Cluster-scoped resources use the corresponding groups without `.m`. Use `crossplane.io/external-name` when the database object name differs from the Kubernetes object name.

## Development

```sh
git submodule update --init --recursive
make generate
go test ./...
make test-terraform-contract
make build
```

Run the installed-provider acceptance against disposable Docker databases and a kind cluster:

```sh
make test-e2e E2E_ENGINE=scylla E2E_AUTH_MODE=certificate
make test-e2e E2E_ENGINE=cassandra E2E_AUTH_MODE=password-mtls
```

Each run installs the built Crossplane package, checks resource lifecycle and drift repair in namespaced and cluster scopes through direct CQL queries, and removes its cluster and fixtures. Keyspace cases exercise deletion protection and management policies without Delete. The database fixture source comes from the same pinned Terraform provider revision as the embedded plugin. CI runs both engines with certificate login, password login over TLS, and password login with mutual TLS. Password cases additionally verify managed-role adoption, Secret-only rotation, controller restart, administrator handover recovery and CA rejection without exposing credentials in diagnostic artifacts.

The runtime image embeds Terraform and the database plugin for Linux AMD64 and ARM64. The image installs the plugin from its local mirror, including on networks without access to the Terraform Registry.

The plugin source and resource documentation come from the [TrogonStack Terraform provider](https://github.com/TrogonStack/terraform-provider-scylladb). To update the dependency, run the following commands with a local checkout and a reviewed commit from that repository. Review the source snapshot, generated APIs and CRDs together.

```sh
python3 hack/terraform-source.py sync ../terraform-provider-scylladb "$PROVIDER_COMMIT"
make generate
go test ./...
```

To install your own build, push the generated `.xpkg` for your node architecture to a registry that Crossplane and its runtime pods can pull from. Use that image reference in a `pkg.crossplane.io/v1` Provider.

```sh
crossplane xpkg push "$PACKAGE_REF" --package-files="$PACKAGE_FILE"
crossplane xpkg install provider "$PACKAGE_REF"
kubectl get providers.pkg.crossplane.io
```

The [grant smoke test](test/e2e/grant.sh) checks the live database after creation, external revocation, reconciliation, and deletion. Run it against a disposable database with a pre-existing test keyspace. Supply `KUBECONFIG`, `NAMESPACE`, `PROVIDER_CONFIG`, `KEYSPACE`, `CQL_HOST`, `CQL_PORT`, and `CQLSHRC`. The Kubernetes ProviderConfig and the cqlsh TLS configuration must target the same database.
