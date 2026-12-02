package config

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/resource/fake"
	"github.com/crossplane/upjet/v2/pkg/terraform"
)

type passwordStateResource struct {
	fake.LegacyTerraformed
	Spec map[string]any `json:"spec"`
}

type passwordStateSecrets struct {
	desired, confirmed []byte
}

func (s passwordStateSecrets) GetSecretValue(_ context.Context, selector xpv2.SecretKeySelector) ([]byte, error) {
	if selector.Name != "desired" || selector.Key != "password" {
		return nil, errors.New("unexpected test Secret selector")
	}
	return s.desired, nil
}

func (s passwordStateSecrets) GetSecretData(_ context.Context, reference *xpv2.SecretReference) (map[string][]byte, error) {
	if reference.Name != "confirmed" {
		return nil, errors.New("unexpected test connection Secret")
	}
	return map[string][]byte{"attribute.password": s.confirmed}, nil
}

func TestRolePasswordReconstructionRetainsConfirmedObservation(t *testing.T) {
	resource := &passwordStateResource{
		Spec: map[string]any{"forProvider": map[string]any{"passwordSecretRef": map[string]any{"name": "desired", "namespace": "database", "key": "password"}}},
	}
	resource.SetName("reader")
	resource.SetUID("reader-test")
	meta.SetExternalName(resource, "reader")
	resource.SetWriteConnectionSecretToReference(&xpv2.SecretReference{Name: "confirmed", Namespace: "database"})
	resource.SetAnnotations(map[string]string{ujresource.AnnotationKeyPrivateRawAttribute: `{"role_password_applied_v1":true}`})
	resource.Type = "scylladb_role"
	resource.ConnectionDetailsMapping = map[string]string{"password": "passwordSecretRef"}
	resource.Parameters = map[string]any{"can_login": true, "is_superuser": false}
	resource.Observation = map[string]any{"id": "reader", "role": "reader", "can_login": true, "is_superuser": false}
	secrets := passwordStateSecrets{desired: []byte("${new-literal}%{directive}"), confirmed: []byte("confirmed-test-value")}
	directory := t.TempDir()
	producer, err := terraform.NewFileProducer(t.Context(), secrets, directory, resource,
		terraform.Setup{Version: "1.5.7", Requirement: terraform.ProviderRequirement{Source: "trogonstack/scylladb", Version: "0.2.0"}},
		GetProvider().Resources["scylladb_role"])
	if err != nil {
		t.Fatal(err)
	}
	if err := producer.EnsureTFState(t.Context(), "reader"); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(directory, "terraform.tfstate"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Resources []struct {
			Instances []struct {
				Attributes map[string]any `json:"attributes"`
			} `json:"instances"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(contents, &state); err != nil {
		t.Fatal("cannot parse reconstructed Terraform state")
	}
	if len(state.Resources) != 1 || len(state.Resources[0].Instances) != 1 {
		t.Fatal("expected one reconstructed role")
	}
	if state.Resources[0].Instances[0].Attributes["password"] != string(secrets.confirmed) {
		t.Fatal("restart reconstruction replaced the confirmed password with the desired password")
	}
	configuration := producer.BuildMainTF()["resource"].(map[string]any)["scylladb_role"].(map[string]any)["reader"].(map[string]any)
	if configuration["password"] == string(secrets.confirmed) {
		t.Fatal("the confirmed observation replaced the desired rotation input")
	}
}
