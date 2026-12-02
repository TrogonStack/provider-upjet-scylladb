// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

type KeyspaceInitParameters struct {

	// (Boolean) Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	// Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	DeletionProtection *bool `json:"deletionProtection,omitempty" tf:"deletion_protection,omitempty"`

	// (Boolean) Whether writes use the commit log. Defaults to true.
	// Whether writes use the commit log. Defaults to true.
	DurableWrites *bool `json:"durableWrites,omitempty" tf:"durable_writes,omitempty"`

	// bit integers. (see below for nested schema)
	Replication *ReplicationInitParameters `json:"replication,omitempty" tf:"replication,omitempty"`

	// (Attributes) ScyllaDB tablet configuration. Omit on Cassandra or a database without tablet metadata. When omitted on ScyllaDB, the server's current setting is observed. Enablement cannot be changed on an existing keyspace. Tablet replication factors can change by one in one datacenter per update. (see below for nested schema)
	Tablets *TabletsInitParameters `json:"tablets,omitempty" tf:"tablets,omitempty"`
}

type KeyspaceObservation struct {

	// (Boolean) Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	// Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	DeletionProtection *bool `json:"deletionProtection,omitempty" tf:"deletion_protection,omitempty"`

	// (Boolean) Whether writes use the commit log. Defaults to true.
	// Whether writes use the commit log. Defaults to true.
	DurableWrites *bool `json:"durableWrites,omitempty" tf:"durable_writes,omitempty"`

	// (String) Name of the keyspace.
	ID *string `json:"id,omitempty" tf:"id,omitempty"`

	// bit integers. (see below for nested schema)
	Replication *ReplicationObservation `json:"replication,omitempty" tf:"replication,omitempty"`

	// (Attributes) ScyllaDB tablet configuration. Omit on Cassandra or a database without tablet metadata. When omitted on ScyllaDB, the server's current setting is observed. Enablement cannot be changed on an existing keyspace. Tablet replication factors can change by one in one datacenter per update. (see below for nested schema)
	Tablets *TabletsObservation `json:"tablets,omitempty" tf:"tablets,omitempty"`
}

type KeyspaceParameters struct {

	// (Boolean) Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	// Refuses keyspace deletion unless explicitly set to false and applied before destroy. Defaults to true, including after import.
	// +kubebuilder:validation:Optional
	DeletionProtection *bool `json:"deletionProtection,omitempty" tf:"deletion_protection,omitempty"`

	// (Boolean) Whether writes use the commit log. Defaults to true.
	// Whether writes use the commit log. Defaults to true.
	// +kubebuilder:validation:Optional
	DurableWrites *bool `json:"durableWrites,omitempty" tf:"durable_writes,omitempty"`

	// bit integers. (see below for nested schema)
	// +kubebuilder:validation:Optional
	Replication *ReplicationParameters `json:"replication,omitempty" tf:"replication,omitempty"`

	// (Attributes) ScyllaDB tablet configuration. Omit on Cassandra or a database without tablet metadata. When omitted on ScyllaDB, the server's current setting is observed. Enablement cannot be changed on an existing keyspace. Tablet replication factors can change by one in one datacenter per update. (see below for nested schema)
	// +kubebuilder:validation:Optional
	Tablets *TabletsParameters `json:"tablets,omitempty" tf:"tablets,omitempty"`
}

type ReplicationInitParameters struct {

	// (String) NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	// NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	Class *string `json:"class,omitempty" tf:"class,omitempty"`

	// (Map of Number) Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// +mapType=granular
	Datacenters map[string]*float64 `json:"datacenters,omitempty" tf:"datacenters,omitempty"`

	// (Number) Replication factor. Required only for SimpleStrategy.
	// Replication factor. Required only for SimpleStrategy.
	ReplicationFactor *float64 `json:"replicationFactor,omitempty" tf:"replication_factor,omitempty"`
}

