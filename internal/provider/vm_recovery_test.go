package provider

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestVMObservationPersistsPartialIdentities(t *testing.T) {
	for _, failure := range []string{"launcher-list", "writer-list"} {
		t.Run(failure, func(t *testing.T) {
			ctx := context.Background()
			p, params, _ := vmProvider(t)
			p.Client.(*fake.Clientset).PrependReactor("list", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
				selector := a.(ktesting.ListAction).GetListRestrictions().Labels.String()
				if failure == "launcher-list" && selector != "" || failure == "writer-list" && selector == "" {
					return true, nil, apierrors.NewServiceUnavailable("private diagnostic")
				}
				return false, nil, nil
			})
			if done, err := p.Complete(ctx, params); done || err == nil || errors.Is(err, state.ErrRecovery) || strings.Contains(err.Error(), "private") {
				t.Fatalf("unexpected completion: %v %v", done, err)
			}
			_, r, err := p.Store.Load(ctx, identity(params.Pvc))
			if err != nil || r.Attempt.VM.VMI == nil || r.Attempt.VM.VMI.UID != "vmi-uid" {
				t.Fatal("validated VMI identity lost", err)
			}
			if failure == "writer-list" && len(r.Attempt.VM.Launchers) != 1 {
				t.Fatal("validated launcher identity lost")
			}
			if r.Attempt.VM.WritersStoppedAt != "" || r.Result != nil || r.Phase == "failed" || r.Reason == "StateRecoveryRequired" {
				t.Fatal("transient observation became durable failure/cessation")
			}
		})
	}
}

func TestVMExtraWritersDenyCessation(t *testing.T) {
	for _, kind := range []string{"pod", "vmi"} {
		for _, claim := range []string{"prime", "scratch", "unrelated"} {
			t.Run(kind+"-"+claim, func(t *testing.T) {
				ctx := context.Background()
				p, params, verifier := vmProvider(t)
				_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
				cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
				name := claim
				if claim == "scratch" {
					name = r.Attempt.Scratch.Name
				}
				if kind == "pod" {
					_, err := p.Client.CoreV1().Pods("control").Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "unrelated", Namespace: "control", UID: "other-pod"}, Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: "disk", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: name}}}}}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}, metav1.CreateOptions{})
					if err != nil {
						t.Fatal(err)
					}
				} else {
					obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": map[string]any{"name": "unrelated", "namespace": "control", "uid": "other-vmi"}, "spec": map[string]any{"volumes": []any{map[string]any{"name": "disk", "persistentVolumeClaim": map[string]any{"claimName": name}}}}, "status": map[string]any{"phase": "Running"}}}
					if _, err := p.VMClient.Resource(worker.VMIResource).Namespace("control").Create(ctx, obj, metav1.CreateOptions{}); err != nil {
						t.Fatal(err)
					}
				}
				_, _, stopped, err := p.observeVM(ctx, cm, r)
				_, stored, _ := p.Store.Load(ctx, r.Request)
				if claim == "unrelated" {
					if err != nil || !stopped || stored.Attempt.VM.WritersStoppedAt == "" {
						t.Fatalf("unrelated claim blocked: %v", err)
					}
				} else if !errors.Is(err, state.ErrRecovery) || stopped || stored.Attempt.VM.WritersStoppedAt != "" || stored.Result != nil || stored.Attempt.VM.Verifier != nil {
					t.Fatalf("extra writer authorized progress: %v", err)
				}
			})
		}
	}
}

func TestVMRecoveryDiagnosisSurvivesObserver(t *testing.T) {
	ctx := context.Background()
	p, params, _ := vmProvider(t)
	pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pod.Spec.HostPID = true
	_, _ = p.Client.CoreV1().Pods("control").Update(ctx, pod, metav1.UpdateOptions{})
	if done, err := p.Complete(ctx, params); done || !errors.Is(err, state.ErrRecovery) {
		t.Fatalf("contradiction accepted %v %v", done, err)
	}
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	if r.Reason != "StateRecoveryRequired" || r.Phase == "failed" || r.Attempt.State != "running" {
		t.Fatal("diagnosis changed attempt or absent")
	}
	if err := p.observeRequest(ctx, state.Name("request", r.InstallationID, r.Request.Namespace, r.Request.UID, 0)); err != nil {
		t.Fatal(err)
	}
	claim, _ := p.Client.CoreV1().PersistentVolumeClaims("tenant").Get(ctx, "claim", metav1.GetOptions{})
	if claim.Annotations[state.Prefix+"reason"] != "StateRecoveryRequired" {
		t.Fatal("observer erased diagnosis")
	}
}

