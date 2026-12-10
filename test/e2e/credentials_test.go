//go:build e2e

package e2e

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	"github.com/redhat-cop/bootc-volume-populator/test/e2e/framework"
)

func canary(t *testing.T, prefix string) string {
	t.Helper()
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return prefix + hex.EncodeToString(b)
}

// credentialRegistry is an isolated basic-auth registry served by the fixture worker image.
type credentialRegistry struct {
	name, host, image string
	password          string
}

func startCredentialRegistry(t *testing.T, id, password string) *credentialRegistry {
	t.Helper()
	name := "credentials-" + id + "-registry"
	r := &credentialRegistry{name: name, host: name + "." + framework.SystemNamespace + ".svc.cluster.local:8080", password: password}
	r.image = r.host + "/fixture:v1"
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.SystemNamespace}, Data: map[string][]byte{"password": []byte(password)}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.SystemNamespace, Labels: map[string]string{"credential-test": id}},
		Spec: corev1.PodSpec{
			AutomountServiceAccountToken: ptr.To(false),
			ServiceAccountName:           "fixture-bootc-worker",
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: ptr.To(true), RunAsUser: ptr.To[int64](65532), RunAsGroup: ptr.To[int64](65532), FSGroup: ptr.To[int64](65532),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name: "registry", Image: env.WorkerImage,
				Args: []string{"--test-registry-listen", ":8080", "--credentials-directory", "/auth"},
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: ptr.To(false), ReadOnlyRootFilesystem: ptr.To(true),
					Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
				ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/healthz", Port: intstr.FromInt32(8080)}}},
				VolumeMounts:   []corev1.VolumeMount{{Name: "auth", MountPath: "/auth", ReadOnly: true}},
			}},
			Volumes: []corev1.Volume{{Name: "auth", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: name}}}},
		},
	}
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.SystemNamespace},
		Spec:       corev1.ServiceSpec{Selector: map[string]string{"credential-test": id}, Ports: []corev1.ServicePort{{Port: 8080, TargetPort: intstr.FromInt32(8080)}}},
	}
	create(t, secret, pod, svc)
	env.Track(t, id, secret, pod, svc)
	env.Eventually(t, 180*time.Second, "registry ready", func(ctx context.Context) (bool, error) {
		var p corev1.Pod
		if err := env.Client.Get(ctx, client.ObjectKeyFromObject(pod), &p); err != nil {
			return false, err
		}
		for _, c := range p.Status.Conditions {
			if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
				return true, nil
			}
		}
		return false, nil
	})
	return r
}

// rotate replaces the registry password and waits until the registry enforces it.
func (r *credentialRegistry) rotate(t *testing.T, password string) {
	t.Helper()
	r.password = password
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: r.name, Namespace: framework.SystemNamespace}}
	if _, err := controllerutil.CreateOrUpdate(t.Context(), env.Client, s, func() error {
		s.Data = map[string][]byte{"password": []byte(password)}
		return nil
	}); err != nil {
		t.Fatalf("rotate registry password: %v", err)
	}
	port, stop := portForward(t, framework.SystemNamespace, r.name, 8080)
	defer stop()
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("fixture:"+password))
	httpClient := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
	env.Eventually(t, 150*time.Second, "registry enforces rotated password", func(ctx context.Context) (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/v2/fixture/manifests/v1", port), nil)
		if err != nil {
			return false, err
		}
		req.Header.Set("Authorization", auth)
		resp, err := httpClient.Do(req)
		if err != nil {
			return false, nil
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK, nil
	})
}

func portForward(t *testing.T, namespace, pod string, port int) (int, func()) {
	t.Helper()
	transport, upgrader, err := spdy.RoundTripperFor(env.Rest)
	if err != nil {
		t.Fatal(err)
	}
	url := env.Kube.CoreV1().RESTClient().Post().Resource("pods").Namespace(namespace).Name(pod).SubResource("portforward").URL()
	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, url)
	stopCh, readyCh := make(chan struct{}), make(chan struct{})
	fw, err := portforward.NewOnAddresses(dialer, []string{"127.0.0.1"}, []string{fmt.Sprintf("0:%d", port)}, stopCh, readyCh, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- fw.ForwardPorts() }()
	select {
	case <-readyCh:
	case err := <-errCh:
		t.Fatalf("port-forward: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("port-forward not ready")
	}
	ports, err := fw.GetPorts()
	if err != nil || len(ports) != 1 {
		t.Fatalf("port-forward ports: %v", err)
	}
	return int(ports[0].Local), func() { close(stopCh) }
}

