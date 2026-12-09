// Package protocol implements the bounded, versioned worker termination protocol.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// MaxOutcomeBytes keeps outcomes below the minimum supported termination allocation.
const MaxOutcomeBytes = 2048

// ErrInvalid is deliberately safe to include in library-generated events.
var ErrInvalid = errors.New("ResultInvalid")

func invalidOutcome(detail string) (Outcome, error) {
	diag.Note("worker outcome rejected", "detail", detail)
	return Outcome{}, ErrInvalid
}

// Outcome is the v1 worker result. Identity is obtained from Kubernetes, never this message.
type Outcome struct {
	SchemaVersion int    `json:"schemaVersion"`
	Outcome       string `json:"outcome"`
	Stage         string `json:"stage"`
	Category      string `json:"category"`
}

// Decode rejects duplicate keys at every depth, trailing JSON, invalid UTF-8 and unsupported results.
func Decode(data []byte) (Outcome, error) {
	var o Outcome
	if len(data) > MaxOutcomeBytes || !utf8.Valid(data) {
		return invalidOutcome("size or utf8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueValue(d); err != nil {
		if err != ErrInvalid {
			return Outcome{}, diag.Error(err, "worker outcome JSON decode failed")
		}
		return invalidOutcome("duplicate or malformed JSON")
	}
	if _, err := d.Token(); err != io.EOF {
		return invalidOutcome("trailing JSON")
	}
	if err := json.Unmarshal(data, &o); err != nil {
		return invalidOutcome("unmarshal")
	}
	if o.SchemaVersion != 1 {
		return invalidOutcome("schema version")
	}
	if o.Stage != "pulling" && o.Stage != "converting" && o.Stage != "verifying" {
		return invalidOutcome("stage")
	}
	if o.Outcome == "succeeded" && o.Stage == "verifying" && o.Category == "Success" {
		return o, nil
	}
	if o.Outcome != "failed" {
		return invalidOutcome("outcome")
	}
	switch o.Category {
	case "CredentialRejected", "RegistryUnavailable", "UnsupportedConfiguration", "InsufficientCapacity", "StorageUnavailable", "ConversionFailed", "OutputVerificationFailed", "InternalError":
		return o, nil
	}
	return invalidOutcome("category")
}

// Successful requires both a valid success result and a successful process exit.
func Successful(data []byte, exitCode int32) bool {
	o, err := Decode(data)
	return err == nil && exitCode == 0 && o.Outcome == "succeeded"
}

// ValidateJSON rejects ambiguous JSON before decoding trusted structured state.
func ValidateJSON(data []byte, limit int) error {
	if len(data) > limit || !utf8.Valid(data) {
		diag.Note("trusted JSON rejected", "detail", "size or utf8")
		return ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueValue(d); err != nil {
		if err != ErrInvalid {
			return diag.Error(err, "trusted JSON decode failed")
		}
		diag.Note("trusted JSON rejected", "detail", "duplicate or malformed JSON")
		return ErrInvalid
	}
	if _, err := d.Token(); err != io.EOF {
		diag.Note("trusted JSON rejected", "detail", "trailing JSON")
		return ErrInvalid
	}
	return nil
}

func uniqueValue(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return diag.Error(err, "trusted JSON token decode failed")
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return diag.Error(err, "trusted JSON object key decode failed")
			}
			s, ok := key.(string)
			if !ok || seen[s] {
				return ErrInvalid
			}
			seen[s] = true
			if err := uniqueValue(d); err != nil {
				if err != ErrInvalid {
					return diag.Error(err, "trusted JSON nested value decode failed")
				}
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return ErrInvalid
		}
	case '[':
		for d.More() {
			if err := uniqueValue(d); err != nil {
				if err != ErrInvalid {
					return diag.Error(err, "trusted JSON nested value decode failed")
				}
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}
