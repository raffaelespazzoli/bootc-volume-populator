package provider

import (
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/storage"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"

	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func applianceFixture(t *testing.T, explicit ...bool) (*Provider, machinery.PopulatorParams, *corev1.Pod, *corev1.Pod) {
	t.Helper()
	ctx := context.Background()
	p, r, sc, claim, prime := measuredFixture(t)
	claim.UID = "22222222-2222-2222-2222-222222222222"
	r.Request = identity(claim)
	_, _ = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(ctx, claim, metav1.UpdateOptions{})
	policy := r.Attempt.VM.Invocation.Storage
	policy.Version = 2
	policy.Profile.SizingVersion = 2
	policy.Profile.SourceDigest = ""
	policy.Profile.RawBytes = 0
	policy.Profile.OutputDeviceBytes = 0
	r.SchemaVersion = 3
	r.Attempt.Appliance = &state.ApplianceRuntime{InvocationID: r.Attempt.VM.InvocationID, CreateRequestedAt: time.Now().UTC().Format(time.RFC3339), Invocation: state.ApplianceInvocation{SecurityProfile: "restricted-kvm-v1", Resources: state.DefaultApplianceResources(), Image: r.Attempt.VM.Invocation.ApplianceImage, BuilderImage: r.Attempt.VM.Invocation.BuilderImage, VerifierImage: r.Attempt.VM.Invocation.VerifierImage, RuntimeSHA256: strings.Repeat("d", 64), ServiceAccount: "worker", DeadlineSeconds: 6600, LogLevel: "info", Storage: policy}}
	r.Attempt.VM = nil
	if len(explicit) > 0 && explicit[0] {
		p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
		name := "auth"
		r.Input.Credential = state.Credential{Mode: "explicit", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", Type: string(corev1.SecretTypeDockerConfigJson)}
		immutable := true
		secret := &corev1.Secret{ObjectMeta: worker.Metadata(r, p.Store.Namespace, p.copyName(r), "credentials"), Immutable: &immutable, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)}}
		secret.UID = "copy-uid"
		token, err := p.CredentialKey.Token(r.InstallationID, r.Request.Namespace, r.Request.UID, secret)
		if err != nil {
			t.Fatal(err)
		}
		r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: r.Input.Source.Namespace, Name: r.Input.Source.Name, UID: r.Input.Source.UID, Image: r.Input.Image, PullSecretName: &name}, Selection: state.SelectionObservation{Mode: "explicit"}, Credential: state.CredentialObservation{State: "present", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", FingerprintKeyID: p.CredentialKey.ID, FingerprintKeyCheck: p.CredentialKey.Check(), ChangeToken: token}, ObservedAt: time.Now().UTC().Format(time.RFC3339)}
		id := identity(secret)
		r.Attempt.CredentialCopy = &id
		r.Cleanup.Credentials = "pending"
		if _, err = p.Client.CoreV1().Secrets(secret.Namespace).Create(ctx, secret, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	scratch := p.scratch(r)
	scratch.UID = "appliance-scratch-uid"
	scratchID := identity(scratch)
	r.Attempt.Scratch = &scratchID
	_, _ = p.Client.CoreV1().PersistentVolumeClaims(scratch.Namespace).Create(ctx, scratch, metav1.CreateOptions{})
	config, e := worker.ApplianceConfig(r)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(config.Data["request.json"], `"schemaVersion":4`) || !strings.Contains(config.Data["request.json"], `"logLevel":"info"`) {
		t.Fatalf("guest config: %s", config.Data["request.json"])
	}
	config.UID = "configuration-uid"
	id := identity(config)
	r.Attempt.Appliance.ConfigMap = &id
	_, _ = p.Client.CoreV1().ConfigMaps(config.Namespace).Create(ctx, config, metav1.CreateOptions{})
	pod, e := worker.AppliancePod(r)
	if e != nil {
		t.Fatal(e)
	}
	pod.UID = "33333333-3333-3333-3333-333333333333"
	pod.Annotations["openshift.io/scc"] = "restricted-v2"
	uid := int64(1001350000)
	pod.Spec.Containers[0].SecurityContext.RunAsUser = &uid
	pod.Spec.NodeName = policy.Profile.SelectedNode
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "appliance", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}}}
	podID := identity(pod)
	r.Attempt.Worker = &podID
	r.Attempt.State = "running"
	r.Cleanup.Worker = "pending"
	_, _ = p.Client.CoreV1().Pods(pod.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	verifier := worker.ApplianceVerifier(r)
	verifier.UID = "verifier-uid"
	verifier.Annotations["openshift.io/scc"] = "restricted-v2"
	verifier.Spec.Containers[0].SecurityContext.RunAsUser = &uid
	result := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: r.Attempt.Appliance.InvocationID, RequestUID: r.Request.UID, WorkerUID: string(pod.UID), AttemptSequence: 1, SourceDigest: r.Input.ResolvedDigest, RuntimeSHA256: r.Attempt.Appliance.Invocation.RuntimeSHA256, Outcome: "succeeded", Stage: "verifying", Category: "Success", Bytes: 10 << 30, PlannedBytes: 10 << 30, OutputBytes: 20 << 30, SHA256: strings.Repeat("c", 64)}
	wire, _ := json.Marshal(result)
	verifier.Status.Phase = corev1.PodSucceeded
	verifier.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "verifier", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: string(wire)}}}}
	_, _ = p.Client.CoreV1().Pods(verifier.Namespace).Create(ctx, verifier, metav1.CreateOptions{})
	if e = r.Validate(); e != nil {
		t.Fatal(e)
	}
	wire, _ = json.Marshal(r)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: state.Name("request", r.InstallationID, r.Request.Namespace, r.Request.UID, 0), Namespace: r.Prime.Namespace, UID: "record-uid", Labels: map[string]string{state.Prefix + "installation-id": r.InstallationID, state.Prefix + "request-uid": r.Request.UID, state.Prefix + "component": "request-state"}}, Data: map[string]string{"request.json": string(wire)}}
	_, _ = p.Client.CoreV1().ConfigMaps(cm.Namespace).Create(ctx, cm, metav1.CreateOptions{})
	prime.Annotations[state.Prefix+"request-record-uid"] = string(cm.UID)
	_, _ = p.Client.CoreV1().PersistentVolumeClaims(prime.Namespace).Update(ctx, prime, metav1.UpdateOptions{})
	return p, machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: sc}, pod, verifier
}

