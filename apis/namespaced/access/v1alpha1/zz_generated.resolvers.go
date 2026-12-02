// Code generated automatically. DO NOT EDIT.

package v1alpha1

import (
	"context"
	v1alpha1 "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/schema/v1alpha1"
	reference "github.com/crossplane/crossplane-runtime/v2/pkg/reference"
	errors "github.com/pkg/errors"
	client "sigs.k8s.io/controller-runtime/pkg/client"
)

// ResolveReferences of this Grant.
func (mg *Grant) ResolveReferences(ctx context.Context, c client.Reader) error {
	r := reference.NewAPINamespacedResolver(c, mg)

	var rsp reference.NamespacedResolutionResponse
	var err error

	rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: reference.FromPtrValue(mg.Spec.ForProvider.Keyspace),
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
		Reference:    mg.Spec.ForProvider.KeyspaceRef,
		Selector:     mg.Spec.ForProvider.KeyspaceSelector,
		To: reference.To{
			List:    &v1alpha1.KeyspaceList{},
			Managed: &v1alpha1.Keyspace{},
		},
	})
	if err != nil {
		return errors.Wrap(err, "mg.Spec.ForProvider.Keyspace")
	}
	mg.Spec.ForProvider.Keyspace = reference.ToPtrValue(rsp.ResolvedValue)
	mg.Spec.ForProvider.KeyspaceRef = rsp.ResolvedReference

	rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: reference.FromPtrValue(mg.Spec.ForProvider.RoleName),
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
		Reference:    mg.Spec.ForProvider.RoleNameRef,
		Selector:     mg.Spec.ForProvider.RoleNameSelector,
		To: reference.To{
			List:    &RoleList{},
			Managed: &Role{},
		},
	})
	if err != nil {
		return errors.Wrap(err, "mg.Spec.ForProvider.RoleName")
	}
	mg.Spec.ForProvider.RoleName = reference.ToPtrValue(rsp.ResolvedValue)
	mg.Spec.ForProvider.RoleNameRef = rsp.ResolvedReference

	rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: reference.FromPtrValue(mg.Spec.InitProvider.Keyspace),
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
		Reference:    mg.Spec.InitProvider.KeyspaceRef,
		Selector:     mg.Spec.InitProvider.KeyspaceSelector,
		To: reference.To{
			List:    &v1alpha1.KeyspaceList{},
			Managed: &v1alpha1.Keyspace{},
		},
	})
	if err != nil {
		return errors.Wrap(err, "mg.Spec.InitProvider.Keyspace")
	}
	mg.Spec.InitProvider.Keyspace = reference.ToPtrValue(rsp.ResolvedValue)
	mg.Spec.InitProvider.KeyspaceRef = rsp.ResolvedReference

	rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: reference.FromPtrValue(mg.Spec.InitProvider.RoleName),
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
		Reference:    mg.Spec.InitProvider.RoleNameRef,
		Selector:     mg.Spec.InitProvider.RoleNameSelector,
		To: reference.To{
			List:    &RoleList{},
			Managed: &Role{},
		},
	})
	if err != nil {
		return errors.Wrap(err, "mg.Spec.InitProvider.RoleName")
	}
	mg.Spec.InitProvider.RoleName = reference.ToPtrValue(rsp.ResolvedValue)
	mg.Spec.InitProvider.RoleNameRef = rsp.ResolvedReference

	return nil
}

