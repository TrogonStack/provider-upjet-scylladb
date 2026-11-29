package clients

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"

	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
	"github.com/TrogonStack/provider-upjet-scylladb/config"
)

func TestTerraformWireContract(t *testing.T) {
	binary := os.Getenv("TEST_TERRAFORM")
	if binary == "" {
		t.Skip("make test-terraform-contract supplies the local Terraform mirror")
	}
	dir := t.TempDir()
	providerConfig, err := configureTLS(dir, "wire-test", &namespaced.ProviderConfigSpec{
		Host: "database.example.org:9142", SystemAuthKeyspace: "system_auth",
	}, testTLSData(t))
	if err != nil {
		t.Fatal(err)
	}

	provider := config.GetProviderNamespaced()
	setup := terraform.Setup{
		Version:       os.Getenv("TERRAFORM_VERSION"),
		Requirement:   terraform.ProviderRequirement{Source: os.Getenv("TERRAFORM_PROVIDER_SOURCE"), Version: os.Getenv("TERRAFORM_PROVIDER_VERSION")},
		Configuration: providerConfig,
	}
	for _, tc := range []struct {
		externalName, forProvider string
		managed                   resource.Terraformed
	}{
		{"reader", `{"canLogin":false,"isSuperuser":false}`, &access.Role{}},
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
					t.Fatalf("terraform %s failed: %v\n%s", args[0], err, output)
				}
			}
		})
	}
}