func TestApplianceCompletionAndFrozenDispatch(t *testing.T) {
	p, params, _, _ := applianceFixture(t)
	cm, frozen, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal("load", err)
	}
	if err = p.checkMeasuredStorage(context.Background(), frozen); err != nil {
		t.Fatal("storage", err)
	}
	wanted, _ := worker.AppliancePod(frozen)
	actual, _ := p.Client.CoreV1().Pods("control").Get(context.Background(), wanted.Name, metav1.GetOptions{})
	if !applianceMatches(actual, wanted) {
		a, b := actual.Spec.Containers[0], wanted.Spec.Containers[0]
		sc := a.SecurityContext.DeepCopy()
		sc.RunAsUser = nil
		sc.RunAsGroup = nil
		t.Fatalf("writer mismatch env=%v deadline=%v grace=%v volumes=%v mounts=%v resources=%v sc=%v args=%v podsc=%+v annotations=%+v vs %+v", reflect.DeepEqual(a.Env, b.Env), reflect.DeepEqual(actual.Spec.ActiveDeadlineSeconds, wanted.Spec.ActiveDeadlineSeconds), reflect.DeepEqual(actual.Spec.TerminationGracePeriodSeconds, wanted.Spec.TerminationGracePeriodSeconds), reflect.DeepEqual(actual.Spec.Volumes, wanted.Spec.Volumes), reflect.DeepEqual(a.VolumeMounts, b.VolumeMounts), reflect.DeepEqual(a.Resources, b.Resources), reflect.DeepEqual(sc, b.SecurityContext), reflect.DeepEqual(a.Args, b.Args), actual.Spec.SecurityContext, actual.Annotations, wanted.Annotations)
	}
	_, frozen, stopped, err := p.observeAppliance(context.Background(), cm, frozen)
	if err != nil || !stopped {
		t.Fatal("observe", err, stopped)
	}
	reader, _ := p.Client.CoreV1().Pods("control").Get(context.Background(), worker.ApplianceVerifier(frozen).Name, metav1.GetOptions{})
	if !verifierMatches(reader, worker.ApplianceVerifier(frozen)) {
		t.Fatal("reader shape")
	}
	p.ApplianceConfig = &state.ApplianceInvocation{Image: "changed"}
	ok, e := p.Complete(context.Background(), params)
	if e != nil || !ok {
		t.Fatalf("complete %v %v", ok, e)
	}
	_, r, e := p.Store.Load(context.Background(), identity(params.Pvc))
	if e != nil || r.Result == nil || r.Result.Appliance == nil || r.Result.VM != nil || r.Phase == "succeeded" {
		t.Fatalf("handoff evidence missing: %v", e)
	}
}

