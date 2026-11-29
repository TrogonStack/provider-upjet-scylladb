package config

import (
	"context"
	"testing"
)

func TestResourceIdentifiers(t *testing.T) {
	p := GetProvider()
	for _, tc := range []struct {
		resource, external, want string
		params                   map[string]any
	}{
		{"scylladb_role", "reporter", "reporter", nil},
		{"scylladb_keyspace_grants", "reports", "reports", nil},
		{"scylladb_table_grants", "daily", "reports.daily", map[string]any{"keyspace": "reports"}},
		{"scylladb_grant", "reporter|SELECT|TABLE|reports|daily", "reporter|SELECT|TABLE|reports|daily", nil},
	} {
		t.Run(tc.resource, func(t *testing.T) {
			got, err := p.Resources[tc.resource].ExternalName.GetIDFn(context.Background(), tc.external, tc.params, nil)
			if err != nil || got != tc.want {
				t.Fatalf("GetID = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestResourceInputValidation(t *testing.T) {
	p := GetProviderNamespaced()
	for _, tc := range []struct {
		resource, external string
		params             map[string]any
	}{
		{"scylladb_role", "${expression}", nil},
		{"scylladb_grant", "reader|unsupported|TABLE|ks|mytable", nil},
		{"scylladb_grant", "reader|SELECT|unsupported|ks|mytable", nil},
		{"scylladb_grant", "reader|SELECT|TABLE", nil},
		{"scylladb_grant", "", map[string]any{"identifier": "${expression}"}},
		{"scylladb_table_grants", "orders", map[string]any{"grant": []any{map[string]any{"role": "%{directive}"}}}},
	} {
		if _, err := p.Resources[tc.resource].ExternalName.GetIDFn(context.Background(), tc.external, tc.params, nil); err == nil {
			t.Errorf("%s accepted invalid resource input", tc.resource)
		}
	}
}