// ResolveReferences of this KeyspaceGrants.
func (mg *KeyspaceGrants) ResolveReferences(ctx context.Context, c client.Reader) error {
	r := reference.NewAPINamespacedResolver(c, mg)

	var rsp reference.NamespacedResolutionResponse
	var err error

	for i3 := 0; i3 < len(mg.Spec.ForProvider.Grant); i3++ {
		rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: reference.FromPtrValue(mg.Spec.ForProvider.Grant[i3].Role),
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
			Reference:    mg.Spec.ForProvider.Grant[i3].RoleRef,
			Selector:     mg.Spec.ForProvider.Grant[i3].RoleSelector,
			To: reference.To{
				List:    &RoleList{},
				Managed: &Role{},
			},
		})
		if err != nil {
			return errors.Wrap(err, "mg.Spec.ForProvider.Grant[i3].Role")
		}
		mg.Spec.ForProvider.Grant[i3].Role = reference.ToPtrValue(rsp.ResolvedValue)
		mg.Spec.ForProvider.Grant[i3].RoleRef = rsp.ResolvedReference

	}
	for i3 := 0; i3 < len(mg.Spec.InitProvider.Grant); i3++ {
		rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: reference.FromPtrValue(mg.Spec.InitProvider.Grant[i3].Role),
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
			Reference:    mg.Spec.InitProvider.Grant[i3].RoleRef,
			Selector:     mg.Spec.InitProvider.Grant[i3].RoleSelector,
			To: reference.To{
				List:    &RoleList{},
				Managed: &Role{},
			},
		})
		if err != nil {
			return errors.Wrap(err, "mg.Spec.InitProvider.Grant[i3].Role")
		}
		mg.Spec.InitProvider.Grant[i3].Role = reference.ToPtrValue(rsp.ResolvedValue)
		mg.Spec.InitProvider.Grant[i3].RoleRef = rsp.ResolvedReference

	}

	return nil
}

// ResolveReferences of this TableGrants.
func (mg *TableGrants) ResolveReferences(ctx context.Context, c client.Reader) error {
	r := reference.NewAPINamespacedResolver(c, mg)

	var rsp reference.NamespacedResolutionResponse
	var err error

	for i3 := 0; i3 < len(mg.Spec.ForProvider.Grant); i3++ {
		rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: reference.FromPtrValue(mg.Spec.ForProvider.Grant[i3].Role),
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
			Reference:    mg.Spec.ForProvider.Grant[i3].RoleRef,
			Selector:     mg.Spec.ForProvider.Grant[i3].RoleSelector,
			To: reference.To{
				List:    &RoleList{},
				Managed: &Role{},
			},
		})
		if err != nil {
			return errors.Wrap(err, "mg.Spec.ForProvider.Grant[i3].Role")
		}
		mg.Spec.ForProvider.Grant[i3].Role = reference.ToPtrValue(rsp.ResolvedValue)
		mg.Spec.ForProvider.Grant[i3].RoleRef = rsp.ResolvedReference

	}
	rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
		CurrentValue: reference.FromPtrValue(mg.Spec.ForProvider.Keyspace),
		Extract:      reference.ExternalName(),
		Namespace:    mg.GetNamespace(),
		Reference:    mg.Spec.ForProvider.KeyspaceRef,
		Selector:     mg.Spec.ForProvider.KeyspaceSelector,
		To: reference.To{
			List:    &v1alpha1.KeyspaceList{},
			Managed: &v1alpha1.Keyspace{},
		},
	})
	if err != nil {
		return errors.Wrap(err, "mg.Spec.ForProvider.Keyspace")
	}
	mg.Spec.ForProvider.Keyspace = reference.ToPtrValue(rsp.ResolvedValue)
	mg.Spec.ForProvider.KeyspaceRef = rsp.ResolvedReference

	for i3 := 0; i3 < len(mg.Spec.InitProvider.Grant); i3++ {
		rsp, err = r.Resolve(ctx, reference.NamespacedResolutionRequest{
			CurrentValue: reference.FromPtrValue(mg.Spec.InitProvider.Grant[i3].Role),
			Extract:      reference.ExternalName(),
			Namespace:    mg.GetNamespace(),
			Reference:    mg.Spec.InitProvider.Grant[i3].RoleRef,
			Selector:     mg.Spec.InitProvider.Grant[i3].RoleSelector,
			To: reference.To{
				List:    &RoleList{},
				Managed: &Role{},
			},
		})
		if err != nil {
			return errors.Wrap(err, "mg.Spec.InitProvider.Grant[i3].Role")
		}
		mg.Spec.InitProvider.Grant[i3].Role = reference.ToPtrValue(rsp.ResolvedValue)
		mg.Spec.InitProvider.Grant[i3].RoleRef = rsp.ResolvedReference

	}

	return nil
}
