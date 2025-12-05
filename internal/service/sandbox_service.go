// Package service 服务层实现
package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// sandboxService 沙箱服务实现
type sandboxService struct {
	config   *config.Config
	runtime  runtime.Runtime
	eventBus eventbus.EventBus
	repo     sandbox.Repository

	// 内存缓存（临时方案，后续可替换为 Redis 或持久化存储）
	cache   sync.Map
	stopCh  chan struct{}
	running bool
	mu      sync.RWMutex
}

// NewSandboxService 创建沙箱服务
func NewSandboxService(
	cfg *config.Config,
	rt runtime.Runtime,
	eb eventbus.EventBus,
	repo sandbox.Repository,
) SandboxService {
	return &sandboxService{
		config:   cfg,
		runtime:  rt,
		eventBus: eb,
		repo:     repo,
		stopCh:   make(chan struct{}),
	}
}

// NewSandboxServiceWithMemoryRepo 创建带内存仓库的沙箱服务（开发/测试用）
func NewSandboxServiceWithMemoryRepo(
	cfg *config.Config,
	rt runtime.Runtime,
	eb eventbus.EventBus,
) SandboxService {
	svc := &sandboxService{
		config:   cfg,
		runtime:  rt,
		eventBus: eb,
		repo:     nil, // 使用内存缓存
		stopCh:   make(chan struct{}),
	}
	return svc
}

// Create 创建沙箱
func (s *sandboxService) Create(ctx context.Context, req *CreateSandboxRequest) (*sandbox.Sandbox, error) {
	logger.Info("Creating sandbox",
		zap.String("sandbox_id", req.SandboxID),
		zap.String("workspace_id", req.WorkspaceID),
		zap.String("type", string(req.Type)),
	)

	// 1. 生成沙箱 ID（如果未提供）
	sandboxID := req.SandboxID
	if sandboxID == "" {
		sandboxID = uuid.New().String()[:8]
	}

	// 2. 创建领域对象
	var sb *sandbox.Sandbox
	var err error

	resources := req.Resources
	if resources.CPU == "" || resources.Memory == "" {
		resources = sandbox.DefaultResources()
	}

	switch req.Type {
	case sandbox.TypeDebug:
		sb, err = sandbox.NewDebugSandbox(sandbox.ID(sandboxID), req.WorkspaceID, resources)
	case sandbox.TypeSelfTest, sandbox.TypeProduction:
		sb, err = sandbox.NewAutoSandbox(sandbox.ID(sandboxID), req.WorkspaceID, req.Type, req.ArtifactID, resources)
	default:
		return nil, perr.InvalidArgumentf("unsupported sandbox type: %s", req.Type)
	}

	if err != nil {
		return nil, perr.Wrap(err, perr.CodeSandboxCreateFailed, "failed to create sandbox")
	}

	// 3. 标记为创建中
	if err := sb.MarkCreating(); err != nil {
		return nil, err
	}

	// 4. 确保 Namespace 存在
	namespace := sb.GetNamespace(s.config.Runtime.PodNamespacePrefix)
	if err := s.runtime.CreateNamespace(ctx, namespace); err != nil {
		logger.Warn("CreateNamespace returned error (may already exist)", zap.Error(err))
	}

	// 5. 构建并创建 Pod
	pod := s.buildPodSpec(sb, namespace)
	if err := s.runtime.CreateSandboxPod(ctx, namespace, pod); err != nil {
		return nil, perr.Wrap(err, perr.CodePodCreateFailed, "failed to create sandbox pod")
	}

	// 6. 更新沙箱信息
	sb.SetPodInfo(pod.Name, namespace)

	// 7. 存储到缓存/仓库
	s.cache.Store(string(sb.ID), sb)
	if s.repo != nil {
		if err := s.repo.Create(ctx, sb); err != nil {
			logger.Warn("Failed to persist sandbox", zap.Error(err))
		}
	}

	// 8. 发布事件
	s.publishEvent(sandbox.CreatedEvent(sb))

	// 9. 启动状态监控
	go s.watchPodStatus(ctx, sb)

	logger.Info("Sandbox created successfully",
		zap.String("sandbox_id", string(sb.ID)),
		zap.String("pod_name", sb.Pod.PodName),
		zap.String("namespace", sb.Pod.Namespace),
	)

	return sb, nil
}

// Get 获取沙箱
func (s *sandboxService) Get(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error) {
	// 先从缓存获取
	if val, ok := s.cache.Load(string(id)); ok {
		return val.(*sandbox.Sandbox), nil
	}

	// 从仓库获取
	if s.repo != nil {
		return s.repo.Get(ctx, id)
	}

	return nil, perr.NotFoundf("sandbox not found: %s", id)
}

