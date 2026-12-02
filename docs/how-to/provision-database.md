# Provision database resources

Use this provider after the database operator has started the cluster and a working
management credential is available. Crossplane can then create keyspaces, roles,
passwords and grants without a recurring bootstrap Job. Table definitions and data
migrations remain application concerns.

## Establish the initial management identity

For a new ScyllaDB cluster, versions supporting `auth_superuser_name` and
`auth_superuser_salted_password` can initialize the management identity through the
database configuration. Supply the supported password hash securely through the
operator's configuration mechanism and verify the initial login before installing
managed resources. The hash algorithm must be available on the database hosts.
These settings initialize authentication metadata; changing them does not rotate
an existing database password. Existing clusters can use their current management
identity and adopt resources by external name.

Configure a verified TLS endpoint and a ProviderConfig with the management
credential Secret. See [connecting to a database](../../README.md#connect-to-a-database).
Password management requires a password-capable server authenticator. A
certificate-only server authenticator can reject CQL password statements even
when the management connection itself authenticates successfully.

## Create a keyspace

Apply the [namespaced Keyspace example](../../examples/namespaced/schema/keyspace.yaml),
or its [cluster-scoped equivalent](../../examples/cluster/schema/keyspace.yaml).
Set the replication datacenter names and factors to match the database topology.
`NetworkTopologyStrategy` uses `replication.datacenters`; `SimpleStrategy` uses
`replication.replicationFactor` and is primarily useful for disposable environments.
On ScyllaDB, explicitly disable tablets when using `SimpleStrategy`.

`durableWrites` and `deletionProtection` default to true. Tablet configuration is
ScyllaDB-specific; omit it for Cassandra. The provider observes the server's tablet
mode when it is omitted. Existing keyspaces cannot change tablet mode through this
resource. Tablet-enabled replication changes are subject to the database's
supported incremental replication-factor rules.

Replication-factor changes can require database repair. The provider changes the
schema but does not run repair; schedule and verify the appropriate repair after
the change.

Retain both deletion guards for keyspaces containing data: keep
`deletionProtection: true` and omit `Delete` from `managementPolicies`, as the
examples do. Removing the Kubernetes resource then leaves the keyspace intact.
To deliberately drop a disposable keyspace, first permit `Delete`, set
`deletionProtection: false`, reconcile those changes, and then delete the resource.

Individual Grant and TableGrants resources can use `keyspaceRef` to select a
managed Keyspace instead of repeating its database name. KeyspaceGrants uses its
external name as the keyspace identity; set that name to the managed keyspace
name or wire it through the composition.

## Manage application passwords

Create a Secret containing the desired password and reference its key through
`spec.forProvider.passwordSecretRef`. The [Role example](../../examples/namespaced/access/role-password.yaml)
also selects a separate `writeConnectionSecretToRef`. The output Secret retains
the last confirmed password and publishes `username` and `password` for consumers.
Upjet also retains its sensitive-state attribute there to reconstruct Terraform
state after a controller restart. Treat the desired and confirmed Secrets as
credentials, with appropriate access controls and backup handling.

The desired input and confirmed output must be different Secrets. Password bytes
must be valid, nonempty UTF-8 without NUL and at most 64 KiB; invalid bytes are
rejected before Terraform serialization. Changing only
the desired Secret triggers password rotation on a subsequent reconciliation.
The existing-role adoption path applies the configured password before recording
it as confirmed. Omitting `passwordSecretRef` leaves the database password
unmanaged. Password tracking compares the desired value with confirmed state;
an out-of-band database password change is not detected until a new desired value
is applied.

Managed passwords are sensitive Terraform inputs, not write-only attributes.
Their values enter the controller's private Terraform configuration and state,
while the Role spec contains Secret references and its status excludes passwords. ProviderConfig
login credentials are supplied separately through private files.

If the output Secret or its retained password attribute is lost, the controller
invalidates only its applied-password acknowledgment and requires an authorized
Update reconciliation to apply the desired password again. It preserves unrelated
private state. Do not manually edit Terraform-state annotations to rotate a
password.

## Rotate the management account

Use a separate desired-password Secret and a durable current-credential Secret,
as shown by the [administrator Role](../../examples/namespaced/access/administrator.yaml)
and [rotation ProviderConfig](../../examples/namespaced/providerconfig/rotation-providerconfig.yaml).
Seed the current Secret with the already-working username and password before
adopting the administrator Role. The output must use Secret type
`connection.crossplane.io/v1alpha1` and remain mutable, including after adoption. Keep TLS material in
a separate Secret. The output accepts only its connection data and must be
controlled solely by this Role; an ExternalSecret may own the desired input,
but must not continuously overwrite the confirmed output.

The ProviderConfig reads the current credential Secret through `passwordSecretRef`.
The Role reads the desired password through `passwordSecretRef` in `forProvider`
and publishes confirmed credentials into the current Secret after the database
accepts the change. Keep `Delete` out of the active administrator's management
policies. Preserve and back up the confirmed credentials, and migrate consumers
before removing the active administrator Role: connection Secrets have the Role
as their Kubernetes owner even when database deletion is disabled.

Set the ProviderConfig's explicit `rotationPasswordSecretRef` to the same desired
password key. The connection first tries the current password. Only a verified
bad-credentials rejection permits a retry with that explicitly authorized next
password, for the same username and authentication mode. TLS, network and other
failures do not select the next password. This permits recovery if a database
password update succeeds but connection-Secret publication is interrupted.

Keep the desired password available until handover is confirmed. A missing current
credential Secret requires restoring that credential source; the provider does
not infer a username or discover alternative credentials. Disable any initial
default login only after the managed management identity has been verified.