func TestApplianceRejectsUnsafeCompletion(t *testing.T) {
	for _, test := range []string{"running", "missing", "replacement", "foreign-result", "wrong-worker", "added-environment", "missing-finalizer", "nonzero-verifier", "lifecycle", "reader-probe"} {
		t.Run(test, func(t *testing.T) {
			p, params, pod, verifier := applianceFixture(t)
			ctx := context.Background()
			switch test {
			case "running":
				pod.Status.Phase = corev1.PodRunning
				pod.Status.ContainerStatuses = nil
			case "missing":
				_ = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{})
			case "replacement":
				pod.UID = "44444444-4444-4444-4444-444444444444"
			case "foreign-result":
				verifier.Status.ContainerStatuses[0].State.Terminated.Message = strings.Replace(verifier.Status.ContainerStatuses[0].State.Terminated.Message, `"schemaVersion":4`, `"schemaVersion":3`, 1)
			case "wrong-worker":
				verifier.Status.ContainerStatuses[0].State.Terminated.Message = strings.ReplaceAll(verifier.Status.ContainerStatuses[0].State.Terminated.Message, string(pod.UID), "44444444-4444-4444-4444-444444444444")
			case "added-environment":
				pod.Spec.Containers[0].Env = append(pod.Spec.Containers[0].Env, corev1.EnvVar{Name: "UNTRUSTED", Value: "1"})
			case "missing-finalizer":
				pod.Finalizers = nil
			case "lifecycle":
				pod.Spec.Containers[0].Lifecycle = &corev1.Lifecycle{PostStart: &corev1.LifecycleHandler{Exec: &corev1.ExecAction{Command: []string{"unauthorized"}}}}
			case "reader-probe":
				verifier.Spec.Containers[0].ReadinessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"unauthorized"}}}}
			case "nonzero-verifier":
				verifier.Status.ContainerStatuses[0].State.Terminated.ExitCode = 1
			}
			if test != "missing" {
				_, _ = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
			}
			_, _ = p.Client.CoreV1().Pods(verifier.Namespace).Update(ctx, verifier, metav1.UpdateOptions{})
			ok, _ := p.Complete(ctx, params)
			if ok {
				t.Fatal("unsafe completion")
			}
		})
	}
}

func TestApplianceRetainedEvidenceCleanup(t *testing.T) {
	p, params, _, _ := applianceFixture(t)
	ctx := context.Background()
	if done, e := p.Complete(ctx, params); e != nil || !done {
		t.Fatal(done, e)
	}
	for i := 0; i < 8; i++ {
		e := p.Cleanup(ctx, params)
		if e != nil && e.Error() != "CleanupPending" {
			t.Fatal(e)
		}
	}
	_, r, e := p.Store.Load(ctx, identity(params.Pvc))
	if e != nil || r.Cleanup.Worker != "complete" || r.Cleanup.Scratch != "complete" || r.Result.Appliance == nil {
		t.Fatal("cleanup lost evidence", e, r.Cleanup)
	}
	if _, e = p.Client.CoreV1().PersistentVolumeClaims(params.PvcPrime.Namespace).Get(ctx, params.PvcPrime.Name, metav1.GetOptions{}); e != nil {
		t.Fatal("provider deleted library prime", e)
	}
}

