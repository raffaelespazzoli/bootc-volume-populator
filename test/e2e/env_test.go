//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

const controllerDeployment = "fixture-bootc"

// Env is the shared connection to the kind fixture and its deployed chart.
type Env struct {
	Config framework.Config
	Rest   *rest.Config
	Client client.Client
	Kube   kubernetes.Interface
	Scheme *runtime.Scheme
	// WorkerImage is the digest-pinned fixture image, reused by reader Pods.
	WorkerImage string
	// AllowedImage is the in-cluster registry source accepted by preflight.
	AllowedImage string
	repoRoot     string
}

type fixtureValues struct {
	Worker struct {
		Image string `json:"image"`
	} `json:"worker"`
	Source struct {
		AllowedImage string `json:"allowedImage"`
	} `json:"source"`
}

// NewEnv connects to the administrator-prepared fixture and validates its prerequisites.
func NewEnv(ctx context.Context, cfg framework.Config) (*Env, error) {
	raw, err := clientcmd.LoadFromFile(cfg.Kubeconfig())
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig (run hack/kind/setup.sh): %w", err)
	}
	if raw.CurrentContext != cfg.Context() {
		return nil, fmt.Errorf("kubeconfig context %q, want %q", raw.CurrentContext, cfg.Context())
	}
	restCfg, err := clientcmd.NewDefaultClientConfig(*raw, nil).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build rest config: %w", err)
	}
	data, err := os.ReadFile(cfg.Values())
	if err != nil {
		return nil, fmt.Errorf("read values (run hack/kind/build-images.sh): %w", err)
	}
	var values fixtureValues
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode values: %w", err)
	}
	if values.Worker.Image == "" || values.Source.AllowedImage == "" {
		return nil, errors.New("values.json lacks worker.image or source.allowedImage")
	}
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return nil, err
	}
	scheme.AddKnownTypes(v1alpha1.GroupVersion, &v1alpha1.BootcImage{}, &v1alpha1.BootcImageList{})
	metav1.AddToGroupVersion(scheme, v1alpha1.GroupVersion)
	c, err := client.New(restCfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("controller-runtime client: %w", err)
	}
	kube, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("clientset: %w", err)
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return nil, err
	}
	e := &Env{Config: cfg, Rest: restCfg, Client: c, Kube: kube, Scheme: scheme, WorkerImage: values.Worker.Image, AllowedImage: values.Source.AllowedImage, repoRoot: root}
	var key corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: "bootc-revision-key"}, &key); err != nil {
		return nil, fmt.Errorf("revision key prerequisite: %w", err)
	}
	if key.Immutable == nil || !*key.Immutable || len(key.Data["key"]) < 32 {
		return nil, errors.New("revision key must be immutable with at least 32 key bytes")
	}
	return e, nil
}

// Deploy installs or upgrades the product chart with the fixture values.
func (e *Env) Deploy(ctx context.Context) error { return e.deployFile(ctx, e.Config.Values()) }

func (e *Env) deployFile(ctx context.Context, values string) error {
	if _, err := e.helm(ctx, "upgrade", "--install", framework.Release,
		filepath.Join(e.repoRoot, "charts", "bootc-volume-populator"),
		"--namespace", framework.SystemNamespace, "-f", values, "--wait", "--timeout", "180s"); err != nil {
		return err
	}
	return e.waitControllerReady(ctx)
}

func (e *Env) helm(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "helm", args...)
	cmd.Env = append(os.Environ(), "KUBECONFIG="+e.Config.Kubeconfig())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("helm %s: %w\n%s", args[0], err, out)
	}
	return out, nil
}

func (e *Env) waitControllerReady(ctx context.Context) error {
	return wait.PollUntilContextTimeout(ctx, 2*time.Second, 180*time.Second, true, func(ctx context.Context) (bool, error) {
		var d appsv1.Deployment
		if err := e.Client.Get(ctx, client.ObjectKey{Namespace: framework.SystemNamespace, Name: controllerDeployment}, &d); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		want := int32(1)
		if d.Spec.Replicas != nil {
			want = *d.Spec.Replicas
		}
		s := d.Status
		return s.ObservedGeneration >= d.Generation && s.UpdatedReplicas == want && s.AvailableReplicas == want && s.Replicas == want, nil
	})
}

