package state

import (
	"context"
	"encoding/json"
	"reflect"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Store reads only protected records and writes with Kubernetes resourceVersion CAS.
type Store struct {
	Client                    kubernetes.Interface
	Namespace, InstallationID string
}

// Load verifies object identity and record ownership; absence remains distinguishable.
func (s Store) Load(ctx context.Context, request Identity) (*corev1.ConfigMap, Record, error) {
	cm, err := s.Client.CoreV1().ConfigMaps(s.Namespace).Get(ctx, Name("request", s.InstallationID, request.Namespace, request.UID, 0), metav1.GetOptions{})
	if err != nil {
		return nil, Record{}, err
	}
	r, err := Decode([]byte(cm.Data["request.json"]))
	if err != nil || r.InstallationID != s.InstallationID || r.Request != request || r.Prime.Namespace != s.Namespace || len(cm.OwnerReferences) != 0 || cm.Labels[Prefix+"installation-id"] != s.InstallationID || cm.Labels[Prefix+"request-uid"] != request.UID || cm.Labels[Prefix+"component"] != "request-state" {
		return nil, Record{}, ErrRecovery
	}
	return cm, r, nil
}

// Admit creates/recovers an uncharged record then durably witnesses its UID on the prime.
func (s Store) Admit(ctx context.Context, request Identity, prime *corev1.PersistentVolumeClaim) (*corev1.ConfigMap, Record, error) {
	cm, r, err := s.Load(ctx, request)
	witness := prime.Annotations[Prefix+"request-record-uid"]
	if apierrors.IsNotFound(err) {
		if witness != "" {
			return nil, r, ErrRecovery
		}
		r = New(s.InstallationID, request, Identity{Namespace: prime.Namespace, Name: prime.Name, UID: string(prime.UID)})
		data, e := json.Marshal(r)
		if e != nil {
			return nil, r, e
		}
		cm = &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: Name("request", s.InstallationID, request.Namespace, request.UID, 0), Namespace: s.Namespace, Labels: map[string]string{Prefix + "installation-id": s.InstallationID, Prefix + "request-uid": request.UID, Prefix + "component": "request-state"}, Annotations: map[string]string{Prefix + "request-namespace": request.Namespace, Prefix + "request-name": request.Name}}, Data: map[string]string{"request.json": string(data)}}
		cm, err = s.Client.CoreV1().ConfigMaps(s.Namespace).Create(ctx, cm, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			cm, r, err = s.Load(ctx, request)
		}
	}
	if err != nil {
		return nil, r, err
	}
	if r.Prime.Identity != (Identity{Namespace: prime.Namespace, Name: prime.Name, UID: string(prime.UID)}) {
		return nil, r, ErrRecovery
	}
	if witness != "" && witness != string(cm.UID) {
		return nil, r, ErrRecovery
	}
	if witness == "" {
		if r.Attempt != nil || r.Cycle.AttemptsStarted != 0 {
			return nil, r, ErrRecovery
		}
		copy := prime.DeepCopy()
		if copy.Annotations == nil {
			copy.Annotations = map[string]string{}
		}
		copy.Annotations[Prefix+"request-record-uid"] = string(cm.UID)
		copy.Annotations[Prefix+"request-namespace"] = request.Namespace
		copy.Annotations[Prefix+"request-name"] = request.Name
		if copy.Labels == nil {
			copy.Labels = map[string]string{}
		}
		copy.Labels[Prefix+"installation-id"] = s.InstallationID
		copy.Labels[Prefix+"request-uid"] = request.UID
		copy.Labels[Prefix+"component"] = "prime"
		if _, err = s.Client.CoreV1().PersistentVolumeClaims(s.Namespace).Update(ctx, copy, metav1.UpdateOptions{}); err != nil {
			return nil, r, err
		}
	}
	return cm, r, nil
}

