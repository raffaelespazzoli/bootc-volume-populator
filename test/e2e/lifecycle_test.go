//go:build e2e

package e2e

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

// Upgrade and uninstall retain the populated claim, its PV binding, trusted
// state and the revision key; reinstall adopts the same completed request.
func TestHelmUpgradeUninstallReinstallAdopts(t *testing.T) {
	env.RestoreFixtureAtEnd(t)
	id := runID(t)
	source := bootcImage("lifecycle-"+id, env.AllowedImage)
	claim := populatedClaim("lifecycle-"+id+"-output", source.Name, nil)
	reader := readerPod("lifecycle-"+id+"-reader", claim.Name, env.WorkerImage)
	create(t, source, claim, reader)
	env.Track(t, id, source, claim, reader)
	env.WaitPhase(t, claim.Name, "succeeded")
	env.WaitPodSucceeded(t, reader.Namespace, reader.Name)
	ctx := t.Context()
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(claim), claim); err != nil {
		t.Fatal(err)
	}
	uid, pvName := string(claim.UID), claim.Spec.VolumeName
	recordCM := func() *corev1.ConfigMap {
		t.Helper()
		var cms corev1.ConfigMapList
		if err := env.Client.List(ctx, &cms, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{state.Prefix + "request-uid": uid, state.Prefix + "component": "request-state"}); err != nil || len(cms.Items) != 1 {
			t.Fatalf("request record: %d %v", len(cms.Items), err)
		}
		return &cms.Items[0]
	}
	recordBefore := recordCM().UID
	var key corev1.Secret
	if err := env.Client.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: "bootc-revision-key"}, &key); err != nil {
		t.Fatal(err)
	}

	if err := env.Deploy(ctx); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if _, err := env.helm(ctx, "uninstall", framework.Release, "--namespace", framework.SystemNamespace, "--wait", "--timeout", "120s"); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(claim), claim); err != nil || string(claim.UID) != uid {
		t.Fatalf("claim not retained: %v", err)
	}
	var pv corev1.PersistentVolume
	if err := env.Client.Get(ctx, client.ObjectKey{Name: pvName}, &pv); err != nil || pv.Spec.ClaimRef == nil || string(pv.Spec.ClaimRef.UID) != uid {
		t.Fatalf("PV binding not retained: %v", err)
	}
	var keyAfter corev1.Secret
	if err := env.Client.Get(ctx, client.ObjectKeyFromObject(&key), &keyAfter); err != nil || keyAfter.UID != key.UID {
		t.Fatalf("revision key not retained: %v", err)
	}
	crd := &unstructured.Unstructured{}
	crd.SetGroupVersionKind(schema.GroupVersionKind{Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"})
	if err := env.Client.Get(ctx, client.ObjectKey{Name: "bootcimages.bootc-volume-populator.redhat-cop.com"}, crd); err != nil {
		t.Fatalf("CRD removed by uninstall: %v", err)
	}

	annotatePhase(t, claim.Name, "pending")
	if err := env.Deploy(ctx); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	env.WaitPhase(t, claim.Name, "succeeded")
	if recordCM().UID != recordBefore {
		t.Fatal("reinstall replaced the trusted request record")
	}
	env.WaitRequestPodsGone(t, uid)
	if err := env.Client.Delete(ctx, reader); err != nil {
		t.Fatal(err)
	}
	env.WaitGone(t, reader, 60*time.Second)
	env.Readback(t, claim.Name)
	if r := env.CurrentRecord(t, uid); r.Phase != "succeeded" || r.Cycle.AttemptsStarted != 1 {
		t.Fatalf("adopted record phase=%s attempts=%d", r.Phase, r.Cycle.AttemptsStarted)
	}
}
