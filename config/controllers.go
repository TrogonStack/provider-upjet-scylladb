package config

import (
	"strings"

	"github.com/crossplane/upjet/v2/pkg/pipeline/templates"
)

func roleControllerTemplate() string {
	controller := templates.ControllerTemplate
	imports := "\t{{ .Imports }}"
	reconciler := "\tr := managed.NewReconciler(mgr, xpresource.ManagedKind({{ .TypePackageAlias }}{{ .CRD.Kind }}_GroupVersionKind), opts...)"
	if strings.Count(controller, imports) != 1 || strings.Count(controller, reconciler) != 1 {
		panic("the Upjet controller template changed; review confirmed credential publication before generating")
	}
	controller = strings.Replace(controller, imports,
		"{{ if eq .ResourceType \"scylladb_role\" }}\n\tcredentials \""+modulePath+"/internal/credentials\"\n{{ end }}\n"+imports, 1)
	protected := strings.Replace(reconciler, "NewReconciler(mgr,", "NewReconciler(credentials.NewPublishingManager(mgr),", 1)
	return strings.Replace(controller, reconciler,
		"{{ if eq .ResourceType \"scylladb_role\" }}\n"+protected+"\n{{ else }}\n"+reconciler+"\n{{ end }}", 1)
}
