package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// GroupVersion identifies the initial namespaced source API.
var GroupVersion = schema.GroupVersion{Group: "bootc-volume-populator.redhat-cop.com", Version: "v1alpha1"}

// BootcImageSpec has only the source image. Registry credentials come from the
// install-default sourcePullSecretName, or anonymous access when that is unset.
type BootcImageSpec struct {
	// +kubebuilder:validation:MinLength=1
	Image string `json:"image"`
}

// BootcImage supplies an image to the volume population framework.
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
type BootcImage struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              BootcImageSpec `json:"spec"`
}

// BootcImageList is a collection of source objects.
// +kubebuilder:object:root=true
type BootcImageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []BootcImage `json:"items"`
}

// AddToScheme registers the source API.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &BootcImage{}, &BootcImageList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}
