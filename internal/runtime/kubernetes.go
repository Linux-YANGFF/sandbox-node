package runtime

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/pkg/config"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// PodStatus Pod状态
type PodStatus string

const (
	PodStatusPending   PodStatus = "Pending"
	PodStatusRunning   PodStatus = "Running"
	PodStatusSucceeded PodStatus = "Succeeded"
	PodStatusFailed    PodStatus = "Failed"
	PodStatusUnknown   PodStatus = "Unknown"
)

// Runtime 运行时接口
type Runtime interface {
	CreateNamespace(ctx context.Context, name string) error
	DeleteNamespace(ctx context.Context, name string) error
	CreateSandboxPod(ctx context.Context, namespace string, pod *corev1.Pod) error
	DeleteSandboxPod(ctx context.Context, namespace, name string) error
	GetPodStatus(ctx context.Context, namespace, name string) (PodStatus, error)
	GetPodLogs(ctx context.Context, namespace, name string) (string, error)
}

// RuntimeProvider 运行时提供者接口 (Kuscia 风格抽象)
type RuntimeProvider interface {
	Runtime
	Name() string
}

// KubernetesRuntime K8s运行时实现
type KubernetesRuntime struct {
	client *kubernetes.Clientset
	config *config.RuntimeConfig
}

// NewKubernetesRuntime 创建K8s运行时
func NewKubernetesRuntime(cfg *config.RuntimeConfig) (*KubernetesRuntime, error) {
	var k8sConfig *rest.Config
	var err error

	if cfg.Kubeconfig != "" {
		k8sConfig, err = clientcmd.BuildConfigFromFlags("", cfg.Kubeconfig)
	} else {
		k8sConfig, err = rest.InClusterConfig()
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create k8s config: %w", err)
	}

	client, err := kubernetes.NewForConfig(k8sConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create k8s client: %w", err)
	}

	return &KubernetesRuntime{
		client: client,
		config: cfg,
	}, nil
}

func (r *KubernetesRuntime) Name() string {
	return "kubernetes"
}

func (r *KubernetesRuntime) CreateNamespace(ctx context.Context, name string) error {
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"managed-by": "sandbox-agent",
			},
		},
	}
	_, err := r.client.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create namespace %s: %w", name, err)
	}
	return nil
}

func (r *KubernetesRuntime) DeleteNamespace(ctx context.Context, name string) error {
	// 级联删除
	err := r.client.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete namespace %s: %w", name, err)
	}
	return nil
}

func (r *KubernetesRuntime) CreateSandboxPod(ctx context.Context, namespace string, pod *corev1.Pod) error {
	// 确保使用配置中的RuntimeClass
	runtimeClass := r.config.DefaultRuntime
	if runtimeClass == "kata" {
		pod.Spec.RuntimeClassName = &r.config.KataRuntimeClass
	} else if runtimeClass == "tee" {
		pod.Spec.RuntimeClassName = &r.config.TEERuntimeClass
	}

	_, err := r.client.CoreV1().Pods(namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create pod %s in %s: %w", pod.Name, namespace, err)
	}
	return nil
}

func (r *KubernetesRuntime) DeleteSandboxPod(ctx context.Context, namespace, name string) error {
	err := r.client.CoreV1().Pods(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s in %s: %w", name, namespace, err)
	}
	return nil
}

func (r *KubernetesRuntime) GetPodStatus(ctx context.Context, namespace, name string) (PodStatus, error) {
	pod, err := r.client.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return PodStatusUnknown, fmt.Errorf("failed to get pod %s in %s: %w", name, namespace, err)
	}

	switch pod.Status.Phase {
	case corev1.PodPending:
		return PodStatusPending, nil
	case corev1.PodRunning:
		return PodStatusRunning, nil
	case corev1.PodSucceeded:
		return PodStatusSucceeded, nil
	case corev1.PodFailed:
		return PodStatusFailed, nil
	default:
		return PodStatusUnknown, nil
	}
}

func (r *KubernetesRuntime) GetPodLogs(ctx context.Context, namespace, name string) (string, error) {
	req := r.client.CoreV1().Pods(namespace).GetLogs(name, &corev1.PodLogOptions{})
	podLogs, err := req.Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("error in opening stream: %w", err)
	}
	defer podLogs.Close()

	buf := make([]byte, 4096) // 限制读取大小，防止日志过大
	n, err := podLogs.Read(buf)
	if err != nil && err.Error() != "EOF" {
		return "", err
	}

	return string(buf[:n]), nil
}
