package provider

// RBAC markers enumerate the controller's permissions. Helm splits namespaced
// mutations into a Role; generated role.yaml is an inventory, not an installation manifest.
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims;persistentvolumes,verbs=get;list;watch;patch;update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch;update
// +kubebuilder:rbac:groups=storage.k8s.io,resources=storageclasses,verbs=get;list;watch
// +kubebuilder:rbac:groups=bootc-volume-populator.redhat-cop.com,resources=bootcimages,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods;persistentvolumeclaims,verbs=create;delete,namespace=controller-namespace
// +kubebuilder:rbac:groups="",resources=pods,verbs=update,namespace=controller-namespace
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;delete,namespace=controller-namespace
// +kubebuilder:rbac:groups=coordination.k8s.io,resources=leases,verbs=get;create;update,namespace=controller-namespace
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;create;delete,namespace=controller-namespace
// +kubebuilder:rbac:groups=kubevirt.io,resources=virtualmachines,verbs=get;list;watch;create;update;delete,namespace=controller-namespace
// +kubebuilder:rbac:groups=kubevirt.io,resources=virtualmachineinstances,verbs=get;list;watch,namespace=controller-namespace
