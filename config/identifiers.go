package config

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// Upjet invokes GetIDFn after resolving references and external names and before
// writing Terraform's JSON configuration. Terraform interprets template strings
// in JSON even when a value originated in a Kubernetes string field.
func checkedExternalName(resource string, external ujconfig.ExternalName) ujconfig.ExternalName {
	getID := external.GetIDFn
	setIdentifier := external.SetIdentifierArgumentFn
	if resource == "scylladb_role" {
		external.SetIdentifierArgumentFn = func(params map[string]any, name string) {
			setIdentifier(params, name)
			if password, ok := params["password"].(string); ok {
				params["password"] = strings.NewReplacer("${", "$${", "%{", "%%{").Replace(password)
			}
		}
	}
	external.GetIDFn = func(ctx context.Context, name string, params, setup map[string]any) (string, error) {
		if resource == "scylladb_role" {
			if password, present := params["password"].(string); present {
				raw := strings.NewReplacer("$${", "${", "%%{", "%{").Replace(password)
				if raw == "" || len(raw) > 64*1024 || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
					return "", errors.New("resolved role password must contain nonempty UTF-8 without NUL and at most 64 KiB")
				}
			}
		}
		if hasTemplateMarker(name) || hasUnsafeParameter(resource, params) {
			return "", errors.New("resource identifiers and parameters must be literal strings without Terraform template markers")
		}
		switch resource {
		case "scylladb_table_grants", "scylladb_keyspace_grants":
			keyspace, _ := params["keyspace"].(string)
			if strings.Contains(keyspace, ".") {
				return "", errors.New("keyspace names containing a period cannot be represented in a grants identifier")
			}
		case "scylladb_grant":
			if err := validateGrant(name, params); err != nil {
				return "", err
			}
		}
		return getID(ctx, name, params, setup)
	}
	return external
}

func hasUnsafeParameter(resource string, params map[string]any) bool {
	for name, value := range params {
		if resource == "scylladb_role" && name == "password" {
			continue
		}
		if hasTemplateMarker(value) {
			return true
		}
	}
	return false
}

func validateGrant(external string, params map[string]any) error {
	if external != "" {
		parts := strings.Split(external, "|")
		if len(parts) != 5 || parts[0] == "" || !validPrivilege(parts[1]) || !validResourceType(parts[2]) {
			return errors.New("grant external name must be role|privilege|resource_type|keyspace|identifier with a supported privilege and resource type")
		}
	}
	for _, field := range []string{"role_name", "keyspace", "identifier"} {
		if s, _ := params[field].(string); strings.Contains(s, "|") {
			return errors.New("grant identifiers cannot contain a vertical bar")
		}
	}
	if s, ok := params["privilege"].(string); ok && !validPrivilege(s) {
		return errors.New("unsupported grant privilege")
	}
	if s, ok := params["resource_type"].(string); ok && !validResourceType(s) {
		return errors.New("unsupported grant resource type")
	}
	return nil
}

func validPrivilege(value string) bool {
	return slices.Contains([]string{"ALL PERMISSIONS", "ALTER", "AUTHORIZE", "CREATE", "DESCRIBE", "DROP", "MODIFY", "SELECT"}, strings.ToUpper(value))
}

func validResourceType(value string) bool {
	return slices.Contains([]string{"ALL KEYSPACES", "KEYSPACE", "TABLE"}, strings.ToUpper(value))
}

func hasTemplateMarker(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.Contains(v, "${") || strings.Contains(v, "%{")
	case map[string]any:
		for _, child := range v {
			if hasTemplateMarker(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if hasTemplateMarker(child) {
				return true
			}
		}
	}
	return false
}
