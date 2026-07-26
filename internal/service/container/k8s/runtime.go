package k8s

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"container-mgmt/internal/domain"
)

// Runtime implements domain.ContainerRuntime against Kubernetes.
//
// Bare Pods have no "stopped but still exists" state, so each logical
// container is modeled as a single-replica Deployment: Start/Stop scale
// replicas 1/0, Remove deletes the Deployment (and its Pods via cascade).
type Runtime struct {
	clientset *kubernetes.Clientset
	namespace string
}

func NewRuntime(kubeconfigPath, namespace string) (*Runtime, error) {
	var cfg *rest.Config
	var err error
	if kubeconfigPath != "" {
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	} else {
		cfg, err = rest.InClusterConfig()
	}
	if err != nil {
		return nil, fmt.Errorf("load kubernetes config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes clientset: %w", err)
	}
	return &Runtime{clientset: clientset, namespace: namespace}, nil
}

func (r *Runtime) Create(ctx context.Context, spec domain.ContainerSpec) (string, error) {
	resources := corev1.ResourceRequirements{Limits: corev1.ResourceList{}}
	if spec.CPULimit != "" {
		if q, err := resource.ParseQuantity(spec.CPULimit); err == nil {
			resources.Limits[corev1.ResourceCPU] = q
		}
	}
	if spec.MemoryLimit != "" {
		if q, err := resource.ParseQuantity(k8sMemoryQuantity(spec.MemoryLimit)); err == nil {
			resources.Limits[corev1.ResourceMemory] = q
		}
	}

	replicas := int32(0) // created but not started; Start() scales to 1
	labels := map[string]string{"app": spec.Name}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: spec.Name, Namespace: r.namespace, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:      "main",
							Image:     spec.Image,
							Resources: resources,
							VolumeMounts: []corev1.VolumeMount{
								{Name: "user-data", MountPath: spec.MountPath},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "user-data",
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{Path: spec.VolumePath},
							},
						},
					},
				},
			},
		},
	}

	_, err := r.clientset.AppsV1().Deployments(r.namespace).Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("k8s deployment create: %w", err)
	}
	return fmt.Sprintf("%s/%s", r.namespace, spec.Name), nil
}

func (r *Runtime) Start(ctx context.Context, externalRef string) error {
	return r.scale(ctx, externalRef, 1)
}

func (r *Runtime) Stop(ctx context.Context, externalRef string) error {
	return r.scale(ctx, externalRef, 0)
}

func (r *Runtime) Remove(ctx context.Context, externalRef string) error {
	_, name, err := splitRef(externalRef)
	if err != nil {
		return err
	}
	if err := r.clientset.AppsV1().Deployments(r.namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
		return fmt.Errorf("k8s deployment delete: %w", err)
	}
	return nil
}

func (r *Runtime) Inspect(ctx context.Context, externalRef string) (domain.ContainerStatus, error) {
	_, name, err := splitRef(externalRef)
	if err != nil {
		return "", err
	}
	dep, err := r.clientset.AppsV1().Deployments(r.namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("k8s deployment get: %w", err)
	}
	if dep.Status.AvailableReplicas > 0 {
		return domain.ContainerStatusRunning, nil
	}
	return domain.ContainerStatusStopped, nil
}

func (r *Runtime) Logs(ctx context.Context, externalRef string) (string, error) {
	_, name, err := splitRef(externalRef)
	if err != nil {
		return "", err
	}

	pods, err := r.clientset.CoreV1().Pods(r.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("app=%s", name),
	})
	if err != nil {
		return "", fmt.Errorf("k8s list pods: %w", err)
	}
	if len(pods.Items) == 0 {
		return "", nil
	}

	req := r.clientset.CoreV1().Pods(r.namespace).GetLogs(pods.Items[0].Name, &corev1.PodLogOptions{TailLines: int64Ptr(200)})
	stream, err := req.Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("k8s pod logs: %w", err)
	}
	defer stream.Close()

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, stream); err != nil {
		return "", fmt.Errorf("read k8s pod logs: %w", err)
	}
	return buf.String(), nil
}

func (r *Runtime) scale(ctx context.Context, externalRef string, replicas int32) error {
	_, name, err := splitRef(externalRef)
	if err != nil {
		return err
	}
	dep, err := r.clientset.AppsV1().Deployments(r.namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("k8s deployment get: %w", err)
	}
	dep.Spec.Replicas = &replicas
	if _, err := r.clientset.AppsV1().Deployments(r.namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("k8s deployment scale: %w", err)
	}
	return nil
}

func splitRef(externalRef string) (namespace, name string, err error) {
	parts := strings.SplitN(externalRef, "/", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("%w: malformed k8s external ref %q", domain.ErrInvalidInput, externalRef)
	}
	return parts[0], parts[1], nil
}

func int64Ptr(v int64) *int64 { return &v }

// k8sMemoryQuantity converts a docker-style memory string (e.g. "512m")
// into a Kubernetes resource.Quantity-parseable string (e.g. "512Mi").
func k8sMemoryQuantity(dockerStyle string) string {
	s := strings.TrimSpace(dockerStyle)
	if s == "" {
		return s
	}
	last := s[len(s)-1]
	switch last {
	case 'k', 'K':
		return s[:len(s)-1] + "Ki"
	case 'm', 'M':
		return s[:len(s)-1] + "Mi"
	case 'g', 'G':
		return s[:len(s)-1] + "Gi"
	default:
		return s
	}
}