// Delete 删除沙箱
func (s *sandboxService) Delete(ctx context.Context, id sandbox.ID) error {
	sb, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	logger.Info("Deleting sandbox",
		zap.String("sandbox_id", string(id)),
		zap.String("pod_name", sb.Pod.PodName),
	)

	// 1. 删除 Pod
	if sb.Pod.PodName != "" && sb.Pod.Namespace != "" {
		if err := s.runtime.DeleteSandboxPod(ctx, sb.Pod.Namespace, sb.Pod.PodName); err != nil {
			logger.Warn("Failed to delete pod", zap.Error(err))
		}
	}

	// 2. 更新状态
	if err := sb.MarkDeleted(); err != nil {
		logger.Warn("Failed to mark sandbox as deleted", zap.Error(err))
	}

	// 3. 从缓存移除
	s.cache.Delete(string(id))

	// 4. 从仓库删除
	if s.repo != nil {
		if err := s.repo.Delete(ctx, id); err != nil {
			logger.Warn("Failed to delete from repo", zap.Error(err))
		}
	}

	// 5. 发布事件
	s.publishEvent(sandbox.DeletedEvent(sb, "user requested"))

	return nil
}

// GetStatus 获取沙箱状态
func (s *sandboxService) GetStatus(ctx context.Context, id sandbox.ID) (sandbox.Status, error) {
	sb, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return sb.Status, nil
}

// GetLogs 获取沙箱日志
func (s *sandboxService) GetLogs(ctx context.Context, id sandbox.ID, opts *LogOptions) (string, error) {
	sb, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}

	if sb.Pod.PodName == "" || sb.Pod.Namespace == "" {
		return "", perr.InvalidArgument("pod info not available")
	}

	return s.runtime.GetPodLogs(ctx, sb.Pod.Namespace, sb.Pod.PodName)
}

// Rollback 回滚到调试沙箱
func (s *sandboxService) Rollback(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error) {
	sb, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	if sb.Type == sandbox.TypeDebug {
		return nil, perr.InvalidArgument("cannot rollback a debug sandbox")
	}

	if sb.ArtifactID == "" {
		return nil, perr.InvalidArgument("no artifact to rollback from")
	}

	logger.Info("Rolling back sandbox to debug",
		zap.String("sandbox_id", string(id)),
		zap.String("artifact_id", sb.ArtifactID),
	)

	// 1. 删除当前沙箱
	if err := s.Delete(ctx, id); err != nil {
		logger.Warn("Failed to delete current sandbox", zap.Error(err))
	}

	// 2. 创建新的调试沙箱
	newReq := &CreateSandboxRequest{
		SandboxID:   uuid.New().String()[:8],
		WorkspaceID: sb.WorkspaceID,
		Type:        sandbox.TypeDebug,
		ArtifactID:  sb.ArtifactID, // 保留工件ID，用于恢复代码
		Resources:   sb.Resources,
	}

	return s.Create(ctx, newReq)
}

// ListActive 列出活跃沙箱
func (s *sandboxService) ListActive(ctx context.Context) ([]*sandbox.Sandbox, error) {
	var result []*sandbox.Sandbox

	s.cache.Range(func(key, value interface{}) bool {
		sb := value.(*sandbox.Sandbox)
		if !sb.IsCompleted() {
			result = append(result, sb)
		}
		return true
	})

	return result, nil
}

// Reconcile 调和沙箱状态
func (s *sandboxService) Reconcile(ctx context.Context, id sandbox.ID) error {
	sb, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	if sb.Pod.PodName == "" || sb.Pod.Namespace == "" {
		return nil
	}

	// 获取 Pod 实际状态
	podStatus, err := s.runtime.GetPodStatus(ctx, sb.Pod.Namespace, sb.Pod.PodName)
	if err != nil {
		logger.Warn("Failed to get pod status", zap.Error(err))
		return err
	}

	// 更新沙箱状态
	oldStatus := sb.Status
	switch podStatus {
	case runtime.PodStatusPending:
		if sb.Status != sandbox.StatusCreating {
			sb.Status = sandbox.StatusCreating
		}
	case runtime.PodStatusRunning:
		if sb.Status != sandbox.StatusRunning {
			sb.MarkRunning()
			s.publishEvent(sandbox.RunningEvent(sb))
		}
	case runtime.PodStatusSucceeded:
		if sb.Status != sandbox.StatusSuccess {
			sb.MarkSuccess(0)
			s.publishEvent(sandbox.CompletedEvent(sb, 0))
		}
	case runtime.PodStatusFailed:
		if sb.Status != sandbox.StatusFailed {
			sb.MarkFailed(1, "pod failed")
			s.publishEvent(sandbox.FailedEvent(sb, 1, "pod failed"))
		}
	}

	if oldStatus != sb.Status {
		logger.Info("Sandbox status changed",
			zap.String("sandbox_id", string(id)),
			zap.String("old_status", string(oldStatus)),
			zap.String("new_status", string(sb.Status)),
		)
		s.cache.Store(string(id), sb)
	}

	return nil
}

