package clients

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusteraccess "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/access/v1alpha1"
	cluster "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/v1beta1"
	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

func passwordSecret(t *testing.T, withCertificate bool) *corev1.Secret {
	t.Helper()
	data := testTLSData(t)
	if !withCertificate {
		delete(data, corev1.TLSCertKey)
		delete(data, corev1.TLSPrivateKeyKey)
	}
	for _, key := range []string{"username", "password"} {
		value := make([]byte, 24)
		if _, err := rand.Read(value); err != nil {
			t.Fatal(err)
		}
		data[key] = []byte(hex.EncodeToString(value))
	}
	identity := make([]byte, 12)
	if _, err := rand.Read(identity); err != nil {
		t.Fatal(err)
	}
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "login", Namespace: "tenant", UID: types.UID("credential-" + hex.EncodeToString(identity)), ResourceVersion: "1"}, Data: data}
}

func passwordSetup(t *testing.T, scope, mode string, secret *corev1.Secret, passwordSecret ...*corev1.Secret) (client.Client, resource.Managed) {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, cluster.SchemeBuilder.AddToScheme, namespaced.SchemeBuilder.AddToScheme, access.AddToScheme, clusteraccess.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	payload := `{"metadata":{"name":"database","namespace":"tenant"},"spec":{"host":"database.example.org:9142","authMode":"` + mode + `","credentials":{"source":"Secret","secretRef":{"name":"login","namespace":"tenant"}}}}`
	if len(passwordSecret) != 0 {
		payload = strings.Replace(payload, `"credentials":`, `"passwordSecretRef":{"name":"`+passwordSecret[0].Name+`","namespace":"`+passwordSecret[0].Namespace+`"},"credentials":`, 1)
	}
	var pc client.Object
	var managed resource.Managed
	switch scope {
	case "legacy":
		pc = &cluster.ProviderConfig{}
		r := &clusteraccess.Role{}
		r.SetProviderConfigReference(&xpv2.Reference{Name: "database"})
		managed = r
	case "cluster":
		pc = &namespaced.ClusterProviderConfig{}
		r := &access.Role{}
		r.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "database"})
		managed = r
	default:
		pc = &namespaced.ProviderConfig{}
		r := &access.Role{}
		r.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "database"})
		managed = r
	}
	if err := json.Unmarshal([]byte(payload), pc); err != nil {
		t.Fatal(err)
	}
	if scope != "namespaced" {
		pc.SetNamespace("")
	}
	managed.SetUID(types.UID("password-" + scope))
	managed.SetName("reader")
	managed.SetNamespace("tenant")
	objects := []client.Object{pc, secret}
	for _, auth := range passwordSecret {
		objects = append(objects, auth)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build(), managed
}

func checkPasswordConfiguration(t *testing.T, configuration terraform.ProviderConfiguration, secret *corev1.Secret, withCertificate bool) {
	t.Helper()
	if configuration["auth_mode"] != "password" {
		t.Fatal("password authentication was not selected")
	}
	auth, ok := configuration["auth_password"].(map[string]any)
	if !ok {
		t.Fatal("password authentication must use credential file references")
	}
	for _, key := range []string{"username", "password"} {
		path, ok := auth[key+"_file"].(string)
		if !ok {
			t.Fatal("missing credential file reference")
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			t.Fatal("credential file must be private and regular")
		}
		for _, dir := range []string{filepath.Dir(path), filepath.Dir(filepath.Dir(path))} {
			info, err := os.Lstat(dir)
			if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
				t.Fatal("credential directories must be private")
			}
		}
		contents, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(contents, secret.Data[key]) {
			t.Fatal("credential file does not contain the selected Secret value")
		}
	}
	_, hasCertificate := configuration["auth_tls"]
	if hasCertificate != withCertificate {
		t.Fatal("client certificate configuration does not match the requested transport")
	}
	serialized, err := json.Marshal(configuration)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range secret.Data {
		if bytes.Contains(serialized, value) {
			t.Fatal("provider configuration exposed a credential value")
		}
	}
}

