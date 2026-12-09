// Package state implements controller-owned request records and conflict-checked transitions.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// Prefix is shared by public projections and protected-resource discovery metadata.
const Prefix = "bootc-volume-populator.redhat-cop.com/"

// ErrRecovery means no new budget, writer or handoff may be authorized.
var ErrRecovery = errors.New("StateRecoveryRequired")

// loggedRecovery records operator-visible recovery without an underlying error value.
func loggedRecovery(detail string) error {
	diag.Note("state recovery required", "detail", detail)
	return ErrRecovery
}

// recovery annotates ErrRecovery for controller logs while remaining errors.Is-compatible.
func recovery(reason string) error {
	diag.Note("state recovery required", "reason", reason)
	return fmt.Errorf("%s: %w", reason, ErrRecovery)
}

var (
	imageDigestRef = regexp.MustCompile(`^.+@sha256:[0-9a-f]{64}$`)
	imageTagRef    = regexp.MustCompile(`^[^@\s]+/[^@\s]+:[A-Za-z0-9._-]{1,128}$`)
)

// validWorkerImage accepts digest pins or repository tags (alwaysPull deployments).
func validWorkerImage(image string) bool {
	return imageDigestRef.MatchString(image) || imageTagRef.MatchString(image)
}

// Identity binds an object by immutable UID as well as its namespaced address.
type Identity struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid"`
}

// PVIdentity identifies the library-owned populated volume.
type PVIdentity struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// Prime retains the original prime identity after the library deletes the object.
type Prime struct {
	Identity
	PV *PVIdentity `json:"pv,omitempty"`
}

// Cycle snapshots the retry limit and durable eligibility for one input cycle.
type Cycle struct {
	Number          int    `json:"number"`
	AttemptsStarted int    `json:"attemptsStarted"`
	RetryLimit      int    `json:"retryLimit"`
	Terminal        bool   `json:"terminal"`
	NextRetryAt     string `json:"nextRetryAt,omitempty"`
}

// Credential records selection without material. Material is never stored in this record.
type Credential struct {
	Mode            string `json:"mode"`
	Namespace       string `json:"namespace,omitempty"`
	Name            string `json:"name,omitempty"`
	UID             string `json:"uid,omitempty"`
	ResourceVersion string `json:"resourceVersion,omitempty"`
	Type            string `json:"type,omitempty"`
}

// Input is frozen after preflight.
type Input struct {
	Source         Identity   `json:"source"`
	Image          string     `json:"image"`
	ResolvedDigest string     `json:"resolvedDigest,omitempty"`
	Credential     Credential `json:"credential"`
}

// Attempt binds a single durable reservation and its actual provider resources.
// Invocation is an optional internal v1 extension frozen before resource creation.
type Invocation struct {
	StopVersion      int    `json:"stopVersion,omitempty"`
	Image            string `json:"image"`
	ServiceAccount   string `json:"serviceAccount"`
	StorageClass     string `json:"storageClass"`
	InsecureRegistry bool   `json:"insecureRegistry,omitempty"`
	TrustSHA256      string `json:"trustSHA256,omitempty"`
	RunID            string `json:"runId,omitempty"`
	OutputMode       string `json:"outputMode,omitempty"` // filesystem|block for converter workers
	WorkerMode       string `json:"workerMode,omitempty"` // fixture|converter
}

type Attempt struct {
	StopRequestedAt  string      `json:"stopRequestedAt,omitempty"`
	WritersStoppedAt string      `json:"writersStoppedAt,omitempty"`
	Invocation       *Invocation `json:"invocation,omitempty"`
	TrustBundle      *Identity   `json:"trustBundle,omitempty"`
	Sequence         int         `json:"sequence"`
	Ordinal          int         `json:"ordinal"`
	State            string      `json:"state"`
	StartedAt        string      `json:"startedAt"`
	Worker           *Identity   `json:"worker,omitempty"`
	Scratch          *Identity   `json:"scratch,omitempty"`
}

// Result is persisted before handoff or successful-worker deletion.
type Result struct {
	AttemptSequence int        `json:"attemptSequence"`
	WorkerUID       string     `json:"workerUid"`
	SourceUID       string     `json:"sourceUid"`
	ResolvedDigest  string     `json:"resolvedDigest"`
	PrimeUID        string     `json:"primeUid"`
	PV              PVIdentity `json:"pv"`
	Verified        bool       `json:"verified"`
	Outcome         string     `json:"outcome"`
	Stage           string     `json:"stage"`
	Category        string     `json:"category"`
	ObservedAt      string     `json:"observedAt"`
}

