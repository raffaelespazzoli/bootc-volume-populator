package appliance

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/distribution/reference"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

var uuidPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func validDigest(value string) bool {
	parsed, e := reference.ParseNormalizedNamed(value)
	if e != nil || parsed.String() != value || !strings.Contains(value, "/") {
		return false
	}
	canonical, ok := parsed.(reference.Canonical)
	if !ok || canonical.Digest().Algorithm().String() != "sha256" {
		return false
	}
	if _, tagged := parsed.(reference.NamedTagged); tagged {
		return false
	}
	return true
}

// Config is data only; no executable, arbitrary path or guest command is supplied.
// The launcher fills WorkerUID from its downward API before guest delivery.
type Config struct {
	SchemaVersion   int    `json:"schemaVersion"`
	InvocationID    string `json:"invocationId"`
	RequestUID      string `json:"requestUid"`
	WorkerUID       string `json:"workerUid"`
	AttemptSequence int    `json:"attemptSequence"`
	SourceDigest    string `json:"sourceDigest"`
	BuilderImage    string `json:"builderImage"`
	RuntimeSHA256   string `json:"runtimeSHA256"`
	RequestedBytes  int64  `json:"requestedBytes"`
	ScratchBytes    int64  `json:"scratchBytes"`
	DeadlineSeconds int    `json:"deadlineSeconds"`
	CredentialMode  string `json:"credentialMode"`
	CredentialType  string `json:"credentialType"`
	OutputMode      string `json:"outputMode"`
}

// DecodeConfig requires the exact closed v3 configuration contract.
func DecodeConfig(data []byte, guest bool) (Config, error) {
	var cfg Config
	if protocol.ValidateJSON(data, 8192) != nil {
		return cfg, ErrPlan
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return cfg, ErrPlan
	}
	required := []string{"schemaVersion", "invocationId", "requestUid", "workerUid", "attemptSequence", "sourceDigest", "builderImage", "runtimeSHA256", "requestedBytes", "scratchBytes", "deadlineSeconds", "credentialMode", "credentialType", "outputMode"}
	if len(fields) != len(required) {
		return cfg, ErrPlan
	}
	for _, key := range required {
		if raw, ok := fields[key]; !ok || bytes.Equal(raw, []byte("null")) {
			return cfg, ErrPlan
		}
	}
	if json.Unmarshal(data, &cfg) != nil || cfg.SchemaVersion != 3 || !uuidPattern.MatchString(cfg.InvocationID) || !uuidPattern.MatchString(cfg.RequestUID) || (guest || cfg.WorkerUID != "") && !uuidPattern.MatchString(cfg.WorkerUID) || cfg.AttemptSequence < 1 || !validDigest(cfg.SourceDigest) || !validDigest(cfg.BuilderImage) || !hashPattern.MatchString(cfg.RuntimeSHA256) || cfg.RequestedBytes <= 0 || cfg.RequestedBytes%512 != 0 || cfg.ScratchBytes < 1048576+34*512 || cfg.ScratchBytes%512 != 0 || cfg.DeadlineSeconds < 1 || cfg.DeadlineSeconds > 86400 || (cfg.OutputMode != "Block" && cfg.OutputMode != "Filesystem") {
		return Config{}, ErrPlan
	}
	if cfg.CredentialMode == "anonymous" {
		if cfg.CredentialType != "" {
			return Config{}, ErrPlan
		}
	} else if (cfg.CredentialMode != "default" && cfg.CredentialMode != "explicit") || (cfg.CredentialType != "kubernetes.io/dockerconfigjson" && cfg.CredentialType != "kubernetes.io/dockercfg") {
		return Config{}, ErrPlan
	}
	return cfg, nil
}

// Expectation is the immutable identity portion used by independent verification.
func (c Config) Expectation() protocol.ApplianceExpectation {
	return protocol.ApplianceExpectation{InvocationID: c.InvocationID, RequestUID: c.RequestUID, WorkerUID: c.WorkerUID, AttemptSequence: c.AttemptSequence, SourceDigest: c.SourceDigest, RuntimeSHA256: c.RuntimeSHA256, RequestedBytes: c.RequestedBytes}
}
