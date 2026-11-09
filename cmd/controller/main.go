// The controller runs the real provider machinery with the restricted simulated fixture adapter.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"regexp"
	"time"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/provider"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
)

func main() {
	ctrl.SetLogger(klog.NewKlogr())
	namespace := flag.String("namespace", "", "protected controller namespace")
	installation := flag.String("installation-id", "", "stable administrator UUID")
	image := flag.String("worker-image", "", "digest-pinned fixture worker")
	workerSA := flag.String("worker-service-account", "", "unprivileged worker identity")
	allowed := flag.String("fixture-image", "", "exact anonymous fixture reference")
	storage := flag.String("storage-class", "", "tested fixture storage class")
	keyName := flag.String("credential-revision-key-secret-name", "", "administrator immutable key Secret")
	keyDir := flag.String("key-directory", "/var/run/bootc-key", "controller-only key mount")
	retry := flag.Int("retry-limit", 3, "tracer requires explicit zero; full policy default remains three")
	insecure := flag.Bool("insecure-fixture-registry", false, "allow HTTP to the exact fixture registry")
	defaultSecret := flag.String("source-pull-secret-name", "", "selected controller-namespace registry Secret")
	flag.Parse()
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	digest := regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`)
	if !uuid.MatchString(*installation) || !digest.MatchString(*image) || *namespace == "" || *workerSA == "" || *storage == "" || *keyName == "" || *retry != 0 {
		log.Fatal("UnsupportedConfiguration")
	}
	if _, err := source.Validate(api.BootcImageSpec{Image: *allowed}); err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	key, err := os.ReadFile(*keyDir + "/key")
	if err != nil || len(key) < 32 {
		log.Fatal("StateRecoveryRequired")
	}
	keyID, err := os.ReadFile(*keyDir + "/keyId")
	if err != nil || !uuid.Match(keyID) {
		log.Fatal("StateRecoveryRequired")
	}
	fingerprintKey := credentials.Key{ID: string(keyID), Bytes: key}
	if fingerprintKey.Validate() != nil {
		log.Fatal("StateRecoveryRequired")
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	keySecret, keyErr := client.CoreV1().Secrets(*namespace).Get(context.Background(), *keyName, metav1.GetOptions{})
	if keyErr != nil || keySecret.Immutable == nil || !*keySecret.Immutable {
		log.Fatal("StateRecoveryRequired")
	}
	apiKey := credentials.Key{ID: string(keySecret.Data["keyId"]), Bytes: keySecret.Data["key"]}
	if apiKey.Validate() != nil || apiKey.ID != fingerprintKey.ID || apiKey.Check() != fingerprintKey.Check() {
		log.Fatal("StateRecoveryRequired")
	}
	hostname, err := os.Hostname()
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	p := &provider.Provider{Client: client, Store: state.Store{Client: client, Namespace: *namespace, InstallationID: *installation}, WorkerImage: *image, WorkerServiceAccount: *workerSA, StorageClass: *storage, SourcePullSecretName: *defaultSecret, CredentialKey: fingerprintKey, Resolver: source.Resolver{AllowedImage: *allowed, Insecure: *insecure}}
	lock := &resourcelock.LeaseLock{LeaseMeta: metav1.ObjectMeta{Name: "bootc-populator-" + *installation, Namespace: *namespace}, Client: client.CoordinationV1(), LockConfig: resourcelock.ResourceLockConfig{Identity: hostname}}
	leaderelection.RunOrDie(context.Background(), leaderelection.LeaderElectionConfig{Lock: lock, LeaseDuration: 30 * time.Second, RenewDeadline: 20 * time.Second, RetryPeriod: 5 * time.Second, ReleaseOnCancel: false, Callbacks: leaderelection.LeaderCallbacks{
		OnStartedLeading: func(ctx context.Context) {
			observer, err := p.NewObserver(ctx, cfg)
			if err != nil {
				log.Fatal("ObserverConfigurationFailed")
			}
			go func() {
				if err := observer.Start(ctx); err != nil {
					log.Fatal("ObserverStopped")
				}
			}()
			machinery.RunControllerWithConfig(machinery.VolumePopulatorConfig{Namespace: *namespace, Prefix: "bootc-volume-populator.redhat-cop.com", Gk: schema.GroupKind{Group: api.GroupVersion.Group, Kind: "BootcImage"}, Gvr: api.GroupVersion.WithResource("bootcimages"), ProviderFunctionConfig: p.Callbacks()})
		},
		OnStoppedLeading: func() { os.Exit(1) },
	}})
}
