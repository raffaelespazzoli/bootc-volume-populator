package state

import (
	"context"
	"encoding/json"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestMissingRecordWithWitnessNeverResetsBudget(t *testing.T) {
	prime := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "prime", Namespace: "control", UID: "prime-uid", Annotations: map[string]string{Prefix + "request-record-uid": "lost-record"}}}
	client := fake.NewClientset(prime)
	store := Store{client, "control", "11111111-1111-1111-1111-111111111111"}
	if _, _, err := store.Admit(context.Background(), Identity{"tenant", "claim", "claim-uid"}, prime); err != ErrRecovery {
		t.Fatalf("expected recovery, got %v", err)
	}
	records, err := client.CoreV1().ConfigMaps("control").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(records.Items) != 0 {
		t.Fatal("created replacement budget")
	}
}

func TestMissingAndConflictingWitness(t *testing.T) {
	for _, tc := range []struct {
		name, witness         string
		charged, wantRecovery bool
	}{{"missing uncharged", "", false, false}, {"missing charged", "", true, true}, {"conflicting", "another-record", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			request := Identity{"tenant", "claim", "claim-uid"}
			prime := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "prime", Namespace: "control", UID: "prime-uid", Annotations: map[string]string{Prefix + "request-record-uid": tc.witness}}}
			r := New("11111111-1111-1111-1111-111111111111", request, Identity{"control", "prime", "prime-uid"})
			if tc.charged {
				if err := r.Reserve(); err != nil {
					t.Fatal(err)
				}
			}
			data, _ := json.Marshal(r)
			cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: Name("request", r.InstallationID, request.Namespace, request.UID, 0), Namespace: "control", UID: "record-uid", Labels: map[string]string{Prefix + "installation-id": r.InstallationID, Prefix + "request-uid": request.UID, Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(data)}}
			client := fake.NewClientset(prime, cm)
			store := Store{client, "control", r.InstallationID}
			_, _, err := store.Admit(context.Background(), request, prime)
			if tc.wantRecovery && err != ErrRecovery || !tc.wantRecovery && err != nil {
				t.Fatalf("wantRecovery=%t err=%v", tc.wantRecovery, err)
			}
			current, err := client.CoreV1().PersistentVolumeClaims("control").Get(context.Background(), "prime", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			expected := tc.witness
			if !tc.wantRecovery {
				expected = "record-uid"
			}
			if current.Annotations[Prefix+"request-record-uid"] != expected {
				t.Fatal("witness incorrectly rewritten")
			}
			_, saved, err := store.Load(context.Background(), request)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Cycle.AttemptsStarted != r.Cycle.AttemptsStarted {
				t.Fatal("witness recovery reset/charged budget")
			}
		})
	}
}

func TestSaveNoopDoesNotWriteOrIncrementRevision(t *testing.T) {
	r := New("11111111-1111-1111-1111-111111111111", Identity{"tenant", "claim", "claim-uid"}, Identity{"control", "prime", "prime-uid"})
	data, _ := json.Marshal(r)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "record", Namespace: "control"}, Data: map[string]string{"request.json": string(data)}}
	client := fake.NewClientset(cm)
	store := Store{client, "control", r.InstallationID}
	if _, err := store.Save(context.Background(), cm, r); err != nil {
		t.Fatal(err)
	}
	if len(client.Actions()) != 0 {
		t.Fatal("no-op transition touched API")
	}
}
