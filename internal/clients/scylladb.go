package clients

import (
	"context"
	"os"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1beta1 "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/v1beta1"
	namespacedv1beta1 "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

const (
	errNoProviderConfig  = "no providerConfigRef provided"
	errGetProviderConfig = "cannot get referenced ProviderConfig"
	errTrackUsage        = "cannot track ProviderConfig usage"
)

// TerraformSetupBuilder configures each managed resource with its selected Secret identity.
func TerraformSetupBuilder(version, providerSource, providerVersion string) terraform.SetupFn {
	return func(ctx context.Context, client client.Client, mg resource.Managed) (terraform.Setup, error) {
		ps := terraform.Setup{
			Version: version,
			Requirement: terraform.ProviderRequirement{
				Source:  providerSource,
				Version: providerVersion,
			},
		}

		pcSpec, err := resolveProviderConfig(ctx, client, mg)
		if err != nil {
			return terraform.Setup{}, errors.Wrap(err, "cannot resolve provider config")
		}

		mode, err := authenticationMode(pcSpec)
		if err != nil {
			return ps, err
		}
		if pcSpec.Credentials.Source != xpv2.CredentialsSourceSecret {
			return ps, errors.New("credentials.source must be Secret")
		}
		ref := pcSpec.Credentials.SecretRef
		if ref.Name == "" || ref.Namespace == "" {
			return ps, errors.New("credential Secret name and namespace are required")
		}
		var secret corev1.Secret
		if err := client.Get(ctx, types.NamespacedName{Namespace: ref.Namespace, Name: ref.Name}, &secret); err != nil {
			return ps, errors.Wrap(err, "cannot read credential Secret")
		}
		var passwordSecret *corev1.Secret
		if mode == namespacedv1beta1.AuthenticationModePassword && pcSpec.PasswordSecretRef != nil {
			passwordRef := pcSpec.PasswordSecretRef
			if passwordRef.Name == "" || passwordRef.Namespace == "" {
				return ps, errors.New("passwordSecretRef name and namespace are required")
			}
			if passwordRef.Name == ref.Name && passwordRef.Namespace == ref.Namespace {
				passwordSecret = &secret
			} else {
				passwordSecret = &corev1.Secret{}
				if err := client.Get(ctx, types.NamespacedName{Namespace: passwordRef.Namespace, Name: passwordRef.Name}, passwordSecret); err != nil {
					return ps, errors.Wrap(err, "cannot read password credential Secret")
				}
			}
		}
		var rotationSecret *corev1.Secret
		if pcSpec.RotationPasswordSecretRef != nil {
			rotationRef := pcSpec.RotationPasswordSecretRef
			if rotationRef.Name == "" || rotationRef.Namespace == "" || rotationRef.Key == "" {
				return ps, errors.New("rotationPasswordSecretRef name, namespace and key are required")
			}
			rotationSecret = &corev1.Secret{}
			if err := client.Get(ctx, types.NamespacedName{Namespace: rotationRef.Namespace, Name: rotationRef.Name}, rotationSecret); err != nil {
				return ps, errors.Wrap(err, "cannot read rotation password Secret")
			}
		}
		ps.Configuration, err = configureCredentials(os.TempDir(), mg.GetUID(), pcSpec, &secret, passwordSecret, rotationSecret)
		return ps, err
	}
}

func resolveProviderConfig(ctx context.Context, crClient client.Client, mg resource.Managed) (*namespacedv1beta1.ProviderConfigSpec, error) {
	switch managed := mg.(type) {
	case resource.LegacyManaged: //nolint:staticcheck // still handling cluster-scoped behavior
		return resolveLegacy(ctx, crClient, managed)
	case resource.ModernManaged:
		return resolveModern(ctx, crClient, managed)
	default:
		return nil, errors.New("resource is not a managed resource")
	}
}

func resolveLegacy(ctx context.Context, client client.Client, mg resource.LegacyManaged) (*namespacedv1beta1.ProviderConfigSpec, error) { //nolint:staticcheck // still handling cluster-scoped behavior
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}
	pc := &clusterv1beta1.ProviderConfig{}
	if err := client.Get(ctx, types.NamespacedName{Name: configRef.Name}, pc); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}

	t := resource.NewLegacyProviderConfigUsageTracker(client, &clusterv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}

	var passwordRef *namespacedv1beta1.TLSSecretReference
	if pc.Spec.PasswordSecretRef != nil {
		passwordRef = &namespacedv1beta1.TLSSecretReference{Name: pc.Spec.PasswordSecretRef.Name, Namespace: pc.Spec.PasswordSecretRef.Namespace}
	}
	return &namespacedv1beta1.ProviderConfigSpec{
		AuthMode:                  pc.Spec.AuthMode,
		PasswordSecretRef:         passwordRef,
		RotationPasswordSecretRef: pc.Spec.RotationPasswordSecretRef,
		Host:                      pc.Spec.Host,
		SystemAuthKeyspace:        pc.Spec.SystemAuthKeyspace,
		Credentials: namespacedv1beta1.ProviderCredentials{
			Source:    pc.Spec.Credentials.Source,
			SecretRef: namespacedv1beta1.TLSSecretReference(pc.Spec.Credentials.SecretRef),
		},
	}, nil
}

func resolveModern(ctx context.Context, crClient client.Client, mg resource.ModernManaged) (*namespacedv1beta1.ProviderConfigSpec, error) {
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}

	var pcSpec namespacedv1beta1.ProviderConfigSpec
	switch configRef.Kind {
	case "ProviderConfig":
		var pc namespacedv1beta1.ProviderConfig
		if err := crClient.Get(ctx, types.NamespacedName{Name: configRef.Name, Namespace: mg.GetNamespace()}, &pc); err != nil {
			return nil, errors.Wrap(err, errGetProviderConfig)
		}
		pcSpec = pc.Spec
		namespace := pcSpec.Credentials.SecretRef.Namespace
		if namespace != "" && namespace != pc.Namespace {
			return nil, errors.New("a namespaced ProviderConfig must reference a TLS Secret in its own namespace")
		}
		pcSpec.Credentials.SecretRef.Namespace = pc.Namespace
		if pcSpec.PasswordSecretRef != nil {
			passwordRef := *pcSpec.PasswordSecretRef
			if passwordRef.Namespace != "" && passwordRef.Namespace != pc.Namespace {
				return nil, errors.New("a namespaced ProviderConfig must reference a password Secret in its own namespace")
			}
			passwordRef.Namespace = pc.Namespace
			pcSpec.PasswordSecretRef = &passwordRef
		}
		if pcSpec.RotationPasswordSecretRef != nil {
			rotationRef := *pcSpec.RotationPasswordSecretRef
			if rotationRef.Namespace != "" && rotationRef.Namespace != pc.Namespace {
				return nil, errors.New("a namespaced ProviderConfig must reference a rotation password Secret in its own namespace")
			}
			rotationRef.Namespace = pc.Namespace
			pcSpec.RotationPasswordSecretRef = &rotationRef
		}
	case "ClusterProviderConfig":
		var pc namespacedv1beta1.ClusterProviderConfig
		if err := crClient.Get(ctx, types.NamespacedName{Name: configRef.Name}, &pc); err != nil {
			return nil, errors.Wrap(err, errGetProviderConfig)
		}
		pcSpec = pc.Spec
	default:
		return nil, errors.New("unknown provider config type")
	}
	t := resource.NewProviderConfigUsageTracker(crClient, &namespacedv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}
	return &pcSpec, nil
}
