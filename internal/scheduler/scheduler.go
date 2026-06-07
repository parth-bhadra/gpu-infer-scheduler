package scheduler

import (
	"context"
	"fmt"
	"sort"
	"sync"

	v1alpha1 "github.com/parth-bhadra/gpu-infer-scheduler/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/resource"
)

type GPUNode struct {
	Name           string
	GPUType        string
	TotalVRAM      resource.Quantity
	AvailableVRAM  resource.Quantity
	ComputeTier    v1alpha1.ComputeTier
	Utilization    float64
	Temperature    float64
	ActiveJobs     int
	Healthy        bool
}

type ScheduleResult struct {
	NodeName string
	Score    float64
	Reason   string
}

type Scheduler struct {
	mu    sync.RWMutex
	nodes map[string]*GPUNode

	weights ScoreWeights
}

type ScoreWeights struct {
	VRAMFit     float64
	ComputeMatch float64
	Utilization float64
	Thermal     float64
}

func DefaultWeights() ScoreWeights {
	return ScoreWeights{
		VRAMFit:      0.4,
		ComputeMatch: 0.3,
		Utilization:  0.2,
		Thermal:      0.1,
	}
}

func New() *Scheduler {
	return &Scheduler{
		nodes:   make(map[string]*GPUNode),
		weights: DefaultWeights(),
	}
}

func (s *Scheduler) UpdateNode(node *GPUNode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[node.Name] = node
}

func (s *Scheduler) RemoveNode(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.nodes, name)
}

func (s *Scheduler) Schedule(_ context.Context, job *v1alpha1.InferenceJob) (*ScheduleResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	candidates := s.filterNodes(job)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no nodes available for job %s (requires %s VRAM, tier %s)",
			job.Name, job.Spec.Model.VRAMRequired.String(), job.Spec.Model.ComputeTier)
	}

	scored := s.scoreNodes(candidates, job)
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})

	return &scored[0], nil
}

func (s *Scheduler) filterNodes(job *v1alpha1.InferenceJob) []*GPUNode {
	var result []*GPUNode
	required := job.Spec.Model.VRAMRequired

	for _, node := range s.nodes {
		if !node.Healthy {
			continue
		}
		if node.AvailableVRAM.Cmp(required) < 0 {
			continue
		}
		if !computeTierSatisfies(node.ComputeTier, job.Spec.Model.ComputeTier) {
			continue
		}
		result = append(result, node)
	}
	return result
}

func (s *Scheduler) scoreNodes(nodes []*GPUNode, job *v1alpha1.InferenceJob) []ScheduleResult {
	results := make([]ScheduleResult, 0, len(nodes))

	for _, node := range nodes {
		vramScore := s.scoreVRAMFit(node, job)
		computeScore := s.scoreComputeMatch(node, job)
		utilScore := s.scoreUtilization(node)
		thermalScore := s.scoreThermal(node)

		total := s.weights.VRAMFit*vramScore +
			s.weights.ComputeMatch*computeScore +
			s.weights.Utilization*utilScore +
			s.weights.Thermal*thermalScore

		results = append(results, ScheduleResult{
			NodeName: node.Name,
			Score:    total,
			Reason:   fmt.Sprintf("vram=%.2f compute=%.2f util=%.2f thermal=%.2f", vramScore, computeScore, utilScore, thermalScore),
		})
	}
	return results
}

// scoreVRAMFit scores higher for tighter fit (bin-packing).
func (s *Scheduler) scoreVRAMFit(node *GPUNode, job *v1alpha1.InferenceJob) float64 {
	available := node.AvailableVRAM.AsApproximateFloat64()
	required := job.Spec.Model.VRAMRequired.AsApproximateFloat64()
	if available == 0 {
		return 0
	}
	ratio := required / available
	if ratio > 1 {
		return 0
	}
	return ratio
}

func (s *Scheduler) scoreComputeMatch(node *GPUNode, job *v1alpha1.InferenceJob) float64 {
	tierMap := map[v1alpha1.ComputeTier]int{
		v1alpha1.ComputeTierLow:    1,
		v1alpha1.ComputeTierMedium: 2,
		v1alpha1.ComputeTierHigh:   3,
	}
	nodeTier := tierMap[node.ComputeTier]
	requiredTier := tierMap[job.Spec.Model.ComputeTier]

	if nodeTier == requiredTier {
		return 1.0
	}
	if nodeTier > requiredTier {
		return 0.7
	}
	return 0.0
}

// scoreUtilization prefers nodes with moderate utilization (balanced load).
func (s *Scheduler) scoreUtilization(node *GPUNode) float64 {
	util := node.Utilization
	if util < 0.3 {
		return 0.8
	}
	if util < 0.7 {
		return 1.0
	}
	if util < 0.9 {
		return 0.5
	}
	return 0.2
}

func (s *Scheduler) scoreThermal(node *GPUNode) float64 {
	temp := node.Temperature
	if temp < 60 {
		return 1.0
	}
	if temp < 75 {
		return 0.7
	}
	if temp < 85 {
		return 0.3
	}
	return 0.0
}

func computeTierSatisfies(nodeTier, requiredTier v1alpha1.ComputeTier) bool {
	tierOrder := map[v1alpha1.ComputeTier]int{
		v1alpha1.ComputeTierLow:    1,
		v1alpha1.ComputeTierMedium: 2,
		v1alpha1.ComputeTierHigh:   3,
	}
	return tierOrder[nodeTier] >= tierOrder[requiredTier]
}
