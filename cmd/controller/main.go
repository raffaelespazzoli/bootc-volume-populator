// The controller runs provider machinery with explicitly selected fixture or VM workers.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/provider"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	storagepolicy "github.com/redhat-cop/bootc-volume-populator/internal/storage"
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	storagev1 "k8s.io/api/storage/v1"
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
)

func main() {
	ctrl.SetLogger(klog.NewKlogr())
	mode := flag.String("worker-mode", "fixture", "fixture, vm or appliance")
	applianceResources := flag.String("appliance-resources-json", "", "frozen outer resources JSON")
	applianceProfile := flag.String("appliance-profile", "restricted-kvm-v1", "measured outer security profile")
	runtimeSHA256 := flag.String("appliance-runtime-sha256", "", "packaged Go guest binary SHA256")
	appliance := flag.String("vm-appliance-image", "", "digest-pinned public containerDisk")
	builderImage := flag.String("builder-image", "", "digest-pinned inner Image Builder")
	verifierImage := flag.String("verifier-image", "", "digest-pinned independent verifier")
	namespace := flag.String("namespace", "", "protected controller namespace")
	installation := flag.String("installation-id", "", "stable administrator UUID")
	image := flag.String("worker-image", "", "digest-pinned fixture worker")
	workerSA := flag.String("worker-service-account", "", "unprivileged worker identity")
	allowed := flag.String("fixture-image", "", "exact anonymous fixture reference")
	storage := flag.String("storage-class", "", "tested fixture storage class")
	keyName := flag.String("credential-revision-key-secret-name", "", "administrator immutable key Secret")
	keyDir := flag.String("key-directory", "/var/run/bootc-key", "controller-only key mount")
	retry := flag.Int("retry-limit", 3, "automatic retries after the initial attempt")
	resetImage := flag.String("reset-image", "", "digest-pinned output reset worker")
	insecure := flag.Bool("insecure-fixture-registry", false, "allow HTTP to the exact fixture registry")
	defaultSecret := flag.String("source-pull-secret-name", "", "selected controller-namespace registry Secret")
	candidateEnabled := flag.Bool("candidate-enabled", false, "enable new VM requests with guest manifest sizing for authenticated bootc sources")
	filesystemClass := flag.String("candidate-filesystem-class", "ontap-nas", "measured Filesystem output class")
	blockWFFC := flag.String("candidate-block-wffc-class", "", "isolated Block WFFC derivative; empty disables")
	filesystemWFFC := flag.String("candidate-filesystem-wffc-class", "", "isolated Filesystem WFFC derivative; empty disables")
	scratchBytes := flag.Int64("candidate-scratch-bytes", storagepolicy.ScratchBytes, "scratch request bytes; exhaustion is checked at runtime, not predicted")
	flag.Parse()
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	digest := regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`)
	if !uuid.MatchString(*installation) || !digest.MatchString(*image) || *namespace == "" || *workerSA == "" || *storage == "" || *keyName == "" || *retry < 0 || !digest.MatchString(*resetImage) {
		log.Fatal("UnsupportedConfiguration")
	}
	if _, err := source.Validate(api.BootcImageSpec{Image: *allowed}); *mode == "fixture" && err != nil {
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
	// Recovery and population share this bounded budget. The client-go default
	// of five requests/second lets retained-request startup reads starve new
	// population callbacks. Sharing one limiter also bounds typed/dynamic clients.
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
	p := &provider.Provider{RetryLimit: *retry, ResetImage: *resetImage, Client: client, Store: state.Store{Client: client, Namespace: *namespace, InstallationID: *installation}, WorkerImage: *image, WorkerServiceAccount: *workerSA, StorageClass: *storage, SourcePullSecretName: *defaultSecret, CredentialKey: fingerprintKey, Resolver: source.Resolver{AllowedImage: *allowed, Insecure: *insecure}}
	// Retained VM recovery must remain available when new-admission mode changes.
	vmClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	p.VMClient = vmClient
	p.GuestResolver = &source.Resolver{ArbitrarySource: true}
	if *mode == "vm" || *mode == "appliance" {
		if *storage != "ontap-san" || *insecure || !vmImagePinsValid(*appliance, *builderImage, *verifierImage) {
			log.Fatal("UnsupportedConfiguration")
		}
		candidate := &storagepolicy.Options{Enabled: *candidateEnabled, FilesystemClass: *filesystemClass, BlockWFFCClass: *blockWFFC, FilesystemWFFCClass: *filesystemWFFC, ScratchBytes: *scratchBytes}
		if *candidateEnabled {
			lookup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			sc, err := client.StorageV1().StorageClasses().Get(lookup, "ontap-san", metav1.GetOptions{})
			cancel()
			if diagnostic := configureCandidateScratch(candidate, sc, err); diagnostic != "" {
				log.Print(diagnostic)
			}
		}
		p.Candidate = candidate
		if *mode == "appliance" {
			if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(*runtimeSHA256) {
				log.Fatal("UnsupportedConfiguration")
			}
			resources := state.DefaultApplianceResources()
			if *applianceResources != "" {
				resources = corev1.ResourceRequirements{}
				if json.Unmarshal([]byte(*applianceResources), &resources) != nil || !state.ValidApplianceResources(resources) {
					log.Fatal("UnsupportedConfiguration")
				}
			}
			if *applianceProfile != "restricted-kvm-v1" {
				log.Fatal("UnsupportedConfiguration")
			}
			p.ApplianceConfig = &state.ApplianceInvocation{SecurityProfile: *applianceProfile, Resources: resources, Image: *appliance, BuilderImage: *builderImage, VerifierImage: *verifierImage, RuntimeSHA256: *runtimeSHA256, ServiceAccount: *workerSA, DeadlineSeconds: 6600}
		} else {
			p.VMConfig = &state.VMInvocation{ApplianceImage: *appliance, BuilderImage: *builderImage, VerifierImage: *verifierImage, PayloadSHA256: worker.PayloadSHA256(), ServiceAccount: *workerSA, StorageClass: *storage, ScratchBytes: 40 * 1024 * 1024 * 1024, OutputBytes: 20 * 1024 * 1024 * 1024, ArtifactBytes: 10 * 1024 * 1024 * 1024, DeadlineSeconds: 3600}
		}
	} else if *mode != "fixture" {
		log.Fatal("UnsupportedConfiguration")
	}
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
			if limiter := populationLimiter(*mode); limiter != nil {
				queue = workqueue.NewTypedRateLimitingQueue(limiter)
			}
			machinery.RunControllerWithConfig(machinery.VolumePopulatorConfig{Namespace: *namespace, Prefix: "bootc-volume-populator.redhat-cop.com", Gk: schema.GroupKind{Group: api.GroupVersion.Group, Kind: "BootcImage"}, Gvr: api.GroupVersion.WithResource("bootcimages"), ProviderFunctionConfig: p.Callbacks(), Workqueue: queue})
		},
		OnStoppedLeading: func() { os.Exit(1) },
	}})
}

// vmImagePinsValid applies the VM record's accepted registry contract before
// starting either reconciler, so unsupported pins cannot strand new requests.
func vmImagePinsValid(images ...string) bool {
	pattern := regexp.MustCompile(`^quay\.io/[^\s@]+@sha256:[a-f0-9]{64}$`)
	for _, image := range images {
		if !pattern.MatchString(image) {
			return false
		}
	}
	return true
}

// populationLimiter bounds VM reconciliation polling because lib v3.2.0 also
// rate-limits an ordinary incomplete callback. It never grants a new conversion
// attempt; the durable retry policy remains authoritative. Fixture mode retains
// the library's default queue.
func populationLimiter(mode string) workqueue.TypedRateLimiter[any] {
	if mode != "vm" && mode != "appliance" {
		return nil
	}
	return workqueue.NewTypedItemExponentialFailureRateLimiter[any](time.Second, 30*time.Second)
}

// configureCandidateScratch disables only new admission on an optional lookup
// failure. Frozen and legacy attempts do not consume these mutable defaults.
// Diagnostics are fixed categories: never log API errors or object contents.
func configureCandidateScratch(candidate *storagepolicy.Options, sc *storagev1.StorageClass, err error) string {
	candidate.ScratchClassUID = ""
	if err != nil {
		candidate.Enabled = false
		return "CandidateAdmissionDisabled: StorageUnavailable"
	}
	if sc == nil || !storagepolicy.ScratchClassMatches(sc) || sc.UID == "" {
		candidate.Enabled = false
		return "CandidateAdmissionDisabled: UnsupportedConfiguration"
	}
	candidate.ScratchClassUID = string(sc.UID)
	return ""
}
