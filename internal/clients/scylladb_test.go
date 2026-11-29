package clients

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusteraccess "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/access/v1alpha1"
	cluster "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/v1beta1"
	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

func testTLSData(t *testing.T) map[string][]byte {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return map[string][]byte{
		"ca.crt": certPEM, "tls.crt": certPEM,
		"tls.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}),
	}
}

func checkTLSConfig(t *testing.T, config terraform.ProviderConfiguration, expected map[string][]byte, workspace string) {
	t.Helper()
	if config["host"] != "scylla.example.org:9142" || config["skip_host_verification"] != false {
		t.Fatal("incorrect CQL endpoint or TLS verification disabled")
	}
	auth := config["auth_tls"].(map[string]any)
	for key, path := range map[string]string{"ca.crt": config["ca_cert_file"].(string), "tls.crt": auth["cert_file"].(string), "tls.key": auth["key_file"].(string)} {
		if filepath.Dir(filepath.Dir(path)) != workspace {
			t.Fatalf("%s is outside the managed resource workspace", key)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("%s was not written with private permissions", key)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, expected[key]) {
			t.Fatalf("unexpected contents of %s", key)
		}
	}
	if _, err := tls.LoadX509KeyPair(auth["cert_file"].(string), auth["key_file"].(string)); err != nil {
		t.Fatal("configured files do not provide a usable client identity")
	}
	body, err := json.Marshal(config)
	if err != nil || bytes.Contains(body, []byte("-----BEGIN")) {
		t.Fatal("provider configuration must only contain references to TLS files")
	}
}

func TestSecretRotationPreservesInFlightIdentity(t *testing.T) {
	tempDir := t.TempDir()
	spec := &namespaced.ProviderConfigSpec{Host: "scylla.example.org:9142"}
	const uid = "test-role"
	first, rotated := testTLSData(t), testTLSData(t)
	a, err := configureTLS(tempDir, uid, spec, first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := configureTLS(tempDir, uid, spec, rotated)
	if err != nil {
		t.Fatal(err)
	}
	if a["ca_cert_file"] == b["ca_cert_file"] {
		t.Fatal("a rotated credential must get a distinct bundle")
	}
	checkTLSConfig(t, a, first, filepath.Join(tempDir, uid))
	checkTLSConfig(t, b, rotated, filepath.Join(tempDir, uid))
}

func TestInvalidTLSInputsFailClosed(t *testing.T) {
	data := testTLSData(t)
	for _, tc := range []struct {
		name, host, uid string
		data            map[string][]byte
	}{
		{"missing port", "db.example.org", "role", data},
		{"bad port", "db.example.org:65536", "role", data},
		{"missing CA", "db.example.org:9142", "role", map[string][]byte{}},
		{"missing client", "db.example.org:9142", "role", map[string][]byte{"ca.crt": data["ca.crt"]}},
		{"mismatched key", "db.example.org:9142", "role", map[string][]byte{"ca.crt": data["ca.crt"], "tls.crt": data["tls.crt"], "tls.key": testTLSData(t)["tls.key"]}},
		{"invalid resource UID", "db.example.org:9142", "..", data},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := configureTLS(dir, types.UID(tc.uid), &namespaced.ProviderConfigSpec{Host: tc.host}, tc.data)
			if err == nil {
				t.Fatal("expected setup failure")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatal("invalid TLS configuration must leave no files behind")
			}
		})
	}
}

func TestTerraformSetupResolvesTLSSecrets(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, cluster.SchemeBuilder.AddToScheme, namespaced.SchemeBuilder.AddToScheme, access.AddToScheme, clusteraccess.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	const host = "scylla.example.org:9142"
	system, tenant := testTLSData(t), testTLSData(t)
	clusterPC := &cluster.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "shared"}, Spec: cluster.ProviderConfigSpec{Host: host, Credentials: cluster.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, SecretRef: cluster.TLSSecretReference{Name: "identity", Namespace: "system"}}}}
	sharedSpec := namespaced.ProviderConfigSpec{Host: host, Credentials: namespaced.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, SecretRef: namespaced.TLSSecretReference{Name: "identity", Namespace: "system"}}}
	sharedPC := &namespaced.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "shared"}, Spec: sharedSpec}
	tenantPC := &namespaced.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "local", Namespace: "tenant"}, Spec: sharedSpec}
	tenantPC.Spec.Credentials.SecretRef.Namespace = ""
	foreignPC := tenantPC.DeepCopy()
	foreignPC.Name = "foreign"
	foreignPC.Spec.Credentials.SecretRef.Namespace = "system"
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(clusterPC, sharedPC, tenantPC, foreignPC,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "identity", Namespace: "system"}, Data: system},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "identity", Namespace: "tenant"}, Data: tenant}).Build()
	legacy := &clusteraccess.Role{}
	legacy.SetProviderConfigReference(&xpv2.Reference{Name: "shared"})
	modern := func(kind, name string) *access.Role {
		r := &access.Role{}
		r.SetNamespace("tenant")
		r.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: kind, Name: name})
		return r
	}
	for _, tc := range []struct {
		name     string
		managed  resource.Managed
		expected map[string][]byte
	}{
		{"legacy", legacy, system},
		{"cluster", modern("ClusterProviderConfig", "shared"), system},
		{"tenant", modern("ProviderConfig", "local"), tenant},
		{"foreign", modern("ProviderConfig", "foreign"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.managed.SetUID(types.UID(tc.name))
			tc.managed.SetName(tc.name)
			cfg, err := TerraformSetupBuilder("1.0", "retailnext/scylladb", "0.1.5")(context.Background(), client, tc.managed)
			if tc.expected == nil {
				if err == nil {
					t.Fatal("a namespaced config must not access another namespace's TLS Secret")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkTLSConfig(t, cfg.Configuration, tc.expected, filepath.Join(os.TempDir(), tc.name))
		})
	}
}
