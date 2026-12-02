package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/crossplane/crossplane-runtime/v2/pkg/fieldpath"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func rolePasswordInitializer(kube client.Client) managed.Initializer {
	return managed.InitializerFn(func(ctx context.Context, mg resource.Managed) error {
		if !mg.GetDeletionTimestamp().IsZero() {
			return nil
		}
		paved, err := fieldpath.PaveObject(mg)
		if err != nil {
			return errors.New("cannot inspect role password references")
		}
		var inputs []xpv2.SecretKeySelector
		for _, path := range []string{"spec.forProvider.passwordSecretRef", "spec.initProvider.passwordSecretRef"} {
			var ref xpv2.SecretKeySelector
			if err := paved.GetValueInto(path, &ref); fieldpath.IsNotFound(err) {
				continue
			} else if err != nil {
				return errors.New("cannot inspect role password references")
			}
			if ref.Name == "" {
				continue
			}
			if mg.GetNamespace() != "" {
				ref.Namespace = mg.GetNamespace()
			}
			inputs = append(inputs, ref)
		}
		if len(inputs) == 0 {
			return nil
		}
		var output xpv2.SecretReference
		switch owner := mg.(type) {
		case resource.ConnectionSecretWriterTo:
			if ref := owner.GetWriteConnectionSecretToReference(); ref != nil {
				output = *ref
			}
		case resource.LocalConnectionSecretWriterTo:
			if ref := owner.GetWriteConnectionSecretToReference(); ref != nil {
				output = xpv2.SecretReference{Name: ref.Name, Namespace: mg.GetNamespace()}
			}
		}
		if output.Name == "" || output.Namespace == "" {
			return errors.New("roles with a managed password require writeConnectionSecretToRef to retain confirmed credentials across controller restarts")
		}
		for _, input := range inputs {
			if input.Name == output.Name && input.Namespace == output.Namespace {
				return errors.New("role password input and connection output Secrets must be different")
			}
		}
		if kube == nil {
			return errors.New("cannot verify the role credential output Secret")
		}
		var secret corev1.Secret
		err = kube.Get(ctx, types.NamespacedName{Name: output.Name, Namespace: output.Namespace}, &secret)
		if err != nil && !kerrors.IsNotFound(err) {
			return errors.New("cannot read the role credential output Secret")
		}
		if err == nil {
			owner := metav1.GetControllerOf(&secret)
			if owner != nil && owner.UID != mg.GetUID() {
				return errors.New("the role credential output Secret is controlled by another resource")
			}
			if secret.Type != resource.SecretTypeConnection {
				return errors.New("the role output must use the Crossplane connection Secret type")
			}
			if secret.Immutable != nil && *secret.Immutable {
				return errors.New("the role credential output Secret must allow credential updates")
			}
			identity := meta.GetExternalName(mg)
			if identity == "" {
				identity = mg.GetName()
			}
			if username := secret.Data["username"]; len(username) != 0 && string(username) != identity {
				return errors.New("the role credential output Secret belongs to a different database identity")
			}
			for key := range secret.Data {
				if key != "username" && key != "password" && key != "attribute.password" {
					return errors.New("the role credential output Secret contains unrelated data; use a dedicated connection Secret")
				}
			}
		}
		var desired corev1.Secret
		selected := inputs[0]
		if err := kube.Get(ctx, types.NamespacedName{Name: selected.Name, Namespace: selected.Namespace}, &desired); err != nil {
			return errors.New("cannot read the desired role password Secret")
		}
		value := desired.Data[selected.Key]
		if len(value) == 0 || len(value) > 64*1024 || bytes.IndexByte(value, 0) >= 0 || !utf8.Valid(value) {
			return errors.New("the desired role password must contain nonempty UTF-8 without NUL and at most 64 KiB")
		}
		private := mg.GetAnnotations()[ujresource.AnnotationKeyPrivateRawAttribute]
		if private == "" {
			return nil
		}
		var state map[string]json.RawMessage
		if err := json.Unmarshal([]byte(private), &state); err != nil {
			return errors.New("cannot inspect the confirmed role password state")
		}
		if _, applied := state["role_password_applied_v1"]; !applied {
			return nil
		}
		if len(secret.Data["attribute.password"]) != 0 {
			return nil
		}
		policies := mg.GetManagementPolicies()
		if !slices.Contains(policies, xpv2.ManagementActionAll) && !slices.Contains(policies, xpv2.ManagementActionUpdate) {
			return errors.New("reconstructing a lost confirmed role password requires the Update management policy")
		}
		delete(state, "role_password_applied_v1")
		restored, err := json.Marshal(state)
		if err != nil {
			return errors.New("cannot invalidate the lost role password observation")
		}
		original := mg.GetAnnotations()
		annotations := maps.Clone(original)
		annotations[ujresource.AnnotationKeyPrivateRawAttribute] = string(restored)
		mg.SetAnnotations(annotations)
		if err := kube.Update(ctx, mg); err != nil {
			mg.SetAnnotations(original)
			return errors.New("cannot persist invalidation of the lost role password observation")
		}
		return nil
	})
}

func roleConnectionDetails(attributes map[string]any) (map[string][]byte, error) {
	password, ok := attributes["password"].(string)
	if !ok {
		return nil, nil
	}
	username, ok := attributes["role"].(string)
	if !ok || username == "" {
		return nil, errors.New("cannot publish confirmed role credentials without a role identity")
	}
	return map[string][]byte{"username": []byte(username), "password": []byte(password)}, nil
}
