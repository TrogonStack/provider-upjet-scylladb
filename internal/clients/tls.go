package clients

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/crossplane/upjet/v2/pkg/terraform"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"

	namespacedv1beta1 "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

var keyspaceIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func configureTLS(tempDir string, uid types.UID, spec *namespacedv1beta1.ProviderConfigSpec, data map[string][]byte) (terraform.ProviderConfiguration, error) {
	host, port, err := net.SplitHostPort(spec.Host)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || (net.ParseIP(host) == nil && len(validation.IsDNS1123Subdomain(host)) > 0) {
		return nil, errors.New("host must contain a DNS name or IP address and TCP port")
	}

	configuration := terraform.ProviderConfiguration{"host": spec.Host, "skip_host_verification": false}
	if spec.SystemAuthKeyspace != "" {
		if !keyspaceIdentifier.MatchString(spec.SystemAuthKeyspace) {
			return nil, errors.New("systemAuthKeyspace must be an unquoted CQL identifier")
		}
		configuration["system_auth_keyspace"] = spec.SystemAuthKeyspace
	}

	ca, cert, key := data[corev1.ServiceAccountRootCAKey], data[corev1.TLSCertKey], data[corev1.TLSPrivateKeyKey]
	if !x509.NewCertPool().AppendCertsFromPEM(ca) {
		return nil, errors.New("TLS Secret must contain a PEM CA bundle in ca.crt")
	}
	if _, err := tls.X509KeyPair(cert, key); err != nil {
		return nil, errors.New("TLS Secret must contain a matching certificate and private key in tls.crt and tls.key")
	}

	if len(validation.IsDNS1123Subdomain(string(uid))) != 0 {
		return nil, errors.New("invalid managed resource UID")
	}
	workspace := filepath.Join(tempDir, string(uid))
	if err := os.Mkdir(workspace, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("create TLS workspace: %w", err)
	}
	info, err := os.Lstat(workspace)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("TLS workspace must be a private directory")
	}

	// Include CA and client certificate in the path so an in-flight Terraform
	// operation can finish with a consistent identity during Secret rotation.
	hash := sha256.New()
	hash.Write(ca)
	hash.Write(cert)
	bundle := filepath.Join(workspace, fmt.Sprintf("tls-%x", hash.Sum(nil)))
	if _, err := os.Stat(bundle); errors.Is(err, os.ErrNotExist) {
		if err := installTLSBundle(workspace, bundle, ca, cert, key); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	configuration["ca_cert_file"] = filepath.Join(bundle, corev1.ServiceAccountRootCAKey)
	configuration["auth_tls"] = map[string]any{
		"cert_file": filepath.Join(bundle, corev1.TLSCertKey),
		"key_file":  filepath.Join(bundle, corev1.TLSPrivateKeyKey),
	}
	return configuration, nil
}

func installTLSBundle(workspace, bundle string, ca, cert, key []byte) error {
	staging, err := os.MkdirTemp(workspace, ".tls-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for name, contents := range map[string][]byte{corev1.ServiceAccountRootCAKey: ca, corev1.TLSCertKey: cert, corev1.TLSPrivateKeyKey: key} {
		if err := os.WriteFile(filepath.Join(staging, name), contents, 0600); err != nil {
			return fmt.Errorf("write TLS bundle: %w", err)
		}
	}
	if err := os.Rename(staging, bundle); err != nil {
		// Concurrent reconciles can install the same validated bundle.
		if info, e := os.Stat(bundle); e != nil || !info.IsDir() {
			return fmt.Errorf("install TLS bundle: %w", err)
		}
	}
	return nil
}
