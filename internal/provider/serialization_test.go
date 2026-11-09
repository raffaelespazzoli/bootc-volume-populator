package provider

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	typedcore "k8s.io/client-go/kubernetes/typed/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// Intercept before the fake client's own mutex: otherwise that mutex could hide
// a broken provider lock and make the concurrency regression falsely pass.
type serializationClient struct {
	kubernetes.Interface
	hook func(context.Context)
}

type serializationCore struct {
	typedcore.CoreV1Interface
	hook func(context.Context)
}

type serializationMaps struct {
	typedcore.ConfigMapInterface
	hook func(context.Context)
}

func (c serializationClient) CoreV1() typedcore.CoreV1Interface {
	return serializationCore{c.Interface.CoreV1(), c.hook}
}
func (c serializationCore) ConfigMaps(namespace string) typedcore.ConfigMapInterface {
	return serializationMaps{c.CoreV1Interface.ConfigMaps(namespace), c.hook}
}
func (c serializationMaps) Get(ctx context.Context, name string, opts metav1.GetOptions) (*corev1.ConfigMap, error) {
	c.hook(ctx)
	return c.ConfigMapInterface.Get(ctx, name, opts)
}

type serializationOrigin struct{}

func TestCallbackAndObserverSerializeSameRequest(t *testing.T) {
	p, params, _ := fixtureProvider(t)
	entered, release, observerAPI := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var callbackOnce, observerOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	wrapped := serializationClient{Interface: p.Client, hook: func(ctx context.Context) {
		if ctx.Value(serializationOrigin{}) == "callback" {
			callbackOnce.Do(func() { close(entered); <-release })
		} else {
			observerOnce.Do(func() { close(observerAPI) })
		}
	}}
	p.Client, p.Store.Client = wrapped, wrapped
	callbackDone, observerDone := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := p.Complete(context.WithValue(context.Background(), serializationOrigin{}, "callback"), params)
		callbackDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("callback did not enter critical section")
	}
	name := state.Name("request", installation, params.Pvc.Namespace, string(params.Pvc.UID), 0)
	go func() {
		_, err := p.reconcileRequest(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: "control", Name: name}})
		observerDone <- err
	}()
	deadline := time.After(2 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
waiting:
	for {
		select {
		case <-observerAPI:
			t.Fatal("observer reached API while same-request callback was blocked")
		case <-deadline:
			t.Fatal("observer did not wait on callback's request lock")
		case <-ticker.C:
			p.locks.mu.Lock()
			entry := p.locks.entries[name]
			both := entry != nil && entry.users == 2
			p.locks.mu.Unlock()
			if both {
				break waiting
			}
		}
	}
	select {
	case <-observerAPI:
		t.Fatal("observer performed API work before callback release")
	default:
	}
	unblock()
	for _, done := range []chan error{callbackDone, observerDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("request operation failed to finish after release")
		}
	}
}
