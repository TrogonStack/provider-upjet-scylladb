// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

type RoleInitParameters struct {

	// (Boolean) Whether the role can authenticate to the database.
	// Whether the role can authenticate to the database.
	CanLogin *bool `json:"canLogin,omitempty" tf:"can_login,omitempty"`

	// (Boolean) Whether the role has superuser privileges.
	// Whether the role has superuser privileges.
	IsSuperuser *bool `json:"isSuperuser,omitempty" tf:"is_superuser,omitempty"`

	// of-band password changes are not detected.
	// Password to set when creating the role or when this configured value changes. Omit to leave the database password unmanaged.
	PasswordSecretRef *v2.SecretKeySelector `json:"passwordSecretRef,omitempty" tf:"-"`
}

type RoleObservation struct {

	// (Boolean) Whether the role can authenticate to the database.
	// Whether the role can authenticate to the database.
	CanLogin *bool `json:"canLogin,omitempty" tf:"can_login,omitempty"`

	// (String) Name of the database role.
	ID *string `json:"id,omitempty" tf:"id,omitempty"`

	// (Boolean) Whether the role has superuser privileges.
	// Whether the role has superuser privileges.
	IsSuperuser *bool `json:"isSuperuser,omitempty" tf:"is_superuser,omitempty"`

	// (List of String) Names of roles granted directly to this role.
	// Names of roles granted directly to this role.
	MemberOf []*string `json:"memberOf,omitempty" tf:"member_of,omitempty"`
}

type RoleParameters struct {

	// (Boolean) Whether the role can authenticate to the database.
	// Whether the role can authenticate to the database.
	// +kubebuilder:validation:Optional
	CanLogin *bool `json:"canLogin,omitempty" tf:"can_login,omitempty"`

	// (Boolean) Whether the role has superuser privileges.
	// Whether the role has superuser privileges.
	// +kubebuilder:validation:Optional
	IsSuperuser *bool `json:"isSuperuser,omitempty" tf:"is_superuser,omitempty"`

	// of-band password changes are not detected.
	// Password to set when creating the role or when this configured value changes. Omit to leave the database password unmanaged.
	// +kubebuilder:validation:Optional
	PasswordSecretRef *v2.SecretKeySelector `json:"passwordSecretRef,omitempty" tf:"-"`
}

// RoleSpec defines the desired state of Role
type RoleSpec struct {
	v2.ClusterManagedResourceSpec `json:",inline"`
	ForProvider                   RoleParameters `json:"forProvider"`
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
	InitProvider RoleInitParameters `json:"initProvider,omitempty"`
}

// RoleStatus defines the observed state of Role.
type RoleStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               RoleObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// Role is the Schema for the Roles API. Manages a database role, its login and superuser flags, and an optional password. Reports the direct memberships recorded by the database.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Cluster,categories={crossplane,managed,scylladb}
type Role struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              RoleSpec   `json:"spec"`
	Status            RoleStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// RoleList contains a list of Roles
type RoleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Role `json:"items"`
}

// Repository type metadata.
var (
	Role_Kind             = "Role"
	Role_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: Role_Kind}.String()
	Role_KindAPIVersion   = Role_Kind + "." + CRDGroupVersion.String()
	Role_GroupVersionKind = CRDGroupVersion.WithKind(Role_Kind)
)

func init() {
	SchemeBuilder.Register(&Role{}, &RoleList{})
}
