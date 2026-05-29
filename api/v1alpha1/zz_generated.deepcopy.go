package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	runtime "k8s.io/apimachinery/pkg/runtime"
)

func (in *CpuBaselinePolicy) DeepCopyInto(out *CpuBaselinePolicy) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

func (in *CpuBaselinePolicy) DeepCopy() *CpuBaselinePolicy {
	if in == nil {
		return nil
	}
	out := new(CpuBaselinePolicy)
	in.DeepCopyInto(out)
	return out
}

func (in *CpuBaselinePolicy) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

func (in *CpuBaselinePolicyList) DeepCopyInto(out *CpuBaselinePolicyList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		in, out := &in.Items, &out.Items
		*out = make([]CpuBaselinePolicy, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

func (in *CpuBaselinePolicyList) DeepCopy() *CpuBaselinePolicyList {
	if in == nil {
		return nil
	}
	out := new(CpuBaselinePolicyList)
	in.DeepCopyInto(out)
	return out
}

func (in *CpuBaselinePolicyList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

func (in *CpuBaselinePolicySpec) DeepCopyInto(out *CpuBaselinePolicySpec) {
	*out = *in
	if in.NodeSelector != nil {
		in, out := &in.NodeSelector, &out.NodeSelector
		*out = make(map[string]string, len(*in))
		for key, val := range *in {
			(*out)[key] = val
		}
	}
	if in.PreferredModels != nil {
		in, out := &in.PreferredModels, &out.PreferredModels
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
}

func (in *CpuBaselinePolicySpec) DeepCopy() *CpuBaselinePolicySpec {
	if in == nil {
		return nil
	}
	out := new(CpuBaselinePolicySpec)
	in.DeepCopyInto(out)
	return out
}

func (in *CpuBaselinePolicyStatus) DeepCopyInto(out *CpuBaselinePolicyStatus) {
	*out = *in
	if in.CommonModels != nil {
		in, out := &in.CommonModels, &out.CommonModels
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
	if in.NodeModels != nil {
		in, out := &in.NodeModels, &out.NodeModels
		*out = make([]CpuBaselineNodeStatus, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
	if in.Warnings != nil {
		in, out := &in.Warnings, &out.Warnings
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
	if in.LastReconcileTime != nil {
		in, out := &in.LastReconcileTime, &out.LastReconcileTime
		*out = (*in).DeepCopy()
	}
	if in.Conditions != nil {
		in, out := &in.Conditions, &out.Conditions
		*out = make([]metav1.Condition, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

func (in *CpuBaselinePolicyStatus) DeepCopy() *CpuBaselinePolicyStatus {
	if in == nil {
		return nil
	}
	out := new(CpuBaselinePolicyStatus)
	in.DeepCopyInto(out)
	return out
}

func (in *CpuBaselineNodeStatus) DeepCopyInto(out *CpuBaselineNodeStatus) {
	*out = *in
	if in.MigrationModels != nil {
		in, out := &in.MigrationModels, &out.MigrationModels
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
}

func (in *CpuBaselineNodeStatus) DeepCopy() *CpuBaselineNodeStatus {
	if in == nil {
		return nil
	}
	out := new(CpuBaselineNodeStatus)
	in.DeepCopyInto(out)
	return out
}