// As returns a client that impersonates user, for exercising API authorization.
func (e *Env) As(t *testing.T, user string) client.Client {
	t.Helper()
	cfg := rest.CopyConfig(e.Rest)
	cfg.Impersonate = rest.ImpersonationConfig{UserName: user}
	c, err := client.New(cfg, client.Options{Scheme: e.Scheme})
	if err != nil {
		t.Fatalf("impersonating client: %v", err)
	}
	return c
}

// Track deletes objs after a passing test and retains them with diagnostics
// after a failing one, so failures can be inspected in place.
func (e *Env) Track(t *testing.T, runID string, objs ...client.Object) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if t.Failed() {
			dir := filepath.Join(e.Config.StateDir, "diagnostics-e2e-"+runID)
			if err := e.collectDiagnostics(ctx, dir); err != nil {
				t.Logf("diagnostics incomplete: %v", err)
			}
			t.Logf("failure diagnostics in %s; test resources retained", dir)
			return
		}
		// Claims must finish finalizing before their BootcImage goes: the library
		// looks the datasource up while releasing its finalizer.
		for i := len(objs) - 1; i >= 0; i-- {
			o := objs[i]
			if err := e.Client.Delete(ctx, o, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
				t.Errorf("cleanup %T %s: %v", o, o.GetName(), err)
				continue
			}
			err := wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
				err := e.Client.Get(ctx, client.ObjectKeyFromObject(o), o)
				return apierrors.IsNotFound(err), client.IgnoreNotFound(err)
			})
			if err != nil {
				t.Errorf("cleanup %T %s not deleted: %v", o, o.GetName(), err)
			}
		}
	})
}

func (e *Env) collectDiagnostics(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var errs []error
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			errs = append(errs, err)
		}
	}
	var b strings.Builder
	for _, ns := range []string{framework.SystemNamespace, framework.TenantNamespace} {
		pods, err := e.Kube.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, p := range pods.Items {
			fmt.Fprintf(&b, "pod %s/%s phase=%s node=%s labels=%v\n", ns, p.Name, p.Status.Phase, p.Spec.NodeName, p.Labels)
		}
		pvcs, err := e.Kube.CoreV1().PersistentVolumeClaims(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, c := range pvcs.Items {
			fmt.Fprintf(&b, "pvc %s/%s uid=%s phase=%s volume=%s annotations=%v\n", ns, c.Name, c.UID, c.Status.Phase, c.Spec.VolumeName, c.Annotations)
		}
	}
	if pvs, err := e.Kube.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{}); err != nil {
		errs = append(errs, err)
	} else {
		for _, v := range pvs.Items {
			var claim string
			if v.Spec.ClaimRef != nil {
				claim = fmt.Sprintf("%s/%s uid=%s", v.Spec.ClaimRef.Namespace, v.Spec.ClaimRef.Name, v.Spec.ClaimRef.UID)
			}
			fmt.Fprintf(&b, "pv %s phase=%s claim=%s\n", v.Name, v.Status.Phase, claim)
		}
	}
	write("resources.txt", b.String())
	b.Reset()
	for _, ns := range []string{framework.SystemNamespace, framework.TenantNamespace} {
		events, err := e.Kube.CoreV1().Events(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sort.Slice(events.Items, func(i, j int) bool {
			return events.Items[i].CreationTimestamp.Before(&events.Items[j].CreationTimestamp)
		})
		for _, ev := range events.Items {
			fmt.Fprintf(&b, "%s %s %s/%s %s %s\n", ev.CreationTimestamp.UTC().Format(time.RFC3339), ns, ev.InvolvedObject.Kind, ev.InvolvedObject.Name, ev.Reason, ev.Message)
		}
	}
	write("events.txt", b.String())
	deploy, err := e.Kube.AppsV1().Deployments(framework.SystemNamespace).Get(ctx, controllerDeployment, metav1.GetOptions{})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	pods, err := e.Kube.CoreV1().Pods(framework.SystemNamespace).List(ctx, metav1.ListOptions{LabelSelector: metav1.FormatLabelSelector(deploy.Spec.Selector)})
	if err != nil {
		errs = append(errs, err)
	} else {
		tail := int64(200)
		for _, p := range pods.Items {
			logs, err := e.Kube.CoreV1().Pods(p.Namespace).GetLogs(p.Name, &corev1.PodLogOptions{TailLines: &tail}).DoRaw(ctx)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			write("controller-"+p.Name+".log", string(logs))
		}
	}
	return errors.Join(errs...)
}

