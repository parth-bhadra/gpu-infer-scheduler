package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	JobsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "gpu_scheduler_jobs_total",
		Help: "Total inference jobs processed",
	})

	JobsActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "gpu_scheduler_jobs_active",
		Help: "Currently running inference jobs",
	})

	ScheduleDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "gpu_scheduler_schedule_duration_seconds",
		Help:    "Time taken to schedule an inference job",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0},
	})

	PreemptionsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "gpu_scheduler_preemptions_total",
		Help: "Total preemption events",
	})

	FailoversTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "gpu_scheduler_failovers_total",
		Help: "Total failover events",
	})

	NodeVRAMAvailable = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gpu_node_vram_available_bytes",
		Help: "Available VRAM per GPU node",
	}, []string{"node", "gpu_type"})

	NodeUtilization = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gpu_node_utilization_percent",
		Help: "GPU utilization percentage per node",
	}, []string{"node", "gpu_type"})

	NodeTemperature = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gpu_node_temperature_celsius",
		Help: "GPU temperature per node",
	}, []string{"node", "gpu_type"})

	InferenceLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gpu_inference_request_duration_seconds",
		Help:    "Inference request latency",
		Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1.0, 2.0, 5.0},
	}, []string{"model", "node"})
)

func RegisterAll(reg prometheus.Registerer) {
	reg.MustRegister(
		JobsTotal,
		JobsActive,
		ScheduleDuration,
		PreemptionsTotal,
		FailoversTotal,
		NodeVRAMAvailable,
		NodeUtilization,
		NodeTemperature,
		InferenceLatency,
	)
}