// Failure preserves the primary error independently of cleanup.
type Failure struct {
	Category   string `json:"category,omitempty"`
	Stage      string `json:"stage"`
	Reason     string `json:"reason"`
	RetryClass string `json:"retryClass"`
	ObservedAt string `json:"observedAt"`
}

// Cleanup distinguishes retained obligations from completed deletion.
type Cleanup struct {
	Worker      string `json:"worker"`
	Credentials string `json:"credentials"`
	Scratch     string `json:"scratch"`
	Prime       string `json:"prime"`
	Finalizer   string `json:"finalizer"`
}

// Record retains runtime-specific contracts with an optional versioned retry extension.
type Record struct {
	CleanupDiagnostic   *CleanupDiagnostic `json:"cleanupDiagnostic,omitempty"`
	Retry               *Retry             `json:"retry,omitempty"`
	SchemaVersion       int                `json:"schemaVersion"`
	InstallationID      string             `json:"installationId"`
	Request             Identity           `json:"request"`
	Prime               Prime              `json:"prime"`
	Revision            int                `json:"revision"`
	Phase               string             `json:"phase"`
	Stage               string             `json:"stage"`
	Reason              string             `json:"reason"`
	Cycle               Cycle              `json:"cycle"`
	NextAttemptSequence int                `json:"nextAttemptSequence"`
	Input               *Input             `json:"input,omitempty"`
	Attempt             *Attempt           `json:"attempt,omitempty"`
	Result              *Result            `json:"result,omitempty"`
	Failure             *Failure           `json:"failure,omitempty"`
	Cleanup             Cleanup            `json:"cleanup"`
	InputObservation    *InputObservation  `json:"inputObservation,omitempty"`
}

// Name is the contract's deterministic role-prefixed object name.
func Name(role, installation, namespace, uid string, sequence int) string {
	key := installation + "\x00" + namespace + "\x00" + uid
	if sequence > 0 {
		key += fmt.Sprintf("\x00%d", sequence)
	}
	sum := sha256.Sum256([]byte(key))
	return role + "-" + hex.EncodeToString(sum[:])[:40]
}

// New creates uncharged admission state; the prime witness must precede Reserve.
func New(installation string, request Identity, prime Identity) Record {
	return Record{SchemaVersion: 1, InstallationID: installation, Request: request, Prime: Prime{Identity: prime}, Phase: "pending", Stage: "preflight", Reason: "Pending", Cycle: Cycle{Number: 1}, NextAttemptSequence: 1, Cleanup: Cleanup{Worker: "not-created", Credentials: "not-created", Scratch: "not-created", Prime: "pending", Finalizer: "pending"}}
}

// Reserve charges exactly once; a restart reuses the existing reservation.
func (r *Record) Reserve() error { return r.ReserveAt(time.Now()) }

// ReserveAt permits deterministic clock testing of durable reservations.
func (r *Record) ReserveAt(now time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Attempt != nil {
		return nil
	}
	if r.Cycle.Terminal || r.Cycle.AttemptsStarted != 0 || r.NextAttemptSequence != 1 {
		return loggedRecovery("invalid record")
	}
	r.Attempt = &Attempt{Sequence: r.NextAttemptSequence, Ordinal: 1, State: "reserved", StartedAt: now.UTC().Format(time.RFC3339Nano)}
	r.NextAttemptSequence++
	r.Cycle.AttemptsStarted++
	r.Phase = "in-progress"
	r.Reason = "Pending"
	r.Stage = "preflight"
	return nil
}

// Fail retains the stopped budget and library obligations; unsupported reopening fails closed.
func (r *Record) Fail(reason string) { r.FailAt(reason, time.Now()) }

