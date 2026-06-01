package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	virtv1alpha1 "github.com/redhat/cpu-baseline-operator/api/v1alpha1"
	"github.com/redhat/cpu-baseline-operator/pkg/cpumodel"
)

func TestReconcileDryRunDoesNotPatchHyperConverged(t *testing.T) {
	reconciler := newTestReconciler(t,
		testPolicy(true, false),
		testNode("worker-0", []string{"IvyBridge", "Haswell-noTSX-IBRS"}),
		testNode("worker-1", []string{"IvyBridge", "Haswell-noTSX-IBRS"}),
		testHyperConverged("IvyBridge"),
	)

	if _, err := reconciler.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: "cluster"}}); err != nil {
		t.Fatalf("Reconcile returned error: %v", err)
	}

	hc := hyperConvergedObject()
	if err := reconciler.Get(context.Background(), types.NamespacedName{Name: "kubevirt-hyperconverged", Namespace: "openshift-cnv"}, hc); err != nil {
		t.Fatalf("failed to get HyperConverged: %v", err)
	}
	model, _, _ := unstructured.NestedString(hc.Object, "spec", "configuration", "defaultCPUModel")
	if model != "IvyBridge" {
		t.Fatalf("defaultCPUModel = %q, want unchanged IvyBridge", model)
	}

	var policy virtv1alpha1.CpuBaselinePolicy
	if err := reconciler.Get(context.Background(), types.NamespacedName{Name: "cluster"}, &policy); err != nil {
		t.Fatalf("failed to get policy: %v", err)
	}
	if policy.Status.SelectedModel != "Haswell-noTSX-IBRS" {
		t.Fatalf("selectedModel = %q, want Haswell-noTSX-IBRS", policy.Status.SelectedModel)
	}
	if !policy.Status.DriftDetected {
		t.Fatal("DriftDetected = false, want true when dry-run selected model differs from HyperConverged")
	}
}

func TestReconcileApplyPatchesHyperConverged(t *testing.T) {
	reconciler := newTestReconciler(t,
		testPolicy(false, true),
		testNode("worker-0", []string{"IvyBridge", "Haswell-noTSX-IBRS"}),
		testNode("worker-1", []string{"IvyBridge", "Haswell-noTSX-IBRS"}),
		testHyperConverged("IvyBridge"),
	)

	if _, err := reconciler.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: "cluster"}}); err != nil {
		t.Fatalf("Reconcile returned error: %v", err)
	}

	hc := hyperConvergedObject()
	if err := reconciler.Get(context.Background(), types.NamespacedName{Name: "kubevirt-hyperconverged", Namespace: "openshift-cnv"}, hc); err != nil {
		t.Fatalf("failed to get HyperConverged: %v", err)
	}
	model, _, _ := unstructured.NestedString(hc.Object, "spec", "configuration", "defaultCPUModel")
	if model != "Haswell-noTSX-IBRS" {
		t.Fatalf("defaultCPUModel = %q, want Haswell-noTSX-IBRS", model)
	}
}

func TestReconcileNoEligibleNodesReportsCondition(t *testing.T) {
	reconciler := newTestReconciler(t,
		testPolicy(true, false),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker-0", Labels: map[string]string{"node-role.kubernetes.io/worker": ""}}},
		testHyperConverged("IvyBridge"),
	)

	if _, err := reconciler.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: "cluster"}}); err == nil {
		t.Fatal("Reconcile returned nil error, want no eligible nodes error")
	}

	var policy virtv1alpha1.CpuBaselinePolicy
	if err := reconciler.Get(context.Background(), types.NamespacedName{Name: "cluster"}, &policy); err != nil {
		t.Fatalf("failed to get policy: %v", err)
	}
	if len(policy.Status.Conditions) != 1 || policy.Status.Conditions[0].Reason != "SelectionFailed" {
		t.Fatalf("conditions = %#v, want SelectionFailed", policy.Status.Conditions)
	}
}

func newTestReconciler(t *testing.T, objects ...runtime.Object) *CpuBaselinePolicyReconciler {
	t.Helper()

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 scheme: %v", err)
	}
	if err := virtv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add policy scheme: %v", err)
	}
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Group: "hco.kubevirt.io", Version: "v1beta1", Kind: "HyperConverged"}, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Group: "hco.kubevirt.io", Version: "v1beta1", Kind: "HyperConvergedList"}, &unstructured.UnstructuredList{})

	client := fake.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(objects...).
		WithStatusSubresource(&virtv1alpha1.CpuBaselinePolicy{}).
		Build()

	return &CpuBaselinePolicyReconciler{Client: client, Scheme: scheme}
}

func testPolicy(dryRun bool, apply bool) *virtv1alpha1.CpuBaselinePolicy {
	return &virtv1alpha1.CpuBaselinePolicy{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster", Generation: 1},
		Spec: virtv1alpha1.CpuBaselinePolicySpec{
			Apply:                   apply,
			DryRun:                  dryRun,
			NodeSelector:            map[string]string{"node-role.kubernetes.io/worker": ""},
			PreferredModels:         []string{"Haswell-noTSX-IBRS", "IvyBridge"},
			SelectionStrategy:       cpumodel.StrategyPreferredOrder,
			RejectMixedVendors:      true,
			HyperConvergedName:      "kubevirt-hyperconverged",
			HyperConvergedNamespace: "openshift-cnv",
		},
	}
}

func testNode(name string, models []string) *corev1.Node {
	labels := map[string]string{
		"node-role.kubernetes.io/worker":     "",
		cpumodel.VendorLabelPrefix + "Intel": "true",
	}
	for _, model := range models {
		labels[cpumodel.MigrationLabelPrefix+model] = "true"
	}
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}
}

func testHyperConverged(defaultModel string) *unstructured.Unstructured {
	hc := hyperConvergedObject()
	hc.SetName("kubevirt-hyperconverged")
	hc.SetNamespace("openshift-cnv")
	_ = unstructured.SetNestedField(hc.Object, defaultModel, "spec", "configuration", "defaultCPUModel")
	return hc
}
