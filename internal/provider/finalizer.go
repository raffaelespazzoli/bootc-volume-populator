package provider

import (
	"github.com/redhat-cop/bootc-volume-populator/internal/worker"
	corev1 "k8s.io/api/core/v1"
)

func hasWriterFinalizer(pod *corev1.Pod) bool {
	for _, f := range pod.Finalizers {
		if f == worker.WriterFinalizer {
			return true
		}
	}
	return false
}
