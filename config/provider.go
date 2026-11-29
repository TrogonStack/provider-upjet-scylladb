package config

import (
	_ "embed"
	"regexp"
	"slices"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

const modulePath = "github.com/TrogonStack/provider-upjet-scylladb"

//go:embed schema.json
var providerSchema []byte

//go:embed provider-metadata.yaml
var providerMetadata []byte

type accessResource struct {
	kind         string
	externalName ujconfig.ExternalName
}

var accessResources = map[string]accessResource{
	"scylladb_role":            {"Role", ujconfig.ParameterAsIdentifier("role")},
	"scylladb_grant":           {"Grant", ujconfig.IdentifierFromProvider},
	"scylladb_keyspace_grants": {"KeyspaceGrants", ujconfig.ParameterAsIdentifier("keyspace")},
	"scylladb_table_grants":    {"TableGrants", ujconfig.TemplatedStringAsIdentifier("table", "{{ .parameters.keyspace }}.{{ .external_name }}")},
}

func GetProvider() *ujconfig.Provider {
	return newProvider("scylladb.crossplane.io")
}

func GetProviderNamespaced() *ujconfig.Provider {
	return newProvider("scylladb.m.crossplane.io",
		ujconfig.WithExampleManifestConfiguration(ujconfig.ExampleManifestConfiguration{
			ManagedResourceNamespace: "crossplane-system",
		}))
}

func newProvider(rootGroup string, options ...ujconfig.ProviderOption) *ujconfig.Provider {
	include := make([]string, 0, len(accessResources))
	for name := range accessResources {
		include = append(include, "^"+regexp.QuoteMeta(name)+"$")
	}
	slices.Sort(include)
	options = append(options,
		ujconfig.WithRootGroup(rootGroup),
		ujconfig.WithIncludeList(include),
		ujconfig.WithFeaturesPackage("internal/features"),
		ujconfig.WithDefaultResourceOptions(func(r *ujconfig.Resource) {
			resource := accessResources[r.Name]
			r.ShortGroup = "access"
			r.Kind = resource.kind
			r.ExternalName = checkedExternalName(r.Name, resource.externalName)
			switch r.Name {
			case "scylladb_grant":
				r.References["role_name"] = ujconfig.Reference{TerraformName: "scylladb_role"}
			case "scylladb_keyspace_grants", "scylladb_table_grants":
				r.References["grant.role"] = ujconfig.Reference{TerraformName: "scylladb_role"}
			}
		}),
	)
	p := ujconfig.NewProvider(providerSchema, "scylladb", modulePath, providerMetadata, options...)
	p.ConfigureResources()
	return p
}