func TestApplianceFrozenRecordAndCrossRuntimeState(t *testing.T) {
	for _, field := range []string{"image", "runtime", "configuration", "kind"} {
		t.Run(field, func(t *testing.T) {
			p, params, _, _ := applianceFixture(t)
			ctx := context.Background()
			cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
			if e != nil {
				t.Fatal(e)
			}
			switch field {
			case "image":
				r.Attempt.Appliance.Invocation.Image = r.Attempt.Appliance.Invocation.BuilderImage
			case "runtime":
				r.Attempt.Appliance.Invocation.RuntimeSHA256 = strings.Repeat("e", 64)
			case "configuration":
				r.Attempt.Appliance.ConfigMap.UID = "replacement"
			case "kind":
				r.SchemaVersion = 2
				r.Attempt.VM = &state.VMRuntime{}
			}
			if _, e = p.Store.Save(ctx, cm, r); e == nil {
				t.Fatal("mutated frozen state")
			}
		})
	}
}

func TestApplianceRejectedAdmissionChargesOnceWithoutResources(t *testing.T) {
	for _, which := range []string{"output", "scratch", "unavailable"} {
		t.Run(which, func(t *testing.T) {
			p, _, sc, claim, prime := measuredFixture(t)
			ctx := context.Background()
			prime.Spec.VolumeName = ""
			if which == "output" {
				claim.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("8Gi")
			}
			if which == "scratch" {
				p.Candidate.ScratchBytes = 1
			}
			if which == "unavailable" {
				p.Candidate.Enabled = false
			}
			client := fake.NewClientset(claim, prime)
			client.PrependReactor("create", "*", func(a ktesting.Action) (bool, runtime.Object, error) {
				m := a.(ktesting.CreateAction).GetObject().(metav1.Object)
				m.SetUID("created-uid")
				if m.GetName() == "" {
					m.SetName("event")
				}
				return false, nil, nil
			})
			p.Client = client
			p.Store.Client = client
			p.ApplianceConfig = &state.ApplianceInvocation{SecurityProfile: "restricted-kvm-v1", Resources: state.DefaultApplianceResources(), Image: storage.MeasuredAppliance, BuilderImage: storage.MeasuredBuilder, VerifierImage: storage.MeasuredBuilder, RuntimeSHA256: strings.Repeat("d", 64), ServiceAccount: "worker", DeadlineSeconds: 6600, LogLevel: "info"}
			input := api.BootcImage{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "tenant", UID: "source-uid"}, Spec: api.BootcImageSpec{Image: storage.MeasuredSource}}
			obj, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&input)
			params := machinery.PopulatorParams{Pvc: claim, PvcPrime: prime, StorageClass: sc, Unstructured: &unstructured.Unstructured{Object: obj}}
			if err := p.Populate(ctx, params); err == nil {
				t.Fatal("capacity failure accepted")
			}
			_, r, err := p.Store.Load(ctx, identity(claim))
			if err != nil {
				t.Fatal(err)
			}
			if r.Cycle.AttemptsStarted != 1 || r.Attempt.Worker != nil || r.Attempt.Scratch != nil || r.Attempt.Appliance.Invocation.Storage.Failure == nil || r.Attempt.Appliance.Invocation.LogLevel != "info" {
				t.Fatal("rejection lost authority or budget")
			}
			if strings.Contains(populationMessage(r), "requiredBytes=") {
				t.Fatal("unjustified required capacity inferred")
			}
			p.Candidate = nil
			_ = p.Populate(ctx, params)
			_, again, err := p.Store.Load(ctx, identity(claim))
			if err != nil || again.Cycle.AttemptsStarted != 1 {
				t.Fatal("rejection restarted")
			}
			for _, action := range client.Actions() {
				if action.GetVerb() == "create" && (action.GetResource().Resource == "secrets" || action.GetResource().Resource == "pods" || action.GetResource().Resource == "persistentvolumeclaims") {
					t.Fatal("rejected request created worker resources")
				}
			}
		})
	}
}

