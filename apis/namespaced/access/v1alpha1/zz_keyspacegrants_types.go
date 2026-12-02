// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

type KeyspaceGrantsGrantInitParameters struct {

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

type KeyspaceGrantsGrantObservation struct {

	// (Set of String) Nonempty set of uppercase CQL privileges.
	// Nonempty set of uppercase CQL privileges.
	// +listType=set
	Privileges []*string `json:"privileges,omitempty" tf:"privileges,omitempty"`

	// (String) Role that receives these privileges.
	// Role that receives these privileges.
	Role *string `json:"role,omitempty" tf:"role,omitempty"`
}

type KeyspaceGrantsGrantParameters struct {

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

type KeyspaceGrantsInitParameters struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	Grant []KeyspaceGrantsGrantInitParameters `json:"grant,omitempty" tf:"grant,omitempty"`
}

type KeyspaceGrantsObservation struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	Grant []KeyspaceGrantsGrantObservation `json:"grant,omitempty" tf:"grant,omitempty"`

	// (String) Name of the keyspace, or keyspace.table for a table.
	ID *string `json:"id,omitempty" tf:"id,omitempty"`
}

type KeyspaceGrantsParameters struct {

	// (Block Set) Direct privileges for one role. Each role can appear once. (see below for nested schema)
	// Direct privileges for one role. Each role can appear once.
	// +kubebuilder:validation:Optional
	Grant []KeyspaceGrantsGrantParameters `json:"grant,omitempty" tf:"grant,omitempty"`
}

// KeyspaceGrantsSpec defines the desired state of KeyspaceGrants
type KeyspaceGrantsSpec struct {
	v2.ManagedResourceSpec `json:",inline"`
	ForProvider            KeyspaceGrantsParameters `json:"forProvider"`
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
	InitProvider KeyspaceGrantsInitParameters `json:"initProvider,omitempty"`
}

// KeyspaceGrantsStatus defines the observed state of KeyspaceGrants.
type KeyspaceGrantsStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               KeyspaceGrantsObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// KeyspaceGrants is the Schema for the KeyspaceGrantss API. Manages all direct grants on this keyspace. Omit grant blocks to revoke all direct grants on this resource. Inherited permissions are outside its scope.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,scylladb}
type KeyspaceGrants struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              KeyspaceGrantsSpec   `json:"spec"`
	Status            KeyspaceGrantsStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KeyspaceGrantsList contains a list of KeyspaceGrantss
type KeyspaceGrantsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []KeyspaceGrants `json:"items"`
}

// Repository type metadata.
var (
	KeyspaceGrants_Kind             = "KeyspaceGrants"
	KeyspaceGrants_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: KeyspaceGrants_Kind}.String()
	KeyspaceGrants_KindAPIVersion   = KeyspaceGrants_Kind + "." + CRDGroupVersion.String()
	KeyspaceGrants_GroupVersionKind = CRDGroupVersion.WithKind(KeyspaceGrants_Kind)
)

func init() {
	SchemeBuilder.Register(&KeyspaceGrants{}, &KeyspaceGrantsList{})
}