// Save refuses backward success transitions and relies on the fetched resourceVersion.
func (s Store) Save(ctx context.Context, cm *corev1.ConfigMap, r Record) (*corev1.ConfigMap, error) {
	old, err := Decode([]byte(cm.Data["request.json"]))
	if err != nil {
		return nil, err
	}
	if old.Request != r.Request || old.Prime.Identity != r.Prime.Identity || old.InstallationID != r.InstallationID || old.Revision != r.Revision || old.Phase == "succeeded" && r.Phase != "succeeded" || old.Result != nil && r.Result == nil || old.Attempt != nil && r.Attempt == nil || old.Prime.PV != nil && !reflect.DeepEqual(old.Prime.PV, r.Prime.PV) {
		return nil, ErrRecovery
	}

	if old.Attempt != nil && r.Attempt != nil && old.Attempt.Sequence != r.Attempt.Sequence {
		at, e := time.Parse(time.RFC3339, r.Attempt.StartedAt)
		if e != nil || r.Retry == nil {
			return nil, ErrRecovery
		}
		expected := old
		if expected.Advance(at, r.Retry.Correction, r.Cycle.RetryLimit) != nil {
			return nil, ErrRecovery
		}
		// Runtime selection is frozen only for the fresh reservation, never rewritten in-place.
		expected.SchemaVersion = r.SchemaVersion
		expected.Attempt.Invocation = r.Attempt.Invocation
		expected.Attempt.VM = r.Attempt.VM
		expected.Attempt.Appliance = r.Attempt.Appliance
		expected.Attempt.TrustBundle = r.Attempt.TrustBundle
		if !reflect.DeepEqual(expected, r) || r.Attempt.Worker != nil || r.Attempt.Scratch != nil || r.Attempt.CredentialCopy != nil || r.Attempt.VM != nil && (r.Attempt.VM.CreateRequestedAt != "" || r.Attempt.VM.PayloadSecret != nil || r.Attempt.VM.VMI != nil || len(r.Attempt.VM.Launchers) != 0 || r.Attempt.VM.Verifier != nil || r.Attempt.VM.WritersStoppedAt != "") || r.Attempt.Appliance != nil && (r.Attempt.Appliance.CreateRequestedAt != "" || r.Attempt.Appliance.ConfigMap != nil || r.Attempt.Appliance.Verifier != nil || r.Attempt.Appliance.WritersStoppedAt != "") {
			return nil, ErrRecovery
		}
		return s.write(ctx, cm, r)
	}
	if old.Retry != nil {
		if r.Retry == nil || old.Retry.Version != r.Retry.Version || old.Retry.ResetImage != r.Retry.ResetImage || old.Retry.ServiceAccount != r.Retry.ServiceAccount || !reflect.DeepEqual(old.Retry.OutputOwner, r.Retry.OutputOwner) || !reflect.DeepEqual(old.Retry.Previous, r.Retry.Previous) || !reflect.DeepEqual(old.Retry.Correction, r.Retry.Correction) {
			return nil, ErrRecovery
		}
		if a := old.Retry.Reset; a != nil {
			b := r.Retry.Reset
			if b == nil || a.Version != b.Version || a.InvocationID != b.InvocationID || a.PriorSequence != b.PriorSequence || a.PV != b.PV || a.Mode != b.Mode || a.CreateRequestedAt != b.CreateRequestedAt || a.Pod != nil && !reflect.DeepEqual(a.Pod, b.Pod) || a.CompletedAt != "" && a.CompletedAt != b.CompletedAt || a.Removed && !b.Removed || a.RecoveryRequired && !b.RecoveryRequired || a.StoppedAt != "" && a.StoppedAt != b.StoppedAt || a.ExitCode != nil && !reflect.DeepEqual(a.ExitCode, b.ExitCode) {
				return nil, ErrRecovery
			}
		}
	} else if r.Retry != nil && old.Attempt != nil {
		return nil, ErrRecovery
	}
	if old.Attempt != nil && old.Attempt.StopRequestedAt != "" && old.Attempt.StopRequestedAt != r.Attempt.StopRequestedAt {
		return nil, ErrRecovery
	}
	if old.Cycle.Number != r.Cycle.Number || old.Cycle.RetryLimit != r.Cycle.RetryLimit && old.Attempt != nil || old.Cycle.AttemptsStarted != r.Cycle.AttemptsStarted && old.Attempt != nil || old.NextAttemptSequence != r.NextAttemptSequence && old.Attempt != nil || old.Failure != nil && !reflect.DeepEqual(old.Failure, r.Failure) || old.Attempt != nil && old.Attempt.WritersStoppedAt != "" && old.Attempt.WritersStoppedAt != r.Attempt.WritersStoppedAt {
		return nil, ErrRecovery
	}
	if old.Failure != nil && (!reflect.DeepEqual(old.Cycle, r.Cycle) || old.Phase != r.Phase || old.Reason != r.Reason) {
		return nil, ErrRecovery
	}
	if old.Input != nil && !reflect.DeepEqual(old.Input, r.Input) || old.Result != nil && !reflect.DeepEqual(old.Result, r.Result) {
		return nil, ErrRecovery
	}
	if old.Attempt != nil && (r.Attempt == nil || old.Attempt.Sequence != r.Attempt.Sequence || old.Attempt.Ordinal != r.Attempt.Ordinal || old.Attempt.StartedAt != r.Attempt.StartedAt || old.Attempt.Worker != nil && !reflect.DeepEqual(old.Attempt.Worker, r.Attempt.Worker) || old.Attempt.Scratch != nil && !reflect.DeepEqual(old.Attempt.Scratch, r.Attempt.Scratch) || old.Attempt.CredentialCopy != nil && !reflect.DeepEqual(old.Attempt.CredentialCopy, r.Attempt.CredentialCopy)) {
		return nil, ErrRecovery
	}
	if old.InputObservation != nil && !reflect.DeepEqual(old.InputObservation, r.InputObservation) {
		return nil, ErrRecovery
	}
	if old.Attempt != nil && old.Attempt.Invocation != nil && !reflect.DeepEqual(old.Attempt.Invocation, r.Attempt.Invocation) {
		return nil, ErrRecovery
	}
	if old.Attempt != nil && old.Attempt.TrustBundle != nil && (r.Attempt == nil || r.Attempt.TrustBundle == nil || *old.Attempt.TrustBundle != *r.Attempt.TrustBundle) {
		return nil, ErrRecovery
	}
	if old.SchemaVersion != r.SchemaVersion && !(old.SchemaVersion == 1 && old.Attempt == nil && (r.SchemaVersion == 2 || r.SchemaVersion == 3)) {
		return nil, ErrRecovery
	}
	if old.Attempt != nil && old.Attempt.VM != nil {
		a, b := old.Attempt.VM, r.Attempt.VM
		if b == nil || a.CapacityResult != nil && !reflect.DeepEqual(a.CapacityResult, b.CapacityResult) || a.CreateRequestedAt != "" && a.CreateRequestedAt != b.CreateRequestedAt || a.StopRequestedAt != "" && a.StopRequestedAt != b.StopRequestedAt || a.InvocationID != b.InvocationID || !reflect.DeepEqual(a.Invocation, b.Invocation) || a.PayloadSecret != nil && !reflect.DeepEqual(a.PayloadSecret, b.PayloadSecret) || a.VMI != nil && !reflect.DeepEqual(a.VMI, b.VMI) || a.Verifier != nil && !reflect.DeepEqual(a.Verifier, b.Verifier) || len(a.Launchers) > 0 && !reflect.DeepEqual(a.Launchers, b.Launchers) || a.WritersStoppedAt != "" && a.WritersStoppedAt != b.WritersStoppedAt {
			return nil, ErrRecovery
		}
	}
	if old.Attempt != nil && old.Attempt.Appliance != nil {
		a, b := old.Attempt.Appliance, r.Attempt.Appliance
		if b == nil || a.InvocationID != b.InvocationID || !reflect.DeepEqual(a.Invocation, b.Invocation) || a.ConfigMap != nil && !reflect.DeepEqual(a.ConfigMap, b.ConfigMap) || a.CreateRequestedAt != "" && a.CreateRequestedAt != b.CreateRequestedAt || a.StopRequestedAt != "" && a.StopRequestedAt != b.StopRequestedAt || a.WritersStoppedAt != "" && a.WritersStoppedAt != b.WritersStoppedAt || a.Verifier != nil && !reflect.DeepEqual(a.Verifier, b.Verifier) || a.CapacityResult != nil && !reflect.DeepEqual(a.CapacityResult, b.CapacityResult) {
			return nil, ErrRecovery
		}
	}
	if reflect.DeepEqual(old, r) {
		return cm, nil
	}
	return s.write(ctx, cm, r)
}

func (s Store) write(ctx context.Context, cm *corev1.ConfigMap, r Record) (*corev1.ConfigMap, error) {
	r.Revision++
	if err := r.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	next := cm.DeepCopy()
	next.Data = map[string]string{"request.json": string(data)}
	return s.Client.CoreV1().ConfigMaps(s.Namespace).Update(ctx, next, metav1.UpdateOptions{})
}

// DiagnosticRequest derives only a diagnostic target from protected metadata.
// It never establishes valid request state or authorizes work or deletion.
func (s Store) DiagnosticRequest(cm *corev1.ConfigMap) (Identity, error) {
	r := Identity{Namespace: cm.Annotations[Prefix+"request-namespace"], Name: cm.Annotations[Prefix+"request-name"], UID: cm.Labels[Prefix+"request-uid"]}
	if cm.Namespace != s.Namespace || cm.UID == "" || len(cm.OwnerReferences) != 0 || !validID(r) || r.Namespace == s.Namespace || cm.Labels[Prefix+"installation-id"] != s.InstallationID || cm.Labels[Prefix+"component"] != "request-state" || cm.Name != Name("request", s.InstallationID, r.Namespace, r.UID, 0) {
		return Identity{}, ErrRecovery
	}
	return r, nil
}
