package command

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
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

	machinery "github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery"
	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/provider"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
	"github.com/redhat-cop/bootc-volume-populator/internal/state"
	storagepolicy "github.com/redhat-cop/bootc-volume-populator/internal/storage"
)

// RunController starts only the controller role. It is not used by reset or verify.
func RunController(args []string) {
	ctrl.SetLogger(klog.NewKlogr())
	fs := flag.NewFlagSet("controller", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("worker-mode", "fixture", "fixture or appliance")
	applianceResources := fs.String("appliance-resources-json", "", "frozen outer resources JSON")
	applianceProfile := fs.String("appliance-profile", "restricted-kvm-v1", "measured outer security profile")
	runtimeSHA256 := fs.String("appliance-runtime-sha256", "", "packaged Go guest binary SHA256")
	appliance := fs.String("vm-appliance-image", "", "digest-pinned worker image")
	builderImage := fs.String("builder-image", "", "legacy digest-pinned builder; empty selects the embedded archive")
	archive := fs.String("builder-archive-sha256", "", "sha256 of the embedded builder OCI archive")
	verifierImage := fs.String("verifier-image", "", "digest-pinned unified verifier image")
	namespace := fs.String("namespace", "", "protected controller namespace")
	installation := fs.String("installation-id", "", "stable administrator UUID")
	image := fs.String("worker-image", "", "digest-pinned fixture worker")
	workerSA := fs.String("worker-service-account", "", "unprivileged worker identity")
	allowed := fs.String("fixture-image", "", "exact anonymous fixture reference")
	storage := fs.String("storage-class", "", "tested storage class")
	keyName := fs.String("credential-revision-key-secret-name", "", "administrator immutable key Secret")
	keyDir := fs.String("key-directory", "/var/run/bootc-key", "controller-only key mount")
	retry := fs.Int("retry-limit", 3, "automatic retries after the initial attempt")
	logLevel := fs.String("log-level", defaultLogLevel, "appliance serial log gate: info or debug")
	resetImage := fs.String("reset-image", "", "digest-pinned output reset worker")
	insecure := fs.Bool("insecure-fixture-registry", false, "allow HTTP to the exact fixture registry")
	defaultSecret := fs.String("source-pull-secret-name", "", "selected controller-namespace registry Secret")
	candidateEnabled := fs.Bool("candidate-enabled", false, "enable new appliance requests with guest manifest sizing")
	blockClass := fs.String("candidate-block-class", "", "Immediate Block output class")
	filesystemClass := fs.String("candidate-filesystem-class", "", "Immediate Filesystem output class")
	blockWFFC := fs.String("candidate-block-wffc-class", "", "isolated Block WFFC derivative; empty disables")
	filesystemWFFC := fs.String("candidate-filesystem-wffc-class", "", "isolated Filesystem WFFC derivative; empty disables")
	scratchClass := fs.String("candidate-scratch-class", "", "request-owned scratch Block class")
	allowedProvisioners := fs.String("candidate-allowed-provisioners", "", "comma-separated CSI provisioner allowlist; empty means any")
	scratchBytes := fs.Int64("candidate-scratch-bytes", storagepolicy.ScratchBytes, "scratch request bytes; exhaustion is checked at runtime, not predicted")
	trustPath := fs.String("trust-bundle", "", "read-only installation CA bundle")
	if err := fs.Parse(args); err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	digest := regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`)
	hash := regexp.MustCompile(`^[a-f0-9]{64}$`)
	if *mode == "vm" || !uuid.MatchString(*installation) || !digest.MatchString(*image) || *namespace == "" || *workerSA == "" || *storage == "" || *keyName == "" || *retry < 0 || !digest.MatchString(*resetImage) || !ValidLogLevel(*logLevel) {
		log.Fatal("UnsupportedConfiguration")
	}
	if _, err := source.Validate(api.BootcImageSpec{Image: *allowed}); *mode == "fixture" && err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	var trustPEM []byte
	if *trustPath != "" {
		bundle, err := os.ReadFile(*trustPath)
		if _, parseErr := source.ParseTrustPEM(bundle); err != nil || parseErr != nil {
			log.Fatal("UnsupportedConfiguration")
		}
		trustPEM = bundle
	}
	if *mode == "appliance" && len(trustPEM) == 0 || *mode == "fixture" && !*insecure && len(trustPEM) == 0 {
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
	p := &provider.Provider{RetryLimit: *retry, ResetImage: *resetImage, Client: client, Store: state.Store{Client: client, Namespace: *namespace, InstallationID: *installation}, WorkerImage: *image, WorkerServiceAccount: *workerSA, StorageClass: *storage, SourcePullSecretName: *defaultSecret, CredentialKey: fingerprintKey, Resolver: resolver, TrustPEM: trustPEM, TrustPath: *trustPath}
	dynamicClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		log.Fatal("UnsupportedConfiguration")
	}
	p.Dynamic = dynamicClient
	guest := source.Resolver{ArbitrarySource: true, TrustPEM: trustPEM}
	p.GuestResolver = &guest
	if *mode == "appliance" {
		if *insecure || !ImagePinsValid(*appliance, *verifierImage) {
			log.Fatal("UnsupportedConfiguration")
		}
		if *builderImage != "" && !ImagePinsValid(*builderImage) || *builderImage == "" && !hash.MatchString(*archive) || *builderImage != "" && *archive != "" {
			log.Fatal("UnsupportedConfiguration")
		}
		if !hash.MatchString(*runtimeSHA256) || *applianceProfile != "restricted-kvm-v1" {
			log.Fatal("UnsupportedConfiguration")
		}
		var allowlist []string
		for _, item := range strings.Split(*allowedProvisioners, ",") {
			if item = strings.TrimSpace(item); item != "" {
				allowlist = append(allowlist, item)
			}
		}
		candidate := &storagepolicy.Options{Enabled: *candidateEnabled, ScratchClassName: *scratchClass, BlockClass: *blockClass, FilesystemClass: *filesystemClass, BlockWFFCClass: *blockWFFC, FilesystemWFFCClass: *filesystemWFFC, AllowedProvisioners: allowlist, ScratchBytes: *scratchBytes}
		if *candidateEnabled {
			lookup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			sc, err := client.StorageV1().StorageClasses().Get(lookup, *scratchClass, metav1.GetOptions{})
			cancel()
			if diagnostic := ConfigureCandidateScratch(candidate, sc, err); diagnostic != "" {
				log.Print(diagnostic)
			}
		}
		p.Candidate = candidate
		resources := state.DefaultApplianceResources()
		if *applianceResources != "" {
			resources = corev1.ResourceRequirements{}
			if json.Unmarshal([]byte(*applianceResources), &resources) != nil || !state.ValidApplianceResources(resources) {
				log.Fatal("UnsupportedConfiguration")
			}
		}
		p.ApplianceConfig = &state.ApplianceInvocation{SecurityProfile: *applianceProfile, Resources: resources, Image: *appliance, BuilderImage: *builderImage, BuilderArchiveSHA256: *archive, VerifierImage: *verifierImage, RuntimeSHA256: *runtimeSHA256, ServiceAccount: *workerSA, DeadlineSeconds: 6600, LogLevel: *logLevel}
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

// PopulationLimiter bounds appliance reconciliation polling because lib v3.2.0 also
// rate-limits an ordinary incomplete callback. It never grants a new conversion
// attempt; the durable retry policy remains authoritative. Fixture mode retains
// the library's default queue.
func PopulationLimiter(mode string) workqueue.TypedRateLimiter[any] {
	if mode != "appliance" {
		return nil
	}
	return workqueue.NewTypedItemExponentialFailureRateLimiter[any](time.Second, 30*time.Second)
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
