//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

const tenantActor = "system:serviceaccount:" + framework.TenantNamespace + ":tenant"

func runID(t *testing.T) string {
	t.Helper()
	id, err := framework.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func bootcImage(name, image string) *v1alpha1.BootcImage {
	return &v1alpha1.BootcImage{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.TenantNamespace},
		Spec:       v1alpha1.BootcImageSpec{Image: image},
	}
}

func populatedClaim(name, source string, annotations map[string]string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.TenantNamespace, Annotations: annotations},
		Spec: corev1.PersistentVolumeClaimSpec{
			StorageClassName: ptr.To(framework.StorageClass),
			AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources:        corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
			DataSourceRef:    &corev1.TypedObjectReference{APIGroup: ptr.To(v1alpha1.GroupVersion.Group), Kind: "BootcImage", Name: source},
		},
	}
}

// readerPod verifies the persisted fixture bytes and, being the first consumer,
// releases WaitForFirstConsumer scheduling for the original claim.
func readerPod(name, claim, image string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.TenantNamespace},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: ptr.To(false),
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot:   ptr.To(true),
				RunAsUser:      ptr.To[int64](65532),
				RunAsGroup:     ptr.To[int64](65532),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name:  "reader",
				Image: image,
				Args:  []string{"--verify-only", "--output", "/output/disk.raw"},
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: ptr.To(false),
					ReadOnlyRootFilesystem:   ptr.To(true),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
				VolumeMounts: []corev1.VolumeMount{{Name: "output", MountPath: "/output", ReadOnly: true}},
			}},
			Volumes: []corev1.Volume{{Name: "output", VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim, ReadOnly: true},
			}}},
		},
	}
}

func create(t *testing.T, objs ...client.Object) {
	t.Helper()
	for _, o := range objs {
		if err := env.Client.Create(t.Context(), o); err != nil {
			t.Fatalf("create %T %s: %v", o, o.GetName(), err)
		}
	}
}

func annotatePhase(t *testing.T, claim, phase string) {
	t.Helper()
	patch := []byte(`{"metadata":{"annotations":{"` + framework.PhaseAnnotation + `":"` + phase + `"}}}`)
	pvc := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: claim, Namespace: framework.TenantNamespace}}
	if err := env.Client.Patch(t.Context(), pvc, client.RawPatch(types.MergePatchType, patch)); err != nil {
		t.Fatalf("forge phase %s on %s: %v", phase, claim, err)
	}
}

// ensureTenantIdentity grants the tenant service account only source and claim access in its namespace.
func ensureTenantIdentity(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "tenant", Namespace: framework.TenantNamespace}}
	role := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: "tenant", Namespace: framework.TenantNamespace}}
	binding := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "tenant", Namespace: framework.TenantNamespace}}
	for _, step := range []struct {
		obj    client.Object
		mutate func()
	}{
		{sa, func() {}},
		{role, func() {
			role.Rules = []rbacv1.PolicyRule{
				{APIGroups: []string{""}, Resources: []string{"persistentvolumeclaims"}, Verbs: []string{"get", "list", "watch", "create", "update", "patch"}},
				{APIGroups: []string{v1alpha1.GroupVersion.Group}, Resources: []string{"bootcimages"}, Verbs: []string{"get", "list", "watch", "create", "update", "patch"}},
			}
		}},
		{binding, func() {
			binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "tenant"}
			binding.Subjects = []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "tenant", Namespace: framework.TenantNamespace}}
		}},
	} {
		if _, err := controllerutil.CreateOrUpdate(ctx, env.Client, step.obj, func() error { step.mutate(); return nil }); err != nil {
			t.Fatalf("tenant identity %T: %v", step.obj, err)
		}
	}
}

func allowed(t *testing.T, user, namespace, verb, group, res string) bool {
	t.Helper()
	sar := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
		User:               user,
		ResourceAttributes: &authorizationv1.ResourceAttributes{Namespace: namespace, Verb: verb, Group: group, Resource: res},
	}}
	if err := env.Client.Create(t.Context(), sar); err != nil {
		t.Fatalf("SubjectAccessReview: %v", err)
	}
	return sar.Status.Allowed
}