func TestTerraformSetupPasswordCredentials(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, scope := range []string{"namespaced", "cluster", "legacy"} {
		for _, withCertificate := range []bool{false, true} {
			t.Run(scope+"/"+map[bool]string{false: "tls", true: "mutual-tls"}[withCertificate], func(t *testing.T) {
				secret := passwordSecret(t, withCertificate)
				cl, managed := passwordSetup(t, scope, "Password", secret)
				setup, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")(context.Background(), cl, managed)
				if err != nil {
					t.Fatalf("password Secret could not configure the provider: %v", err)
				}
				checkPasswordConfiguration(t, setup.Configuration, secret, withCertificate)
			})
		}
	}
}

func TestTerraformPasswordSecretRotation(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	secret := passwordSecret(t, false)
	cl, managed := passwordSetup(t, "namespaced", "Password", secret)
	build := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")
	first, err := build(context.Background(), cl, managed)
	if err != nil {
		t.Fatal(err)
	}
	original := secret.DeepCopy()
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(secret), secret); err != nil {
		t.Fatal(err)
	}
	secret.Data["password"] = passwordSecret(t, false).Data["password"]
	if err := cl.Update(context.Background(), secret); err != nil {
		t.Fatal(err)
	}
	rotated, err := build(context.Background(), cl, managed)
	if err != nil {
		t.Fatal(err)
	}
	if first.Configuration["auth_password"].(map[string]any)["password_file"] == rotated.Configuration["auth_password"].(map[string]any)["password_file"] {
		t.Fatal("rotation must publish a new immutable credential bundle")
	}
	checkPasswordConfiguration(t, first.Configuration, original, false)
	checkPasswordConfiguration(t, rotated.Configuration, secret, false)
}

func TestTerraformSetupSeparatePasswordSecret(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, scope := range []string{"namespaced", "cluster", "legacy"} {
		t.Run(scope, func(t *testing.T) {
			tlsSecret := passwordSecret(t, true)
			delete(tlsSecret.Data, "username")
			delete(tlsSecret.Data, "password")
			authSecret := passwordSecret(t, false)
			authSecret.Name = "login-password"
			authSecret.UID = "password-secret"
			delete(authSecret.Data, "ca.crt")
			cl, managed := passwordSetup(t, scope, "Password", tlsSecret, authSecret)
			setup, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")(context.Background(), cl, managed)
			if err != nil {
				t.Fatal(err)
			}
			checkPasswordConfiguration(t, setup.Configuration, authSecret, true)
		})
	}
}

func TestIndependentTLSAndPasswordRotation(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	tlsSecret := passwordSecret(t, false)
	delete(tlsSecret.Data, "username")
	delete(tlsSecret.Data, "password")
	authSecret := passwordSecret(t, false)
	authSecret.Name = "login-password"
	authSecret.UID = "password-secret"
	delete(authSecret.Data, "ca.crt")
	cl, managed := passwordSetup(t, "namespaced", "Password", tlsSecret, authSecret)
	build := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")
	first, err := build(context.Background(), cl, managed)
	if err != nil {
		t.Fatal(err)
	}
	originalAuth := authSecret.DeepCopy()
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(authSecret), authSecret); err != nil {
		t.Fatal(err)
	}
	authSecret.Data["password"] = passwordSecret(t, false).Data["password"]
	if err := cl.Update(context.Background(), authSecret); err != nil {
		t.Fatal(err)
	}
	second, err := build(context.Background(), cl, managed)
	if err != nil {
		t.Fatal(err)
	}
	if first.Configuration["auth_password"].(map[string]any)["password_file"] == second.Configuration["auth_password"].(map[string]any)["password_file"] {
		t.Fatal("password rotation reused an in-flight credential bundle")
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(tlsSecret), tlsSecret); err != nil {
		t.Fatal(err)
	}
	tlsSecret.Data["ca.crt"] = testTLSData(t)["ca.crt"]
	if err := cl.Update(context.Background(), tlsSecret); err != nil {
		t.Fatal(err)
	}
	third, err := build(context.Background(), cl, managed)
	if err != nil {
		t.Fatal(err)
	}
	if second.Configuration["ca_cert_file"] == third.Configuration["ca_cert_file"] {
		t.Fatal("CA rotation reused an in-flight credential bundle")
	}
	checkPasswordConfiguration(t, first.Configuration, originalAuth, false)
	checkPasswordConfiguration(t, second.Configuration, authSecret, false)
	checkPasswordConfiguration(t, third.Configuration, authSecret, false)
}

