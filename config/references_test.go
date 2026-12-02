package config

import (
	"context"
	"encoding/json"
	"testing"

	clusteraccess "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/access/v1alpha1"
	clusterschema "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/schema/v1alpha1"
	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	schema "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestGeneratedKeyspaceReferencesResolveExternalIdentity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		keyspace  resource.Managed
		resources []resource.Managed
	}{
		{"namespaced", &schema.Keyspace{}, []resource.Managed{&access.Grant{}, &access.TableGrants{}}},
		{"cluster", &clusterschema.Keyspace{}, []resource.Managed{&clusteraccess.Grant{}, &clusteraccess.TableGrants{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			for _, add := range []func(*runtime.Scheme) error{schema.AddToScheme, clusterschema.AddToScheme, access.AddToScheme, clusteraccess.AddToScheme} {
				if err := add(scheme); err != nil {
					t.Fatal(err)
				}
			}
			tc.keyspace.SetName("keyspace-object")
			if tc.name == "namespaced" {
				tc.keyspace.SetNamespace("database")
			}
			meta.SetExternalName(tc.keyspace, "actual_database")
			kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.keyspace).Build()
			for _, mg := range tc.resources {
				if err := json.Unmarshal([]byte(`{"metadata":{"name":"grant-object"},"spec":{"forProvider":{"keyspaceRef":{"name":"keyspace-object"}}}}`), mg); err != nil {
					t.Fatal(err)
				}
				mg.SetNamespace(tc.keyspace.GetNamespace())
				resolver := mg.(interface {
					ResolveReferences(context.Context, client.Reader) error
				})
				if err := resolver.ResolveReferences(context.Background(), kube); err != nil {
					t.Fatal(err)
				}
				encoded, err := json.Marshal(mg)
				if err != nil {
					t.Fatal(err)
				}
				var actual struct {
					Spec struct {
						ForProvider struct {
							Keyspace string `json:"keyspace"`
						} `json:"forProvider"`
					} `json:"spec"`
				}
				if err := json.Unmarshal(encoded, &actual); err != nil {
					t.Fatal(err)
				}
				if actual.Spec.ForProvider.Keyspace != "actual_database" {
					t.Fatal("Keyspace reference did not resolve the database identity")
				}
			}
		})
	}
}
