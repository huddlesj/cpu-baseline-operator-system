package controller

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	virtv1alpha1 "github.com/redhat/cpu-baseline-operator/api/v1alpha1"
	"github.com/redhat/cpu-baseline-operator/pkg/cpumodel"
)

type CpuBaselinePolicyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=virt.redhat.com,resources=cpubaselinepolicies,verbs=get;list;watch
// +kubebuilder:rbac:groups=virt.redhat.com,resources=cpubaselinepolicies/status,verbs=get;update;patch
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
		NodeModels:        nodeStatusFromModels(nodeModels),
		SelectionStrategy: cpumodel.NormalizeStrategy(policy.Spec.SelectionStrategy),
		LastReconcileTime: &now,
	}
	if err != nil {
		status.Warnings = []string{err.Error()}
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "DiscoveryFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	selection, err := cpumodel.SelectBaseline(nodeModels, policy.Spec.PreferredModels, policy.Spec.SelectionStrategy, policy.Spec.RejectMixedVendors)
	if err != nil {
		status.Warnings = []string{err.Error()}
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "SelectionFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	status.SelectedModel = selection.SelectedModel
	status.CommonModels = selection.CommonModels
	status.Warnings = selection.Warnings

	if policy.Spec.DryRun || !policy.Spec.Apply {
		status.DriftDetected = r.hyperConvergedDriftDetected(ctx, &policy, selection.SelectedModel)
		reason := "ApplyDisabled"
		message := "selected CPU model without patching HyperConverged; set spec.apply=true to apply"
		if policy.Spec.DryRun {
			reason = "DryRun"
			message = "selected CPU model without patching HyperConverged"
		}
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionTrue, reason, message)
		return ctrl.Result{RequeueAfter: 10 * time.Minute}, r.updateStatus(ctx, &policy, status)
	}

	patched, err := r.patchHyperConverged(ctx, &policy, selection.SelectedModel)
	if err != nil {
		status.Warnings = append(status.Warnings, err.Error())
		setCondition(&status, policy.Generation, "Ready", metav1.ConditionFalse, "PatchFailed", err.Error())
		_ = r.updateStatus(ctx, &policy, status)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	if patched {
		logger.Info("patched HyperConverged defaultCPUModel", "model", selection.SelectedModel)
	} else {
		logger.Info("HyperConverged defaultCPUModel already matches selected model", "model", selection.SelectedModel)
	}
	status.Applied = true
	status.DriftDetected = false
	setCondition(&status, policy.Generation, "Ready", metav1.ConditionTrue, "Applied", "HyperConverged defaultCPUModel matches selected model")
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
			Vendor:   cpumodel.VendorFromLabels(node.Labels),
			Models:   models,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NodeName < out[j].NodeName
	})
	return out, len(nodes.Items), nil
}

func (r *CpuBaselinePolicyReconciler) patchHyperConverged(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy, model string) (bool, error) {
	hc, err := r.getHyperConverged(ctx, policy)
	if err != nil {
		if apierrors.IsNotFound(err) {
			namespace, name := hyperConvergedNamespacedName(policy)
			return false, fmt.Errorf("HyperConverged %s/%s not found", namespace, name)
		}
		return false, err
	}

	currentModel, _, _ := unstructured.NestedString(hc.Object, "spec", "configuration", "defaultCPUModel")
	if currentModel == model {
		return false, nil
	}

	patch := client.MergeFrom(hc.DeepCopy())
	if err := unstructured.SetNestedField(hc.Object, model, "spec", "configuration", "defaultCPUModel"); err != nil {
		return false, err
	}
	return true, r.Patch(ctx, hc, patch)
}

func (r *CpuBaselinePolicyReconciler) hyperConvergedDriftDetected(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy, selectedModel string) bool {
	hc, err := r.getHyperConverged(ctx, policy)
	if err != nil {
		return false
	}
	currentModel, _, _ := unstructured.NestedString(hc.Object, "spec", "configuration", "defaultCPUModel")
	return currentModel != "" && currentModel != selectedModel
}

