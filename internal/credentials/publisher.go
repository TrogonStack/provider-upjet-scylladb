package credentials

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	clusteraccess "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/access/v1alpha1"
	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
)

type publishingManager struct {
	manager.Manager
	client client.Client
}

func NewPublishingManager(m manager.Manager) manager.Manager {
	return &publishingManager{Manager: m, client: &publishingClient{Client: m.GetClient()}}
}

func (m *publishingManager) GetClient() client.Client { return m.client }

type publishingClient struct{ client.Client }

func (c *publishingClient) Create(ctx context.Context, object client.Object, options ...client.CreateOption) error {
	if err := requireRoleSecretShape(object); err != nil {
		return err
	}
	if unconfirmedRoleCredentials(object) {
		return nil
	}
	return credentialPublicationError(object, c.Client.Create(ctx, object, options...))
}

func (c *publishingClient) Update(ctx context.Context, object client.Object, options ...client.UpdateOption) error {
	if err := requireRoleSecretShape(object); err != nil {
		return err
	}
	if unconfirmedRoleCredentials(object) {
		return nil
	}
	return credentialPublicationError(object, c.Client.Update(ctx, object, options...))
}

func (c *publishingClient) Patch(ctx context.Context, object client.Object, patch client.Patch, options ...client.PatchOption) error {
	// The applicator passes the current Secret; its merge patch contains the desired credentials.
	intended := object
	if _, secret := object.(*corev1.Secret); secret {
		if patch.Type() != types.MergePatchType {
			return errors.New("unsupported role credential Secret patch type")
		}
		data, err := patch.Data(object)
		if err != nil {
			return errors.New("cannot inspect connection Secret publication")
		}
		desired := &corev1.Secret{}
		if err := json.Unmarshal(data, desired); err != nil {
			return errors.New("cannot inspect connection Secret publication")
		}
		if _, guarded := roleCredentialSecret(desired); !guarded {
			return errors.New("cannot establish the intended role credential Secret publication")
		}
		intended = desired
	}
	if unconfirmedRoleCredentials(intended) {
		return nil
	}
	err := c.Client.Patch(ctx, object, patch, options...)
	if err != nil {
		if desired, guarded := roleCredentialSecret(intended); guarded {
			// The applicator retries using this object, so retain its original intended data.
			*object.(*corev1.Secret) = *desired.DeepCopy()
		}
	}
	return credentialPublicationError(intended, err)
}

func roleCredentialSecret(object client.Object) (*corev1.Secret, bool) {
	secret, ok := object.(*corev1.Secret)
	if !ok || secret.Type != resource.SecretTypeConnection {
		return nil, false
	}
	owner := metav1.GetControllerOf(secret)
	if owner == nil || owner.Kind != "Role" || (owner.APIVersion != access.CRDGroupVersion.String() && owner.APIVersion != clusteraccess.CRDGroupVersion.String()) {
		return nil, false
	}
	return secret, true
}

func unconfirmedRoleCredentials(object client.Object) bool {
	secret, guarded := roleCredentialSecret(object)
	if !guarded {
		return false
	}
	confirmed := secret.Data["attribute.password"]
	return len(confirmed) == 0 || len(secret.Data["username"]) == 0 || !bytes.Equal(secret.Data["password"], confirmed)
}

func credentialPublicationError(object client.Object, err error) error {
	if err == nil {
		return nil
	}
	if _, guarded := roleCredentialSecret(object); !guarded {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	var status kerrors.APIStatus
	if errors.As(err, &status) {
		original := status.Status()
		return &kerrors.StatusError{ErrStatus: metav1.Status{Status: original.Status, Reason: original.Reason, Code: original.Code, Message: "cannot publish confirmed role credentials"}}
	}
	return errors.New("cannot publish confirmed role credentials")
}

func requireRoleSecretShape(object client.Object) error {
	if _, secret := object.(*corev1.Secret); !secret {
		return nil
	}
	if _, guarded := roleCredentialSecret(object); !guarded {
		return errors.New("cannot establish the intended role credential Secret publication")
	}
	return nil
}
