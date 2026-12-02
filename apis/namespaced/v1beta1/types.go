package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
)

// AuthenticationMode selects the CQL authentication exchange.
type AuthenticationMode string

const (
	AuthenticationModeCertificate AuthenticationMode = "Certificate"
	AuthenticationModePassword    AuthenticationMode = "Password"
)

// A ProviderConfigSpec defines the desired state of a ProviderConfig.
// +kubebuilder:validation:XValidation:rule="!has(self.passwordSecretRef) || (has(self.authMode) && self.authMode == 'Password')",message="passwordSecretRef requires Password authMode"
// +kubebuilder:validation:XValidation:rule="!has(self.rotationPasswordSecretRef) || (has(self.authMode) && self.authMode == 'Password')",message="rotationPasswordSecretRef requires Password authMode"
type ProviderConfigSpec struct {
	// Host is the CQL endpoint, including the TLS port, e.g. db.example.org:9142.
	// +kubebuilder:validation:MinLength=1
	Host string `json:"host"`

	// AuthMode selects certificate or password authentication over verified TLS.
	// +kubebuilder:validation:Enum=Certificate;Password
	// +kubebuilder:default=Certificate
	// +optional
	AuthMode AuthenticationMode `json:"authMode,omitempty"`

	// PasswordSecretRef selects a separate Secret containing username and password.
	// If omitted in Password mode, both keys come from Credentials.SecretRef.
	// +optional
	PasswordSecretRef *TLSSecretReference `json:"passwordSecretRef,omitempty"`

	// RotationPasswordSecretRef selects an explicitly authorized next password for
	// the same login. It is used only when the current password is rejected.
	// +optional
	RotationPasswordSecretRef *RotationPasswordSecretReference `json:"rotationPasswordSecretRef,omitempty"`

	// SystemAuthKeyspace overrides the Terraform provider's default auth keyspace.
	// +optional
	SystemAuthKeyspace string `json:"systemAuthKeyspace,omitempty"`

	// Credentials select the CA bundle and optional client certificate, plus password credentials when no separate Secret is selected.
	Credentials ProviderCredentials `json:"credentials"`
}

// ProviderCredentials select the Kubernetes Secret containing connection credentials.
type ProviderCredentials struct {
	// Source of the provider credentials.
	// +kubebuilder:validation:Enum=Secret
	Source xpv2.CredentialsSource `json:"source"`

	// SecretRef identifies the TLS Secret.
	SecretRef TLSSecretReference `json:"secretRef"`
}

// TLSSecretReference identifies a Secret used for CQL connection credentials.
type TLSSecretReference struct {
	// Name of the Secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Namespace is required for a cluster-scoped configuration. A namespaced
	// configuration can only use a Secret from its own namespace.
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

type RotationPasswordSecretReference struct {
	TLSSecretReference `json:",inline"`

	// Key selects the password from the Secret.
	// +kubebuilder:validation:MinLength=1
	Key string `json:"key"`
}

// A ProviderConfigStatus reflects the observed state of a ProviderConfig.
type ProviderConfigStatus struct {
	xpv2.ProviderConfigStatus `json:",inline"`
}

// +kubebuilder:object:root=true

// A ProviderConfig configures a ScyllaDB provider.
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="SECRET-NAME",type="string",JSONPath=".spec.credentials.secretRef.name",priority=1
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,provider,scylladb}
type ProviderConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProviderConfigSpec   `json:"spec"`
	Status ProviderConfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ProviderConfigList contains a list of ProviderConfig.
type ProviderConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ProviderConfig `json:"items"`
}

// +kubebuilder:object:root=true

// A ProviderConfigUsage indicates that a resource is using a ProviderConfig.
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="CONFIG-NAME",type="string",JSONPath=".providerConfigRef.name"
// +kubebuilder:printcolumn:name="RESOURCE-KIND",type="string",JSONPath=".resourceRef.kind"
// +kubebuilder:printcolumn:name="RESOURCE-NAME",type="string",JSONPath=".resourceRef.name"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,provider,scylladb}
type ProviderConfigUsage struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	xpv2.TypedProviderConfigUsage `json:",inline"`
}

// +kubebuilder:object:root=true

// ProviderConfigUsageList contains a list of ProviderConfigUsage
type ProviderConfigUsageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ProviderConfigUsage `json:"items"`
}

// +kubebuilder:object:root=true

// A ClusterProviderConfig configures a ScyllaDB provider.
// +kubebuilder:validation:XValidation:rule="has(self.spec.credentials.secretRef.namespace) && size(self.spec.credentials.secretRef.namespace) > 0",message="cluster configuration requires an explicit credential Secret namespace"
// +kubebuilder:validation:XValidation:rule="!has(self.spec.passwordSecretRef) || (has(self.spec.passwordSecretRef.namespace) && size(self.spec.passwordSecretRef.namespace) > 0)",message="cluster configuration requires an explicit password Secret namespace"
// +kubebuilder:validation:XValidation:rule="!has(self.spec.rotationPasswordSecretRef) || (has(self.spec.rotationPasswordSecretRef.namespace) && size(self.spec.rotationPasswordSecretRef.namespace) > 0)",message="cluster configuration requires an explicit rotation password Secret namespace"
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="SECRET-NAME",type="string",JSONPath=".spec.credentials.secretRef.name",priority=1
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:resource:scope=Cluster,categories={crossplane,provider,scylladb}
type ClusterProviderConfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ProviderConfigSpec   `json:"spec"`
	Status ProviderConfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ClusterProviderConfigList contains a list of ProviderConfig.
type ClusterProviderConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ClusterProviderConfig `json:"items"`
}