// buildPodSpec 构建 Pod 规格
func (s *sandboxService) buildPodSpec(sb *sandbox.Sandbox, namespace string) *corev1.Pod {
	podName := sb.GetPodName()

	// 基础 Pod 配置
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: namespace,
			Labels: map[string]string{
				"app":          "sandbox",
				"sandbox-id":   string(sb.ID),
				"workspace-id": sb.WorkspaceID,
				"sandbox-type": string(sb.Type),
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:  "sandbox-runner",
					Image: "sandbox-runner:latest", // TODO: 从配置读取
					Env:   s.buildEnvVars(sb),
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse(sb.Resources.CPU),
							corev1.ResourceMemory: resource.MustParse(sb.Resources.Memory),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse(sb.Resources.CPU),
							corev1.ResourceMemory: resource.MustParse(sb.Resources.Memory),
						},
					},
					VolumeMounts: s.buildVolumeMounts(sb),
				},
			},
			Volumes: s.buildVolumes(sb),
		},
	}

	// 设置命令
	switch sb.Type {
	case sandbox.TypeDebug:
		pod.Spec.Containers[0].Command = []string{"/usr/local/bin/sandbox-runner", "--mode=debug"}
	case sandbox.TypeSelfTest, sandbox.TypeProduction:
		pod.Spec.Containers[0].Command = []string{"/usr/local/bin/sandbox-runner", "--mode=auto"}
	}

	// 安全上下文
	pod.Spec.SecurityContext = &corev1.PodSecurityContext{
		RunAsNonRoot: boolPtr(true),
		RunAsUser:    int64Ptr(1000),
		FSGroup:      int64Ptr(1000),
	}

	return pod
}

// buildEnvVars 构建环境变量
func (s *sandboxService) buildEnvVars(sb *sandbox.Sandbox) []corev1.EnvVar {
	return []corev1.EnvVar{
		{Name: "SANDBOX_ID", Value: string(sb.ID)},
		{Name: "SANDBOX_MODE", Value: string(sb.Type)},
		{Name: "INPUT_DIR", Value: "/work/data"},
		{Name: "OUTPUT_DIR", Value: "/work/output"},
		{Name: "CODE_DIR", Value: "/work/code"},
	}
}

// buildVolumeMounts 构建卷挂载
func (s *sandboxService) buildVolumeMounts(sb *sandbox.Sandbox) []corev1.VolumeMount {
	mounts := []corev1.VolumeMount{
		{Name: "data", MountPath: "/work/data"},
		{Name: "output", MountPath: "/work/output"},
		{Name: "certs", MountPath: "/mnt/certs"},
	}

	// 代码目录
	codeMount := corev1.VolumeMount{
		Name:      "code",
		MountPath: "/work/code",
	}
	if sb.Type != sandbox.TypeDebug {
		codeMount.ReadOnly = true
	}
	mounts = append(mounts, codeMount)

	return mounts
}

// buildVolumes 构建卷
func (s *sandboxService) buildVolumes(sb *sandbox.Sandbox) []corev1.Volume {
	volumes := []corev1.Volume{
		{
			Name: "code",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
		{
			Name: "data",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium: corev1.StorageMediumMemory, // tmpfs
				},
			},
		},
		{
			Name: "output",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium: corev1.StorageMediumMemory, // tmpfs
				},
			},
		},
		{
			Name: "certs",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
	}

	return volumes
}

// watchPodStatus 监控 Pod 状态
func (s *sandboxService) watchPodStatus(ctx context.Context, sb *sandbox.Sandbox) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			// 检查沙箱是否还在缓存中
			if _, ok := s.cache.Load(string(sb.ID)); !ok {
				return
			}

			// 检查是否已终态
			if sb.IsCompleted() {
				return
			}

			// 调和状态
			if err := s.Reconcile(ctx, sb.ID); err != nil {
				logger.Debug("Reconcile error", zap.Error(err))
			}
		}
	}
}

// publishEvent 发布事件
func (s *sandboxService) publishEvent(event sandbox.Event) {
	if s.eventBus == nil {
		return
	}

	s.eventBus.Publish(eventbus.Event{
		Type:    eventbus.EventType(event.Type),
		Payload: event,
	})
}

// 辅助函数
func boolPtr(b bool) *bool {
	return &b
}

func int64Ptr(i int64) *int64 {
	return &i
}
