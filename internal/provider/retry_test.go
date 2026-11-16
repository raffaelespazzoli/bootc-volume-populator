package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestPreflightRetryRestartAndCorrection(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer server.Close()
	image := strings.TrimPrefix(server.URL, "http://") + "/fixture:v1"
	class := "standard"
	group := sourceResource.Group
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim", Namespace: "tenant", UID: "claim"}, Spec: corev1.PersistentVolumeClaimSpec{StorageClassName: &class, AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}}, DataSourceRef: &corev1.TypedObjectReference{APIGroup: &group, Kind: "BootcImage", Name: "source"}}}
	prime := claim.DeepCopy()
	prime.Namespace = "control"
	prime.Name = "prime"
	prime.UID = "prime"
	prime.Spec.DataSourceRef = nil
	input := &unstructured.Unstructured{Object: map[string]any{"apiVersion": group + "/v1alpha1", "kind": "BootcImage", "metadata": map[string]any{"name": "source", "namespace": "tenant", "uid": "source"}, "spec": map[string]any{"image": image}}}
	client := fake.NewClientset(claim, prime, &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class}})
	client.PrependReactor("create", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
		o := a.(ktesting.CreateAction).GetObject().(*corev1.ConfigMap)
		o.UID = types.UID(o.Name)
		return false, nil, nil
	})
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), input)
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	p := &Provider{Client: client, VMClient: dyn, Store: state.Store{Client: client, Namespace: "control", InstallationID: installation}, StorageClass: class, WorkerServiceAccount: "worker", WorkerImage: "registry.test/worker@sha256:" + strings.Repeat("a", 64), ResetImage: "registry.test/reset@sha256:" + strings.Repeat("b", 64), RetryLimit: 3, Resolver: source.Resolver{AllowedImage: image, Insecure: true}, Now: func() time.Time { return now }}
	params := machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: class}}, Unstructured: input}
	for ordinal := 1; ordinal <= 4; ordinal++ {
		_ = p.Populate(ctx, params)
		_, r, e := p.Store.Load(ctx, identity(claim))
		if e != nil {
			t.Fatal(e)
		}
		if r.Cycle.AttemptsStarted != ordinal || r.Failure == nil {
			b, _ := json.Marshal(r)
			t.Fatalf("attempt %d: %s", ordinal, b)
		}
		if r.Stage != "preflight" || r.Failure.Stage != "preflight" || r.Failure.Reason != "RegistryUnavailable" || r.Attempt.Ordinal != ordinal || r.Attempt.Worker != nil {
			t.Fatalf("initial/retry preflight diagnostics: stage=%s failure=%+v attempt=%+v", r.Stage, r.Failure, r.Attempt)
		}
		projected, e := client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(ctx, claim.Name, metav1.GetOptions{})
		if e != nil {
			t.Fatal(e)
		}
		annotations := projected.Annotations
		if annotations[state.Prefix+"stage"] != r.Stage || annotations[state.Prefix+"phase"] != r.Phase || annotations[state.Prefix+"reason"] != r.Reason || annotations[state.Prefix+"attempt-number"] != strconv.Itoa(ordinal) || annotations[state.Prefix+"attempt"] != "" || annotations[state.Prefix+"next-retry-at"] != r.Cycle.NextRetryAt || annotations[state.Prefix+"retryable"] != strconv.FormatBool(r.Cycle.NextRetryAt != "") {
			t.Fatalf("projection differs from trusted retry state: %+v", annotations)
		}
		if ordinal < 4 && r.Cycle.NextRetryAt == "" {
			t.Fatal("scheduled retry has no deadline")
		}
		if ordinal == 4 {
			if _, present := annotations[state.Prefix+"next-retry-at"]; present {
				t.Fatal("exhaustion retained stale deadline annotation")
			}
		}
		deadline := r.Cycle.NextRetryAt
		for poll := 0; poll < 3; poll++ {
			_ = p.Populate(ctx, params)
		}
		_, again, e := p.Store.Load(ctx, identity(claim))
		if e != nil || again.Cycle.AttemptsStarted != ordinal || again.Cycle.NextRetryAt != deadline {
			t.Fatal("poll changed budget")
		}
		if ordinal < 4 {
			now, _ = time.Parse(time.RFC3339, deadline)
		} else if r.Reason != "RetryExhausted" || !r.Cycle.Terminal {
			t.Fatal("not exhausted")
		}
		// Recreate the provider to model loss of every controller-local retry variable.
		p = &Provider{Client: client, VMClient: dyn, Store: p.Store, StorageClass: class, WorkerServiceAccount: p.WorkerServiceAccount, WorkerImage: p.WorkerImage, ResetImage: p.ResetImage, RetryLimit: 3, Resolver: p.Resolver, Now: func() time.Time { return now }}
	}
	obj, _ := dyn.Resource(sourceResource).Namespace("tenant").Get(ctx, "source", metav1.GetOptions{})
	obj.SetAnnotations(map[string]string{"metadata-only": "true"})
	_, _ = dyn.Resource(sourceResource).Namespace("tenant").Update(ctx, obj, metav1.UpdateOptions{})
	_ = p.Populate(ctx, params)
	_, r, _ := p.Store.Load(ctx, identity(claim))
	if r.Cycle.Number != 1 {
		t.Fatal("metadata reopened")
	}
	_ = unstructured.SetNestedField(obj.Object, "registry.test/invalid:v2", "spec", "image")
	_, _ = dyn.Resource(sourceResource).Namespace("tenant").Update(ctx, obj, metav1.UpdateOptions{})
	_ = p.Populate(ctx, params)
	_, r, e := p.Store.Load(ctx, identity(claim))
	if e != nil || r.Cycle.Number != 2 || r.Cycle.AttemptsStarted != 1 || r.Attempt.Sequence != 5 {
		t.Fatalf("correction: %+v %v", r.Cycle, e)
	}
	_ = p.Populate(ctx, params)
	_, r, _ = p.Store.Load(ctx, identity(claim))
	if r.Cycle.Number != 2 || r.Cycle.AttemptsStarted != 1 {
		t.Fatal("duplicate correction")
	}
	// A second invalid-but-changed source produces the same public failure
	// reason on a fresh sequence. The observer must reload after Populate;
	// cleanup must never save or inspect the previous snapshot's sequence.
	cm, before, e := p.Store.Load(ctx, identity(claim))
	if e != nil {
		t.Fatal(e)
	}
	before.Cleanup.Worker = "not-created"
	before.Cleanup.Scratch = "not-created"
	if _, e = p.Store.Save(ctx, cm, before); e != nil {
		t.Fatal(e)
	}
	cm, before, e = p.Store.Load(ctx, identity(claim))
	if e != nil {
		t.Fatal(e)
	}
	_ = unstructured.SetNestedField(obj.Object, "registry.test/invalid:v3", "spec", "image")
	_, _ = dyn.Resource(sourceResource).Namespace("tenant").Update(ctx, obj, metav1.UpdateOptions{})
	eventNumber := 0
	client.PrependReactor("create", "events", func(a ktesting.Action) (bool, runtime.Object, error) {
		eventNumber++
		a.(ktesting.CreateAction).GetObject().(*corev1.Event).Name = "correction-event-" + strconv.Itoa(eventNumber)
		return false, nil, nil
	})
	client.ClearActions()
	if e = p.observeRequest(ctx, cm.Name); e != nil {
		t.Fatal(e)
	}
	_, after, e := p.Store.Load(ctx, identity(claim))
	if e != nil || after.Attempt.Sequence != before.Attempt.Sequence+1 || after.Cycle.Number != 3 || after.Reason != before.Reason {
		t.Fatalf("observer used stale correction snapshot: before=%+v after=%+v err=%v", before.Cycle, after.Cycle, e)
	}
	if after.Cleanup.Worker != "complete" || after.Cleanup.Scratch != "complete" {
		t.Fatal("fresh failed attempt cleanup was not observed")
	}

	// A cleanup read error differs from the population reason but must still
	// produce an independent diagnosis for this unchanged failed attempt.
	cm, after, e = p.Store.Load(ctx, identity(claim))
	if e != nil {
		t.Fatal(e)
	}
	after.Cleanup.Worker = "pending"
	if _, e = p.Store.Save(ctx, cm, after); e != nil {
		t.Fatal(e)
	}
	client.PrependReactor("get", "pods", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("injected cleanup read failure")
	})
	if e = p.observeRequest(ctx, cm.Name); e == nil {
		t.Fatal("cleanup failure lost")
	}
	_, diagnosed, e := p.Store.Load(ctx, identity(claim))
	if e != nil || diagnosed.CleanupDiagnostic == nil || diagnosed.Attempt.Sequence != after.Attempt.Sequence || diagnosed.Reason != after.Reason {
		t.Fatal("failed retry bypassed independent cleanup diagnosis", e)
	}
}
