package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cluster "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/v1beta1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

func setRotationReference(t *testing.T, cl client.Client, scope string, reference *namespaced.RotationPasswordSecretReference) {
	t.Helper()
	var pc client.Object
	key := types.NamespacedName{Name: "database"}
	switch scope {
	case "legacy":
		pc = &cluster.ProviderConfig{}
	case "cluster":
		pc = &namespaced.ClusterProviderConfig{}
	default:
		pc = &namespaced.ProviderConfig{}
		key.Namespace = "tenant"
	}
	if err := cl.Get(context.Background(), key, pc); err != nil {
		t.Fatal(err)
	}
	switch p := pc.(type) {
	case *cluster.ProviderConfig:
		p.Spec.RotationPasswordSecretRef = reference
	case *namespaced.ClusterProviderConfig:
		p.Spec.RotationPasswordSecretRef = reference
	case *namespaced.ProviderConfig:
		p.Spec.RotationPasswordSecretRef = reference
	}
	if err := cl.Update(context.Background(), pc); err != nil {
		t.Fatal(err)
	}
}

func rotationSetup(t *testing.T, scope, mode string) (client.Client, resource.Managed, *corev1.Secret, *corev1.Secret, *corev1.Secret) {
	t.Helper()
	tlsSecret, current, next := passwordSecret(t, true), passwordSecret(t, false), passwordSecret(t, false)
	current.Name = "current-login"
	next.Name = "next-login"
	next.ResourceVersion = ""
	next.Data = map[string][]byte{"candidate": next.Data["password"]}
	cl, managed := passwordSetup(t, scope, mode, tlsSecret, current)
	if err := cl.Create(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	setRotationReference(t, cl, scope, &namespaced.RotationPasswordSecretReference{
		TLSSecretReference: namespaced.TLSSecretReference{Name: next.Name, Namespace: next.Namespace},
		Key:                "candidate",
	})
	return cl, managed, tlsSecret, current, next
}

func checkRotationConfiguration(t *testing.T, configuration terraform.ProviderConfiguration, current, next *corev1.Secret) string {
	t.Helper()
	auth, ok := configuration["auth_password"].(map[string]any)
	if !ok {
		t.Fatal("password authentication configuration missing")
	}
	path, ok := auth["rotation_password_file"].(string)
	if !ok || path == "" {
		t.Fatal("explicit rotation credential file missing")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatal("rotation credential file must be private")
	}
	value, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(value, next.Data["candidate"]) {
		t.Fatal("rotation credential file does not match the selected Secret key")
	}
	username, err := os.ReadFile(auth["username_file"].(string))
	if err != nil || !bytes.Equal(username, current.Data["username"]) {
		t.Fatal("rotation changed the configured login identity")
	}
	encoded, err := json.Marshal(configuration)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, next.Data["candidate"]) {
		t.Fatal("rotation credential was embedded in Terraform configuration")
	}
	return path
}

func TestExplicitRotationSecretConfiguresPrivateFile(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, scope := range []string{"namespaced", "cluster", "legacy"} {
		t.Run(scope, func(t *testing.T) {
			cl, managed, _, current, next := rotationSetup(t, scope, "Password")
			if scope == "namespaced" {
				setRotationReference(t, cl, scope, &namespaced.RotationPasswordSecretReference{
					TLSSecretReference: namespaced.TLSSecretReference{Name: next.Name}, Key: "candidate",
				})
			}
			build := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.2.0")
			first, err := build(context.Background(), cl, managed)
			if err != nil {
				t.Fatal(err)
			}
			old := next.DeepCopy()
			oldPath := checkRotationConfiguration(t, first.Configuration, current, old)
			next.Data["candidate"] = passwordSecret(t, false).Data["password"]
			if err := cl.Update(context.Background(), next); err != nil {
				t.Fatal(err)
			}
			second, err := build(context.Background(), cl, managed)
			if err != nil {
				t.Fatal(err)
			}
			if checkRotationConfiguration(t, second.Configuration, current, next) == oldPath {
				t.Fatal("Secret rotation reused the previous immutable credential bundle")
			}
			checkRotationConfiguration(t, first.Configuration, current, old)
		})
	}
}

func TestRotationRequiresTheConfiguredCurrentCredentialSecret(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	cl, managed, _, current, next := rotationSetup(t, "namespaced", "Password")
	if err := cl.Delete(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	_, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.2.0")(context.Background(), cl, managed)
	if err == nil {
		t.Fatal("rotation inferred a current identity after its configured credential Secret was removed")
	}
	if bytes.Contains([]byte(err.Error()), next.Data["candidate"]) {
		t.Fatal("missing-current-credential error exposed the rotation password")
	}
}

func TestRotationSecretMustBeExplicitAndValid(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, tc := range []struct {
		name, scope, mode string
		change            func(*namespaced.RotationPasswordSecretReference, *corev1.Secret)
	}{
		{"certificate mode", "namespaced", "Certificate", func(_ *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) {}},
		{"foreign namespace", "namespaced", "Password", func(ref *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) { ref.Namespace = "other" }},
		{"cluster missing namespace", "cluster", "Password", func(ref *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) { ref.Namespace = "" }},
		{"legacy missing namespace", "legacy", "Password", func(ref *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) { ref.Namespace = "" }},
		{"missing key", "namespaced", "Password", func(ref *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) { ref.Key = "" }},
		{"unknown key", "namespaced", "Password", func(ref *namespaced.RotationPasswordSecretReference, _ *corev1.Secret) { ref.Key = "absent" }},
		{"empty value", "namespaced", "Password", func(_ *namespaced.RotationPasswordSecretReference, secret *corev1.Secret) {
			secret.Data["candidate"] = nil
		}},
		{"nul value", "namespaced", "Password", func(_ *namespaced.RotationPasswordSecretReference, secret *corev1.Secret) {
			secret.Data["candidate"] = append(secret.Data["candidate"], 0)
		}},
		{"oversized value", "namespaced", "Password", func(_ *namespaced.RotationPasswordSecretReference, secret *corev1.Secret) {
			secret.Data["candidate"] = bytes.Repeat([]byte{'x'}, maxCredentialBytes+1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, managed, _, _, next := rotationSetup(t, tc.scope, tc.mode)
			ref := &namespaced.RotationPasswordSecretReference{
				TLSSecretReference: namespaced.TLSSecretReference{Name: next.Name, Namespace: next.Namespace},
				Key:                "candidate",
			}
			tc.change(ref, next)
			setRotationReference(t, cl, tc.scope, ref)
			if err := cl.Update(context.Background(), next); err != nil {
				t.Fatal(err)
			}
			if _, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.2.0")(context.Background(), cl, managed); err == nil {
				t.Fatal("invalid rotation credential configuration accepted")
			} else if value := next.Data["candidate"]; len(value) > 0 && bytes.Contains([]byte(err.Error()), value) {
				t.Fatal("rotation configuration error exposed credential material")
			}
		})
	}
}
