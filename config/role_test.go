package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	access "github.com/TrogonStack/provider-upjet-scylladb/apis/namespaced/access/v1alpha1"
	xpresource "github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource/fake"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujresource "github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/hashicorp/hcl/v2"
	hcljson "github.com/hashicorp/hcl/v2/json"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kubefake "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type clusterPasswordRole struct {
	fake.Managed
	fake.ConnectionSecretWriterTo `json:"-"`
	Spec                          map[string]any `json:"spec"`
}

type failingPasswordStateUpdate struct{ client.Client }

func (failingPasswordStateUpdate) Update(context.Context, client.Object, ...client.UpdateOption) error {
	return errors.New("injected API update failure")
}

func TestRolePasswordRecoversLostConfirmedObservation(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, access.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name            string
		secret          bool
		retained        bool
		noUpdate        bool
		rejectUpdate    bool
		markerless      bool
		wantInvalidated bool
		wantError       bool
	}{
		{name: "missing Secret", wantInvalidated: true},
		{name: "missing retained value", secret: true, wantInvalidated: true},
		{name: "retained value", secret: true, retained: true},
		{name: "markerless adoption", markerless: true},
		{name: "Update prohibited", noUpdate: true, wantError: true},
		{name: "API write rejected", rejectUpdate: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role := &access.Role{}
			if err := json.Unmarshal([]byte(`{"apiVersion":"access.scylladb.m.crossplane.io/v1alpha1","kind":"Role","metadata":{"name":"reader","namespace":"database"},"spec":{"managementPolicies":["*"],"writeConnectionSecretToRef":{"name":"confirmed"},"forProvider":{"passwordSecretRef":{"name":"desired","key":"password"}}}}`), role); err != nil {
				t.Fatal(err)
			}
			private := map[string]json.RawMessage{"other_state": json.RawMessage(`"b3BhcXVlLXByaXZhdGUtc3RhdGU="`)}
			if !tc.markerless {
				private["role_password_applied_v1"] = json.RawMessage(`"dHJ1ZQ=="`)
			}
			initial, err := json.Marshal(private)
			if err != nil {
				t.Fatal(err)
			}
			role.SetAnnotations(map[string]string{ujresource.AnnotationKeyPrivateRawAttribute: string(initial), "other.annotation": "preserved"})
			if tc.noUpdate {
				role.SetManagementPolicies(xpv2.ManagementPolicies{xpv2.ManagementActionObserve})
			}
			objects := []client.Object{role, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "desired", Namespace: "database"}, Data: map[string][]byte{"password": []byte("desired-test-value")}}}
			if tc.secret {
				secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database"}, Type: xpresource.SecretTypeConnection}
				if tc.retained {
					secret.Data = map[string][]byte{"attribute.password": []byte("confirmed-test-value")}
				}
				objects = append(objects, secret)
			}
			kube := kubefake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
			var writer client.Client = kube
			if tc.rejectUpdate {
				writer = failingPasswordStateUpdate{Client: kube}
			}
			if err := rolePasswordInitializer(writer).Initialize(context.Background(), role); (err != nil) != tc.wantError {
				t.Fatalf("credential observation recovery error = %v; want error %t", err, tc.wantError)
			}
			persisted := &access.Role{}
			if err := kube.Get(context.Background(), client.ObjectKeyFromObject(role), persisted); err != nil {
				t.Fatal(err)
			}
			var actual map[string]json.RawMessage
			if err := json.Unmarshal([]byte(persisted.GetAnnotations()[ujresource.AnnotationKeyPrivateRawAttribute]), &actual); err != nil {
				t.Fatal("private state became invalid")
			}
			if string(actual["other_state"]) != string(private["other_state"]) || persisted.GetAnnotations()["other.annotation"] != "preserved" {
				t.Fatal("recovery changed unrelated private state")
			}
			_, markerPresent := actual["role_password_applied_v1"]
			if markerPresent != (!tc.markerless && !tc.wantInvalidated) {
				t.Fatal("unexpected applied-password marker after recovery")
			}
			if tc.wantError && role.GetAnnotations()[ujresource.AnnotationKeyPrivateRawAttribute] != string(initial) {
				t.Fatal("failed recovery changed the in-memory private state")
			}
		})
	}
}

