package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"errors"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	ktesting "k8s.io/client-go/testing"
)

// Exercise the actual manager, informer initial lists/watches, event index and
// queue against a small HTTP API backed by the same fake object tracker as the
// provider's live client. This tests observer plumbing, not API-server semantics.
func TestObserverStartupEventsAndShutdown(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	// Fake trackers do not assign resource versions; supply them for predicates.
	cm, _, _ := p.Store.Load(context.Background(), identity(params.Pvc))
	cm.ResourceVersion = "1"
	_, _ = p.Client.CoreV1().ConfigMaps(cm.Namespace).Update(context.Background(), cm, metav1.UpdateOptions{})
	claim := params.Pvc.DeepCopy()
	claim.ResourceVersion = "1"
	_, _ = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(context.Background(), claim, metav1.UpdateOptions{})
	var watches, totalWatches atomic.Int32
	disconnect := make(chan struct{})
	var failedRead atomic.Bool
	p.Client.(*fake.Clientset).PrependReactor("get", "configmaps", func(a ktesting.Action) (bool, runtime.Object, error) {
		// Fail one live record read after startup and prove
		// queue backoff converges without fabricating state or needing another event.
		if a.(ktesting.GetAction).GetName() == cm.Name && !failedRead.Swap(true) {
			return true, nil, errors.New("temporary API failure")
		}
		return false, nil, nil
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		switch req.URL.Path {
		case "/api":
			_ = enc.Encode(metav1.APIVersions{TypeMeta: metav1.TypeMeta{Kind: "APIVersions", APIVersion: "v1"}, Versions: []string{"v1"}})
			return
		case "/apis":
			_ = enc.Encode(metav1.APIGroupList{TypeMeta: metav1.TypeMeta{Kind: "APIGroupList", APIVersion: "v1"}})
			return
		case "/api/v1":
			resources := []metav1.APIResource{}
			for _, pair := range [][2]string{{"configmaps", "ConfigMap"}, {"pods", "Pod"}, {"persistentvolumeclaims", "PersistentVolumeClaim"}, {"persistentvolumes", "PersistentVolume"}} {
				resources = append(resources, metav1.APIResource{Name: pair[0], Kind: pair[1], Namespaced: pair[0] != "persistentvolumes", Verbs: metav1.Verbs{"get", "list", "watch"}})
			}
			_ = enc.Encode(metav1.APIResourceList{TypeMeta: metav1.TypeMeta{Kind: "APIResourceList", APIVersion: "v1"}, GroupVersion: "v1", APIResources: resources})
			return
		}
		opts := metav1.ListOptions{LabelSelector: req.URL.Query().Get("labelSelector")}
		var obj runtime.Object
		var stream watch.Interface
		var err error
		isWatch := req.URL.Query().Get("watch") == "true"
		switch {
		case strings.HasSuffix(req.URL.Path, "/configmaps"):
			if req.URL.Path != "/api/v1/namespaces/control/configmaps" {
				t.Error("unscoped ConfigMap watch", req.URL.Path)
			}
			api := p.Client.CoreV1().ConfigMaps("control")
			if isWatch {
				stream, err = api.Watch(req.Context(), opts)
			} else {
				list, e := api.List(req.Context(), opts)
				err = e
				list.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMapList"}
				list.ResourceVersion = "1"
				obj = list
			}
		case strings.HasSuffix(req.URL.Path, "/pods"):
			if req.URL.Path != "/api/v1/namespaces/control/pods" {
				t.Error("unscoped Pod watch", req.URL.Path)
			}
			api := p.Client.CoreV1().Pods("control")
			if isWatch {
				stream, err = api.Watch(req.Context(), opts)
			} else {
				list, e := api.List(req.Context(), opts)
				err = e
				list.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "PodList"}
				list.ResourceVersion = "1"
				obj = list
			}
		case strings.HasSuffix(req.URL.Path, "/persistentvolumeclaims"):
			api := p.Client.CoreV1().PersistentVolumeClaims("")
			if isWatch {
				stream, err = api.Watch(req.Context(), opts)
			} else {
				list, e := api.List(req.Context(), opts)
				err = e
				list.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeClaimList"}
				list.ResourceVersion = "1"
				obj = list
			}
		case strings.HasSuffix(req.URL.Path, "/persistentvolumes"):
			api := p.Client.CoreV1().PersistentVolumes()
			if isWatch {
				stream, err = api.Watch(req.Context(), opts)
			} else {
				list, e := api.List(req.Context(), opts)
				err = e
				list.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeList"}
				list.ResourceVersion = "1"
				obj = list
			}
		default:
			t.Error("unexpected API resource", req.URL.Path)
			http.NotFound(w, req)
			return
		}
		if err != nil {
			http.Error(w, "fixture API error", 500)
			return
		}
		if !isWatch {
			_ = enc.Encode(obj)
			return
		}
		connection := totalWatches.Add(1)
		watches.Add(1)
		reconnect := (<-chan struct{})(nil)
		if connection <= 4 {
			reconnect = disconnect
		}
		defer watches.Add(-1)
		defer stream.Stop()
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		if req.URL.Query().Get("sendInitialEvents") == "true" {
			var initial []runtime.Object
			kind := ""
			switch {
			case strings.HasSuffix(req.URL.Path, "/configmaps"):
				list, _ := p.Client.CoreV1().ConfigMaps("control").List(req.Context(), opts)
				kind = "ConfigMap"
				for i := range list.Items {
					initial = append(initial, &list.Items[i])
				}
			case strings.HasSuffix(req.URL.Path, "/pods"):
				list, _ := p.Client.CoreV1().Pods("control").List(req.Context(), opts)
				kind = "Pod"
				for i := range list.Items {
					initial = append(initial, &list.Items[i])
				}
			case strings.HasSuffix(req.URL.Path, "/persistentvolumeclaims"):
				list, _ := p.Client.CoreV1().PersistentVolumeClaims("").List(req.Context(), opts)
				kind = "PersistentVolumeClaim"
				for i := range list.Items {
					initial = append(initial, &list.Items[i])
				}
			case strings.HasSuffix(req.URL.Path, "/persistentvolumes"):
				list, _ := p.Client.CoreV1().PersistentVolumes().List(req.Context(), opts)
				kind = "PersistentVolume"
				for i := range list.Items {
					initial = append(initial, &list.Items[i])
				}
			}
			for _, obj := range initial {
				obj.GetObjectKind().SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind(kind))
				if enc.Encode(map[string]any{"type": watch.Added, "object": obj}) != nil {
					return
				}
			}
			if enc.Encode(map[string]any{"type": watch.Bookmark, "object": map[string]any{"apiVersion": "v1", "kind": kind, "metadata": map[string]any{"resourceVersion": "1", "annotations": map[string]string{"k8s.io/initial-events-end": "true"}}}}) != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
		for {
			select {
			case <-reconnect:
				return
			case <-req.Context().Done():
				return
			case e, ok := <-stream.ResultChan():
				if !ok {
					return
				}
				switch e.Object.(type) {
				case *corev1.ConfigMap:
					e.Object.GetObjectKind().SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("ConfigMap"))
				case *corev1.PersistentVolumeClaim:
					e.Object.GetObjectKind().SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("PersistentVolumeClaim"))
				case *corev1.PersistentVolume:
					e.Object.GetObjectKind().SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("PersistentVolume"))
				case *corev1.Pod:
					e.Object.GetObjectKind().SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Pod"))
				}
				if enc.Encode(map[string]any{"type": e.Type, "object": e.Object}) != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}
	}))
	defer server.Close()
	defer server.CloseClientConnections()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr, err := p.NewObserver(ctx, &rest.Config{Host: server.URL, ContentConfig: rest.ContentConfig{ContentType: "application/json"}})
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- mgr.Start(ctx) }()
	eventually(t, func() bool {
		got, err := p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(context.Background(), claim.Name, metav1.GetOptions{})
		return err == nil && got.Annotations[state.Prefix+"phase"] != "succeeded" && watches.Load() == 4
	}, "initial list did not adopt and repair retained request")
	close(disconnect)
	eventually(t, func() bool { return totalWatches.Load() >= 8 && watches.Load() == 4 }, "watches did not reconnect")
	// A tenant metadata edit must be repaired by the watched PVC event, without
	// a new ConfigMap event or a periodic scan.
	got, _ := p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(context.Background(), claim.Name, metav1.GetOptions{})
	got.ResourceVersion = "2"
	got.Annotations[state.Prefix+"phase"] = "succeeded"
	_, err = p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Update(context.Background(), got, metav1.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		got, err := p.Client.CoreV1().PersistentVolumeClaims(claim.Namespace).Get(context.Background(), claim.Name, metav1.GetOptions{})
		return err == nil && got.Annotations[state.Prefix+"phase"] != "succeeded"
	}, "PVC event did not repair annotation")
	cancel()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("manager did not stop on leader context cancellation")
	}
	eventually(t, func() bool { return watches.Load() == 0 }, "watch connections survived shutdown")
}

func eventually(t *testing.T, condition func() bool, message string) {
	t.Helper()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if condition() {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal(message)
		case <-ticker.C:
		}
	}
}
