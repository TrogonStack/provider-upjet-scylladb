package credentials

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	clusteraccess "github.com/TrogonStack/provider-upjet-scylladb/apis/cluster/access/v1alpha1"
	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	namespaced "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/v1beta1"
)

type testManager struct {
	manager.Manager
	kube   client.Client
	scheme *runtime.Scheme
}

func (m testManager) GetClient() client.Client   { return m.kube }
func (m testManager) GetScheme() *runtime.Scheme { return m.scheme }

func publisherScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, access.AddToScheme, clusteraccess.AddToScheme, namespaced.SchemeBuilder.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	return scheme
}

func TestPublishersRetainSeededCredentialsUntilConfirmed(t *testing.T) {
	for _, scope := range []string{"namespaced", "cluster"} {
		t.Run(scope, func(t *testing.T) {
			scheme := publisherScheme(t)
			seed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database"}, Type: resource.SecretTypeConnection,
				Data: map[string][]byte{"username": []byte("administrator"), "password": []byte("prior-test-value")}}
			kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(seed).Build()
			guard := NewPublishingManager(testManager{kube: kube, scheme: scheme}).GetClient()
			var publish func(managed.ConnectionDetails) error
			if scope == "namespaced" {
				role := &access.Role{ObjectMeta: metav1.ObjectMeta{Name: "administrator", Namespace: "database", UID: "role-owner"}}
				role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: seed.Name})
				publisher := managed.NewAPILocalSecretPublisher(guard, scheme)
				publish = func(details managed.ConnectionDetails) error {
					_, err := publisher.PublishConnection(context.Background(), role, details)
					return err
				}
			} else {
				role := &clusteraccess.Role{ObjectMeta: metav1.ObjectMeta{Name: "administrator", UID: "role-owner"}}
				role.SetWriteConnectionSecretToReference(&xpv2.SecretReference{Name: seed.Name, Namespace: seed.Namespace})
				publisher := managed.NewAPISecretPublisher(guard, scheme)
				publish = func(details managed.ConnectionDetails) error {
					_, err := publisher.PublishConnection(context.Background(), role, details)
					return err
				}
			}
			if err := publish(nil); err != nil {
				t.Fatal(err)
			}
			var actual corev1.Secret
			if err := kube.Get(context.Background(), client.ObjectKeyFromObject(seed), &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.Data, seed.Data) || !reflect.DeepEqual(actual.OwnerReferences, seed.OwnerReferences) {
				t.Fatal("an unconfirmed observation changed the working credentials or ownership")
			}
			confirmed := managed.ConnectionDetails{"username": []byte("administrator"), "password": []byte("next-test-value"), "attribute.password": []byte("next-test-value")}
			if err := publish(confirmed); err != nil {
				t.Fatal(err)
			}
			if err := kube.Get(context.Background(), client.ObjectKeyFromObject(seed), &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.Data, map[string][]byte(confirmed)) || metav1.GetControllerOf(&actual) == nil {
				t.Fatal("confirmed credentials were not published with controller ownership")
			}
		})
	}
}

func TestUnconfirmedPublicationDoesNotCreateEmptySecret(t *testing.T) {
	scheme := publisherScheme(t)
	kube := fake.NewClientBuilder().WithScheme(scheme).Build()
	guard := NewPublishingManager(testManager{kube: kube, scheme: scheme}).GetClient()
	role := &access.Role{ObjectMeta: metav1.ObjectMeta{Name: "reader", Namespace: "database", UID: "role-owner"}}
	role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: "confirmed"})
	_, err := managed.NewAPILocalSecretPublisher(guard, scheme).PublishConnection(context.Background(), role, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := kube.Get(context.Background(), types.NamespacedName{Name: "confirmed", Namespace: "database"}, &corev1.Secret{}); !kerrors.IsNotFound(err) {
		t.Fatal("an unconfirmed observation created an empty credential Secret")
	}
}