// pullSecret writes a default source credential for the registry; revision
// changes only formatting so content fingerprints change without new material.
func pullSecret(t *testing.T, name string, r *credentialRegistry, legacy bool, revision int, valid bool) *corev1.Secret {
	t.Helper()
	entry := map[string]any{r.host: map[string]string{"username": "fixture", "password": r.password}}
	var content any = map[string]any{"auths": entry}
	key, typ := corev1.DockerConfigJsonKey, corev1.SecretTypeDockerConfigJson
	if legacy {
		content, key, typ = entry, corev1.DockerConfigKey, corev1.SecretTypeDockercfg
	}
	data, err := json.MarshalIndent(content, "", strings.Repeat(" ", revision))
	if err != nil {
		t.Fatal(err)
	}
	if !valid {
		data = []byte("{}")
	}
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: framework.SystemNamespace}}
	if _, err := controllerutil.CreateOrUpdate(t.Context(), env.Client, s, func() error {
		s.Type, s.Data = typ, map[string][]byte{key: data}
		return nil
	}); err != nil {
		t.Fatalf("pull secret %s: %v", name, err)
	}
	return s
}

// populate runs one request against image and asserts its single-attempt outcome.
func populate(t *testing.T, id, name, image, expected string) state.Record {
	t.Helper()
	source := bootcImage(name, image)
	claim := selectedNodeClaim(name, source.Name, env.Node(t), nil)
	create(t, source, claim)
	env.Track(t, id, source, claim)
	r := env.WaitRecord(t, string(claim.UID), env.Config.PhaseWait, expected, func(r state.Record) (bool, error) {
		if expected == "succeeded" && r.Phase == "failed" {
			return false, errorf("failed: %s", r.Reason)
		}
		return r.Phase == expected, nil
	})
	if r.Cycle.AttemptsStarted != 1 {
		t.Fatalf("%s: attempts %d", name, r.Cycle.AttemptsStarted)
	}
	if expected == "failed" {
		if r.Attempt != nil && r.Attempt.Worker != nil {
			t.Fatalf("%s: failed preflight launched worker %+v", name, r.Attempt.Worker)
		}
		return r
	}
	var pv corev1.PersistentVolume
	if err := env.Client.Get(t.Context(), client.ObjectKey{Name: r.Prime.PV.Name}, &pv); err != nil {
		t.Fatal(err)
	}
	if r.Result == nil || !r.Result.Verified || pv.Spec.ClaimRef == nil || string(pv.Spec.ClaimRef.UID) != r.Request.UID {
		t.Fatalf("%s: result=%+v claimRef=%+v", name, r.Result, pv.Spec.ClaimRef)
	}
	reader := readerPod(name+"-reader", claim.Name, env.WorkerImage)
	create(t, reader)
	env.Track(t, id, reader)
	env.WaitPodSucceeded(t, reader.Namespace, reader.Name)
	return r
}