func TestPasswordSetupRejectsInvalidSecretsWithoutFallback(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, tc := range []struct {
		name, scope, mode string
		mutate            func(*corev1.Secret, *corev1.Secret)
	}{
		{"unknown mode", "namespaced", "Unknown", func(_, _ *corev1.Secret) {}},
		{"foreign password namespace", "namespaced", "Password", func(_, auth *corev1.Secret) { auth.Namespace = "foreign" }},
		{"missing cluster password namespace", "cluster", "Password", func(_, auth *corev1.Secret) { auth.Namespace = "" }},
		{"missing legacy password namespace", "legacy", "Password", func(_, auth *corev1.Secret) { auth.Namespace = "" }},
		{"certificate with password reference", "namespaced", "Certificate", func(_, _ *corev1.Secret) {}},
		{"missing username", "namespaced", "Password", func(_, auth *corev1.Secret) { delete(auth.Data, "username") }},
		{"empty password", "namespaced", "Password", func(_, auth *corev1.Secret) { auth.Data["password"] = nil }},
		{"NUL username", "namespaced", "Password", func(_, auth *corev1.Secret) { auth.Data["username"] = append(auth.Data["username"], 0) }},
		{"NUL password", "namespaced", "Password", func(_, auth *corev1.Secret) { auth.Data["password"] = append(auth.Data["password"], 0) }},
		{"unpaired client certificate", "namespaced", "Password", func(tls, _ *corev1.Secret) { delete(tls.Data, "tls.key") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tlsSecret, authSecret := passwordSecret(t, true), passwordSecret(t, false)
			authSecret.Name = "login-password"
			authSecret.UID = "password-secret"
			tc.mutate(tlsSecret, authSecret)
			cl, managed := passwordSetup(t, tc.scope, tc.mode, tlsSecret, authSecret)
			_, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")(context.Background(), cl, managed)
			if err == nil {
				t.Fatal("invalid credential configuration was accepted")
			}
			for _, secret := range []*corev1.Secret{tlsSecret, authSecret} {
				for _, key := range []string{"username", "password"} {
					if value := secret.Data[key]; len(value) != 0 && strings.Contains(err.Error(), string(value)) {
						t.Fatal("configuration error exposed a credential value")
					}
				}
			}
		})
	}
}

func TestPasswordSetupBoundsCredentialSize(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, key := range []string{"username", "password"} {
		t.Run(key, func(t *testing.T) {
			secret := passwordSecret(t, false)
			secret.Data[key] = bytes.Repeat([]byte{'x'}, 65537)
			cl, managed := passwordSetup(t, "namespaced", "Password", secret)
			_, err := TerraformSetupBuilder("1.5.7", "trogonstack/scylladb", "0.1.0")(context.Background(), cl, managed)
			if err == nil {
				t.Fatal("oversized credential was materialized")
			}
			workspace := filepath.Join(os.TempDir(), string(managed.GetUID()))
			if _, statErr := os.Stat(workspace); !os.IsNotExist(statErr) {
				t.Fatal("invalid credential left files behind")
			}
		})
	}
}