func TestFailedRoleUpdatePreservesCurrentCredentials(t *testing.T) {
	scheme := publisherScheme(t)
	role := &access.Role{ObjectMeta: metav1.ObjectMeta{Name: "administrator", Namespace: "database", UID: "role-owner"}}
	role.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "database"})
	role.SetManagementPolicies(xpv2.ManagementPolicies{xpv2.ManagementActionAll})
	role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: "confirmed"})
	seed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database"}, Type: resource.SecretTypeConnection,
		Data: map[string][]byte{"username": []byte("administrator"), "password": []byte("prior-test-value")}}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(role, seed).WithStatusSubresource(role).Build()
	if err := resource.NewProviderConfigUsageTracker(kube, &namespaced.ProviderConfigUsage{}).Track(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	updated := false
	external := managed.ExternalClientFns{
		DisconnectFn: func(context.Context) error { return nil },
		ObserveFn: func(context.Context, resource.Managed) (managed.ExternalObservation, error) {
			return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false}, nil
		},
		UpdateFn: func(context.Context, resource.Managed) (managed.ExternalUpdate, error) {
			updated = true
			return managed.ExternalUpdate{}, errors.New("injected database update failure")
		},
	}
	reconciler := managed.NewReconciler(NewPublishingManager(testManager{kube: kube, scheme: scheme}), resource.ManagedKind(access.Role_GroupVersionKind),
		managed.WithInitializers(managed.InitializerFn(func(context.Context, resource.Managed) error { return nil })),
		managed.WithExternalConnector(managed.ExternalConnectorFn(func(context.Context, resource.Managed) (managed.ExternalClient, error) { return external, nil })))
	_, _ = reconciler.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(role)})
	if !updated {
		t.Fatal("the test did not reach the injected external update failure")
	}
	var actual corev1.Secret
	if err := kube.Get(context.Background(), client.ObjectKeyFromObject(seed), &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual.Data, seed.Data) || !reflect.DeepEqual(actual.OwnerReferences, seed.OwnerReferences) {
		t.Fatal("failed password reconciliation changed the working credentials or ownership")
	}
}

type failedCredentialWriter struct {
	client.Client
	failure error
}

func (c failedCredentialWriter) Create(context.Context, client.Object, ...client.CreateOption) error {
	return c.failure
}
func (c failedCredentialWriter) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	return c.failure
}

func TestPublisherErrorsExcludeCredentialPayload(t *testing.T) {
	for _, exists := range []bool{false, true} {
		for _, category := range []string{"forbidden", "conflict", "unknown"} {
			t.Run(fmt.Sprintf("existing=%t/%s", exists, category), func(t *testing.T) {
				scheme := publisherScheme(t)
				seed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database"}, Type: resource.SecretTypeConnection, Data: map[string][]byte{"username": []byte("administrator"), "password": []byte("prior-test-value")}}
				builder := fake.NewClientBuilder().WithScheme(scheme)
				if exists {
					builder = builder.WithObjects(seed)
				}
				kube := builder.Build()
				password := []byte("test-credential-payload")
				raw := errors.New("backend rejected " + string(password) + " " + base64.StdEncoding.EncodeToString(password))
				var failure error = raw
				switch category {
				case "forbidden":
					failure = kerrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, seed.Name, raw)
				case "conflict":
					failure = kerrors.NewConflict(schema.GroupResource{Resource: "secrets"}, seed.Name, raw)
				}
				guard := NewPublishingManager(testManager{kube: failedCredentialWriter{Client: kube, failure: failure}, scheme: scheme}).GetClient()
				role := &access.Role{ObjectMeta: metav1.ObjectMeta{Name: "administrator", Namespace: "database", UID: "role-owner"}}
				role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: seed.Name})
				_, err := managed.NewAPILocalSecretPublisher(guard, scheme).PublishConnection(context.Background(), role, managed.ConnectionDetails{"username": []byte("administrator"), "password": password, "attribute.password": password})
				if err == nil {
					t.Fatal("publication unexpectedly succeeded")
				}
				if strings.Contains(err.Error(), string(password)) || strings.Contains(err.Error(), base64.StdEncoding.EncodeToString(password)) {
					t.Fatal("publication error exposed credential payload")
				}
				if category == "forbidden" && !kerrors.IsForbidden(err) {
					t.Fatal("publication lost forbidden status")
				}
				if category == "conflict" && !kerrors.IsConflict(err) {
					t.Fatal("publication lost conflict status")
				}
			})
		}
	}
}

