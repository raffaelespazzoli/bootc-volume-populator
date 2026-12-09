package state

import (
	corev1 "k8s.io/api/core/v1"
)

// SourceObservation retains readable input without credential material.
type SourceObservation struct {
	State     string `json:"state"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid,omitempty"`
	Image     string `json:"image,omitempty"`
}

type SelectionObservation struct {
	Mode              string  `json:"mode"`
	DefaultSecretName *string `json:"defaultSecretName"`
}

// CredentialObservation records selection outcome without content fingerprints.
type CredentialObservation struct {
	State     string `json:"state"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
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
	// Default: name/namespace/type only. UID/RV are not frozen across re-reads.
	return c.Mode == "default" && c.Namespace != "" && c.Name != "" && c.UID == "" && c.ResourceVersion == "" && oneOf(c.Type, string(corev1.SecretTypeDockerConfigJson), string(corev1.SecretTypeDockercfg))
}

// Valid rejects inconsistent observations rather than trusting partially decoded state.
func (o InputObservation) Valid() bool {
	s, c := o.Source, o.Credential
	if !validTime(o.ObservedAt) || !oneOf(s.State, "present", "missing", "inaccessible", "invalid") || s.Namespace == "" || s.Name == "" || !oneOf(o.Selection.Mode, "default", "anonymous") {
		return false
	}
	if s.State == "present" && (s.UID == "" || s.Image == "") {
		return false
	}
	if o.Selection.DefaultSecretName != nil && *o.Selection.DefaultSecretName == "" {
		return false
	}
	if o.Selection.Mode == "default" && o.Selection.DefaultSecretName == nil {
		return false
	}
	if o.Selection.Mode == "anonymous" && (o.Selection.DefaultSecretName != nil || c.State != "anonymous") {
		return false
	}
	if c.State == "anonymous" {
		return o.Selection.Mode == "anonymous" && c.Namespace == "" && c.Name == ""
	}
	if o.Selection.Mode == "anonymous" || c.Namespace == "" || c.Name == "" {
		return false
	}
	if o.Selection.Mode == "default" && c.Name != *o.Selection.DefaultSecretName {
		return false
	}
	if oneOf(c.State, "missing", "inaccessible") {
		return true
	}
	return oneOf(c.State, "present", "invalid")
}
