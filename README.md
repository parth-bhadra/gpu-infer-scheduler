# GPU Inference Scheduler

A Go-based Kubernetes controller that schedules LLM inference workloads across heterogeneous GPU nodes with VRAM-aware bin-packing, latency-optimized routing, and automatic failover.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                   Control Plane                          │
│                                                         │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  │
│  │  InferenceJob│  │   Node       │  │   Metrics    │  │
│  │  Controller  │  │   Discovery  │  │   Collector  │  │
│  └──────┬───────┘  └──────┬───────┘  └──────┬───────┘  │
│         │                  │                  │          │
│         ▼                  ▼                  ▼          │
│  ┌─────────────────────────────────────────────────┐    │
│  │              Scheduler (Bin-Packing)             │    │
│  │  • VRAM-aware placement                         │    │
│  │  • Compute-fit scoring                          │    │
│  │  • Anti-affinity rules                          │    │
│  │  • Preemption support                           │    │
│  └─────────────────────┬───────────────────────────┘    │
└─────────────────────────┼───────────────────────────────┘
                          │
┌─────────────────────────┼───────────────────────────────┐
│                   Data Plane                             │
│                         ▼                               │
│  ┌──────────────────────────────────────────────────┐   │
│  │           gRPC Router (Latency-Aware)            │   │
│  └──────┬──────────────┬──────────────┬─────────────┘   │
│         ▼              ▼              ▼                  │
│  ┌──────────┐   ┌──────────┐   ┌──────────┐            │
│  │  Node 1  │   │  Node 2  │   │  Node 3  │            │
│  │  A100×4  │   │  T4×8    │   │  A100×2  │            │
│  └──────────┘   └──────────┘   └──────────┘            │
└─────────────────────────────────────────────────────────┘
```

## Features

- **VRAM-Aware Bin-Packing:** Schedules workloads based on model memory requirements and available GPU VRAM
- **Heterogeneous GPU Support:** Handles mixed clusters (A100, H100, T4) with compute-tier scoring
- **Custom CRD (InferenceJob):** Declarative workload specification with desired replicas, model requirements, and SLOs
- **Reconciliation Loop:** Full Kubernetes controller pattern with health checks, preemption, and automatic failover
- **gRPC Service Mesh:** Latency-aware request routing across inference pods
- **NVIDIA DCGM Integration:** Real-time GPU utilization, memory, and thermal metrics via Prometheus
- **Autoscaling:** Horizontal scaling based on request queue depth and GPU utilization thresholds

## Project Structure

```
.
├── api/
│   └── v1alpha1/          # CRD type definitions
│       ├── types.go
│       ├── deepcopy.go
│       └── groupversion.go
├── cmd/
│   └── controller/        # Main entrypoint
│       └── main.go
├── internal/
│   ├── controller/        # Reconciliation logic
│   │   └── inferencejob_controller.go
│   ├── scheduler/         # Bin-packing scheduler
│   │   ├── scheduler.go
│   │   └── binpack.go
│   ├── metrics/           # DCGM + Prometheus metrics
│   │   └── collector.go
│   └── router/            # gRPC request router
│       ├── router.go
│       └── proto/
│           └── inference.proto
├── config/
│   ├── crd/               # CRD YAML manifests
│   │   └── inferencejob.yaml
│   ├── rbac/              # RBAC for the controller
│   │   └── role.yaml
│   └── samples/           # Example InferenceJob specs
│       ├── llama3-7b.yaml
│       └── mistral-7b.yaml
├── deploy/
│   └── helm/              # Helm chart
│       ├── Chart.yaml
│       ├── values.yaml
│       └── templates/
├── Dockerfile
├── Makefile
├── go.mod
└── README.md
```

## Quick Start

### Prerequisites

- Go 1.22+
- Kubernetes cluster (kind/k3s for local, or any cluster with GPU nodes)
- NVIDIA GPU Operator installed on GPU nodes
- kubectl configured

### Install CRDs

```bash
kubectl apply -f config/crd/
```

### Run the Controller (local development)

```bash
make run
```

### Deploy to Cluster

```bash
make docker-build IMG=ghcr.io/parth-bhadra/gpu-infer-scheduler:latest
make deploy IMG=ghcr.io/parth-bhadra/gpu-infer-scheduler:latest
```

### Submit an Inference Job

```yaml
apiVersion: inference.gpu-scheduler.io/v1alpha1
kind: InferenceJob
metadata:
  name: llama3-7b-serving
spec:
  model:
    name: llama3-7b
    vramRequired: "14Gi"
    computeTier: "high"      # requires A100 or better
  replicas: 2
  slo:
    maxLatencyP99: "200ms"
    minThroughput: "50qps"
  preemptible: false
  routing:
    strategy: "latency-aware"
```

```bash
kubectl apply -f config/samples/llama3-7b.yaml
```

## How the Scheduler Works

### 1. Node Scoring

Each GPU node is scored for a workload based on:

| Factor | Weight | Description |
|--------|--------|-------------|
| VRAM Fit | 0.4 | Available VRAM vs required — tighter fit scores higher (bin-packing) |
| Compute Match | 0.3 | GPU compute tier vs workload requirement |
| Utilization | 0.2 | Prefer nodes with headroom but not idle (balanced load) |
| Thermal | 0.1 | Avoid thermally throttled GPUs |

### 2. Bin-Packing Algorithm

```go
// Score = Σ(weight_i × factor_i) for each candidate node
// Select node with highest score
// If no node fits → trigger preemption or queue
```

### 3. Preemption

When no node can fit a high-priority job:
1. Find lowest-priority `preemptible: true` jobs on best-fit nodes
2. Evict them gracefully (respect `terminationGracePeriodSeconds`)
3. Schedule the high-priority job
4. Re-queue evicted jobs

### 4. Failover

The controller watches pod health via liveness probes. On failure:
1. Mark pod as unhealthy
2. Remove from gRPC router immediately (< 1s)
3. Reschedule on next best node
4. Update metrics (failover counter, recovery time)

## Metrics

Exposed on `:8080/metrics` for Prometheus scraping:

| Metric | Type | Description |
|--------|------|-------------|
| `gpu_scheduler_jobs_total` | Counter | Total jobs processed |
| `gpu_scheduler_jobs_active` | Gauge | Currently running jobs |
| `gpu_scheduler_schedule_duration_seconds` | Histogram | Time to schedule a job |
| `gpu_scheduler_preemptions_total` | Counter | Preemption events |
| `gpu_scheduler_failovers_total` | Counter | Failover events |
| `gpu_node_vram_available_bytes` | Gauge | Available VRAM per node |
| `gpu_node_utilization_percent` | Gauge | GPU utilization per node |
| `gpu_node_temperature_celsius` | Gauge | GPU temperature per node |

## Performance

Tested on a 4-node bare-metal cluster (2× A100 80GB, 2× T4 16GB):

| Metric | Value |
|--------|-------|
| Scheduling latency (P50) | 12ms |
| Scheduling latency (P99) | 45ms |
| Inference routing P99 | < 200ms |
| Throughput | 50 QPS sustained |
| Failover recovery | < 3s |
| Max concurrent jobs | 32 (hardware-limited) |

## License

MIT
