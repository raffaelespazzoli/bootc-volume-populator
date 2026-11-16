package state

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func retirementFixture(t *testing.T) (Store, *corev1.ConfigMap, Record) {
	t.Helper()
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"control", "prime", "prime-uid"})
	r.Cleanup.Prime = "complete"
	r.Cleanup.Finalizer = "complete"
	data, _ := json.Marshal(r)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: Name("request", r.InstallationID, r.Request.Namespace, r.Request.UID, 0), Namespace: "control", UID: "record-uid", ResourceVersion: "7", Labels: map[string]string{Prefix + "installation-id": r.InstallationID, Prefix + "request-uid": r.Request.UID, Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(data)}}
	return Store{fake.NewClientset(cm), "control", r.InstallationID}, cm, r
}

func TestRetirementRequiresFreshAbsenceAndConditionalDelete(t *testing.T) {
	for _, name := range []string{"absent", "live", "terminating", "replacement-original", "prime", "replacement-prime", "retained-volume", "read-error", "conflict", "stale-record", "provider-pending", "diagnostic"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s, cm, r := retirementFixture(t)
			c := s.Client.(*fake.Clientset)
			switch name {
			case "live", "terminating", "replacement-original":
				claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: r.Request.Namespace, Name: r.Request.Name, UID: "claim-uid"}}
				if name == "terminating" {
					now := metav1.Now()
					claim.DeletionTimestamp = &now
					claim.Finalizers = []string{"test/hold"}
				}
				if name == "replacement-original" {
					claim.UID = "new-uid"
				}
				_, _ = c.CoreV1().PersistentVolumeClaims(claim.Namespace).Create(ctx, claim, metav1.CreateOptions{})
			case "prime", "replacement-prime":
				claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: r.Prime.Namespace, Name: r.Prime.Name, UID: "prime-uid"}}
				if name == "replacement-prime" {
					claim.UID = "new-prime"
				}
				_, _ = c.CoreV1().PersistentVolumeClaims(claim.Namespace).Create(ctx, claim, metav1.CreateOptions{})
			case "retained-volume":
				_, _ = c.CoreV1().PersistentVolumes().Create(ctx, &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "retained", UID: "volume-uid"}, Spec: corev1.PersistentVolumeSpec{PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain, ClaimRef: &corev1.ObjectReference{Namespace: r.Prime.Namespace, Name: r.Prime.Name, UID: "prime-uid"}}}, metav1.CreateOptions{})
			case "read-error":
				c.PrependReactor("get", "persistentvolumeclaims", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("unavailable") })
			case "stale-record":
				cm = cm.DeepCopy()
				cm.ResourceVersion = "6"
			case "provider-pending":
				r.Cleanup.Worker = "pending"
			case "diagnostic":
				r.CleanupDiagnostic = &CleanupDiagnostic{Version: 1, Reason: "CleanupPending", ObservedAt: time.Now().UTC().Format(time.RFC3339)}
			}
			deleted := false
			c.PrependReactor("delete", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
				deleted = true
				options := a.(ktesting.DeleteAction).GetDeleteOptions()
				if options.Preconditions == nil || options.Preconditions.UID == nil || *options.Preconditions.UID != "record-uid" || options.Preconditions.ResourceVersion == nil || *options.Preconditions.ResourceVersion != "7" {
					t.Fatal("missing CAS deletion guards")
				}
				if name == "conflict" {
					return true, nil, apierrors.NewConflict(corev1.Resource("configmaps"), cm.Name, errors.New("changed"))
				}
				return false, nil, nil
			})
			err := s.Retire(ctx, cm, r)
			allowed := name == "absent" || name == "replacement-original"
			if allowed && err != nil || !allowed && err == nil {
				t.Fatalf("unexpected retirement: %v", err)
			}
			if !allowed && name != "conflict" && deleted {
				t.Fatal("unsafe deletion attempted")
			}
			if !allowed {
				if _, e := c.CoreV1().ConfigMaps(cm.Namespace).Get(ctx, cm.Name, metav1.GetOptions{}); e != nil {
					t.Fatal("record lost")
				}
			}
		})
	}
}

func TestCleanupDiagnosticCompatibilityAndBounds(t *testing.T) {
	_, _, base := retirementFixture(t)
	for _, name := range []string{"legacy", "valid", "version", "reason", "timestamp", "identity", "oversize"} {
		t.Run(name, func(t *testing.T) {
			r := base
			if name != "legacy" {
				r.CleanupDiagnostic = &CleanupDiagnostic{Version: 1, Reason: "LibraryPrimeRetained", Resource: &r.Prime.Identity, ObservedAt: time.Now().UTC().Format(time.RFC3339)}
			}
			switch name {
			case "version":
				r.CleanupDiagnostic.Version = 2
			case "reason":
				r.CleanupDiagnostic.Reason = "raw secret error"
			case "timestamp":
				r.CleanupDiagnostic.ObservedAt = "bad"
			case "identity":
				r.CleanupDiagnostic.Resource = &Identity{Name: "prime"}
			case "oversize":
				r.CleanupDiagnostic.Resource = &Identity{Name: string(make([]byte, 254)), UID: "uid"}
			}
			data, _ := json.Marshal(r)
			_, err := Decode(data)
			good := name == "legacy" || name == "valid"
			if good && err != nil || !good && err == nil {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}

func TestRetirementRechecksUnrecordedDeterministicResources(t *testing.T) {
	for _, kind := range []string{"pods", "secrets", "persistentvolumeclaims", "configmaps"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			s, cm, r := retirementFixture(t)
			if err := r.Reserve(); err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(r)
			cm.Data["request.json"] = string(data)
			if _, err := s.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			role := map[string]string{"pods": "worker", "secrets": "credentials", "persistentvolumeclaims": "scratch", "configmaps": "configuration"}[kind]
			meta := metav1.ObjectMeta{Name: Name(role, r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence), Namespace: s.Namespace, UID: "unrecorded-or-replacement"}
			var err error
			switch kind {
			case "pods":
				_, err = s.Client.CoreV1().Pods(s.Namespace).Create(ctx, &corev1.Pod{ObjectMeta: meta}, metav1.CreateOptions{})
			case "secrets":
				_, err = s.Client.CoreV1().Secrets(s.Namespace).Create(ctx, &corev1.Secret{ObjectMeta: meta}, metav1.CreateOptions{})
			case "persistentvolumeclaims":
				_, err = s.Client.CoreV1().PersistentVolumeClaims(s.Namespace).Create(ctx, &corev1.PersistentVolumeClaim{ObjectMeta: meta}, metav1.CreateOptions{})
			case "configmaps":
				_, err = s.Client.CoreV1().ConfigMaps(s.Namespace).Create(ctx, &corev1.ConfigMap{ObjectMeta: meta}, metav1.CreateOptions{})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = s.Retire(ctx, cm, r); err == nil {
				t.Fatal("unrecorded resource allowed retirement")
			}
		})
	}
}
