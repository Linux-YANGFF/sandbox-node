// Package lifecycle 沙箱生命周期管理
package lifecycle

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// SandboxType 沙箱类型
type SandboxType string

const (
	// SandboxTypeDebug 调试沙箱
	SandboxTypeDebug SandboxType = "DEBUG"
	// SandboxTypeSelfTest 自测沙箱
	SandboxTypeSelfTest SandboxType = "SELF_TEST"
	// SandboxTypeProduction 生产沙箱
	SandboxTypeProduction SandboxType = "PRODUCTION"
)

// SandboxStatus 沙箱状态
type SandboxStatus string

const (
	// StatusCreating 创建中
	StatusCreating SandboxStatus = "CREATING"
	// StatusRunning 运行中
	StatusRunning SandboxStatus = "RUNNING"
	// StatusSuccess 成功完成
	StatusSuccess SandboxStatus = "SUCCESS"
	// StatusFailed 失败
	StatusFailed SandboxStatus = "FAILED"
	// StatusStopped 已停止
	StatusStopped SandboxStatus = "STOPPED"
)

// SandboxInfo 沙箱信息
type SandboxInfo struct {
	SandboxID       string
	WorkspaceID     string
	Type            SandboxType
	Status          SandboxStatus
	PodName         string
	Namespace       string
	CertFingerprint string
	ArtifactID      string
	ExitCode        int
}

// Manager 生命周期管理器接口
type Manager interface {
	// CreateSandbox 创建沙箱
	CreateSandbox(ctx context.Context, req *CreateSandboxRequest) (*SandboxInfo, error)

	// GetSandbox 获取沙箱信息
	GetSandbox(ctx context.Context, sandboxID string) (*SandboxInfo, error)

	// DeleteSandbox 删除沙箱
	DeleteSandbox(ctx context.Context, sandboxID string) error

	// RollbackToDebug 回滚到调试沙箱
	RollbackToDebug(ctx context.Context, sandboxID string) (*SandboxInfo, error)

	// GetPodStatus 获取Pod状态
	GetPodStatus(ctx context.Context, sandboxID string) (SandboxStatus, error)

	// Start 启动管理器
	Start(ctx context.Context) error

	// Stop 停止管理器
	Stop(ctx context.Context) error
}

// CreateSandboxRequest 创建沙箱请求
type CreateSandboxRequest struct {
	SandboxID   string
	WorkspaceID string
	Type        SandboxType
	ArtifactID  string
	Resources   ResourceConfig
}

// ResourceConfig 资源配置
type ResourceConfig struct {
	CPU     string
	Memory  string
	Storage string
}

// manager 管理器实现
type manager struct {
	config   *config.Config
	runtime  runtime.Runtime
	eventBus eventbus.EventBus
}

// NewManager 创建管理器实例
func NewManager(cfg *config.Config, rt runtime.Runtime, eb eventbus.EventBus) Manager {
	return &manager{
		config:   cfg,
		runtime:  rt,
		eventBus: eb,
	}
}

// CreateSandbox 实现创建沙箱
func (m *manager) CreateSandbox(ctx context.Context, req *CreateSandboxRequest) (*SandboxInfo, error) {
	logger.Info("Creating sandbox",
		zap.String("sandbox_id", req.SandboxID),
		zap.String("type", string(req.Type)))

	// 1. 确保Namespace存在
	namespace := m.getNamespace(req.WorkspaceID)
	if err := m.runtime.CreateNamespace(ctx, namespace); err != nil {
		// 如果Namespace已存在，通常Create会返回AlreadyExists错误，需要处理
		// 简单起见，这里假设CreateNamespace内部处理了幂等性，或者忽略AlreadyExists
		// 为了健壮性，可以在Runtime层处理，或者先Check后Create
		// 这里简单记录Error，如果真的是Failed则后续Pod创建会失败
		logger.Warn("CreateNamespace returned error (may already exist)", zap.Error(err))
	}

	// 2. 创建Pod
	podName := fmt.Sprintf("sandbox-%s", req.SandboxID)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: podName,
			Labels: map[string]string{
				"app":        "sandbox",
				"sandbox_id": req.SandboxID,
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "sandbox-runner",
					Image: "sandbox-runner:latest", // TODO: 从配置读取镜像
					// TODO: 配置Resources, VolumeMounts等
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}

	if err := m.runtime.CreateSandboxPod(ctx, namespace, pod); err != nil {
		return nil, fmt.Errorf("failed to create sandbox pod: %w", err)
	}

	// 3. 发布事件
	m.eventBus.Publish(eventbus.Event{
		Type: eventbus.EventSandboxCreated,
		Payload: &SandboxInfo{
			SandboxID:   req.SandboxID,
			WorkspaceID: req.WorkspaceID,
			Status:      StatusCreating,
			PodName:     podName,
			Namespace:   namespace,
		},
	})

	return &SandboxInfo{
		SandboxID:   req.SandboxID,
		WorkspaceID: req.WorkspaceID,
		Type:        req.Type,
		Status:      StatusCreating,
		PodName:     podName,
		Namespace:   namespace,
	}, nil
}

// GetSandbox 实现获取沙箱
func (m *manager) GetSandbox(ctx context.Context, sandboxID string) (*SandboxInfo, error) {
	// TODO: 应该从本地缓存或KV存储中获取，这里简化处理，暂时无法反查WorkspaceID
	// 实际项目中需要有一个存储层来维护 SandboxID -> Metadata 的映射
	return nil, fmt.Errorf("not implemented")
}

// DeleteSandbox 实现删除沙箱
func (m *manager) DeleteSandbox(ctx context.Context, sandboxID string) error {
	// 同样需要知道Namespace
	// 假设sandboxID包含足够信息或者有存储层
	// 这里暂时Mock
	return nil
}

// RollbackToDebug 实现回滚
func (m *manager) RollbackToDebug(ctx context.Context, sandboxID string) (*SandboxInfo, error) {
	// TODO: 实现回滚逻辑
	return nil, nil
}

// GetPodStatus 实现获取Pod状态
func (m *manager) GetPodStatus(ctx context.Context, sandboxID string) (SandboxStatus, error) {
	// 需要Namespace
	return StatusRunning, nil
}

// Start 启动管理器
func (m *manager) Start(ctx context.Context) error {
	logger.Info("Starting lifecycle manager")
	// TODO: 启动Pod监听器等
	return nil
}

// Stop 停止管理器
func (m *manager) Stop(ctx context.Context) error {
	logger.Info("Stopping lifecycle manager")
	// TODO: 清理资源
	return nil
}

func (m *manager) getNamespace(workspaceID string) string {
	return fmt.Sprintf("%s%s", m.config.Runtime.PodNamespacePrefix, workspaceID)
}