func TestVMDeadlineStopsExactWriterAndPreservesBudget(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
	pod, _ := p.Client.CoreV1().Pods("control").Get(ctx, "launcher", metav1.GetOptions{})
	pod.Status.Phase = corev1.PodRunning
	_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, pod, metav1.UpdateOptions{})
	editRecord(t, p, func(r *state.Record) {
		r.Attempt.VM.CreateRequestedAt = time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	})
	_, before, _ := p.Store.Load(ctx, identity(params.Pvc))
	if done, err := p.Complete(ctx, params); done || err == nil {
		t.Fatal("expired startup accepted")
	}
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	if r.Phase != "failed" || r.Reason != "ConversionFailed" || r.Attempt.VM.StopRequestedAt == "" || r.Attempt.VM.WritersStoppedAt != "" || !reflect.DeepEqual(before.Input, r.Input) || before.Cycle.AttemptsStarted != r.Cycle.AttemptsStarted || before.Attempt.VM.Invocation != r.Attempt.VM.Invocation {
		t.Fatalf("deadline lost invariants: %+v", r)
	}
	vm, err := p.VMClient.Resource(worker.VMResource).Namespace("control").Get(ctx, r.Attempt.Worker.Name, metav1.GetOptions{})
	strategy, _, _ := unstructured.NestedString(vm.Object, "spec", "runStrategy")
	if err != nil || strategy != "Halted" {
		t.Fatal("expired VM not halted", err)
	}
}

