package main

import (
	"errors"
	"strings"
	"testing"
	"time"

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

func TestApplianceReconciliationPollIsBoundedWithoutChangingFixtureQueue(t *testing.T) {
	if command.PopulationLimiter("fixture") != nil || command.PopulationLimiter("vm") != nil {
		t.Fatal("fixture and removed vm mode must retain no special queue")
	}
	limiter := command.PopulationLimiter("appliance")
	for n := 0; n < 30; n++ {
		delay := limiter.When("pvc/test/request")
		if delay < time.Second || delay > 30*time.Second || n > 5 && delay != 30*time.Second {
			t.Fatalf("poll %d delay %s", n, delay)
		}
	}
	if delay := limiter.When("pvc/test/other"); delay != time.Second {
		t.Fatalf("unrelated request inherited delay: %s", delay)
	}
	limiter.Forget("pvc/test/request")
	if delay := limiter.When("pvc/test/request"); delay != time.Second {
		t.Fatalf("completed reconciliation retained backoff: %s", delay)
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
