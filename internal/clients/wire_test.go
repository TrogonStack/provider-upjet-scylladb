package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"

	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	schema "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
	"github.com/TrogonStack/provider-upjet-scylladb/config"
)

func TestTerraformWireContract(t *testing.T) {
	binary := os.Getenv("TEST_TERRAFORM")
	if binary == "" {
		t.Skip("make test-terraform-contract supplies the local Terraform mirror")
	}
	t.Setenv("TMPDIR", t.TempDir())
	providerConfig, err := configureTLS(t.TempDir(), "wire-test", &namespaced.ProviderConfigSpec{
		Host: "database.example.org:9142", SystemAuthKeyspace: "system_auth",
	}, testTLSData(t))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name          string
		configuration terraform.ProviderConfiguration
		credentials   map[string][]byte
	}{{name: "certificate", configuration: providerConfig}}
	for _, clientCertificate := range []bool{false, true} {
		secret := passwordSecret(t, clientCertificate)
		cl, managed := passwordSetup(t, "namespaced", "Password", secret)
		setup, err := TerraformSetupBuilder(os.Getenv("TERRAFORM_VERSION"), os.Getenv("TERRAFORM_PROVIDER_SOURCE"), os.Getenv("TERRAFORM_PROVIDER_VERSION"))(context.Background(), cl, managed)
		if err != nil {
			t.Fatal(err)
		}
		name := "password-tls"
		if clientCertificate {
			name = "password-mtls"
		}
		cases = append(cases, struct {
			name          string
			configuration terraform.ProviderConfiguration
			credentials   map[string][]byte
		}{name, setup.Configuration, secret.Data})
	}
	provider := config.GetProviderNamespaced()
	for _, authentication := range cases {
		t.Run(authentication.name, func(t *testing.T) {
			setup := terraform.Setup{
				Version:       os.Getenv("TERRAFORM_VERSION"),
				Requirement:   terraform.ProviderRequirement{Source: os.Getenv("TERRAFORM_PROVIDER_SOURCE"), Version: os.Getenv("TERRAFORM_PROVIDER_VERSION")},
				Configuration: authentication.configuration,
			}
			for _, tc := range []struct {
				externalName, forProvider string
				managed                   resource.Terraformed
			}{
				{"reader", `{"canLogin":false,"isSuperuser":false}`, &access.Role{}},
				{"reports", `{"replication":{"class":"SimpleStrategy","replicationFactor":1},"durableWrites":true,"deletionProtection":true}`, &schema.Keyspace{}},
				{"reader|SELECT|KEYSPACE|reports|", `{"roleName":"reader","privilege":"SELECT","resourceType":"KEYSPACE","keyspace":"reports"}`, &access.Grant{}},
				{"analytics", `{"grant":[{"role":"reader","privileges":["SELECT"]}]}`, &access.KeyspaceGrants{}},
				{"daily", `{"keyspace":"reports","grant":[{"role":"reader","privileges":["SELECT"]}]}`, &access.TableGrants{}},
			} {
				t.Run(tc.managed.GetTerraformResourceType(), func(t *testing.T) {
					if err := json.Unmarshal([]byte(`{"metadata":{"name":"example"},"spec":{"forProvider":`+tc.forProvider+`}}`), tc.managed); err != nil {
						t.Fatal(err)
					}
					meta.SetExternalName(tc.managed, tc.externalName)
					dir := t.TempDir()
					cfg := provider.Resources[tc.managed.GetTerraformResourceType()]
					fp, err := terraform.NewFileProducer(t.Context(), nil, dir, tc.managed, setup, cfg)
					if err != nil {
						t.Fatal(err)
					}
					params, err := tc.managed.GetParameters()
					if err != nil {
						t.Fatal(err)
					}
					id, err := cfg.ExternalName.GetIDFn(t.Context(), tc.externalName, params, nil)
					if err != nil {
						t.Fatal(err)
					}
					if err := fp.EnsureTFState(t.Context(), id); err != nil {
						t.Fatal(err)
					}
					if _, err := fp.WriteMainTF(); err != nil {
						t.Fatal(err)
					}
					for _, args := range [][]string{{"init", "-input=false", "-backend=false"}, {"validate", "-no-color"}, {"show", "-json"}} {
						command := exec.CommandContext(t.Context(), binary, args...)
						command.Dir = dir
						if output, err := command.CombinedOutput(); err != nil {
							for _, value := range authentication.credentials {
								output = bytes.ReplaceAll(output, value, []byte("[REDACTED]"))
							}
							t.Fatalf("terraform %s failed: %v\n%s", args[0], err, output)
						}
					}
					for _, file := range []string{"main.tf.json", "terraform.tfstate"} {
						contents, err := os.ReadFile(filepath.Join(dir, file))
						if err != nil {
							t.Fatal(err)
						}
						for _, value := range authentication.credentials {
							if bytes.Contains(contents, value) {
								t.Fatal("Terraform configuration or state exposed credential material")
							}
						}
					}
				})
			}
		})
	}
}