type namespacedPasswordRole struct {
	fake.Managed
	fake.LocalConnectionSecretWriterTo `json:"-"`
	Spec                               map[string]any `json:"spec"`
}

func TestRolePasswordPersistenceRequired(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	kube := kubefake.NewClientBuilder().WithScheme(scheme).WithObjects(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "desired", Namespace: "database"}, Data: map[string][]byte{"password": []byte("desired-test-value")}}).Build()
	for _, scope := range []string{"cluster", "namespaced"} {
		for _, tc := range []struct {
			name, source, output string
			initial              bool
			wantError            bool
		}{
			{name: "unmanaged"},
			{name: "missing output", source: "desired", wantError: true},
			{name: "same secret", source: "desired", output: "desired", wantError: true},
			{name: "separate secrets", source: "desired", output: "confirmed"},
			{name: "initial password", source: "desired", output: "confirmed", initial: true},
		} {
			t.Run(scope+"/"+tc.name, func(t *testing.T) {
				params := map[string]any{}
				if tc.source != "" {
					params["passwordSecretRef"] = map[string]any{"name": tc.source, "namespace": "database", "key": "password"}
				}
				field := "forProvider"
				if tc.initial {
					field = "initProvider"
				}
				var managed xpresource.Managed
				if scope == "cluster" {
					role := &clusterPasswordRole{Spec: map[string]any{field: params}}
					if tc.output != "" {
						role.SetWriteConnectionSecretToReference(&xpv2.SecretReference{Name: tc.output, Namespace: "database"})
					}
					managed = role
				} else {
					role := &namespacedPasswordRole{Spec: map[string]any{field: params}}
					role.SetNamespace("database")
					if tc.output != "" {
						role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: tc.output})
					}
					managed = role
				}
				err := rolePasswordInitializer(kube).Initialize(context.Background(), managed)
				if (err != nil) != tc.wantError {
					t.Fatalf("credential persistence validation error = %v; want error %t", err, tc.wantError)
				}
			})
		}
	}
}

func TestRoleOutputSecretPreflightPrecedesPasswordManagement(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		change    func(*corev1.Secret)
		external  string
		wantError bool
	}{
		{name: "dedicated login seed", change: func(*corev1.Secret) {}},
		{name: "foreign controller", change: func(secret *corev1.Secret) {
			controller := true
			secret.OwnerReferences = []metav1.OwnerReference{{UID: "other-owner", Controller: &controller}}
		}, wantError: true},
		{name: "combined TLS data", change: func(secret *corev1.Secret) { secret.Data["ca.crt"] = []byte("unrelated-test-data") }, wantError: true},
		{name: "unrelated data", change: func(secret *corev1.Secret) { secret.Data["other"] = []byte("unrelated-test-data") }, wantError: true},
		{name: "unowned opaque Secret", change: func(secret *corev1.Secret) { secret.Type = corev1.SecretTypeOpaque }, wantError: true},
		{name: "different identity", change: func(secret *corev1.Secret) { secret.Data["username"] = []byte("different-identity") }, wantError: true},
		{name: "external identity", change: func(secret *corev1.Secret) { secret.Data["username"] = []byte("external-administrator") }, external: "external-administrator"},
		{name: "already owned opaque Secret", change: func(secret *corev1.Secret) {
			controller := true
			secret.Type = corev1.SecretTypeOpaque
			secret.OwnerReferences = []metav1.OwnerReference{{UID: "role-owner", Controller: &controller}}
		}, wantError: true},
		{name: "immutable output", change: func(secret *corev1.Secret) { immutable := true; secret.Immutable = &immutable }, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			role := &namespacedPasswordRole{Spec: map[string]any{"forProvider": map[string]any{"passwordSecretRef": map[string]any{"name": "desired", "key": "password"}}}}
			role.SetNamespace("database")
			role.SetName("administrator")
			role.SetUID("role-owner")
			if tc.external != "" {
				role.SetAnnotations(map[string]string{"crossplane.io/external-name": tc.external})
			}
			role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: "confirmed"})
			seed := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "confirmed", Namespace: "database"}, Type: xpresource.SecretTypeConnection,
				Data: map[string][]byte{"username": []byte("administrator"), "password": []byte("seed-test-value")}}
			tc.change(seed)
			kube := kubefake.NewClientBuilder().WithScheme(scheme).WithObjects(seed, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "desired", Namespace: "database"}, Data: map[string][]byte{"password": []byte("desired-test-value")}}).Build()
			if err := rolePasswordInitializer(kube).Initialize(context.Background(), role); (err != nil) != tc.wantError {
				t.Fatalf("output Secret preflight error = %v; want error %t", err, tc.wantError)
			}
		})
	}
}

