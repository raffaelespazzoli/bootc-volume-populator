package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/command"
	storagepolicy "github.com/redhat-cop/bootc-volume-populator/internal/storage"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestImagePinsRejectUnsupportedRegistryBeforeReconciliation(t *testing.T) {
	valid := "quay.io/example/worker@sha256:" + strings.Repeat("a", 64)
	if !command.ImagePinsValid(valid, valid) {
		t.Fatal("accepted Quay pins rejected")
	}
	for _, invalid := range []string{
		"docker.io/example/worker@sha256:" + strings.Repeat("a", 64),
		"quay.io/example/worker:latest", "", "quay.io/example/worker@sha256:" + strings.Repeat("A", 64),
		"quay.io/example/worker @sha256:" + strings.Repeat("a", 64),
	} {
		if command.ImagePinsValid(valid, invalid) || command.ImagePinsValid(invalid, valid) {
			t.Fatalf("accepted unsupported pin %q", invalid)
		}
	}
}

func TestPopulationLimiterUnusedForFixtureAndRetiredModes(t *testing.T) {
	for _, mode := range []string{"fixture", "converter", "appliance", "vm"} {
		if command.PopulationLimiter(mode) != nil {
			t.Fatalf("mode %q must not install a special queue", mode)
		}
	}
}

func TestCandidateScratchStartupFailureDisablesAdmission(t *testing.T) {
	immediate := storagev1.VolumeBindingImmediate
	valid := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "scratch-class", UID: "frozen"}, VolumeBindingMode: &immediate, Provisioner: "csi.example.io"}
	for _, tc := range []struct {
		sc   *storagev1.StorageClass
		err  error
		want string
	}{
		{valid, nil, ""}, {nil, errors.New("sensitive API error"), "CandidateAdmissionDisabled: StorageUnavailable"},
		{nil, nil, "CandidateAdmissionDisabled: UnsupportedConfiguration"}, {&storagev1.StorageClass{}, nil, "CandidateAdmissionDisabled: UnsupportedConfiguration"},
	} {
		candidate := &storagepolicy.Options{Enabled: true, ScratchClassName: "scratch-class"}
		if got := command.ConfigureCandidateScratch(candidate, tc.sc, tc.err); got != tc.want {
			t.Fatalf("diagnostic %q", got)
		}
		if tc.want != "" && (candidate.Enabled || candidate.ScratchClassUID != "") {
			t.Fatal("new admission enabled")
		}
		if tc.want == "" && candidate.ScratchClassUID != "frozen" {
			t.Fatal("identity not frozen")
		}
	}
	candidate := &storagepolicy.Options{Enabled: true, ScratchClassName: "scratch-class", AllowedProvisioners: []string{"csi.allowed.io"}}
	if got := command.ConfigureCandidateScratch(candidate, valid, nil); got != "CandidateAdmissionDisabled: UnsupportedConfiguration" || candidate.Enabled {
		t.Fatal("disallowed provisioner accepted")
	}
}