type ReplicationObservation struct {

	// (String) NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	// NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	Class *string `json:"class,omitempty" tf:"class,omitempty"`

	// (Map of Number) Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// +mapType=granular
	Datacenters map[string]*float64 `json:"datacenters,omitempty" tf:"datacenters,omitempty"`

	// (Number) Replication factor. Required only for SimpleStrategy.
	// Replication factor. Required only for SimpleStrategy.
	ReplicationFactor *float64 `json:"replicationFactor,omitempty" tf:"replication_factor,omitempty"`
}

type ReplicationParameters struct {

	// (String) NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	// NetworkTopologyStrategy or SimpleStrategy. Prefer NetworkTopologyStrategy for production deployments.
	// +kubebuilder:validation:Optional
	Class *string `json:"class" tf:"class,omitempty"`

	// (Map of Number) Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// Datacenter name to replication factor. Required only for NetworkTopologyStrategy.
	// +kubebuilder:validation:Optional
	// +mapType=granular
	Datacenters map[string]*float64 `json:"datacenters,omitempty" tf:"datacenters,omitempty"`

	// (Number) Replication factor. Required only for SimpleStrategy.
	// Replication factor. Required only for SimpleStrategy.
	// +kubebuilder:validation:Optional
	ReplicationFactor *float64 `json:"replicationFactor,omitempty" tf:"replication_factor,omitempty"`
}

type TabletsInitParameters struct {

	// (Boolean) Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	// Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	Enabled *bool `json:"enabled,omitempty" tf:"enabled,omitempty"`
}

type TabletsObservation struct {

	// (Boolean) Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	// Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	Enabled *bool `json:"enabled,omitempty" tf:"enabled,omitempty"`
}

type TabletsParameters struct {

	// (Boolean) Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	// Whether the new keyspace uses tablets. Enabled tablets require NetworkTopologyStrategy.
	// +kubebuilder:validation:Optional
	Enabled *bool `json:"enabled" tf:"enabled,omitempty"`
}

// KeyspaceSpec defines the desired state of Keyspace
type KeyspaceSpec struct {
	v2.ClusterManagedResourceSpec `json:",inline"`
	ForProvider                   KeyspaceParameters `json:"forProvider"`
	// THIS IS A BETA FIELD. It will be honored
	// unless the Management Policies feature flag is disabled.
	// InitProvider holds the same fields as ForProvider, with the exception
	// of Identifier and other resource reference fields. The fields that are
	// in InitProvider are merged into ForProvider when the resource is created.
	// The same fields are also added to the terraform ignore_changes hook, to
	// avoid updating them after creation. This is useful for fields that are
	// required on creation, but we do not desire to update them after creation,
	// for example because of an external controller is managing them, like an
	// autoscaler.
	InitProvider KeyspaceInitParameters `json:"initProvider,omitempty"`
}

// KeyspaceStatus defines the observed state of Keyspace.
type KeyspaceStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               KeyspaceObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// Keyspace is the Schema for the Keyspaces API. Manages a keyspace and its replication settings. Changing replication factors does not run database repair; complete the required repair procedure separately. Deletion is protected by default.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Cluster,categories={crossplane,managed,scylladb}
type Keyspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	// +kubebuilder:validation:XValidation:rule="!('*' in self.managementPolicies || 'Create' in self.managementPolicies || 'Update' in self.managementPolicies) || has(self.forProvider.replication) || (has(self.initProvider) && has(self.initProvider.replication))",message="spec.forProvider.replication is a required parameter"
	Spec   KeyspaceSpec   `json:"spec"`
	Status KeyspaceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KeyspaceList contains a list of Keyspaces
type KeyspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Keyspace `json:"items"`
}

// Repository type metadata.
var (
	Keyspace_Kind             = "Keyspace"
	Keyspace_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: Keyspace_Kind}.String()
	Keyspace_KindAPIVersion   = Keyspace_Kind + "." + CRDGroupVersion.String()
	Keyspace_GroupVersionKind = CRDGroupVersion.WithKind(Keyspace_Kind)
)

func init() {
	SchemeBuilder.Register(&Keyspace{}, &KeyspaceList{})
}