func TestApplianceCreateResponseRecoveryDoesNotRelaunch(t *testing.T) {
	p, params, pod, _ := applianceFixture(t)
	ctx := context.Background()
	cm, r, e := p.Store.Load(ctx, identity(params.Pvc))
	if e != nil {
		t.Fatal(e)
	}
	r.Attempt.Worker = nil
	r.Attempt.State = "reserved"
	data, _ := json.Marshal(r)
	cm.Data["request.json"] = string(data)
	_, _ = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{})
	cm, r, e = p.Store.Load(ctx, identity(params.Pvc))
	if e != nil {
		t.Fatal(e)
	}
	if e = p.ensureAppliance(ctx, cm, r); e != nil {
		t.Fatal(e)
	}
	cm, r, e = p.Store.Load(ctx, identity(params.Pvc))
	if e != nil || r.Attempt.Worker == nil || r.Attempt.Worker.UID != string(pod.UID) {
		t.Fatal("create gap identity lost", e)
	}
	_ = p.Client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{})
	if e = p.ensureAppliance(ctx, cm, r); e == nil {
		t.Fatal("missing bound writer relaunched")
	}
	pods, _ := p.Client.CoreV1().Pods(pod.Namespace).List(ctx, metav1.ListOptions{})
	for _, item := range pods.Items {
		if item.Name == pod.Name {
			t.Fatal("replacement writer created")
		}
	}
}

func TestApplianceCompetingVolumeUserBlocksVerification(t *testing.T) {
	p, params, pod, _ := applianceFixture(t)
	ctx := context.Background()
	other := pod.DeepCopy()
	other.Name = "unrelated-writer"
	other.UID = "other"
	other.Status = corev1.PodStatus{Phase: corev1.PodRunning}
	_, _ = p.Client.CoreV1().Pods(other.Namespace).Create(ctx, other, metav1.CreateOptions{})
	if done, e := p.Complete(ctx, params); e == nil || done {
		t.Fatal("competing writer accepted", done, e)
	}
}

func TestApplianceCompletionRejectsReplacedConfiguration(t *testing.T) {
	p, params, _, _ := applianceFixture(t)
	ctx := context.Background()
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	id := r.Attempt.Appliance.ConfigMap
	config, _ := p.Client.CoreV1().ConfigMaps(id.Namespace).Get(ctx, id.Name, metav1.GetOptions{})
	config.UID = "replacement"
	_, _ = p.Client.CoreV1().ConfigMaps(id.Namespace).Update(ctx, config, metav1.UpdateOptions{})
	if done, e := p.Complete(ctx, params); e == nil || done {
		t.Fatal("replaced configuration authorized completion", done, e)
	}
}

