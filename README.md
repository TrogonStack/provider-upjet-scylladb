# Crossplane provider for ScyllaDB

Manage CQL roles and permissions on an existing ScyllaDB or Apache Cassandra database through Crossplane. The provider uses Upjet and the TrogonStack ScyllaDB Terraform provider. Database administrators retain ownership of keyspace and table creation and role passwords.

## Connect to a database

Use a CQL endpoint that requires mutual TLS. The client certificate must map to a database role with permission to inspect and manage the requested objects. The endpoint must match the server certificate.

1. Provision a Kubernetes Secret containing the CA bundle in `ca.crt`, the client certificate chain in `tls.crt`, and its private key in `tls.key`.
1. Set `spec.host` and the Secret name in the [namespaced ProviderConfig](examples/namespaced/providerconfig/providerconfig.yaml). Place both objects in the same namespace. Cluster administrators can also configure a [ClusterProviderConfig](examples/namespaced/providerconfig/clusterproviderconfig.yaml) with an explicit Secret namespace.
1. Apply the [Role](examples/namespaced/access/role.yaml) and [Grant](examples/namespaced/access/grant.yaml) examples to grant read access to an existing keyspace. Change the namespace and keyspace to match your database.

ScyllaDB uses `system` as the default authorization keyspace in this provider. For Apache Cassandra 5, configure `spec.systemAuthKeyspace: system_auth` and map the client certificate identity to a database role using Cassandra's native certificate authenticator.

The controller reads the TLS Secret on reconciliation. Each managed resource gets a private temporary directory for the certificate files used by its Terraform process. A certificate rotation takes effect on a subsequent reconciliation. Restrict who can create ProviderConfigs and who can use a cluster-wide database identity.

## Resource ownership

| Kind | Database effect |
| --- | --- |
| `Role` | Manages the role's login and superuser flags. The external name is the CQL role name. |
| `Grant` | Manages an individual privilege for a role on the specified resource. |
| `KeyspaceGrants` | Reconciles all direct grants on an existing keyspace. The external name identifies the keyspace. |
| `TableGrants` | Reconciles all direct grants on an existing table. The external name identifies the table within `spec.forProvider.keyspace`. |

Choose one owner for each permission. Applying an authoritative grants resource revokes permissions omitted from its spec. Deleting it revokes the direct grants on its target. Overlapping an individual Grant with an authoritative resource can cause the controllers to undo each other's work.

Namespaced resources use `access.scylladb.m.crossplane.io/v1alpha1`. Cluster-scoped resources use `access.scylladb.crossplane.io/v1alpha1`. Use `crossplane.io/external-name` when the database object name differs from the Kubernetes object name.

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
make test-e2e E2E_ENGINE=scylla
make test-e2e E2E_ENGINE=cassandra
```

Each run installs the built Crossplane package, checks resource lifecycle and drift repair in namespaced and cluster scopes through direct CQL queries, and removes its cluster and fixtures. The database fixture source comes from the same pinned Terraform provider revision as the embedded plugin. CI runs the database engines independently.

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
