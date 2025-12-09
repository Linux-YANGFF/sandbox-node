package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// KubernetesSandboxRepo 基于 K8s 的沙箱仓库
// 直接查询 Pod 状态，不存储本地 DB
type k8sSandboxRepo struct {
	client    *kubernetes.Clientset
	config    *config.RuntimeConfig
	namespace string // 基础命名空间前缀，或者如果只用一个 namespace
}

// NewKubernetesSandboxRepo 创建 K8s 沙箱仓库
func NewKubernetesSandboxRepo(cfg *config.RuntimeConfig) (sandbox.Repository, error) {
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

	return &k8sSandboxRepo{
		client:    client,
		config:    cfg,
		namespace: cfg.PodNamespacePrefix,
	}, nil
}

// podToSandbox 将 Pod 转换为 Sandbox 领域对象
func (r *k8sSandboxRepo) podToSandbox(pod *corev1.Pod) *sandbox.Sandbox {
	// 从 Labels 和 Annotations 恢复元数据
	id := pod.Labels["sandbox-id"]
	workspaceID := pod.Labels["workspace-id"]
	sType := sandbox.Type(pod.Labels["sandbox-type"])
	artifactID := pod.Annotations["artifact-id"]

	// 资源解析 (简化)
	resources := sandbox.Resources{}
	if len(pod.Spec.Containers) > 0 {
		c := pod.Spec.Containers[0]
		resources.CPU = c.Resources.Requests.Cpu().String()
		resources.Memory = c.Resources.Requests.Memory().String()
	}

	// 状态映射
	status := sandbox.StatusPending
	switch pod.Status.Phase {
	case corev1.PodPending:
		status = sandbox.StatusCreating
	case corev1.PodRunning:
		status = sandbox.StatusRunning
	case corev1.PodSucceeded:
		status = sandbox.StatusSuccess
	case corev1.PodFailed:
		status = sandbox.StatusFailed
	}
	// 如果正在删除
	if pod.DeletionTimestamp != nil {
		status = sandbox.StatusDeleted // 或者 Terminating
	}

	sb := &sandbox.Sandbox{
		ID:          sandbox.ID(id),
		WorkspaceID: workspaceID,
		Type:        sType,
		Status:      status,
		ArtifactID:  artifactID,
		Resources:   resources,
		Pod: sandbox.PodInfo{
			PodName:   pod.Name,
			Namespace: pod.Namespace,
			NodeName:  pod.Spec.NodeName,
			PodIP:     pod.Status.PodIP,
		},
		CreatedAt: pod.CreationTimestamp.Time,
		UpdatedAt: time.Now(), // 实时查询
	}

	if pod.Status.StartTime != nil {
		t := pod.Status.StartTime.Time
		sb.StartedAt = &t
	}

	// ExitCode
	if len(pod.Status.ContainerStatuses) > 0 {
		state := pod.Status.ContainerStatuses[0].State
		if state.Terminated != nil {
			exitCode := int(state.Terminated.ExitCode)
			sb.ExitCode = &exitCode
			sb.CompletedAt = &state.Terminated.FinishedAt.Time
			if state.Terminated.Message != "" {
				sb.Error = state.Terminated.Message
			}
		}
	}

	return sb
}

func (r *k8sSandboxRepo) Create(ctx context.Context, s *sandbox.Sandbox) error {
	// 在 "无状态" 架构中，Create 操作其实就是创建 Pod。
	// 但通常 Repository 负责存储，Service 负责调用 Runtime 创建资源。
	// 这里为了适配接口，我们可以在 Create 中什么都不做，或者把 Service 里的 Pod 创建逻辑下沉到这里。
	// 鉴于 Service 层已经有 CreateSandboxPod 逻辑，Repository 这里的 Create 其实是多余的。
	// **关键点**：Service 不应该再调用 Repo.Create，而是直接调用 Runtime.CreatePod。
	// 为了兼容现有接口，这里留空或记录日志。
	return nil
}

func (r *k8sSandboxRepo) Get(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error) {
	// 需要遍历 Namespace 或利用 LabelSelector 全局搜索
	// 假设 Namespace = prefix + workspaceID，但 Get 接口没有 workspaceID。
	// 方案1：搜索所有 Namespace (低效)
	// 方案2：要求 Service 传 workspaceID (改动大)
	// 方案3：利用 FieldSelector 搜索所有 Namespace 的 Pod (需要 ClusterRole)

	// 假设我们有权限 List All Namespaces
	pods, err := r.client.CoreV1().Pods("").List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("sandbox-id=%s", id),
	})
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to list pods")
	}

	if len(pods.Items) == 0 {
		return nil, perr.NotFound("sandbox not found")
	}

	// 取第一个匹配的
	return r.podToSandbox(&pods.Items[0]), nil
}

func (r *k8sSandboxRepo) Update(ctx context.Context, s *sandbox.Sandbox) error {
	// K8s Pod 的某些字段是不可变的，通常 Update 是为了更新 DB 状态。
	// 现在状态在 K8s 里，Update 操作可能意味着 Patch Pod (例如加 Annotation)。
	// 暂时留空，除非需要更新 Label/Annotation。
	return nil
}

func (r *k8sSandboxRepo) Delete(ctx context.Context, id sandbox.ID) error {
	// 同样，Service 层通常调用 Runtime.DeletePod。
	// 这里可以实现为删除 Pod。

	// 1. 先找到 Pod
	sb, err := r.Get(ctx, id)
	if err != nil {
		return err
	}

	// 2. 删除
	err = r.client.CoreV1().Pods(sb.Pod.Namespace).Delete(ctx, sb.Pod.PodName, metav1.DeleteOptions{})
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to delete pod")
	}
	return nil
}

func (r *k8sSandboxRepo) List(ctx context.Context, workspaceID string) ([]*sandbox.Sandbox, error) {
	namespace := fmt.Sprintf("%s%s", r.config.PodNamespacePrefix, workspaceID)

	pods, err := r.client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: "app=sandbox",
	})

	// 如果 Namespace 不存在，视为列表为空
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return []*sandbox.Sandbox{}, nil
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to list pods")
	}

	var result []*sandbox.Sandbox
	for _, pod := range pods.Items {
		result = append(result, r.podToSandbox(&pod))
	}
	return result, nil
}

func (r *k8sSandboxRepo) ListByStatus(ctx context.Context, status sandbox.Status) ([]*sandbox.Sandbox, error) {
	// 这是一个跨 Workspace 查询，比较重
	pods, err := r.client.CoreV1().Pods("").List(ctx, metav1.ListOptions{
		LabelSelector: "app=sandbox",
	})
	if err != nil {
		return nil, err
	}

	var result []*sandbox.Sandbox
	for _, pod := range pods.Items {
		sb := r.podToSandbox(&pod)
		if sb.Status == status {
			result = append(result, sb)
		}
	}
	return result, nil
}

func (r *k8sSandboxRepo) ListActive(ctx context.Context) ([]*sandbox.Sandbox, error) {
	// 活跃 = 非 Succeeded/Failed
	pods, err := r.client.CoreV1().Pods("").List(ctx, metav1.ListOptions{
		LabelSelector: "app=sandbox",
		FieldSelector: "status.phase!=Succeeded,status.phase!=Failed",
	})
	if err != nil {
		return nil, err
	}

	var result []*sandbox.Sandbox
	for _, pod := range pods.Items {
		result = append(result, r.podToSandbox(&pod))
	}
	return result, nil
}
