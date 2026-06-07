package controller

import (
	"context"
	"fmt"
	"time"

	v1alpha1 "github.com/parth-bhadra/gpu-infer-scheduler/api/v1alpha1"
	"github.com/parth-bhadra/gpu-infer-scheduler/internal/scheduler"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

type InferenceJobReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Scheduler *scheduler.Scheduler
}

// +kubebuilder:rbac:groups=inference.gpu-scheduler.io,resources=inferencejobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=inference.gpu-scheduler.io,resources=inferencejobs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch

func (r *InferenceJobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var job v1alpha1.InferenceJob
	if err := r.Get(ctx, req.NamespacedName, &job); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	switch job.Status.Phase {
	case "", v1alpha1.JobPhasePending:
		return r.handlePending(ctx, &job)
	case v1alpha1.JobPhaseScheduled:
		return r.handleScheduled(ctx, &job)
	case v1alpha1.JobPhaseRunning:
		return r.handleRunning(ctx, &job)
	case v1alpha1.JobPhaseFailed:
		return r.handleFailed(ctx, &job)
	default:
		logger.Info("unknown phase", "phase", job.Status.Phase)
		return ctrl.Result{}, nil
	}
}

func (r *InferenceJobReconciler) handlePending(ctx context.Context, job *v1alpha1.InferenceJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	result, err := r.Scheduler.Schedule(ctx, job)
	if err != nil {
		logger.Info("scheduling failed, will retry", "error", err)
		r.setCondition(job, "Schedulable", metav1.ConditionFalse, "NoFit", err.Error())
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	logger.Info("scheduled job", "node", result.NodeName, "score", result.Score)

	job.Status.Phase = v1alpha1.JobPhaseScheduled
	job.Status.ScheduledNodes = []string{result.NodeName}
	now := metav1.Now()
	job.Status.LastScheduleTime = &now
	r.setCondition(job, "Schedulable", metav1.ConditionTrue, "Scheduled",
		fmt.Sprintf("Scheduled on %s (score: %.2f)", result.NodeName, result.Score))

	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	if err := r.createInferencePod(ctx, job, result.NodeName); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *InferenceJobReconciler) handleScheduled(ctx context.Context, job *v1alpha1.InferenceJob) (ctrl.Result, error) {
	pods, err := r.getJobPods(ctx, job)
	if err != nil {
		return ctrl.Result{}, err
	}

	readyCount := int32(0)
	for _, pod := range pods {
		if pod.Status.Phase == corev1.PodRunning {
			for _, cond := range pod.Status.Conditions {
				if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
					readyCount++
				}
			}
		}
	}

	if readyCount >= job.Spec.Replicas {
		job.Status.Phase = v1alpha1.JobPhaseRunning
		job.Status.ReadyReplicas = readyCount
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

func (r *InferenceJobReconciler) handleRunning(ctx context.Context, job *v1alpha1.InferenceJob) (ctrl.Result, error) {
	pods, err := r.getJobPods(ctx, job)
	if err != nil {
		return ctrl.Result{}, err
	}

	readyCount := int32(0)
	for _, pod := range pods {
		if pod.Status.Phase == corev1.PodRunning {
			readyCount++
		}
		if pod.Status.Phase == corev1.PodFailed {
			job.Status.Phase = v1alpha1.JobPhaseFailed
			r.setCondition(job, "Healthy", metav1.ConditionFalse, "PodFailed",
				fmt.Sprintf("Pod %s failed", pod.Name))
			if err := r.Status().Update(ctx, job); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{Requeue: true}, nil
		}
	}

	job.Status.ReadyReplicas = readyCount
	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

func (r *InferenceJobReconciler) handleFailed(ctx context.Context, job *v1alpha1.InferenceJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("job failed, attempting reschedule", "job", job.Name)

	job.Status.Phase = v1alpha1.JobPhasePending
	job.Status.ScheduledNodes = nil
	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{Requeue: true}, nil
}

func (r *InferenceJobReconciler) createInferencePod(ctx context.Context, job *v1alpha1.InferenceJob, nodeName string) error {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-infer-0", job.Name),
			Namespace: job.Namespace,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": "gpu-infer-scheduler",
				"inference.gpu-scheduler.io/job": job.Name,
				"inference.gpu-scheduler.io/model": job.Spec.Model.Name,
			},
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: v1alpha1.GroupVersion.String(),
					Kind:       "InferenceJob",
					Name:       job.Name,
					UID:        job.UID,
				},
			},
		},
		Spec: corev1.PodSpec{
			NodeName: nodeName,
			Containers: []corev1.Container{
				{
					Name:  "inference",
					Image: job.Spec.Model.Image,
					Resources: corev1.ResourceRequirements{
						Limits: corev1.ResourceList{
							"nvidia.com/gpu": *job.Spec.Model.VRAMRequired.DeepCopy().ToDec(),
						},
					},
					Ports: []corev1.ContainerPort{
						{Name: "grpc", ContainerPort: 8081, Protocol: corev1.ProtocolTCP},
						{Name: "metrics", ContainerPort: 8082, Protocol: corev1.ProtocolTCP},
					},
					LivenessProbe: &corev1.Probe{
						ProbeHandler: corev1.ProbeHandler{
							GRPC: &corev1.GRPCAction{Port: 8081},
						},
						InitialDelaySeconds: 30,
						PeriodSeconds:       10,
					},
					ReadinessProbe: &corev1.Probe{
						ProbeHandler: corev1.ProbeHandler{
							GRPC: &corev1.GRPCAction{Port: 8081},
						},
						InitialDelaySeconds: 10,
						PeriodSeconds:       5,
					},
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}

	return r.Create(ctx, pod)
}

func (r *InferenceJobReconciler) getJobPods(ctx context.Context, job *v1alpha1.InferenceJob) ([]corev1.Pod, error) {
	var podList corev1.PodList
	if err := r.List(ctx, &podList, client.InNamespace(job.Namespace),
		client.MatchingLabels{"inference.gpu-scheduler.io/job": job.Name}); err != nil {
		return nil, err
	}
	return podList.Items, nil
}

func (r *InferenceJobReconciler) setCondition(job *v1alpha1.InferenceJob, condType string, status metav1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	cond := metav1.Condition{
		Type:               condType,
		Status:             status,
		LastTransitionTime: now,
		Reason:             reason,
		Message:            message,
	}

	for i, existing := range job.Status.Conditions {
		if existing.Type == condType {
			job.Status.Conditions[i] = cond
			return
		}
	}
	job.Status.Conditions = append(job.Status.Conditions, cond)
}

func (r *InferenceJobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.InferenceJob{}).
		Owns(&corev1.Pod{}).
		Complete(r)
}