func TestRoleConnectionDetailsRequireConfirmedPassword(t *testing.T) {
	for _, tc := range []struct {
		name       string
		attributes map[string]any
		want       bool
		wantError  bool
	}{
		{name: "unmanaged", attributes: map[string]any{"role": "reader"}},
		{name: "unconfirmed", attributes: map[string]any{"role": "reader", "password": nil}},
		{name: "confirmed", attributes: map[string]any{"role": "reader", "password": "test-only-value"}, want: true},
		{name: "missing identity", attributes: map[string]any{"password": "test-only-value"}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			details, err := roleConnectionDetails(tc.attributes)
			if (err != nil) != tc.wantError {
				t.Fatalf("connection detail generation error = %v; want error %t", err, tc.wantError)
			}
			if (len(details) > 0) != tc.want {
				t.Fatalf("published credentials = %t; want %t", len(details) > 0, tc.want)
			}
			if tc.want && (string(details["username"]) != tc.attributes["role"] || string(details["password"]) != tc.attributes["password"]) {
				t.Fatal("published credentials do not match the confirmed observation")
			}
		})
	}
}

func TestRolePasswordEscapesTerraformTemplates(t *testing.T) {
	provider := GetProviderNamespaced()
	external := provider.Resources["scylladb_role"].ExternalName
	for _, password := range []string{"plain", "${identifier}", "%{if value}text%{endif}", "$${already-literal}", "quote'and\"newline\n"} {
		params := map[string]any{"password": password}
		external.SetIdentifierArgumentFn(params, "reader")
		if _, err := external.GetIDFn(context.Background(), "reader", params, nil); err != nil {
			t.Fatal("a literal password was rejected")
		}
		if params["role"] != "reader" {
			t.Fatal("password handling changed the role identity")
		}
		encoded, err := json.Marshal(map[string]any{"password": params["password"]})
		if err != nil {
			t.Fatal("could not serialize the literal password")
		}
		file, diagnostics := hcljson.Parse(encoded, "literal-password.tf.json")
		if diagnostics.HasErrors() {
			t.Fatal("could not parse the literal password configuration")
		}
		attributes, diagnostics := file.Body.JustAttributes()
		if diagnostics.HasErrors() {
			t.Fatal("could not read the literal password configuration")
		}
		value, diagnostics := attributes["password"].Expr.Value(&hcl.EvalContext{})
		if diagnostics.HasErrors() || value.AsString() != password {
			t.Fatal("Terraform changed or interpreted the literal password")
		}
	}
	if _, err := external.GetIDFn(context.Background(), "${identifier}", map[string]any{"password": "literal"}, nil); err == nil {
		t.Fatal("identifier interpolation was accepted")
	}
	if _, err := external.GetIDFn(context.Background(), "reader", map[string]any{"role": "%{directive}"}, nil); err == nil {
		t.Fatal("non-password parameter interpolation was accepted")
	}
}

