package state

import (
	"regexp"

	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	corev1 "k8s.io/api/core/v1"
)

// SourceObservation retains readable input without credential material.
type SourceObservation struct {
	State          string  `json:"state"`
	Namespace      string  `json:"namespace"`
	Name           string  `json:"name"`
	UID            string  `json:"uid,omitempty"`
	Image          string  `json:"image,omitempty"`
	PullSecretName *string `json:"pullSecretName"`
}
type SelectionObservation struct {
	Mode              string  `json:"mode"`
	DefaultSecretName *string `json:"defaultSecretName"`
}
type CredentialObservation struct {
	State               string `json:"state"`
	Namespace           string `json:"namespace,omitempty"`
	Name                string `json:"name,omitempty"`
	UID                 string `json:"uid,omitempty"`
	ResourceVersion     string `json:"resourceVersion,omitempty"`
	FingerprintKeyID    string `json:"fingerprintKeyId,omitempty"`
	FingerprintKeyCheck string `json:"fingerprintKeyCheck,omitempty"`
	ChangeToken         string `json:"changeToken,omitempty"`
}
type InputObservation struct {
	Source     SourceObservation     `json:"source"`
	Selection  SelectionObservation  `json:"selection"`
	Credential CredentialObservation `json:"credential"`
	ObservedAt string                `json:"observedAt"`
}

func validCredential(c Credential) bool {
	if c.Mode == "anonymous" {
		return c.Namespace == "" && c.Name == "" && c.UID == "" && c.ResourceVersion == "" && c.Type == ""
	}
	return oneOf(c.Mode, "explicit", "default") && c.Namespace != "" && c.Name != "" && c.UID != "" && c.ResourceVersion != "" && oneOf(c.Type, string(corev1.SecretTypeDockerConfigJson), string(corev1.SecretTypeDockercfg))
}

// Valid rejects inconsistent observations rather than trusting partially decoded state.
func (o InputObservation) Valid() bool {
	s, c := o.Source, o.Credential
	if !validTime(o.ObservedAt) || !oneOf(s.State, "present", "missing", "inaccessible", "invalid") || s.Namespace == "" || s.Name == "" || !oneOf(o.Selection.Mode, "explicit", "default", "anonymous") {
		return false
	}
	if s.State == "present" && (s.UID == "" || s.Image == "") {
		return false
	}
	if o.Selection.DefaultSecretName != nil && *o.Selection.DefaultSecretName == "" {
		return false
	}
	if o.Selection.Mode == "explicit" && (s.PullSecretName == nil || *s.PullSecretName == "") {
		return false
	}
	if o.Selection.Mode == "default" && (o.Selection.DefaultSecretName == nil || s.PullSecretName != nil) {
		return false
	}
	if o.Selection.Mode == "anonymous" && (o.Selection.DefaultSecretName != nil || s.PullSecretName != nil || c.State != "anonymous") {
		return false
	}
	if c.State == "anonymous" {
		return o.Selection.Mode == "anonymous" && c.Namespace == "" && c.Name == "" && c.UID == "" && c.ResourceVersion == "" && c.FingerprintKeyID == "" && c.FingerprintKeyCheck == "" && c.ChangeToken == ""
	}
	if o.Selection.Mode == "anonymous" || c.Namespace == "" || c.Name == "" {
		return false
	}
	if o.Selection.Mode == "explicit" && (c.Namespace != s.Namespace || c.Name != *s.PullSecretName) {
		return false
	}
	if o.Selection.Mode == "default" && c.Name != *o.Selection.DefaultSecretName {
		return false
	}
	if oneOf(c.State, "missing", "inaccessible") {
		return c.UID == "" && c.ResourceVersion == "" && c.FingerprintKeyID == "" && c.FingerprintKeyCheck == "" && c.ChangeToken == ""
	}
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	return oneOf(c.State, "present", "invalid") && c.UID != "" && c.ResourceVersion != "" && regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(c.FingerprintKeyID) && hex.MatchString(c.FingerprintKeyCheck) && hex.MatchString(c.ChangeToken)
}

// CheckKey prevents key replacement, even with a reused keyId, from changing trusted state.
func (o InputObservation) CheckKey(k credentials.Key) error {
	if k.Validate() != nil {
		return ErrRecovery
	}
	if o.Credential.FingerprintKeyID != "" && (o.Credential.FingerprintKeyID != k.ID || o.Credential.FingerprintKeyCheck != k.Check()) {
		return ErrRecovery
	}
	return nil
}
