package clients

import (
	"bytes"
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
	"unicode/utf8"

	"github.com/crossplane/upjet/v2/pkg/terraform"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"

	namespacedv1beta1 "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

const maxCredentialBytes = 64 * 1024

var keyspaceIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func authenticationMode(spec *namespacedv1beta1.ProviderConfigSpec) (namespacedv1beta1.AuthenticationMode, error) {
	mode := spec.AuthMode
	if mode == "" {
		mode = namespacedv1beta1.AuthenticationModeCertificate
	}
	switch mode {
	case namespacedv1beta1.AuthenticationModeCertificate:
		if spec.PasswordSecretRef != nil {
			return "", errors.New("passwordSecretRef requires Password authMode")
		}
		if spec.RotationPasswordSecretRef != nil {
			return "", errors.New("rotationPasswordSecretRef requires Password authMode")
		}
	case namespacedv1beta1.AuthenticationModePassword:
	default:
		return "", errors.New("authMode must be Certificate or Password")
	}
	return mode, nil
}

func configureTLS(tempDir string, uid types.UID, spec *namespacedv1beta1.ProviderConfigSpec, data map[string][]byte) (terraform.ProviderConfiguration, error) {
	return configureCredentials(tempDir, uid, spec, &corev1.Secret{Data: data}, nil)
}

func configureCredentials(tempDir string, uid types.UID, spec *namespacedv1beta1.ProviderConfigSpec, tlsSecret, passwordSecret *corev1.Secret, rotationSecrets ...*corev1.Secret) (terraform.ProviderConfiguration, error) {
	mode, err := authenticationMode(spec)
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(spec.Host)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || (net.ParseIP(host) == nil && len(validation.IsDNS1123Subdomain(host)) > 0) {
		return nil, errors.New("host must contain a DNS name or IP address and TCP port")
	}
	configuration := terraform.ProviderConfiguration{"host": spec.Host}
	if spec.SystemAuthKeyspace != "" {
		if !keyspaceIdentifier.MatchString(spec.SystemAuthKeyspace) {
			return nil, errors.New("systemAuthKeyspace must be an unquoted CQL identifier")
		}
		configuration["system_auth_keyspace"] = spec.SystemAuthKeyspace
	}
	data := tlsSecret.Data
	ca, cert, key := data[corev1.ServiceAccountRootCAKey], data[corev1.TLSCertKey], data[corev1.TLSPrivateKeyKey]
	if !x509.NewCertPool().AppendCertsFromPEM(ca) {
		return nil, errors.New("credential Secret must contain a PEM CA bundle in ca.crt")
	}
	hasCertificate := len(cert) != 0 || len(key) != 0
	if mode == namespacedv1beta1.AuthenticationModeCertificate || hasCertificate {
		if _, err := tls.X509KeyPair(cert, key); err != nil {
			return nil, errors.New("credential Secret must contain a matching certificate and private key in tls.crt and tls.key")
		}
		hasCertificate = true
	}
	files := map[string][]byte{corev1.ServiceAccountRootCAKey: ca}
	var rotationSecret *corev1.Secret
	if len(rotationSecrets) > 0 {
		rotationSecret = rotationSecrets[0]
	}
	if hasCertificate {
		files[corev1.TLSCertKey], files[corev1.TLSPrivateKeyKey] = cert, key
	}
	if mode == namespacedv1beta1.AuthenticationModePassword {
		if passwordSecret == nil {
			passwordSecret = tlsSecret
		}
		for _, name := range []string{"username", "password"} {
			value := passwordSecret.Data[name]
			if len(value) == 0 || len(value) > maxCredentialBytes || bytes.IndexByte(value, 0) >= 0 || !utf8.Valid(value) {
				return nil, fmt.Errorf("password credential Secret must contain a non-empty UTF-8 %s of at most 64 KiB without NUL bytes", name)
			}
			files[name] = value
		}
		for _, secret := range []*corev1.Secret{tlsSecret, passwordSecret} {
			if secret.UID == "" || secret.ResourceVersion == "" {
				return nil, errors.New("password credential Secrets must have server-assigned identity and resourceVersion")
			}
		}
		if spec.RotationPasswordSecretRef != nil {
			if rotationSecret == nil || spec.RotationPasswordSecretRef.Key == "" {
				return nil, errors.New("an explicit rotation password Secret and key are required")
			}
			value := rotationSecret.Data[spec.RotationPasswordSecretRef.Key]
			if len(value) == 0 || len(value) > maxCredentialBytes || bytes.IndexByte(value, 0) >= 0 || !utf8.Valid(value) {
				return nil, errors.New("rotation password Secret must contain a non-empty UTF-8 selected value of at most 64 KiB without NUL bytes")
			}
			if rotationSecret.UID == "" || rotationSecret.ResourceVersion == "" {
				return nil, errors.New("rotation password Secret must have server-assigned identity and resourceVersion")
			}
			files["rotation-password"] = value
		}
		configuration["auth_mode"] = "password"
	} else {
		configuration["auth_mode"] = "certificate"
	}
	if len(validation.IsDNS1123Subdomain(string(uid))) != 0 {
		return nil, errors.New("invalid managed resource UID")
	}
	workspace := filepath.Join(tempDir, string(uid))
	if err := os.Mkdir(workspace, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("create credential workspace: %w", err)
	}
	if err := privateDirectory(workspace); err != nil {
		return nil, err
	}

	hash := sha256.New()
	if mode == namespacedv1beta1.AuthenticationModePassword {
		// Secret versions identify rotation without exposing a password-derived hash.
		fmt.Fprintf(hash, "%q:%q:%q:%q:%q", mode, tlsSecret.UID, tlsSecret.ResourceVersion, passwordSecret.UID, passwordSecret.ResourceVersion)
		if spec.RotationPasswordSecretRef != nil {
			fmt.Fprintf(hash, ":%q:%q:%q", rotationSecret.UID, rotationSecret.ResourceVersion, spec.RotationPasswordSecretRef.Key)
		}
	} else {
		hash.Write(ca)
		hash.Write(cert)
	}
	bundle := filepath.Join(workspace, fmt.Sprintf("credentials-%x", hash.Sum(nil)))
	if _, err := os.Lstat(bundle); errors.Is(err, os.ErrNotExist) {
		if err := installCredentialBundle(workspace, bundle, files); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if err := verifyCredentialBundle(bundle, files); err != nil {
		return nil, err
	}
	configuration["ca_cert_file"] = filepath.Join(bundle, corev1.ServiceAccountRootCAKey)
	if hasCertificate {
		configuration["auth_tls"] = map[string]any{
			"cert_file": filepath.Join(bundle, corev1.TLSCertKey),
			"key_file":  filepath.Join(bundle, corev1.TLSPrivateKeyKey),
		}
	}
	if mode == namespacedv1beta1.AuthenticationModePassword {
		configuration["auth_password"] = map[string]any{
			"username_file": filepath.Join(bundle, "username"),
			"password_file": filepath.Join(bundle, "password"),
		}
		if spec.RotationPasswordSecretRef != nil {
			configuration["auth_password"].(map[string]any)["rotation_password_file"] = filepath.Join(bundle, "rotation-password")
		}
	}
	return configuration, nil
}

func privateDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return errors.New("credential workspace must be a private directory")
	}
	return nil
}

func verifyCredentialBundle(bundle string, files map[string][]byte) error {
	if err := privateDirectory(bundle); err != nil {
		return err
	}
	for name, expected := range files {
		path := filepath.Join(bundle, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return errors.New("credential bundle must contain private regular files")
		}
		actual, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(actual, expected) {
			return errors.New("credential bundle does not match the selected Secret version")
		}
	}
	return nil
}

func installCredentialBundle(workspace, bundle string, files map[string][]byte) error {
	staging, err := os.MkdirTemp(workspace, ".credentials-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(staging, name), contents, 0600); err != nil {
			return fmt.Errorf("write credential bundle: %w", err)
		}
	}
	if err := os.Rename(staging, bundle); err != nil {
		if err := verifyCredentialBundle(bundle, files); err != nil {
			return errors.New("cannot install immutable credential bundle")
		}
	}
	return nil
}