func TestRolePasswordRejectsInvalidSecretBytesBeforeSerialization(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"cluster", "namespaced"} {
		for _, field := range []string{"forProvider", "initProvider"} {
			for _, tc := range []struct {
				name    string
				value   []byte
				invalid bool
			}{
				{"valid literal", []byte("literal'${value}"), false},
				{"empty", nil, true}, {"invalid UTF8", []byte{0xff, 0xfe}, true}, {"NUL", []byte{'a', 0, 'b'}, true},
				{"too long", bytes.Repeat([]byte{'a'}, 64*1024+1), true},
			} {
				t.Run(scope+"/"+field+"/"+tc.name, func(t *testing.T) {
					parameters := map[string]any{"passwordSecretRef": map[string]any{"name": "desired", "namespace": "database", "key": "password"}}
					var role xpresource.Managed
					if scope == "namespaced" {
						r := &namespacedPasswordRole{Spec: map[string]any{field: parameters}}
						r.SetNamespace("database")
						r.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: "confirmed"})
						role = r
					} else {
						r := &clusterPasswordRole{Spec: map[string]any{field: parameters}}
						r.SetWriteConnectionSecretToReference(&xpv2.SecretReference{Name: "confirmed", Namespace: "database"})
						role = r
					}
					secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "desired", Namespace: "database"}, Data: map[string][]byte{"password": tc.value}}
					kube := kubefake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
					err := rolePasswordInitializer(kube).Initialize(context.Background(), role)
					if (err != nil) != tc.invalid {
						t.Fatalf("raw password validation returned error=%t; want %t", err != nil, tc.invalid)
					}
				})
			}
		}
	}
}

func TestRolePasswordValidatesOnlyTheEffectiveSecret(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, retained := range []bool{false, true} {
		t.Run(fmt.Sprintf("shadowed-init-retained=%t", retained), func(t *testing.T) {
			role := &namespacedPasswordRole{Spec: map[string]any{
				"forProvider":  map[string]any{"passwordSecretRef": map[string]any{"name": "desired", "key": "password"}},
				"initProvider": map[string]any{"passwordSecretRef": map[string]any{"name": "shadowed", "key": "password"}},
			}}
			role.SetNamespace("database")
			role.SetWriteConnectionSecretToReference(&xpv2.LocalSecretReference{Name: "confirmed"})
			objects := []client.Object{&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "desired", Namespace: "database"}, Data: map[string][]byte{"password": []byte("desired-test-value")}}}
			if retained {
				objects = append(objects, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "shadowed", Namespace: "database"}, Data: map[string][]byte{"password": {0xff, 0xfe}}})
			}
			kube := kubefake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
			if err := rolePasswordInitializer(kube).Initialize(context.Background(), role); err != nil {
				t.Fatal("raw password validation required the overridden initProvider Secret")
			}
		})
	}
}

func TestRolePasswordRejectsInvalidResolvedBytes(t *testing.T) {
	external := GetProviderNamespaced().Resources["scylladb_role"].ExternalName
	for _, value := range []string{"", string([]byte{0xff, 0xfe}), "a\x00b"} {
		parameters := map[string]any{"password": value}
		external.SetIdentifierArgumentFn(parameters, "reader")
		if _, err := external.GetIDFn(context.Background(), "reader", parameters, nil); err == nil {
			t.Fatal("invalid resolved password bytes reached Terraform serialization")
		}
	}
}

func TestRolePasswordSizeLimitUsesRawBytes(t *testing.T) {
	external := GetProviderNamespaced().Resources["scylladb_role"].ExternalName
	for _, size := range []int{64 * 1024, 64*1024 + 1} {
		password := "${" + strings.Repeat("a", size-4) + "%{"
		parameters := map[string]any{"password": password}
		external.SetIdentifierArgumentFn(parameters, "reader")
		_, err := external.GetIDFn(context.Background(), "reader", parameters, nil)
		if (err != nil) != (size > 64*1024) {
			t.Fatal("the password size limit used escaped bytes instead of raw bytes")
		}
		if err != nil {
			continue
		}
		encoded, err := json.Marshal(parameters)
		if err != nil {
			t.Fatal(err)
		}
		file, diagnostics := hcljson.Parse(encoded, "boundary-password.tf.json")
		if diagnostics.HasErrors() {
			t.Fatal("could not parse boundary password configuration")
		}
		attributes, diagnostics := file.Body.JustAttributes()
		if diagnostics.HasErrors() {
			t.Fatal("could not read boundary password configuration")
		}
		value, diagnostics := attributes["password"].Expr.Value(&hcl.EvalContext{})
		if diagnostics.HasErrors() || value.AsString() != password {
			t.Fatal("the boundary password changed during Terraform decoding")
		}
	}
}
