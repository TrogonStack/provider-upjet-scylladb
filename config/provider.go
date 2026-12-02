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
	group        string
	externalName ujconfig.ExternalName
}

var accessResources = map[string]accessResource{
	"scylladb_role":            {"Role", "access", ujconfig.ParameterAsIdentifier("role")},
	"scylladb_grant":           {"Grant", "access", ujconfig.IdentifierFromProvider},
	"scylladb_keyspace":        {"Keyspace", "schema", ujconfig.ParameterAsIdentifier("name")},
	"scylladb_keyspace_grants": {"KeyspaceGrants", "access", ujconfig.ParameterAsIdentifier("keyspace")},
	"scylladb_table_grants":    {"TableGrants", "access", ujconfig.TemplatedStringAsIdentifier("table", "{{ .parameters.keyspace }}.{{ .external_name }}")},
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
		ujconfig.WithControllerTemplate(roleControllerTemplate()),
		ujconfig.WithDefaultResourceOptions(func(r *ujconfig.Resource) {
			resource := accessResources[r.Name]
			r.ShortGroup = resource.group
			r.Kind = resource.kind
			r.ExternalName = checkedExternalName(r.Name, resource.externalName)
			switch r.Name {
			case "scylladb_role":
				r.InitializerFns = append(r.InitializerFns, rolePasswordInitializer)
				r.Sensitive.AdditionalConnectionDetailsFn = roleConnectionDetails
			case "scylladb_grant":
				r.References["role_name"] = ujconfig.Reference{TerraformName: "scylladb_role"}
				r.References["keyspace"] = ujconfig.Reference{TerraformName: "scylladb_keyspace"}
			case "scylladb_keyspace_grants", "scylladb_table_grants":
				r.References["grant.role"] = ujconfig.Reference{TerraformName: "scylladb_role"}
				if r.Name == "scylladb_table_grants" {
					r.References["keyspace"] = ujconfig.Reference{TerraformName: "scylladb_keyspace"}
				}
			}
		}),
	)
	p := ujconfig.NewProvider(providerSchema, "scylladb", modulePath, providerMetadata, options...)
	p.ConfigureResources()
	return p
}