// WaitPhase waits for the original PVC's phase projection to equal expected.
func (e *Env) WaitPhase(t *testing.T, name, expected string) {
	t.Helper()
	var last string
	err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, e.Config.PhaseWait, true, func(ctx context.Context) (bool, error) {
		var pvc corev1.PersistentVolumeClaim
		if err := e.Client.Get(ctx, client.ObjectKey{Namespace: framework.TenantNamespace, Name: name}, &pvc); err != nil {
			return false, err
		}
		last = pvc.Annotations[framework.PhaseAnnotation]
		return framework.PhaseReached(pvc.Annotations, expected)
	})
	if err != nil {
		t.Fatalf("PVC %s phase %q (last %q): %v", name, expected, last, err)
	}
}

// WaitPodSucceeded waits for a Pod to complete successfully, failing fast on Failed.
func (e *Env) WaitPodSucceeded(t *testing.T, namespace, name string) {
	t.Helper()
	err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, 180*time.Second, true, func(ctx context.Context) (bool, error) {
		var p corev1.Pod
		if err := e.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &p); err != nil {
			return false, err
		}
		if p.Status.Phase == corev1.PodFailed {
			return false, fmt.Errorf("pod failed: %s", p.Status.Message)
		}
		return p.Status.Phase == corev1.PodSucceeded, nil
	})
	if err != nil {
		t.Fatalf("pod %s/%s Succeeded: %v", namespace, name, err)
	}
}

// WaitGone waits until obj no longer exists.
func (e *Env) WaitGone(t *testing.T, obj client.Object, timeout time.Duration) {
	t.Helper()
	err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		err := e.Client.Get(ctx, client.ObjectKeyFromObject(obj), obj)
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	if err != nil {
		t.Fatalf("%T %s deletion: %v", obj, obj.GetName(), err)
	}
}

// WaitRequestPodsGone waits until no controller-namespace Pod belongs to the request.
func (e *Env) WaitRequestPodsGone(t *testing.T, requestUID string) {
	t.Helper()
	err := wait.PollUntilContextTimeout(t.Context(), 2*time.Second, 120*time.Second, true, func(ctx context.Context) (bool, error) {
		var pods corev1.PodList
		if err := e.Client.List(ctx, &pods, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{state.Prefix + "request-uid": requestUID}); err != nil {
			return false, err
		}
		return len(pods.Items) == 0, nil
	})
	if err != nil {
		t.Fatalf("request %s worker Pods not removed: %v", requestUID, err)
	}
}

// RequestRecords decodes the trusted request-state records for a request UID.
func (e *Env) RequestRecords(t *testing.T, requestUID string) []state.Record {
	t.Helper()
	var cms corev1.ConfigMapList
	if err := e.Client.List(t.Context(), &cms, client.InNamespace(framework.SystemNamespace), client.MatchingLabels{state.Prefix + "request-uid": requestUID}); err != nil {
		t.Fatalf("list request state: %v", err)
	}
	var records []state.Record
	for _, cm := range cms.Items {
		data, ok := cm.Data["request.json"]
		if !ok {
			continue
		}
		r, err := state.Decode([]byte(data))
		if err != nil {
			t.Fatalf("decode request state %s: %v", cm.Name, err)
		}
		records = append(records, r)
	}
	return records
}
