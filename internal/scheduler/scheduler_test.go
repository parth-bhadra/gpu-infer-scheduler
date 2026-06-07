package scheduler

import (
	"context"
	"testing"

	v1alpha1 "github.com/parth-bhadra/gpu-infer-scheduler/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestSchedule_SelectsBestFitNode(t *testing.T) {
	s := New()

	s.UpdateNode(&GPUNode{
		Name:          "node-a100-1",
		GPUType:       "A100",
		TotalVRAM:     resource.MustParse("80Gi"),
		AvailableVRAM: resource.MustParse("40Gi"),
		ComputeTier:   v1alpha1.ComputeTierHigh,
		Utilization:   0.5,
		Temperature:   55,
		Healthy:       true,
	})
	s.UpdateNode(&GPUNode{
		Name:          "node-t4-1",
		GPUType:       "T4",
		TotalVRAM:     resource.MustParse("16Gi"),
		AvailableVRAM: resource.MustParse("16Gi"),
		ComputeTier:   v1alpha1.ComputeTierLow,
		Utilization:   0.1,
		Temperature:   40,
		Healthy:       true,
	})

	job := &v1alpha1.InferenceJob{
		ObjectMeta: metav1.ObjectMeta{Name: "test-job"},
		Spec: v1alpha1.InferenceJobSpec{
			Model: v1alpha1.ModelSpec{
				Name:         "llama3-7b",
				VRAMRequired: resource.MustParse("14Gi"),
				ComputeTier:  v1alpha1.ComputeTierHigh,
			},
			Replicas: 1,
		},
	}

	result, err := s.Schedule(context.Background(), job)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.NodeName != "node-a100-1" {
		t.Errorf("expected node-a100-1, got %s", result.NodeName)
	}
}

func TestSchedule_RejectsInsufficientVRAM(t *testing.T) {
	s := New()

	s.UpdateNode(&GPUNode{
		Name:          "node-t4-1",
		GPUType:       "T4",
		TotalVRAM:     resource.MustParse("16Gi"),
		AvailableVRAM: resource.MustParse("8Gi"),
		ComputeTier:   v1alpha1.ComputeTierLow,
		Utilization:   0.7,
		Temperature:   60,
		Healthy:       true,
	})

	job := &v1alpha1.InferenceJob{
		ObjectMeta: metav1.ObjectMeta{Name: "big-job"},
		Spec: v1alpha1.InferenceJobSpec{
			Model: v1alpha1.ModelSpec{
				Name:         "llama3-70b",
				VRAMRequired: resource.MustParse("40Gi"),
				ComputeTier:  v1alpha1.ComputeTierHigh,
			},
			Replicas: 1,
		},
	}

	_, err := s.Schedule(context.Background(), job)
	if err == nil {
		t.Fatal("expected error for insufficient VRAM, got nil")
	}
}

func TestSchedule_SkipsUnhealthyNodes(t *testing.T) {
	s := New()

	s.UpdateNode(&GPUNode{
		Name:          "node-unhealthy",
		GPUType:       "A100",
		TotalVRAM:     resource.MustParse("80Gi"),
		AvailableVRAM: resource.MustParse("80Gi"),
		ComputeTier:   v1alpha1.ComputeTierHigh,
		Utilization:   0.0,
		Temperature:   30,
		Healthy:       false,
	})
	s.UpdateNode(&GPUNode{
		Name:          "node-healthy",
		GPUType:       "A100",
		TotalVRAM:     resource.MustParse("80Gi"),
		AvailableVRAM: resource.MustParse("60Gi"),
		ComputeTier:   v1alpha1.ComputeTierHigh,
		Utilization:   0.4,
		Temperature:   50,
		Healthy:       true,
	})

	job := &v1alpha1.InferenceJob{
		ObjectMeta: metav1.ObjectMeta{Name: "test-job"},
		Spec: v1alpha1.InferenceJobSpec{
			Model: v1alpha1.ModelSpec{
				Name:         "mistral-7b",
				VRAMRequired: resource.MustParse("14Gi"),
				ComputeTier:  v1alpha1.ComputeTierHigh,
			},
			Replicas: 1,
		},
	}

	result, err := s.Schedule(context.Background(), job)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.NodeName != "node-healthy" {
		t.Errorf("expected node-healthy, got %s", result.NodeName)
	}
}

func TestSchedule_PrefersTighterVRAMFit(t *testing.T) {
	s := New()

	s.UpdateNode(&GPUNode{
		Name:          "node-big",
		GPUType:       "A100",
		TotalVRAM:     resource.MustParse("80Gi"),
		AvailableVRAM: resource.MustParse("80Gi"),
		ComputeTier:   v1alpha1.ComputeTierHigh,
		Utilization:   0.5,
		Temperature:   50,
		Healthy:       true,
	})
	s.UpdateNode(&GPUNode{
		Name:          "node-tight",
		GPUType:       "A100",
		TotalVRAM:     resource.MustParse("80Gi"),
		AvailableVRAM: resource.MustParse("16Gi"),
		ComputeTier:   v1alpha1.ComputeTierHigh,
		Utilization:   0.5,
		Temperature:   50,
		Healthy:       true,
	})

	job := &v1alpha1.InferenceJob{
		ObjectMeta: metav1.ObjectMeta{Name: "test-job"},
		Spec: v1alpha1.InferenceJobSpec{
			Model: v1alpha1.ModelSpec{
				Name:         "llama3-7b",
				VRAMRequired: resource.MustParse("14Gi"),
				ComputeTier:  v1alpha1.ComputeTierHigh,
			},
			Replicas: 1,
		},
	}

	result, err := s.Schedule(context.Background(), job)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.NodeName != "node-tight" {
		t.Errorf("expected node-tight (tighter bin-pack), got %s", result.NodeName)
	}
}
