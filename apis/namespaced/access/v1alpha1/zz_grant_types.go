// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

type GrantInitParameters struct {

	// (String) Table name when the scope is TABLE.
	// Table name when the scope is TABLE.
	Identifier *string `json:"identifier,omitempty" tf:"identifier,omitempty"`

	// (String) Keyspace containing the resource. Required for KEYSPACE and TABLE.
	// Keyspace containing the resource. Required for KEYSPACE and TABLE.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1.Keyspace
	Keyspace *string `json:"keyspace,omitempty" tf:"keyspace,omitempty"`

	// Reference to a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceRef *v2.NamespacedReference `json:"keyspaceRef,omitempty" tf:"-"`

	// Selector for a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceSelector *v2.NamespacedSelector `json:"keyspaceSelector,omitempty" tf:"-"`

	// (String) Uppercase CQL privilege to grant.
	// Uppercase CQL privilege to grant.
	Privilege *string `json:"privilege,omitempty" tf:"privilege,omitempty"`

	// (String) CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	// CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	ResourceType *string `json:"resourceType,omitempty" tf:"resource_type,omitempty"`

	// (String) Role receiving the privilege.
	// Role receiving the privilege.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1.Role
	RoleName *string `json:"roleName,omitempty" tf:"role_name,omitempty"`

	// Reference to a Role in access to populate roleName.
	// +kubebuilder:validation:Optional
	RoleNameRef *v2.NamespacedReference `json:"roleNameRef,omitempty" tf:"-"`

	// Selector for a Role in access to populate roleName.
	// +kubebuilder:validation:Optional
	RoleNameSelector *v2.NamespacedSelector `json:"roleNameSelector,omitempty" tf:"-"`
}

type GrantObservation struct {

	// (String) Grant identity in role|privilege|resource_type|keyspace|identifier format. Unused trailing fields are empty.
	ID *string `json:"id,omitempty" tf:"id,omitempty"`

	// (String) Table name when the scope is TABLE.
	// Table name when the scope is TABLE.
	Identifier *string `json:"identifier,omitempty" tf:"identifier,omitempty"`

	// (String) Keyspace containing the resource. Required for KEYSPACE and TABLE.
	// Keyspace containing the resource. Required for KEYSPACE and TABLE.
	Keyspace *string `json:"keyspace,omitempty" tf:"keyspace,omitempty"`

	// (List of String) Direct permissions held by the role on this exact resource.
	// Direct permissions held by the role on this exact resource.
	Permissions []*string `json:"permissions,omitempty" tf:"permissions,omitempty"`

	// (String) Uppercase CQL privilege to grant.
	// Uppercase CQL privilege to grant.
	Privilege *string `json:"privilege,omitempty" tf:"privilege,omitempty"`

	// (String) CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	// CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	ResourceType *string `json:"resourceType,omitempty" tf:"resource_type,omitempty"`

	// (String) Role receiving the privilege.
	// Role receiving the privilege.
	RoleName *string `json:"roleName,omitempty" tf:"role_name,omitempty"`
}

type GrantParameters struct {

	// (String) Table name when the scope is TABLE.
	// Table name when the scope is TABLE.
	// +kubebuilder:validation:Optional
	Identifier *string `json:"identifier,omitempty" tf:"identifier,omitempty"`

	// (String) Keyspace containing the resource. Required for KEYSPACE and TABLE.
	// Keyspace containing the resource. Required for KEYSPACE and TABLE.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1.Keyspace
	// +kubebuilder:validation:Optional
	Keyspace *string `json:"keyspace,omitempty" tf:"keyspace,omitempty"`

	// Reference to a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceRef *v2.NamespacedReference `json:"keyspaceRef,omitempty" tf:"-"`

	// Selector for a Keyspace in schema to populate keyspace.
	// +kubebuilder:validation:Optional
	KeyspaceSelector *v2.NamespacedSelector `json:"keyspaceSelector,omitempty" tf:"-"`

	// (String) Uppercase CQL privilege to grant.
	// Uppercase CQL privilege to grant.
	// +kubebuilder:validation:Optional
	Privilege *string `json:"privilege,omitempty" tf:"privilege,omitempty"`

	// (String) CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	// CQL resource scope: ALL KEYSPACES, KEYSPACE, or TABLE.
	// +kubebuilder:validation:Optional
	ResourceType *string `json:"resourceType,omitempty" tf:"resource_type,omitempty"`

	// (String) Role receiving the privilege.
	// Role receiving the privilege.
	// +crossplane:generate:reference:type=github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1.Role
	// +kubebuilder:validation:Optional
	RoleName *string `json:"roleName,omitempty" tf:"role_name,omitempty"`

	// Reference to a Role in access to populate roleName.
	// +kubebuilder:validation:Optional
	RoleNameRef *v2.NamespacedReference `json:"roleNameRef,omitempty" tf:"-"`

	// Selector for a Role in access to populate roleName.
	// +kubebuilder:validation:Optional
	RoleNameSelector *v2.NamespacedSelector `json:"roleNameSelector,omitempty" tf:"-"`
}

// GrantSpec defines the desired state of Grant
type GrantSpec struct {
	v2.ManagedResourceSpec `json:",inline"`
	ForProvider            GrantParameters `json:"forProvider"`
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
	InitProvider GrantInitParameters `json:"initProvider,omitempty"`
}

// GrantStatus defines the observed state of Grant.
type GrantStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               GrantObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// Grant is the Schema for the Grants API. Manages one direct privilege for a role on a database resource.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,scylladb}
type Grant struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	// +kubebuilder:validation:XValidation:rule="!('*' in self.managementPolicies || 'Create' in self.managementPolicies || 'Update' in self.managementPolicies) || has(self.forProvider.privilege) || (has(self.initProvider) && has(self.initProvider.privilege))",message="spec.forProvider.privilege is a required parameter"
	// +kubebuilder:validation:XValidation:rule="!('*' in self.managementPolicies || 'Create' in self.managementPolicies || 'Update' in self.managementPolicies) || has(self.forProvider.resourceType) || (has(self.initProvider) && has(self.initProvider.resourceType))",message="spec.forProvider.resourceType is a required parameter"
	Spec   GrantSpec   `json:"spec"`
	Status GrantStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// GrantList contains a list of Grants
type GrantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Grant `json:"items"`
}

// Repository type metadata.
var (
	Grant_Kind             = "Grant"
	Grant_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: Grant_Kind}.String()
	Grant_KindAPIVersion   = Grant_Kind + "." + CRDGroupVersion.String()
	Grant_GroupVersionKind = CRDGroupVersion.WithKind(Grant_Kind)
)

func init() {
	SchemeBuilder.Register(&Grant{}, &GrantList{})
}
