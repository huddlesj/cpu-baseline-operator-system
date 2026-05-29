package controller

import (
	"context"
	"fmt"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	virtv1alpha1 "gitlab.jk308.com/testgroup/cpu-baseline-operator/api/v1alpha1"
	"gitlab.jk308.com/testgroup/cpu-baseline-operator/pkg/cpumodel"
)

type CpuBaselinePolicyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=virt.jk308.com,resources=cpubaselinepolicies,verbs=get;list;watch
// +kubebuilder:rbac:groups=virt.jk308.com,resources=cpubaselinepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
// +kubebuilder:rbac:groups=hco.kubevirt.io,resources=hyperconvergeds,verbs=get;list;watch;patch;update

func (r *CpuBaselinePolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var policy virtv1alpha1.CpuBaselinePolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	nodeModels, observed, err := r.discoverNodeModels(ctx, policy.Spec.NodeSelector, policy.Spec.AllowNonMigrationLabels)
	now := metav1.NewTime(time.Now())
	status := virtv1alpha1.CpuBaselinePolicyStatus{
		ObservedNodeCount: int32(observed),
		EligibleNodeCount: int32(len(nodeModels)),
		LastReconcileTime: &now,
	}
	if err != nil {
		status.Warnings = []string{err.Error()}
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "DiscoveryFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	selection, err := cpumodel.SelectBaseline(nodeModels, policy.Spec.PreferredModels, policy.Spec.RejectMixedVendors)
	if err != nil {
		status.Warnings = []string{err.Error()}
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "SelectionFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	status.SelectedModel = selection.SelectedModel
	status.CommonModels = selection.CommonModels
	status.Warnings = selection.Warnings

	if policy.Spec.DryRun {
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionTrue, "DryRun", "selected CPU model without patching HyperConverged")
		return ctrl.Result{RequeueAfter: 10 * time.Minute}, r.updateStatus(ctx, &policy, status)
	}

	if err := r.patchHyperConverged(ctx, &policy, selection.SelectedModel); err != nil {
		status.Warnings = append(status.Warnings, err.Error())
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "PatchFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	logger.Info("patched HyperConverged defaultCPUModel", "model", selection.SelectedModel)
	setCondition(&status, policy.Generation, "Ready", metav1.ConditionTrue, "Applied", "patched HyperConverged defaultCPUModel")
	return ctrl.Result{RequeueAfter: 10 * time.Minute}, r.updateStatus(ctx, &policy, status)
}

func (r *CpuBaselinePolicyReconciler) discoverNodeModels(ctx context.Context, selector map[string]string, allowNonMigrationLabels bool) ([]cpumodel.NodeModels, int, error) {
	var nodes corev1.NodeList
	if err := r.List(ctx, &nodes); err != nil {
		return nil, 0, err
	}

	out := make([]cpumodel.NodeModels, 0, len(nodes.Items))
	for _, node := range nodes.Items {
		if !matchesSelector(node.Labels, selector) {
			continue
		}
		models := cpumodel.ModelsFromLabels(node.Labels, allowNonMigrationLabels)
		if len(models) == 0 {
			continue
		}
		out = append(out, cpumodel.NodeModels{
			NodeName: node.Name,
			Models:   models,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NodeName < out[j].NodeName
	})
	return out, len(nodes.Items), nil
}

func (r *CpuBaselinePolicyReconciler) patchHyperConverged(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy, model string) error {
	name := policy.Spec.HyperConvergedName
	if name == "" {
		name = "kubevirt-hyperconverged"
	}
	namespace := policy.Spec.HyperConvergedNamespace
	if namespace == "" {
		namespace = "openshift-cnv"
	}

	hc := &unstructured.Unstructured{}
	hc.SetAPIVersion("hco.kubevirt.io/v1beta1")
	hc.SetKind("HyperConverged")
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, hc); err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("HyperConverged %s/%s not found", namespace, name)
		}
		return err
	}

	patch := client.MergeFrom(hc.DeepCopy())
	if err := unstructured.SetNestedField(hc.Object, model, "spec", "configuration", "defaultCPUModel"); err != nil {
		return err
	}
	return r.Patch(ctx, hc, patch)
}

func (r *CpuBaselinePolicyReconciler) updateStatus(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy, status virtv1alpha1.CpuBaselinePolicyStatus) error {
	patch := client.MergeFrom(policy.DeepCopy())
	policy.Status = status
	return r.Status().Patch(ctx, policy, patch)
}

func (r *CpuBaselinePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&virtv1alpha1.CpuBaselinePolicy{}).
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(r.policiesForNode)).
		Complete(r)
}

func (r *CpuBaselinePolicyReconciler) policiesForNode(ctx context.Context, obj client.Object) []reconcile.Request {
	var policies virtv1alpha1.CpuBaselinePolicyList
	if err := r.List(ctx, &policies); err != nil {
		return nil
	}

	requests := make([]reconcile.Request, 0, len(policies.Items))
	for _, policy := range policies.Items {
		requests = append(requests, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: policy.Name},
		})
	}
	return requests
}

func matchesSelector(labels map[string]string, selector map[string]string) bool {
	for key, value := range selector {
		actual, ok := labels[key]
		if !ok {
			return false
		}
		if value != "" && actual != value {
			return false
		}
	}
	return true
}

func setCondition(status *virtv1alpha1.CpuBaselinePolicyStatus, generation int64, conditionType string, conditionStatus metav1.ConditionStatus, reason string, message string) {
	condition := metav1.Condition{
		Type:               conditionType,
		Status:             conditionStatus,
		ObservedGeneration: generation,
		LastTransitionTime: metav1.Now(),
		Reason:             reason,
		Message:            message,
	}
	status.Conditions = []metav1.Condition{condition}
}