func TestApplianceFailedLauncherCannotAuthorizePersistedSuccess(t *testing.T) {
	for _, reason := range []string{"DeadlineExceeded", "OOMKilled", "Error"} {
		t.Run(reason, func(t *testing.T) {
			p, params, pod, _ := applianceFixture(t)
			pod.Status.Phase = corev1.PodFailed
			pod.Status.Reason = reason
			pod.Status.ContainerStatuses[0].State.Terminated.ExitCode = 137
			pod.Status.ContainerStatuses[0].State.Terminated.Reason = reason
			if _, err := p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(context.Background(), pod, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			complete, _ := p.Complete(context.Background(), params)
			if complete {
				t.Fatal("failed launcher authorized handoff")
			}
			_, record, err := p.Store.Load(context.Background(), identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			if record.Result != nil || record.Phase != "failed" || record.Reason != "ConversionFailed" || record.Attempt.Appliance.WritersStoppedAt == "" {
				t.Fatalf("failed launcher state: phase=%s reason=%s result=%v cessation=%q", record.Phase, record.Reason, record.Result, record.Attempt.Appliance.WritersStoppedAt)
			}
		})
	}
}

func TestApplianceStopIntentWriteFailurePreservesRunningResources(t *testing.T) {
	ctx := context.Background()
	p, params, pod, verifier := applianceFixture(t, true)
	if err := p.Client.CoreV1().Pods(verifier.Namespace).Delete(ctx, verifier.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "appliance", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
	if _, err := p.Client.CoreV1().Pods(pod.Namespace).UpdateStatus(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	cm, before, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	client := p.Client.(*fake.Clientset)
	client.ClearActions()
	durableBefore := cm.Data["request.json"]
	attemptedStop := false
	client.PrependReactor("update", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
		updated := a.(ktesting.UpdateAction).GetObject().(*corev1.ConfigMap)
		if updated.Name != cm.Name {
			return false, nil, nil
		}
		var proposed state.Record
		if err := json.Unmarshal([]byte(updated.Data["request.json"]), &proposed); err != nil {
			t.Fatal(err)
		}
		attemptedStop = proposed.Attempt.Appliance.StopRequestedAt != ""
		return true, nil, state.ErrRecovery
	})
	if err = p.cleanupAppliance(ctx, cm, before); err == nil || !attemptedStop {
		t.Fatal("did not fail persisting stop intent", err, attemptedStop)
	}
	for _, a := range client.Actions() {
		resource := a.GetResource().Resource
		if a.GetVerb() == "delete" || (resource == "pods" && (a.GetVerb() == "update" || a.GetVerb() == "patch")) {
			t.Fatalf("mutation before stop intent persisted: %s %s", a.GetVerb(), resource)
		}
	}
	current, err := client.CoreV1().Pods(pod.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
	if err != nil || !reflect.DeepEqual(current.Finalizers, pod.Finalizers) || current.DeletionTimestamp != nil {
		t.Fatal("writer/finalizer changed", err)
	}
	if _, err = client.CoreV1().PersistentVolumeClaims(before.Attempt.Scratch.Namespace).Get(ctx, before.Attempt.Scratch.Name, metav1.GetOptions{}); err != nil {
		t.Fatal("scratch removed", err)
	}
	if _, err = client.CoreV1().Secrets(before.Attempt.CredentialCopy.Namespace).Get(ctx, before.Attempt.CredentialCopy.Name, metav1.GetOptions{}); err != nil {
		t.Fatal("credentials removed", err)
	}
	afterCM, after, err := p.Store.Load(ctx, identity(params.Pvc))
	if err != nil || afterCM.Data["request.json"] != durableBefore || after.Attempt.Appliance.StopRequestedAt != "" {
		t.Fatal("durable cleanup state changed", err)
	}
}

func TestPopulateThenCompleteObservesDeletingApplianceWriter(t *testing.T) {
	for _, which := range []string{"bound", "unbound", "replaced"} {
		t.Run(which, func(t *testing.T) {
			ctx := context.Background()
			p, params, pod, _ := applianceFixture(t)
			cm, before, err := p.Store.Load(ctx, identity(params.Pvc))
			if err != nil {
				t.Fatal(err)
			}
			originalUID := before.Attempt.Worker.UID
			if which == "unbound" {
				before.Attempt.Worker = nil
				before.Attempt.State = "reserved"
				data, e := json.Marshal(before)
				if e != nil {
					t.Fatal(e)
				}
				cm.Data["request.json"] = string(data)
				if _, e = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(ctx, cm, metav1.UpdateOptions{}); e != nil {
					t.Fatal(e)
				}
			}
			stamp := metav1.Now()
			pod.DeletionTimestamp = &stamp
			pod.Status.Phase = corev1.PodFailed
			pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "appliance", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 143}}}}
			if which == "replaced" {
				pod.UID = "44444444-4444-4444-4444-444444444444"
			}
			if _, err = p.Client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			client := p.Client.(*fake.Clientset)
			eventCount := 0
			client.PrependReactor("create", "events", func(a ktesting.Action) (bool, runtime.Object, error) {
				eventCount++
				a.(ktesting.CreateAction).GetObject().(*corev1.Event).Name = fmt.Sprintf("event-%d", eventCount)
				return false, nil, nil
			})
			client.ClearActions()
			err = p.Populate(ctx, params)
			if which != "bound" {
				if err == nil {
					t.Fatal("deleting unbound/replaced writer accepted")
				}
				_, after, e := p.Store.Load(ctx, identity(params.Pvc))
				if e != nil {
					t.Fatal(e)
				}
				if !reflect.DeepEqual(before.Attempt, after.Attempt) || after.Result != nil {
					t.Fatal("deleting writer was adopted or reinterpreted")
				}
			} else {
				if err != nil {
					t.Fatalf("Populate blocked exact retained deleting writer: %v", err)
				}
				if done, e := p.Complete(ctx, params); done || e != nil {
					t.Fatalf("Complete failed to observe terminal failure: done=%v err=%v", done, e)
				}
				_, after, e := p.Store.Load(ctx, identity(params.Pvc))
				if e != nil {
					t.Fatal(e)
				}
				if after.Attempt.Worker.UID != originalUID || after.Attempt.Appliance.WritersStoppedAt == "" || after.Phase != "failed" || after.Failure == nil || after.Failure.Reason != "ConversionFailed" || after.Result != nil {
					t.Fatal("terminal deleting writer lost cessation/failure identity")
				}
			}
			for _, a := range client.Actions() {
				if a.GetVerb() == "create" && (a.GetResource().Resource == "pods" || a.GetResource().Resource == "persistentvolumeclaims" || a.GetResource().Resource == "configmaps") {
					t.Fatalf("callback recreated resources: %v", a)
				}
			}
		})
	}
}