func (r *CpuBaselinePolicyReconciler) getHyperConverged(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy) (*unstructured.Unstructured, error) {
	namespace, name := hyperConvergedNamespacedName(policy)
	hc := hyperConvergedObject()
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, hc); err != nil {
		return nil, err
	}
	return hc, nil
}

func hyperConvergedNamespacedName(policy *virtv1alpha1.CpuBaselinePolicy) (string, string) {
	name := policy.Spec.HyperConvergedName
	if name == "" {
		name = "kubevirt-hyperconverged"
	}
	namespace := policy.Spec.HyperConvergedNamespace
	if namespace == "" {
		namespace = "openshift-cnv"
	}
	return namespace, name
}

func hyperConvergedObject() *unstructured.Unstructured {
	hc := &unstructured.Unstructured{}
	hc.SetAPIVersion("hco.kubevirt.io/v1beta1")
	hc.SetKind("HyperConverged")
	return hc
}

func (r *CpuBaselinePolicyReconciler) updateStatus(ctx context.Context, policy *virtv1alpha1.CpuBaselinePolicy, status virtv1alpha1.CpuBaselinePolicyStatus) error {
	patch := client.MergeFrom(policy.DeepCopy())
	policy.Status = status
	return r.Status().Patch(ctx, policy, patch)
}

func (r *CpuBaselinePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&virtv1alpha1.CpuBaselinePolicy{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(r.policiesForNode), builder.WithPredicates(cpuLabelChangedPredicate())).
		Watches(hyperConvergedObject(), handler.EnqueueRequestsFromMapFunc(r.policiesForHyperConverged), builder.WithPredicates(predicate.GenerationChangedPredicate{})).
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

func (r *CpuBaselinePolicyReconciler) policiesForHyperConverged(ctx context.Context, obj client.Object) []reconcile.Request {
	var policies virtv1alpha1.CpuBaselinePolicyList
	if err := r.List(ctx, &policies); err != nil {
		return nil
	}

	requests := make([]reconcile.Request, 0, len(policies.Items))
	for _, policy := range policies.Items {
		namespace, name := hyperConvergedNamespacedName(&policy)
		if obj.GetName() != name || obj.GetNamespace() != namespace {
			continue
		}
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

func cpuLabelChangedPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(event event.CreateEvent) bool {
			return hasCPULabels(event.Object.GetLabels())
		},
		DeleteFunc: func(event event.DeleteEvent) bool {
			return hasCPULabels(event.Object.GetLabels())
		},
		UpdateFunc: func(event event.UpdateEvent) bool {
			return !reflect.DeepEqual(relevantCPULabels(event.ObjectOld.GetLabels()), relevantCPULabels(event.ObjectNew.GetLabels()))
		},
		GenericFunc: func(event event.GenericEvent) bool {
			return hasCPULabels(event.Object.GetLabels())
		},
	}
}

func relevantCPULabels(labels map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range labels {
		if strings.HasPrefix(key, cpumodel.MigrationLabelPrefix) ||
			strings.HasPrefix(key, cpumodel.ModelLabelPrefix) ||
			strings.HasPrefix(key, "cpu-vendor.node.kubevirt.io/") ||
			strings.HasPrefix(key, "kubevirt.io/schedulable") {
			out[key] = value
		}
	}
	return out
}

func hasCPULabels(labels map[string]string) bool {
	return len(relevantCPULabels(labels)) > 0
}

func nodeStatusFromModels(nodes []cpumodel.NodeModels) []virtv1alpha1.CpuBaselineNodeStatus {
	out := make([]virtv1alpha1.CpuBaselineNodeStatus, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, virtv1alpha1.CpuBaselineNodeStatus{
			NodeName:        node.NodeName,
			Vendor:          node.Vendor,
			MigrationModels: append([]string(nil), node.Models...),
		})
	}
	return out
}
