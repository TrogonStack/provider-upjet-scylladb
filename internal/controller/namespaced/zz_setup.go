package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/upjet/v2/pkg/controller"

	grant "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/access/grant"
	keyspacegrants "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/access/keyspacegrants"
	role "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/access/role"
	tablegrants "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/access/tablegrants"
	providerconfig "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/providerconfig"
	keyspace "github.com/TrogonStack/provider-upjet-scylladb/internal/controller/namespaced/schema/keyspace"
)

// Setup creates all controllers with the supplied logger and adds them to
// the supplied manager.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		grant.Setup,
		keyspacegrants.Setup,
		role.Setup,
		tablegrants.Setup,
		providerconfig.Setup,
		keyspace.Setup,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupGated creates all controllers with the supplied logger and adds them to
// the supplied manager gated.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		grant.SetupGated,
		keyspacegrants.SetupGated,
		role.SetupGated,
		tablegrants.SetupGated,
		providerconfig.SetupGated,
		keyspace.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupWebhookWithManager registers conversion webhooks for all resource kinds in the group.
func SetupWebhookWithManager(mgr ctrl.Manager) error {
	for _, setup := range []func(ctrl.Manager) error{
		grant.SetupWebhookWithManager,
		keyspacegrants.SetupWebhookWithManager,
		role.SetupWebhookWithManager,
		tablegrants.SetupWebhookWithManager,
		providerconfig.SetupWebhookWithManager,
		keyspace.SetupWebhookWithManager,
	} {
		if err := setup(mgr); err != nil {
			return err
		}
	}
	return nil
}