// Validate rejects records that this restricted tracer cannot safely interpret.
func (r Record) Validate() error {
	if err := r.validateRetry(); err != nil {
		return err
	}
	// Schema 2 (KubeVirt VM) and 3 (appliance) are retired; fail closed.
	if r.SchemaVersion != 1 || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(r.InstallationID) || !validID(r.Request) || !validID(r.Prime.Identity) || r.Revision < 0 || r.Cycle.AttemptsStarted < 0 {
		return loggedRecovery("invalid record")
	}
	if !oneOf(r.Phase, "pending", "in-progress", "failed", "succeeded") || !oneOf(r.Stage, "preflight", "provisioning", "scheduling", "pulling", "converting", "verifying", "binding", "cleanup", "complete") || !oneOf(r.Reason, "Pending", "Provisioning", "Scheduling", "Pulling", "Converting", "Verifying", "Binding", "Succeeded", "InvalidSource", "CredentialUnavailable", "CredentialRejected", "UnsupportedConfiguration", "InsufficientCapacity", "RegistryUnavailable", "StorageUnavailable", "WorkerInterrupted", "ConversionFailed", "OutputVerificationFailed", "RetryExhausted", "RetryScheduled", "ResultInvalid", "StateRecoveryRequired", "CleanupPending", "CleanupRequired") {
		return loggedRecovery("invalid record")
	}
	for _, s := range []string{r.Cleanup.Worker, r.Cleanup.Credentials, r.Cleanup.Scratch, r.Cleanup.Prime, r.Cleanup.Finalizer} {
		if !oneOf(s, "not-created", "pending", "complete", "retained") {
			return loggedRecovery("invalid record")
		}
	}
	if err := r.validateCleanupDiagnostic(); err != nil {
		return err
	}
	if r.Attempt == nil {
		if r.Cycle.AttemptsStarted != 0 || r.NextAttemptSequence != 1 || r.Input != nil || r.Result != nil {
			return loggedRecovery("invalid record")
		}
	} else {
		a := r.Attempt
		if a.StopRequestedAt != "" && !validTime(a.StopRequestedAt) || a.WritersStoppedAt != "" && !validTime(a.WritersStoppedAt) || a.Invocation != nil && a.Invocation.StopVersion != 0 && a.Invocation.StopVersion != 1 {
			return loggedRecovery("invalid record")
		}
		if a.Invocation != nil && (!validWorkerImage(a.Invocation.Image) || a.Invocation.ServiceAccount == "" || a.Invocation.StorageClass == "") {
			return recovery("invalid worker invocation image or identity")
		}
		if a.Invocation != nil && a.Invocation.RunID != "" && !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(a.Invocation.RunID) {
			return loggedRecovery("invalid record")
		}
		if a.Invocation != nil && a.Invocation.OutputMode != "" && a.Invocation.OutputMode != "filesystem" && a.Invocation.OutputMode != "block" {
			return loggedRecovery("invalid record")
		}
		if a.Invocation != nil && a.Invocation.WorkerMode != "" && a.Invocation.WorkerMode != "fixture" && a.Invocation.WorkerMode != "converter" {
			return loggedRecovery("invalid record")
		}
		if a.Sequence < 1 || a.Ordinal < 1 || r.NextAttemptSequence != a.Sequence+1 || r.Cycle.AttemptsStarted != a.Ordinal || !oneOf(a.State, "reserved", "running", "verified", "failed") || !validTime(a.StartedAt) {
			return loggedRecovery("invalid record")
		}
		if a.Worker != nil && !validID(*a.Worker) || a.Scratch != nil && !validID(*a.Scratch) || a.TrustBundle != nil && (!validID(*a.TrustBundle) || a.TrustBundle.Namespace != r.Prime.Namespace) {
			return loggedRecovery("invalid record")
		}
		if a.Invocation != nil && a.Invocation.TrustSHA256 != "" && !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(a.Invocation.TrustSHA256) {
			return loggedRecovery("invalid record")
		}
		if a.State == "running" && (a.Worker == nil || a.Scratch == nil || r.Input == nil) {
			return loggedRecovery("invalid record")
		}
	}
	if r.Input != nil && (!validID(r.Input.Source) || !validCredential(r.Input.Credential) || !strings.Contains(r.Input.ResolvedDigest, "@sha256:")) {
		return loggedRecovery("invalid record")
	}
	if r.InputObservation != nil && !r.InputObservation.Valid() {
		return loggedRecovery("invalid record")
	}
	if r.Input != nil && r.Input.Credential.Mode == "default" && r.Input.Credential.Namespace != r.Prime.Namespace {
		return loggedRecovery("invalid record")
	}
	if r.Input != nil && r.Input.Credential.Mode != "anonymous" && r.InputObservation == nil {
		return loggedRecovery("invalid record")
	}
	if r.Input != nil && r.InputObservation != nil {
		o := r.InputObservation
		c := r.Input.Credential
		if o.Source.State != "present" || o.Source.UID != r.Input.Source.UID || o.Source.Namespace != r.Input.Source.Namespace || o.Source.Name != r.Input.Source.Name || o.Source.Image != r.Input.Image || o.Selection.Mode != c.Mode {
			return loggedRecovery("invalid record")
		}
		if c.Mode != "anonymous" && (o.Credential.State != "present" || o.Credential.Namespace != c.Namespace || o.Credential.Name != c.Name) {
			return loggedRecovery("invalid record")
		}
	}
	if r.Result != nil {
		v := r.Result
		if r.Attempt == nil || r.Attempt.Worker == nil || r.Input == nil || r.Prime.PV == nil || r.Attempt.State != "verified" || v.AttemptSequence != r.Attempt.Sequence || v.WorkerUID != r.Attempt.Worker.UID || v.SourceUID != r.Input.Source.UID || v.ResolvedDigest != r.Input.ResolvedDigest || v.PrimeUID != r.Prime.UID || v.PV != *r.Prime.PV || v.PV.Name == "" || v.PV.UID == "" || !v.Verified || v.Outcome != "succeeded" || v.Stage != "verifying" || v.Category != "Success" || !validTime(v.ObservedAt) {
			return loggedRecovery("invalid record")
		}
	}
	if r.Phase == "succeeded" && (r.Result == nil || r.Stage != "complete" || r.Reason != "Succeeded" || !r.Cycle.Terminal) {
		return loggedRecovery("invalid record")
	}
	if r.Phase == "failed" && !r.Cycle.Terminal {
		return loggedRecovery("invalid record")
	}
	return nil
}
func validID(i Identity) bool { return i.Namespace != "" && i.Name != "" && i.UID != "" }
func validTime(s string) bool {
	_, err := time.Parse(time.RFC3339, s)
	return err == nil && strings.HasSuffix(s, "Z")
}
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

