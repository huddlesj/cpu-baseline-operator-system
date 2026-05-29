package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type CpuBaselinePolicySpec struct {
	Apply                   bool              `json:"apply,omitempty"`
	DryRun                  bool              `json:"dryRun,omitempty"`
	NodeSelector            map[string]string `json:"nodeSelector,omitempty"`
	PreferredModels         []string          `json:"preferredModels,omitempty"`
	SelectionStrategy       string            `json:"selectionStrategy,omitempty"`
	AllowNonMigrationLabels bool              `json:"allowNonMigrationLabels,omitempty"`
	RejectMixedVendors      bool              `json:"rejectMixedVendors,omitempty"`
	HyperConvergedName      string            `json:"hyperConvergedName,omitempty"`
	HyperConvergedNamespace string            `json:"hyperConvergedNamespace,omitempty"`
}

type CpuBaselineNodeStatus struct {
	NodeName        string   `json:"nodeName,omitempty"`
	Vendor          string   `json:"vendor,omitempty"`
	MigrationModels []string `json:"migrationModels,omitempty"`
}

type CpuBaselinePolicyStatus struct {
	SelectedModel     string                  `json:"selectedModel,omitempty"`
	SelectionStrategy string                  `json:"selectionStrategy,omitempty"`
	CommonModels      []string                `json:"commonModels,omitempty"`
	NodeModels        []CpuBaselineNodeStatus `json:"nodeModels,omitempty"`
	ObservedNodeCount int32                   `json:"observedNodeCount,omitempty"`
	EligibleNodeCount int32                   `json:"eligibleNodeCount,omitempty"`
	Applied           bool                    `json:"applied,omitempty"`
	DriftDetected     bool                    `json:"driftDetected,omitempty"`
	Warnings          []string                `json:"warnings,omitempty"`
	LastReconcileTime *metav1.Time            `json:"lastReconcileTime,omitempty"`
	Conditions        []metav1.Condition      `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Selected",type=string,JSONPath=`.status.selectedModel`
// +kubebuilder:printcolumn:name="Apply",type=boolean,JSONPath=`.spec.apply`
// +kubebuilder:printcolumn:name="DryRun",type=boolean,JSONPath=`.spec.dryRun`
type CpuBaselinePolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CpuBaselinePolicySpec   `json:"spec,omitempty"`
	Status CpuBaselinePolicyStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type CpuBaselinePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CpuBaselinePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&CpuBaselinePolicy{}, &CpuBaselinePolicyList{})
}
