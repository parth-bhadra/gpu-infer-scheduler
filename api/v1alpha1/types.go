package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// InferenceJobSpec defines the desired state of an InferenceJob.
type InferenceJobSpec struct {
	Model       ModelSpec   `json:"model"`
	Replicas    int32       `json:"replicas"`
	SLO         SLOSpec     `json:"slo,omitempty"`
	Preemptible bool        `json:"preemptible,omitempty"`
	Routing     RoutingSpec `json:"routing,omitempty"`
	Priority    int32       `json:"priority,omitempty"`
}

type ModelSpec struct {
	Name         string            `json:"name"`
	VRAMRequired resource.Quantity `json:"vramRequired"`
	ComputeTier  ComputeTier       `json:"computeTier"`
	Image        string            `json:"image,omitempty"`
}

type ComputeTier string

const (
	ComputeTierLow    ComputeTier = "low"
	ComputeTierMedium ComputeTier = "medium"
	ComputeTierHigh   ComputeTier = "high"
)

type SLOSpec struct {
	MaxLatencyP99 string `json:"maxLatencyP99,omitempty"`
	MinThroughput string `json:"minThroughput,omitempty"`
}

type RoutingSpec struct {
	Strategy RoutingStrategy `json:"strategy,omitempty"`
}

type RoutingStrategy string

const (
	RoutingStrategyRoundRobin  RoutingStrategy = "round-robin"
	RoutingStrategyLatencyAware RoutingStrategy = "latency-aware"
	RoutingStrategyLeastLoaded  RoutingStrategy = "least-loaded"
)

// InferenceJobStatus defines the observed state of an InferenceJob.
type InferenceJobStatus struct {
	Phase           JobPhase           `json:"phase,omitempty"`
	ReadyReplicas   int32              `json:"readyReplicas,omitempty"`
	Conditions      []metav1.Condition `json:"conditions,omitempty"`
	ScheduledNodes  []string           `json:"scheduledNodes,omitempty"`
	LastScheduleTime *metav1.Time      `json:"lastScheduleTime,omitempty"`
}

type JobPhase string

const (
	JobPhasePending   JobPhase = "Pending"
	JobPhaseScheduled JobPhase = "Scheduled"
	JobPhaseRunning   JobPhase = "Running"
	JobPhaseFailed    JobPhase = "Failed"
	JobPhaseEvicted   JobPhase = "Evicted"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Model",type=string,JSONPath=`.spec.model.name`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyReplicas`

// InferenceJob is the Schema for the inferencejobs API.
type InferenceJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   InferenceJobSpec   `json:"spec,omitempty"`
	Status InferenceJobStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// InferenceJobList contains a list of InferenceJob.
type InferenceJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []InferenceJob `json:"items"`
}
