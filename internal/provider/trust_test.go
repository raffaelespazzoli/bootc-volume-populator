package provider

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestFrozenTrustIgnoresRotatedInstallationBundle(t *testing.T) {
	first := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer first.Close()
	second := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer second.Close()
	original := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: first.Certificate().Raw})
	rotated := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: second.Certificate().Raw})
	r := state.Record{InstallationID: "11111111-1111-1111-1111-111111111111", Request: state.Identity{Namespace: "tenant", Name: "claim", UID: "request"}, Prime: state.Prime{Identity: state.Identity{Namespace: "control", Name: "prime", UID: "prime"}}, Attempt: &state.Attempt{Sequence: 1, Invocation: &state.Invocation{TrustSHA256: source.TrustFingerprint(original)}}}
	name := state.Name("trust", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	immutable := true
	secret := &corev1.Secret{ObjectMeta: worker.Metadata(r, "control", name, "trust"), Immutable: &immutable, Data: map[string][]byte{"ca.crt": original}}
	secret.UID = "trust-uid"
	r.Attempt.TrustBundle = &state.Identity{Namespace: "control", Name: name, UID: "trust-uid"}
	p := &Provider{Client: fake.NewSimpleClientset(secret), TrustPEM: rotated, Store: state.Store{Namespace: "control"}}
	got, err := p.frozenTrust(context.Background(), r)
	if err != nil || source.TrustFingerprint(got) != source.TrustFingerprint(original) {
		t.Fatalf("rotated bundle used: %v %x", err, got)
	}
	if _, err = x509.ParseCertificate(first.Certificate().Raw); err != nil {
		t.Fatal(err)
	}
}

func TestOwnedTrustSecretIsDeletedAndMismatchIsKept(t *testing.T) {
	ctx := context.Background()
	p, params, _ := fixtureProvider(t)
	cm, r, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	bundle := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	r.Attempt.Invocation.TrustSHA256 = source.TrustFingerprint(bundle)
	name := state.Name("trust", r.InstallationID, r.Request.Namespace, r.Request.UID, r.Attempt.Sequence)
	immutable := true
	secret := &corev1.Secret{ObjectMeta: worker.Metadata(r, "control", name, "trust"), Immutable: &immutable, Data: map[string][]byte{"ca.crt": bundle}}
	secret.UID = "trust-uid"
	owned, err := p.Client.CoreV1().Secrets("control").Create(ctx, secret, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Client.CoreV1().Secrets("control").Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "installation-trust", Namespace: "control"}, Data: map[string][]byte{"ca.crt": bundle}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	r.Attempt.TrustBundle = &state.Identity{Namespace: owned.Namespace, Name: owned.Name, UID: string(owned.UID)}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cm.Data["request.json"] = string(encoded)
	if _, err = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	mismatch := r
	mismatch.Attempt = r.Attempt
	wrong := *r.Attempt.TrustBundle
	wrong.UID = "other"
	copied := *r.Attempt
	copied.TrustBundle = &wrong
	mismatch.Attempt = &copied
	if _, err = p.deleteOwnedTrust(ctx, mismatch); !errors.Is(err, state.ErrRecovery) {
		t.Fatal(err)
	}
	if _, err = p.Client.CoreV1().Secrets(owned.Namespace).Get(ctx, owned.Name, metav1.GetOptions{}); err != nil {
		t.Fatal("mismatched trust deleted", err)
	}
	pod, err := p.Client.CoreV1().Pods(r.Attempt.Worker.Namespace).Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: worker.ContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}}}
	if _, err = p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	var last error
	for range 4 {
		last = p.Cleanup(ctx, params)
		if last == nil || last.Error() != "CleanupPending" {
			break
		}
	}
	if _, err = p.Client.CoreV1().Secrets(owned.Namespace).Get(ctx, owned.Name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Fatalf("owned trust retained cleanup=%v secretErr=%v", last, err)
	}
	if _, err = p.Client.CoreV1().Secrets("control").Get(ctx, "installation-trust", metav1.GetOptions{}); err != nil {
		t.Fatal("installation trust deleted", err)
	}
}

func TestNewAttemptFreezeRereadsTrustFile(t *testing.T) {
	first := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer first.Close()
	second := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer second.Close()
	original := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: first.Certificate().Raw})
	rotated := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: second.Certificate().Raw})
	path := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(path, rotated, 0600); err != nil {
		t.Fatal(err)
	}
	p := &Provider{TrustPEM: original, TrustPath: path, Client: fake.NewSimpleClientset(), Store: state.Store{Namespace: "control"}}
	record := &state.Record{InstallationID: "11111111-1111-1111-1111-111111111111", Request: state.Identity{Namespace: "tenant", Name: "claim", UID: "request"}, Attempt: &state.Attempt{Sequence: 1}}
	if err := p.selectInvocation(record, nil, nil, machinery.PopulatorParams{}); err != nil {
		t.Fatal(err)
	}
	if record.Attempt.Invocation.TrustSHA256 != source.TrustFingerprint(rotated) {
		t.Fatal("startup bundle reused")
	}
	if err := p.freezeTrust(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	name := state.Name("trust", record.InstallationID, record.Request.Namespace, record.Request.UID, record.Attempt.Sequence)
	secret, err := p.Client.CoreV1().Secrets("control").Get(context.Background(), name, metav1.GetOptions{})
	if err != nil || !bytes.Equal(secret.Data["ca.crt"], rotated) {
		t.Fatalf("froze stale bundle: %v", err)
	}
}
