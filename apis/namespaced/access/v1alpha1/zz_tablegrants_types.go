// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

type TableGrantsGrantInitParameters struct {

	// (Set of String) Nonempty set of uppercase CQL privileges.
	// Nonempty set of uppercase CQL privileges.
	// +listType=set
	Privileges []*string `json:"privileges,omitempty" tf:"privileges,omitempty"`

	// (String) Role that receives these privileges.
	// Role that receives these privileges.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1.Role
	Role *string `json:"role,omitempty" tf:"role,omitempty"`

	// Reference to a Role in access to populate role.
	// +kubebuilder:validation:Optional
	RoleRef *v2.NamespacedReference `json:"roleRef,omitempty" tf:"-"`

	// Selector for a Role in access to populate role.
	// +kubebuilder:validation:Optional
	RoleSelector *v2.NamespacedSelector `json:"roleSelector,omitempty" tf:"-"`
}

type TableGrantsGrantObservation struct {

	// (Set of String) Nonempty set of uppercase CQL privileges.
	// Nonempty set of uppercase CQL privileges.
	// +listType=set
	Privileges []*string `json:"privileges,omitempty" tf:"privileges,omitempty"`

	// (String) Role that receives these privileges.
	// Role that receives these privileges.
	Role *string `json:"role,omitempty" tf:"role,omitempty"`
}

type TableGrantsGrantParameters struct {

	// (Set of String) Nonempty set of uppercase CQL privileges.
	// Nonempty set of uppercase CQL privileges.
	// +kubebuilder:validation:Optional
	// +listType=set
	Privileges []*string `json:"privileges" tf:"privileges,omitempty"`

	// (String) Role that receives these privileges.
	// Role that receives these privileges.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1.Role
	// +kubebuilder:validation:Optional
	Role *string `json:"role,omitempty" tf:"role,omitempty"`

	// Reference to a Role in access to populate role.
	// +kubebuilder:validation:Optional
	RoleRef *v2.NamespacedReference `json:"roleRef,omitempty" tf:"-"`

	// Selector for a Role in access to populate role.
	// +kubebuilder:validation:Optional
	RoleSelector *v2.NamespacedSelector `json:"roleSelector,omitempty" tf:"-"`
}

type TableGrantsInitParameters struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	Grant []TableGrantsGrantInitParameters `json:"grant,omitempty" tf:"grant,omitempty"`
}

type TableGrantsObservation struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	Grant []TableGrantsGrantObservation `json:"grant,omitempty" tf:"grant,omitempty"`

	// (String) Name of the keyspace, or keyspace.table for a table.
	ID *string `json:"id,omitempty" tf:"id,omitempty"`

	// (String) Name of the keyspace.
	// Name of the keyspace.
	Keyspace *string `json:"keyspace,omitempty" tf:"keyspace,omitempty"`
}

type TableGrantsParameters struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	// +kubebuilder:validation:Optional
	Grant []TableGrantsGrantParameters `json:"grant,omitempty" tf:"grant,omitempty"`

	// (String) Name of the keyspace.
	// Name of the keyspace.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1.Keyspace
	// +kubebuilder:validation:Optional
	Keyspace *string `json:"keyspace,omitempty" tf:"keyspace,omitempty"`

	// Reference to a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceRef *v2.NamespacedReference `json:"keyspaceRef,omitempty" tf:"-"`

	// Selector for a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceSelector *v2.NamespacedSelector `json:"keyspaceSelector,omitempty" tf:"-"`
}

// TableGrantsSpec defines the desired state of TableGrants
type TableGrantsSpec struct {
	v2.ManagedResourceSpec `json:",inline"`
	ForProvider            TableGrantsParameters `json:"forProvider"`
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
	InitProvider TableGrantsInitParameters `json:"initProvider,omitempty"`
}

// TableGrantsStatus defines the observed state of TableGrants.
type TableGrantsStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               TableGrantsObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// TableGrants is the Schema for the TableGrantss API. Manages all direct grants on this table. Omit grant blocks to revoke all direct grants on this resource. Inherited permissions are outside its scope.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,scylladb}
type TableGrants struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              TableGrantsSpec   `json:"spec"`
	Status            TableGrantsStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TableGrantsList contains a list of TableGrantss
type TableGrantsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TableGrants `json:"items"`
}

// Repository type metadata.
var (
	TableGrants_Kind             = "TableGrants"
	TableGrants_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: TableGrants_Kind}.String()
	TableGrants_KindAPIVersion   = TableGrants_Kind + "." + CRDGroupVersion.String()
	TableGrants_GroupVersionKind = CRDGroupVersion.WithKind(TableGrants_Kind)
)

func init() {
	SchemeBuilder.Register(&TableGrants{}, &TableGrantsList{})
}