// Decode does not silently discard unsupported optional state that could reset budgets.
func Decode(data []byte) (Record, error) {
	var r Record
	if protocol.ValidateJSON(data, 65536) != nil {
		return r, loggedRecovery("invalid record decode")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return r, loggedRecovery("invalid record decode")
	}
	for _, key := range []string{"schemaVersion", "installationId", "request", "prime", "revision", "phase", "stage", "reason", "cycle", "nextAttemptSequence", "cleanup"} {
		if _, ok := fields[key]; !ok {
			return r, loggedRecovery("invalid record decode")
		}
	}

	if raw, ok := fields["inputObservation"]; ok {
		var observation map[string]json.RawMessage
		if json.Unmarshal(raw, &observation) != nil || !requiredFields(observation, "source", "selection", "credential", "observedAt") {
			return r, loggedRecovery("invalid record decode")
		}
		for part, required := range map[string][]string{"source": {"state", "namespace", "name"}, "selection": {"mode", "defaultSecretName"}, "credential": {"state"}} {
			var object map[string]json.RawMessage
			if json.Unmarshal(observation[part], &object) != nil {
				return r, loggedRecovery("invalid record decode")
			}
			for _, key := range required {
				if _, ok := object[key]; !ok {
					return r, loggedRecovery("invalid record decode")
				}
			}
		}
	}
	var cycle map[string]json.RawMessage
	if json.Unmarshal(fields["cycle"], &cycle) != nil {
		return r, loggedRecovery("invalid record decode")
	}
	for _, k := range []string{"number", "attemptsStarted", "retryLimit", "terminal"} {
		if v, ok := cycle[k]; !ok || string(v) == "null" {
			return r, loggedRecovery("invalid record decode")
		}
	}
	if json.Unmarshal(data, &r) != nil {
		return r, loggedRecovery("invalid record decode")
	}
	// Retired appliance/VM attempt or result slots fail closed.
	if attempt, ok := fields["attempt"]; ok {
		var attemptFields map[string]json.RawMessage
		if json.Unmarshal(attempt, &attemptFields) != nil {
			return r, loggedRecovery("invalid record decode")
		}
		if _, has := attemptFields["appliance"]; has {
			return r, loggedRecovery("invalid record decode")
		}
		if _, has := attemptFields["vm"]; has {
			return r, loggedRecovery("invalid record decode")
		}
	}
	if result, ok := fields["result"]; ok {
		var resultFields map[string]json.RawMessage
		if json.Unmarshal(result, &resultFields) != nil {
			return r, loggedRecovery("invalid record decode")
		}
		if _, has := resultFields["appliance"]; has {
			return r, loggedRecovery("invalid record decode")
		}
		if _, has := resultFields["vm"]; has {
			return r, loggedRecovery("invalid record decode")
		}
	}
	if r.SchemaVersion == 2 || r.SchemaVersion == 3 {
		return r, loggedRecovery("invalid record decode")
	}
	if r.Retry != nil {
		normalized, _ := json.Marshal(r)
		var originalShape, normalizedShape any
		if json.Unmarshal(data, &originalShape) != nil || json.Unmarshal(normalized, &normalizedShape) != nil || !sameJSONShape(originalShape, normalizedShape) {
			return r, loggedRecovery("invalid record decode")
		}
	}
	return r, r.Validate()
}

func requiredFields(fields map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || string(value) == "null" {
			return false
		}
	}
	return true
}
