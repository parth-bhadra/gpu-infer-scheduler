package v1alpha1

import "k8s.io/apimachinery/pkg/runtime"

func (in *InferenceJob) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

func (in *InferenceJob) DeepCopy() *InferenceJob {
	if in == nil {
		return nil
	}
	out := new(InferenceJob)
	in.DeepCopyInto(out)
	return out
}

func (in *InferenceJob) DeepCopyInto(out *InferenceJob) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

func (in *InferenceJobSpec) DeepCopyInto(out *InferenceJobSpec) {
	*out = *in
	out.Model = in.Model
	out.SLO = in.SLO
	out.Routing = in.Routing
}

func (in *InferenceJobStatus) DeepCopyInto(out *InferenceJobStatus) {
	*out = *in
	if in.Conditions != nil {
		in, out := &in.Conditions, &out.Conditions
		*out = make([]any, len(*in))
		copy(*out, *in)
	}
	if in.ScheduledNodes != nil {
		in, out := &in.ScheduledNodes, &out.ScheduledNodes
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
	if in.LastScheduleTime != nil {
		in, out := &in.LastScheduleTime, &out.LastScheduleTime
		*out = (*in).DeepCopy()
	}
}

func (in *InferenceJobList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

func (in *InferenceJobList) DeepCopy() *InferenceJobList {
	if in == nil {
		return nil
	}
	out := new(InferenceJobList)
	in.DeepCopyInto(out)
	return out
}

func (in *InferenceJobList) DeepCopyInto(out *InferenceJobList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		in, out := &in.Items, &out.Items
		*out = make([]InferenceJob, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}
