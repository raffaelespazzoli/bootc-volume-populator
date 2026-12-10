package framework

import "fmt"

// PhaseAnnotation is the original-PVC phase projection.
const PhaseAnnotation = "bootc-volume-populator.redhat-cop.com/phase"

// PhaseReached reports whether the projected phase equals expected. Waiting for
// success fails fast on a terminal failure; other mismatches keep waiting so a
// forged projection can be observed being repaired.
func PhaseReached(annotations map[string]string, expected string) (bool, error) {
	actual := annotations[PhaseAnnotation]
	if actual == expected {
		return true, nil
	}
	if expected == "succeeded" && actual == "failed" {
		return false, fmt.Errorf("reached terminal phase failed instead of succeeded")
	}
	return false, nil
}