// TestDefaultCredentialMatrix covers anonymous access, default JSON and legacy
// formats, missing/invalid defaults, rotation with restart and canary leaks.
func TestDefaultCredentialMatrix(t *testing.T) {
	env.RestoreFixtureAtEnd(t)
	env.ProtectSecretsDuring(t)
	id := runID(t)
	password := canary(t, "credential-canary-")
	canaries := []string{password}
	reg := startCredentialRegistry(t, id, password)
	deploy := func(defaultSecret string) {
		t.Helper()
		env.DeployValues(t, env.Override(t, map[string]any{"source.allowedImage": reg.image, "sourcePullSecretName": defaultSecret}))
	}
	name := func(suffix string) string { return "credentials-" + id + "-" + suffix }
	frozenDigest := func(r state.Record) {
		t.Helper()
		if r.Input == nil || !strings.HasPrefix(r.Input.ResolvedDigest, reg.host+"/fixture@sha256:") {
			t.Fatalf("digest not frozen to the private registry: %+v", r.Input)
		}
	}
	defaults := []*corev1.Secret{
		pullSecret(t, name("default"), reg, false, 1, true),
		pullSecret(t, name("invalid"), reg, false, 1, false),
	}
	env.Track(t, id, defaults[0], defaults[1])

	deploy("")
	populate(t, id, name("anonymous-private"), reg.image, "failed")
	deploy(name("default"))
	frozenDigest(populate(t, id, name("default-json"), reg.image, "succeeded"))
	deploy(name("missing"))
	if r := populate(t, id, name("default-missing"), reg.image, "failed"); r.Reason != "CredentialUnavailable" && r.Reason != "CredentialRejected" {
		t.Fatalf("missing default reason %s", r.Reason)
	}
	deploy(name("invalid"))
	if r := populate(t, id, name("default-invalid"), reg.image, "failed"); r.Reason != "CredentialUnavailable" {
		t.Fatalf("invalid default reason %s", r.Reason)
	}

	rotated := canary(t, "credential-canary-")
	canaries = append(canaries, rotated)
	reg.rotate(t, rotated)
	pullSecret(t, name("default"), reg, false, 2, true)
	env.RestartController(t)
	deploy(name("default"))
	frozenDigest(populate(t, id, name("rotated-default"), reg.image, "succeeded"))
	legacy := pullSecret(t, name("default-legacy"), reg, true, 1, true)
	env.Track(t, id, legacy)
	deploy(name("default-legacy"))
	frozenDigest(populate(t, id, name("default-legacy-pull"), reg.image, "succeeded"))

	controller := "system:serviceaccount:" + framework.SystemNamespace + ":fixture-bootc"
	for _, actor := range []string{controller, controller + "-worker"} {
		if allowed(t, actor, framework.TenantNamespace, "get", "", "secrets") {
			t.Errorf("%s may read tenant Secrets", actor)
		}
	}
	if allowed(t, controller, framework.SystemNamespace, "list", "", "secrets") {
		t.Error("controller may list controller-namespace Secrets")
	}
	assertNoCanaries(t, canaries)
}

// assertNoCanaries scans state, claims, events and controller logs for plaintext or base64 secrets.
func assertNoCanaries(t *testing.T, canaries []string) {
	t.Helper()
	ctx := t.Context()
	var cms corev1.ConfigMapList
	var pvcs corev1.PersistentVolumeClaimList
	var events corev1.EventList
	if err := env.Client.List(ctx, &cms, client.InNamespace(framework.SystemNamespace)); err != nil {
		t.Fatal(err)
	}
	if err := env.Client.List(ctx, &pvcs, client.InNamespace(framework.TenantNamespace)); err != nil {
		t.Fatal(err)
	}
	if err := env.Client.List(ctx, &events); err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{"logs": controllerLogs(t, ctx)}
	for name, obj := range map[string]any{"configmaps": cms, "claims": pvcs, "events": events} {
		data, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = string(data)
	}
	for name, text := range sources {
		for _, c := range canaries {
			for _, needle := range []string{c, base64.StdEncoding.EncodeToString([]byte(c))} {
				if strings.Contains(text, needle) {
					t.Errorf("credential canary leaked into %s", name)
				}
			}
		}
	}
}

func controllerLogs(t *testing.T, ctx context.Context) string {
	t.Helper()
	deploy, err := env.Kube.AppsV1().Deployments(framework.SystemNamespace).Get(ctx, controllerDeployment, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pods, err := env.Kube.CoreV1().Pods(framework.SystemNamespace).List(ctx, metav1.ListOptions{LabelSelector: metav1.FormatLabelSelector(deploy.Spec.Selector)})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range pods.Items {
		logs, err := env.Kube.CoreV1().Pods(p.Namespace).GetLogs(p.Name, &corev1.PodLogOptions{}).DoRaw(ctx)
		if err != nil {
			t.Fatalf("controller logs: %v", err)
		}
		b.Write(logs)
	}
	return b.String()
}
