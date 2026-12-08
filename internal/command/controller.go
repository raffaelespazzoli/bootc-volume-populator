package command

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	"k8s.io/client-go/util/flowcontrol"
	"k8s.io/client-go/util/workqueue"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/provider"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	storagepolicy "github.com/redhat-cop/bootc-volume-populator/internal/storage"
	storagev1 "k8s.io/api/storage/v1"
)

// RunController starts only the controller role. It is not used by reset or verify.
func RunController(args []string) {
	ctrl.SetLogger(klog.NewKlogr())
	fs := flag.NewFlagSet("controller", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("worker-mode", "converter", "converter (product) or fixture (kind simulation); appliance and vm are retired")
	_ = fs.String("appliance-resources-json", "", "retired")
	_ = fs.String("appliance-profile", "", "retired")
	_ = fs.String("appliance-runtime-sha256", "", "retired")
	_ = fs.String("vm-appliance-image", "", "retired")
	_ = fs.String("builder-image", "", "retired")
	_ = fs.String("builder-archive-sha256", "", "retired")
	_ = fs.String("verifier-image", "", "retired")
	namespace := fs.String("namespace", "", "protected controller namespace")
	installation := fs.String("installation-id", "", "stable administrator UUID")
	image := fs.String("worker-image", "", "digest-pinned converter or fixture worker image")
	workerSA := fs.String("worker-service-account", "", "worker identity (converter uses privileged SCC binding)")
	allowed := fs.String("fixture-image", "", "exact anonymous fixture reference (fixture mode only)")
	storage := fs.String("storage-class", "", "tested storage class")
	keyName := fs.String("credential-revision-key-secret-name", "", "administrator immutable key Secret")
	keyDir := fs.String("key-directory", "/var/run/bootc-key", "controller-only key mount")
	retry := fs.Int("retry-limit", 3, "automatic retries after the initial attempt")
	logLevel := fs.String("log-level", defaultLogLevel, "installation log gate: info or debug")
	resetImage := fs.String("reset-image", "", "digest-pinned output reset worker")
	insecure := fs.Bool("insecure-fixture-registry", false, "allow HTTP to the exact fixture registry")
	defaultSecret := fs.String("source-pull-secret-name", "", "selected controller-namespace registry Secret")
	_ = fs.Bool("candidate-enabled", false, "retired")
	_ = fs.String("candidate-block-class", "", "retired")
	_ = fs.String("candidate-filesystem-class", "", "retired")
	_ = fs.String("candidate-block-wffc-class", "", "retired")
	_ = fs.String("candidate-filesystem-wffc-class", "", "retired")
	_ = fs.String("candidate-scratch-class", "", "retired")
	_ = fs.String("candidate-allowed-provisioners", "", "retired")
	_ = fs.Int64("candidate-scratch-bytes", storagepolicy.ScratchBytes, "retired")
	trustPath := fs.String("trust-bundle", "", "read-only installation CA bundle")
	resourcesJSON := fs.String("worker-resources-json", "", "optional ResourceRequirements JSON for converter Pods")
	if err := fs.Parse(args); err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	digest := regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`)
	if *mode != "fixture" && *mode != "converter" {
		log.Fatal("UnsupportedConfiguration: worker mode must be converter or fixture")
	}
	if !uuid.MatchString(*installation) || !digest.MatchString(*image) || *namespace == "" || *workerSA == "" || *storage == "" || *keyName == "" || *retry < 0 || !digest.MatchString(*resetImage) || !ValidLogLevel(*logLevel) {
		log.Fatal("UnsupportedConfiguration")
	}
	var workerResources corev1.ResourceRequirements
	if *resourcesJSON != "" {
		if err := json.Unmarshal([]byte(*resourcesJSON), &workerResources); err != nil {
			log.Fatal("UnsupportedConfiguration")
		}
	}
	var trustPEM []byte
	if *trustPath != "" {
		bundle, err := os.ReadFile(*trustPath)
		if _, parseErr := source.ParseTrustPEM(bundle); err != nil || parseErr != nil {
			log.Fatal("UnsupportedConfiguration")
		}
		trustPEM = bundle
	}
	if *mode == "fixture" {
		if _, err := source.Validate(api.BootcImageSpec{Image: *allowed}); err != nil {
			log.Fatal("UnsupportedConfiguration")
		}
		if !*insecure && len(trustPEM) == 0 {
			log.Fatal("UnsupportedConfiguration")
		}
	} else if len(trustPEM) == 0 && !*insecure {
		// Converter preflight still needs installation trust for HTTPS registries unless explicitly insecure.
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
	cfg.QPS, cfg.Burst = 20, 40
	cfg.RateLimiter = flowcontrol.NewTokenBucketRateLimiter(cfg.QPS, cfg.Burst)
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
	resolver := source.Resolver{AllowedImage: *allowed, Insecure: *insecure, TrustPEM: trustPEM}
	if *mode == "converter" {
		resolver = source.Resolver{ArbitrarySource: true, Insecure: *insecure, TrustPEM: trustPEM}
	}
	p := &provider.Provider{RetryLimit: *retry, ResetImage: *resetImage, Client: client, Store: state.Store{Client: client, Namespace: *namespace, InstallationID: *installation}, WorkerImage: *image, WorkerServiceAccount: *workerSA, WorkerMode: *mode, WorkerResources: workerResources, StorageClass: *storage, SourcePullSecretName: *defaultSecret, CredentialKey: fingerprintKey, Resolver: resolver, TrustPEM: trustPEM, TrustPath: *trustPath}
	dynamicClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	p.Dynamic = dynamicClient
	guest := source.Resolver{ArbitrarySource: true, TrustPEM: trustPEM, Insecure: *insecure}
	p.GuestResolver = &guest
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
			var queue workqueue.TypedRateLimitingInterface[any]
			if limiter := PopulationLimiter(*mode); limiter != nil {
				queue = workqueue.NewTypedRateLimitingQueue(limiter)
			}
			machinery.RunControllerWithConfig(machinery.VolumePopulatorConfig{Namespace: *namespace, Prefix: "bootc-volume-populator.redhat-cop.com", Gk: schema.GroupKind{Group: api.GroupVersion.Group, Kind: "BootcImage"}, Gvr: api.GroupVersion.WithResource("bootcimages"), ProviderFunctionConfig: p.Callbacks(), Workqueue: queue})
		},
		OnStoppedLeading: func() { os.Exit(1) },
	}})
}

const defaultLogLevel = "info"

// ValidLogLevel accepts only the installation serial gate. Unknown values fail
// closed and never fall through to debug.
func ValidLogLevel(level string) bool {
	return level == "info" || level == "debug"
}

// ImagePinsValid applies the accepted Quay digest contract before reconciliation.
func ImagePinsValid(images ...string) bool {
	pattern := regexp.MustCompile(`^quay\.io/[^\s@]+@sha256:[a-f0-9]{64}$`)
	for _, image := range images {
		if !pattern.MatchString(image) {
			return false
		}
	}
	return true
}

// PopulationLimiter is unused for fixture mode; the library default queue remains.
// Appliance-mode polling bounds are retired with that worker path.
func PopulationLimiter(mode string) workqueue.TypedRateLimiter[any] {
	_ = mode
	return nil
}

// ConfigureCandidateScratch disables only new admission on an optional lookup
// failure. Frozen and legacy attempts do not consume these mutable defaults.
// Diagnostics are fixed categories: never log API errors or object contents.
func ConfigureCandidateScratch(candidate *storagepolicy.Options, sc *storagev1.StorageClass, err error) string {
	candidate.ScratchClassUID = ""
	if err != nil {
		candidate.Enabled = false
		return "CandidateAdmissionDisabled: StorageUnavailable"
	}
	if sc == nil || !storagepolicy.ScratchClassMatches(sc, candidate.ScratchClassName) || !storagepolicy.ProvisionerAllowed(sc.Provisioner, candidate.AllowedProvisioners) || sc.UID == "" {
		candidate.Enabled = false
		return "CandidateAdmissionDisabled: UnsupportedConfiguration"
	}
	candidate.ScratchClassUID = string(sc.UID)
	return ""
}