func TestCredentialPublisherRejectsAmbiguousSecretPatches(t *testing.T) {
	scheme := publisherScheme(t)
	controller := true
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database", OwnerReferences: []metav1.OwnerReference{{APIVersion: access.CRDGroupVersion.String(), Kind: "Role", UID: "role-owner", Controller: &controller}}}, Type: resource.SecretTypeConnection, Data: map[string][]byte{"username": []byte("administrator"), "password": []byte("prior-test-value"), "attribute.password": []byte("prior-test-value")}}
	for _, tc := range []struct {
		name  string
		patch client.Patch
	}{
		{"partial merge", client.RawPatch(types.MergePatchType, []byte(`{"data":{"password":"dGVzdC1wYXlsb2Fk"}}`))},
		{"JSON patch", client.RawPatch(types.JSONPatchType, []byte(`[{"op":"replace","path":"/data/password","value":"dGVzdC1wYXlsb2Fk"}]`))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
			guard := NewPublishingManager(testManager{kube: kube, scheme: scheme}).GetClient()
			if err := guard.Patch(context.Background(), secret.DeepCopy(), tc.patch); err == nil {
				t.Fatal("an ambiguous Secret patch was accepted")
			}
			var actual corev1.Secret
			if err := kube.Get(context.Background(), client.ObjectKeyFromObject(secret), &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.Data, secret.Data) {
				t.Fatal("an ambiguous patch changed confirmed credentials")
			}
		})
	}
}

func TestCredentialPublisherRejectsUnknownSecretWrites(t *testing.T) {
	scheme := publisherScheme(t)
	for _, operation := range []string{"create", "update"} {
		t.Run(operation, func(t *testing.T) {
			seed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "unrecognized", Namespace: "database"}, Data: map[string][]byte{"password": []byte("test-payload")}}
			kube := fake.NewClientBuilder().WithScheme(scheme).Build()
			if operation == "update" {
				if err := kube.Create(context.Background(), seed); err != nil {
					t.Fatal(err)
				}
			}
			guard := NewPublishingManager(testManager{kube: kube, scheme: scheme}).GetClient()
			var err error
			if operation == "create" {
				err = guard.Create(context.Background(), seed)
			} else {
				updated := seed.DeepCopy()
				updated.Data["password"] = []byte("replacement-test-payload")
				err = guard.Update(context.Background(), updated)
			}
			if err == nil {
				t.Fatal("an unrecognized Secret write was accepted")
			}
			if strings.Contains(err.Error(), "test-payload") {
				t.Fatal("unrecognized Secret write exposed payload data")
			}
			var actual corev1.Secret
			read := kube.Get(context.Background(), client.ObjectKeyFromObject(seed), &actual)
			if operation == "create" && !kerrors.IsNotFound(read) {
				t.Fatal("unrecognized Secret was created")
			}
			if operation == "update" && (read != nil || !reflect.DeepEqual(seed.Data, actual.Data)) {
				t.Fatal("unrecognized Secret was changed")
			}
		})
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).Build()
	guard := NewPublishingManager(testManager{kube: kube, scheme: scheme}).GetClient()
	if err := guard.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ordinary", Namespace: "database"}}); err != nil {
		t.Fatal("non-Secret operation was blocked")
	}
}
