package scheduler

import (
	"context"
	"fmt"
	"sort"

	v1alpha1 "github.com/parth-bhadra/gpu-infer-scheduler/api/v1alpha1"
)

type PreemptionCandidate struct {
	JobName  string
	NodeName string
	Priority int32
	VRAMUsed float64
}

// ScheduleWithPreemption attempts normal scheduling first, then tries
// preempting lower-priority jobs if no nodes are available.
func (s *Scheduler) ScheduleWithPreemption(ctx context.Context, job *v1alpha1.InferenceJob, activeJobs []v1alpha1.InferenceJob) (*ScheduleResult, []string, error) {
	result, err := s.Schedule(ctx, job)
	if err == nil {
		return result, nil, nil
	}

	if !job.Spec.Preemptible {
		candidates := s.findPreemptionCandidates(job, activeJobs)
		if len(candidates) == 0 {
			return nil, nil, fmt.Errorf("no preemption candidates for job %s", job.Name)
		}

		evictions := s.selectEvictions(candidates, job)
		if len(evictions) == 0 {
			return nil, nil, fmt.Errorf("cannot free enough VRAM via preemption for job %s", job.Name)
		}

		evictedNames := make([]string, len(evictions))
		for i, e := range evictions {
			evictedNames[i] = e.JobName
		}

		return &ScheduleResult{
			NodeName: evictions[0].NodeName,
			Score:    1.0,
			Reason:   fmt.Sprintf("preempted %d jobs", len(evictions)),
		}, evictedNames, nil
	}

	return nil, nil, err
}

func (s *Scheduler) findPreemptionCandidates(job *v1alpha1.InferenceJob, activeJobs []v1alpha1.InferenceJob) []PreemptionCandidate {
	var candidates []PreemptionCandidate

	for _, active := range activeJobs {
		if !active.Spec.Preemptible {
			continue
		}
		if active.Spec.Priority >= job.Spec.Priority {
			continue
		}

		for _, nodeName := range active.Status.ScheduledNodes {
			candidates = append(candidates, PreemptionCandidate{
				JobName:  active.Name,
				NodeName: nodeName,
				Priority: active.Spec.Priority,
				VRAMUsed: active.Spec.Model.VRAMRequired.AsApproximateFloat64(),
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})

	return candidates
}

func (s *Scheduler) selectEvictions(candidates []PreemptionCandidate, job *v1alpha1.InferenceJob) []PreemptionCandidate {
	required := job.Spec.Model.VRAMRequired.AsApproximateFloat64()

	nodeGroups := make(map[string][]PreemptionCandidate)
	for _, c := range candidates {
		nodeGroups[c.NodeName] = append(nodeGroups[c.NodeName], c)
	}

	for nodeName, group := range nodeGroups {
		s.mu.RLock()
		node, exists := s.nodes[nodeName]
		s.mu.RUnlock()
		if !exists {
			continue
		}

		available := node.AvailableVRAM.AsApproximateFloat64()
		var selected []PreemptionCandidate
		freed := 0.0

		for _, c := range group {
			selected = append(selected, c)
			freed += c.VRAMUsed
			if available+freed >= required {
				return selected
			}
		}
	}

	return nil
}