func TestTenantCannotMutateControllerNamespace(t *testing.T) {
	ensureTenantIdentity(t)
	for _, res := range []string{"pods", "configmaps", "secrets", "persistentvolumeclaims"} {
		for _, verb := range []string{"create", "update", "patch", "delete"} {
			if allowed(t, tenantActor, framework.SystemNamespace, verb, "", res) {
				t.Errorf("tenant may %s %s in the controller namespace", verb, res)
			}
		}
	}
	for _, sa := range []string{"fixture-bootc-worker", "fixture-bootc"} {
		if allowed(t, "system:serviceaccount:"+framework.SystemNamespace+":"+sa, framework.TenantNamespace, "get", "", "secrets") {
			t.Errorf("%s may read tenant Secrets", sa)
		}
	}

	// Exercise real API authorization, not only SubjectAccessReview.
	id := runID(t)
	sentinel := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "denial-sentinel-" + id, Namespace: framework.SystemNamespace},
		Data:       map[string]string{"sentinel": "unchanged"},
	}
	create(t, sentinel)
	env.Track(t, id, sentinel)
	tenant := env.As(t, tenantActor)
	ctx := t.Context()
	forbidden := func(action string, err error) {
		t.Helper()
		if !apierrors.IsForbidden(err) {
			t.Errorf("tenant %s: want Forbidden, got %v", action, err)
		}
	}
	forbidden("create configmap", tenant.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "denied-create-" + id, Namespace: framework.SystemNamespace}}))
	replaced := sentinel.DeepCopy()
	replaced.Data["sentinel"] = "changed"
	forbidden("replace configmap", tenant.Update(ctx, replaced))
	forbidden("patch configmap", tenant.Patch(ctx, sentinel.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(`{"data":{"sentinel":"changed"}}`))))
	forbidden("delete configmap", tenant.Delete(ctx, sentinel.DeepCopy()))
	var got corev1.ConfigMap
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(sentinel), &got); err != nil || got.Data["sentinel"] != "unchanged" {
		t.Fatalf("sentinel changed or missing: %v %v", got.Data, err)
	}
}

func TestPopulationHandsOffVerifiedFixtureBytes(t *testing.T) {
	id := runID(t)
	source := bootcImage("fixture-"+id, env.AllowedImage)
	claim := populatedClaim("fixture-"+id+"-output", source.Name, map[string]string{"example.test/preserve": "kept"})
	reader := readerPod("fixture-"+id+"-reader", claim.Name, env.WorkerImage)
	create(t, source, claim, reader)
	env.Track(t, id, source, claim, reader)

	env.WaitPhase(t, claim.Name, "succeeded")
	env.WaitPodSucceeded(t, reader.Namespace, reader.Name)

	ctx := t.Context()
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(claim), claim); err != nil {
		t.Fatal(err)
	}
	var pv corev1.PersistentVolume
	if err := env.Client.Get(ctx, client.ObjectKey{Name: claim.Spec.VolumeName}, &pv); err != nil {
		t.Fatalf("bound PV %q: %v", claim.Spec.VolumeName, err)
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != claim.UID {
		t.Fatalf("PV %s claimRef %+v, want claim UID %s", pv.Name, pv.Spec.ClaimRef, claim.UID)
	}
	if claim.Annotations["example.test/preserve"] != "kept" {
		t.Fatalf("unrelated annotation lost: %v", claim.Annotations)
	}
	uid := string(claim.UID)
	env.WaitRequestPodsGone(t, uid)

	// A fresh reader after the writer is gone is persistence evidence.
	if err := env.Client.Delete(ctx, reader); err != nil {
		t.Fatal(err)
	}
	env.WaitGone(t, reader, 60*time.Second)
	reread := readerPod(reader.Name, claim.Name, env.WorkerImage)
	create(t, reread)
	env.WaitPodSucceeded(t, reread.Namespace, reread.Name)

	// A user-forged projection cannot reset the trusted completed attempt.
	annotatePhase(t, claim.Name, "pending")
	env.WaitPhase(t, claim.Name, "succeeded")
	records := env.RequestRecords(t, uid)
	if len(records) != 1 {
		t.Fatalf("want one request record, got %d", len(records))
	}
	r := records[0]
	if r.Cycle.AttemptsStarted != 1 || r.Result == nil || !r.Result.Verified {
		t.Fatalf("record attempts=%d result=%+v, want one verified attempt", r.Cycle.AttemptsStarted, r.Result)
	}
}

func TestForgedSuccessOnRejectedRequestIsRepaired(t *testing.T) {
	var nodes corev1.NodeList
	if err := env.Client.List(t.Context(), &nodes); err != nil || len(nodes.Items) == 0 {
		t.Fatalf("list nodes: %v", err)
	}
	id := runID(t)
	source := bootcImage("invalid-"+id, "unqualified:v1")
	claim := populatedClaim("rejected-"+id+"-output", source.Name, map[string]string{
		"volume.kubernetes.io/selected-node": nodes.Items[0].Name,
	})
	create(t, source, claim)
	env.Track(t, id, source, claim)

	env.WaitPhase(t, claim.Name, "failed")
	annotatePhase(t, claim.Name, "succeeded")
	env.WaitPhase(t, claim.Name, "failed")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(claim), claim); err != nil {
		t.Fatal(err)
	}
	if claim.Spec.VolumeName != "" {
		t.Fatalf("rejected claim bound to %s", claim.Spec.VolumeName)
	}
	records := env.RequestRecords(t, string(claim.UID))
	if len(records) != 1 {
		t.Fatalf("want one request record, got %d", len(records))
	}
	r := records[0]
	if r.Phase != "failed" || r.Result != nil || r.Cycle.AttemptsStarted != 1 || (r.Attempt != nil && r.Attempt.Worker != nil) {
		t.Fatalf("record phase=%s result=%+v attempts=%d attempt=%+v; want failed preflight without worker", r.Phase, r.Result, r.Cycle.AttemptsStarted, r.Attempt)
	}
}