func TestLogLevelFrozenPerAttempt(t *testing.T) {
	p := &Provider{Candidate: &storage.Options{}, ApplianceConfig: &state.ApplianceInvocation{LogLevel: "debug", Image: "quay.io/example/appliance@sha256:" + strings.Repeat("a", 64), BuilderArchiveSHA256: strings.Repeat("b", 64)}}
	first := &state.Record{Attempt: &state.Attempt{Sequence: 1}}
	if err := p.selectInvocation(first, nil, nil, machinery.PopulatorParams{}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(first.Attempt.Appliance.Invocation)
	if !strings.Contains(string(raw), `"logLevel":"debug"`) {
		t.Fatalf("frozen invocation: %s", raw)
	}
	p.ApplianceConfig.LogLevel = "info"
	if first.Attempt.Appliance.Invocation.LogLevel != "debug" {
		t.Fatal("in-flight log level changed")
	}
	second := &state.Record{Attempt: &state.Attempt{Sequence: 2}}
	if err := p.selectInvocation(second, nil, nil, machinery.PopulatorParams{}); err != nil {
		t.Fatal(err)
	}
	if second.Attempt.Appliance.Invocation.LogLevel != "info" || first.Attempt.Appliance.Invocation.LogLevel != "debug" {
		t.Fatal("new attempt did not take the installation level")
	}
}

func TestApplianceConfigRejectsMissingLogLevel(t *testing.T) {
	p, params, _, _ := applianceFixture(t)
	_, r, err := p.Store.Load(context.Background(), identity(params.Pvc))
	if err != nil {
		t.Fatal(err)
	}
	r.Attempt.Appliance.Invocation.LogLevel = ""
	if _, err = worker.ApplianceConfig(r); err == nil {
		t.Fatal("missing log level defaulted")
	}
	r.Attempt.Appliance.Invocation.LogLevel = "trace"
	if _, err = worker.ApplianceConfig(r); err == nil {
		t.Fatal("invalid log level accepted")
	}
}