func TestVMRecoverCreateSaveGapsBeforeCleanup(t *testing.T) {
	for _, which := range []string{"scratch", "payload", "verifier"} {
		for _, replace := range []bool{false, true} {
			t.Run(which+map[bool]string{false: "-gap", true: "-replacement"}[replace], func(t *testing.T) {
				ctx := context.Background()
				p, params, verifier := vmProvider(t)
				addScratch(t, p, params)
				// Save real cessation before a verifier is permitted to exist.
				cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
				cm, r, stopped, err := p.observeVM(ctx, cm, r)
				if err != nil || !stopped {
					t.Fatal(err)
				}
				vid := identity(verifier)
				r.Attempt.VM.Verifier = &vid
				if _, err = p.Store.Save(ctx, cm, r); err != nil {
					t.Fatal(err)
				}
				if !replace {
					editRecord(t, p, func(r *state.Record) {
						switch which {
						case "scratch":
							r.Attempt.Worker = nil
							r.Attempt.State = "reserved"
							r.Attempt.VM.VMI = nil
							r.Attempt.VM.Launchers = nil
							r.Attempt.VM.Verifier = nil
							r.Attempt.VM.WritersStoppedAt = ""
							r.Attempt.Scratch = nil
						case "payload":
							r.Attempt.Worker = nil
							r.Attempt.VM.VMI = nil
							r.Attempt.VM.Launchers = nil
							r.Attempt.VM.Verifier = nil
							r.Attempt.VM.WritersStoppedAt = ""
							r.Attempt.VM.PayloadSecret = nil
							r.Attempt.State = "reserved"
						case "verifier":
							r.Attempt.VM.Verifier = nil
						}
					})
					if which == "payload" || which == "scratch" {
						_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
					}
				} else {
					switch which {
					case "scratch":
						obj, _ := p.Client.CoreV1().PersistentVolumeClaims("control").Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{})
						obj.UID = "replacement"
						_, _ = p.Client.CoreV1().PersistentVolumeClaims("control").Update(ctx, obj, metav1.UpdateOptions{})
					case "payload":
						obj, _ := p.Client.CoreV1().Secrets("control").Get(ctx, r.Attempt.VM.PayloadSecret.Name, metav1.GetOptions{})
						obj.UID = "replacement"
						_, _ = p.Client.CoreV1().Secrets("control").Update(ctx, obj, metav1.UpdateOptions{})
					case "verifier":
						verifier.UID = "replacement"
						_, _ = p.Client.CoreV1().Pods("control").Update(ctx, verifier, metav1.UpdateOptions{})
					}
				}
				cm, r, _ = p.Store.Load(ctx, identity(params.Pvc))
				_, _, err = p.recoverVMResources(ctx, cm, r)
				if replace {
					if !errors.Is(err, state.ErrRecovery) {
						t.Fatal("replacement adopted", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				_, r, err = p.Store.Load(ctx, identity(params.Pvc))
				if err != nil {
					t.Fatal(err)
				}
				switch which {
				case "scratch":
					if r.Attempt.Scratch == nil {
						t.Fatal("scratch lost")
					}
				case "payload":
					if r.Attempt.VM.PayloadSecret == nil {
						t.Fatal("payload lost")
					}
				case "verifier":
					if r.Attempt.VM.Verifier == nil {
						t.Fatal("verifier lost")
					}
				}
			})
		}
	}
}

func TestVMActiveRecoveredVerifierBlocksStorageCleanup(t *testing.T) {
	ctx := context.Background()
	p, params, v := vmProvider(t)
	addScratch(t, p, params)
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	_, _, stopped, err := p.observeVM(ctx, cm, r)
	if err != nil || !stopped {
		t.Fatal(err)
	}
	v.Status.Phase = corev1.PodRunning
	v.Status.ContainerStatuses = nil
	_, _ = p.Client.CoreV1().Pods("control").UpdateStatus(ctx, v, metav1.UpdateOptions{})
	if err = p.Cleanup(ctx, params); err == nil {
		t.Fatal("active verifier ignored")
	}
	_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if r.Attempt.VM.Verifier == nil {
		t.Fatal("reader identity not retained")
	}
	if _, err = p.Client.CoreV1().PersistentVolumeClaims("control").Get(ctx, r.Attempt.Scratch.Name, metav1.GetOptions{}); err != nil {
		t.Fatal("scratch deleted while reader active")
	}
}

func TestVMCredentialCopyGapRecoveryAndFailureSafety(t *testing.T) {
	for _, fault := range []string{"none", "replacement", "save", "read"} {
		t.Run(fault, func(t *testing.T) {
			ctx := context.Background()
			p, params, v := vmProvider(t)
			_ = p.Client.CoreV1().Pods("control").Delete(ctx, v.Name, metav1.DeleteOptions{})
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			_ = p.Client.CoreV1().Secrets("control").Delete(ctx, r.Attempt.VM.PayloadSecret.Name, metav1.DeleteOptions{})
			p.CredentialKey = credentials.Key{ID: installation, Bytes: []byte(strings.Repeat("k", 32))}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "auth", Namespace: "tenant", UID: "source-secret", ResourceVersion: "1"}, Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"quay.io":{"username":"user","password":"canary"}}}`)}}
			_, _ = p.Client.CoreV1().Secrets("tenant").Create(ctx, secret, metav1.CreateOptions{})
			token, _ := p.CredentialKey.Token(installation, r.Request.Namespace, r.Request.UID, secret)
			name := "auth"
			r.Input.Credential = state.Credential{Mode: "explicit", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", Type: string(secret.Type)}
			r.InputObservation = &state.InputObservation{Source: state.SourceObservation{State: "present", Namespace: "tenant", Name: "source", UID: "source-uid", Image: r.Input.Image, PullSecretName: &name}, Selection: state.SelectionObservation{Mode: "explicit"}, Credential: state.CredentialObservation{State: "present", Namespace: "tenant", Name: name, UID: "source-secret", ResourceVersion: "1", FingerprintKeyID: installation, FingerprintKeyCheck: p.CredentialKey.Check(), ChangeToken: token}, ObservedAt: r.Attempt.StartedAt}
			r.Attempt.State = "reserved"
			r.Attempt.Worker = nil
			r.Attempt.Scratch = nil
			r.Attempt.VM.PayloadSecret = nil
			yes := true
			copy := &corev1.Secret{ObjectMeta: worker.Metadata(r, "control", p.copyName(r), "credentials"), Type: secret.Type, Data: credentials.Data(secret), Immutable: &yes}
			copy.UID = "copy-uid"
			_, _ = p.Client.CoreV1().Secrets("control").Create(ctx, copy, metav1.CreateOptions{})
			if fault == "replacement" {
				id := identity(copy)
				id.UID = "old-copy"
				r.Attempt.CredentialCopy = &id
			}
			editRecord(t, p, func(stored *state.Record) { *stored = r })
			cm, r, _ = p.Store.Load(ctx, r.Request)
			before, err := state.Decode([]byte(cm.Data["request.json"]))
			if err != nil {
				t.Fatal(err)
			}
			client := p.Client.(*fake.Clientset)
			if fault == "save" {
				client.PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewServiceUnavailable("canary")
				})
			}
			if fault == "read" {
				client.PrependReactor("get", "secrets", func(ktesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewServiceUnavailable("canary")
				})
			}
			_, _, err = p.recoverVMResources(ctx, cm, r)
			_, after, loadErr := p.Store.Load(ctx, r.Request)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if fault == "none" {
				if err != nil || after.Attempt.CredentialCopy == nil || after.Attempt.CredentialCopy.UID != "copy-uid" {
					t.Fatal("copy not recovered", err)
				}
				return
			}
			if err == nil || strings.Contains(err.Error(), "canary") || !reflect.DeepEqual(before, after) {
				t.Fatalf("failed recovery changed trusted state: %v", err)
			}
			if fault == "replacement" && !errors.Is(err, state.ErrRecovery) {
				t.Fatal("replacement was not diagnosed")
			}
			for _, a := range client.Actions() {
				if a.GetVerb() == "delete" && a.GetResource().Resource == "secrets" && a.(ktesting.DeleteAction).GetName() == copy.Name {
					t.Fatal("copy deleted before durable recovery")
				}
			}
		})
	}
}

func TestVMDeadlineBeforeVMIExists(t *testing.T) {
	ctx := context.Background()
	p, params, verifier := vmProvider(t)
	_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
	_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	_ = p.VMClient.Resource(worker.VMIResource).Namespace("control").Delete(ctx, r.Attempt.Worker.Name, metav1.DeleteOptions{})
	editRecord(t, p, func(r *state.Record) { r.Attempt.VM.CreateRequestedAt = time.Now().UTC().Format(time.RFC3339) })
	if done, err := p.Complete(ctx, params); done || err != nil {
		t.Fatalf("normal startup diagnosed: %v", err)
	}
	editRecord(t, p, func(r *state.Record) {
		r.Attempt.VM.CreateRequestedAt = time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	})
	if done, err := p.Complete(ctx, params); done || err == nil {
		t.Fatal("startup not bounded")
	}
	_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if r.Phase != "failed" || r.Attempt.VM.StopRequestedAt == "" || r.Attempt.VM.WritersStoppedAt != "" {
		t.Fatal("timeout invented cessation")
	}
}

func TestVMVerifierRecoverySaveFailurePreventsDeletion(t *testing.T) {
	ctx := context.Background()
	p, params, _ := vmProvider(t)
	addScratch(t, p, params)
	cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
	if _, _, stopped, err := p.observeVM(ctx, cm, r); err != nil || !stopped {
		t.Fatal(err)
	}
	client := p.Client.(*fake.Clientset)
	client.ClearActions()
	client.PrependReactor("update", "configmaps", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewServiceUnavailable("private")
	})
	if err := p.Cleanup(ctx, params); err == nil || errors.Is(err, state.ErrRecovery) {
		t.Fatalf("failed save misclassified: %v", err)
	}
	for _, a := range client.Actions() {
		if a.GetVerb() == "delete" {
			t.Fatal("deleted before verifier recovery was durable")
		}
	}
	_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
	if r.Attempt.VM.Verifier != nil || r.Result != nil || r.Reason == "StateRecoveryRequired" {
		t.Fatal("failed save changed durable state")
	}
}

func TestVMVerificationDeadlineAndUnscheduledCancellation(t *testing.T) {
	for _, created := range []bool{false, true} {
		t.Run(map[bool]string{false: "never-created", true: "unscheduled"}[created], func(t *testing.T) {
			ctx := context.Background()
			p, params, verifier := vmProvider(t)
			addScratch(t, p, params)
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			if _, _, stopped, err := p.observeVM(ctx, cm, r); err != nil || !stopped {
				t.Fatal(err)
			}
			if created {
				verifier.Status = corev1.PodStatus{Phase: corev1.PodPending}
				verifier.ResourceVersion = "reader-version"
				_, _ = p.Client.CoreV1().Pods("control").Update(ctx, verifier, metav1.UpdateOptions{})
			} else {
				_ = p.Client.CoreV1().Pods("control").Delete(ctx, verifier.Name, metav1.DeleteOptions{})
			}
			editRecord(t, p, func(r *state.Record) {
				r.Attempt.VM.WritersStoppedAt = time.Now().Add(-901 * time.Second).UTC().Format(time.RFC3339)
			})
			client := p.Client.(*fake.Clientset)
			client.ClearActions()
			if done, err := p.Complete(ctx, params); done || err == nil {
				t.Fatal("overdue verifier accepted")
			}
			_, r, _ = p.Store.Load(ctx, identity(params.Pvc))
			if r.Phase != "failed" || r.Reason != "OutputVerificationFailed" || r.Result != nil {
				t.Fatal("deadline did not fail verification")
			}
			for _, a := range client.Actions() {
				if a.GetVerb() == "create" && a.GetResource().Resource == "pods" {
					t.Fatal("created reader after deadline")
				}
				if a.GetVerb() == "delete" && a.GetResource().Resource == "persistentvolumeclaims" {
					t.Fatal("storage deleted before confirming reader deletion")
				}
				if a.GetVerb() == "delete" && a.GetResource().Resource == "pods" && a.(ktesting.DeleteAction).GetName() == verifier.Name {
					pre := a.(ktesting.DeleteAction).GetDeleteOptions().Preconditions
					if pre == nil || pre.UID == nil || string(*pre.UID) != "verifier-uid" || pre.ResourceVersion == nil || *pre.ResourceVersion != "reader-version" {
						t.Fatal("reader cancellation lacks exact preconditions")
					}
				}
			}
			if created {
				if _, err := client.CoreV1().Pods("control").Get(ctx, verifier.Name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
					t.Fatal("unscheduled reader not cancelled", err)
				}
			}
		})
	}
}

func TestVMVerifierMutationsNeverEstablishResult(t *testing.T) {
	mutations := map[string]func(*corev1.Pod){
		"unchanged":        func(*corev1.Pod) {},
		"deadline":         func(p *corev1.Pod) { n := int64(901); p.Spec.ActiveDeadlineSeconds = &n },
		"missing-deadline": func(p *corev1.Pod) { p.Spec.ActiveDeadlineSeconds = nil },
		"writable":         func(p *corev1.Pod) { p.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly = false },
		"image":            func(p *corev1.Pod) { p.Spec.Containers[0].Image = "quay.io/other@sha256:" + strings.Repeat("a", 64) },
		"command":          func(p *corev1.Pod) { p.Spec.Containers[0].Command = []string{"sh"} },
		"args":             func(p *corev1.Pod) { p.Spec.Containers[0].Args = []string{"--other"} },
		"root":             func(p *corev1.Pod) { n := int64(0); p.Spec.Containers[0].SecurityContext.RunAsUser = &n },
		"capability": func(p *corev1.Pod) {
			p.Spec.Containers[0].SecurityContext.Capabilities.Add = []corev1.Capability{"SYS_ADMIN"}
		},
		"privilege": func(p *corev1.Pod) { b := true; p.Spec.Containers[0].SecurityContext.AllowPrivilegeEscalation = &b },
		"host-pid":  func(p *corev1.Pod) { p.Spec.HostPID = true },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p, params, v := vmProvider(t)
			mutate(v)
			if _, err := p.Client.CoreV1().Pods("control").Update(ctx, v, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			done, err := p.Complete(ctx, params)
			_, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			if name == "unchanged" {
				if err != nil || !done || r.Result == nil {
					t.Fatal("admitted nonroot control rejected", err)
				}
				return
			}
			if done || err == nil || r.Result != nil {
				t.Fatal("mutated verifier established completion", err)
			}
		})
	}
}

func TestVMCleanupRetainsScheduledOrMutatedPendingVerifier(t *testing.T) {
	for _, kind := range []string{"scheduled", "mutated", "ambiguous"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			p, params, v := vmProvider(t)
			addScratch(t, p, params)
			cm, r, _ := p.Store.Load(ctx, identity(params.Pvc))
			if _, _, stopped, err := p.observeVM(ctx, cm, r); err != nil || !stopped {
				t.Fatal(err)
			}
			v.Status = corev1.PodStatus{Phase: corev1.PodPending}
			if kind == "scheduled" {
				v.Spec.NodeName = "node"
			} else if kind == "ambiguous" {
				v.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "verifier", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
			} else {
				v.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly = false
			}
			_, _ = p.Client.CoreV1().Pods("control").Update(ctx, v, metav1.UpdateOptions{})
			client := p.Client.(*fake.Clientset)
			client.ClearActions()
			if err := p.Cleanup(ctx, params); err == nil {
				t.Fatal("unproven reader considered cleaned")
			}
			for _, a := range client.Actions() {
				if a.GetVerb() == "delete" {
					t.Fatal("deleted resource with active or mutated reader")
				}
			}
		})
	}
}
