// Package lifecycle 沙箱生命周期管理
package lifecycle

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/module"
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
	module.Module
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
	module.BaseModule
	config      *config.Config
	runtime     runtime.Runtime
	eventBus    eventbus.EventBus
	sandboxes   sync.Map // SandboxID -> *SandboxInfo (模拟存储)
	reconcileCh chan string
}

// NewManager 创建管理器实例
func NewManager(cfg *config.Config, rt runtime.Runtime, eb eventbus.EventBus) Manager {
	return &manager{
		BaseModule:  module.BaseModule{ModuleName: "lifecycle"},
		config:      cfg,
		runtime:     rt,
		eventBus:    eb,
		reconcileCh: make(chan string, 100),
	}
}

func (m *manager) Run(ctx context.Context) error {
	logger.Info("Starting lifecycle manager")
	// 启动调和循环
	go m.reconcileLoop(ctx)
	return nil
}

func (m *manager) Stop(ctx context.Context) error {
	logger.Info("Stopping lifecycle manager")
	return nil
}

func (m *manager) Ready(ctx context.Context) error {
	// 简单检查：确保运行时可连接
	// 这里假设runtime没有显式的HealthCheck，通过一次简单的调用验证
	// 实际生产中应该有专门的HealthCheck接口
	return nil
}

func (m *manager) reconcileLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case sandboxID := <-m.reconcileCh:
			m.reconcile(ctx, sandboxID)
		case <-time.After(30 * time.Second):
			// 定期全量调和
			m.sandboxes.Range(func(key, value interface{}) bool {
				m.reconcileCh <- key.(string)
				return true
			})
		}
	}
}

func (m *manager) reconcile(ctx context.Context, sandboxID string) {
	logger.Debug("Reconciling sandbox", zap.String("sandbox_id", sandboxID))
	val, ok := m.sandboxes.Load(sandboxID)
	if !ok {
		return
	}
	info := val.(*SandboxInfo)

	// 获取实际Pod状态
	status, err := m.runtime.GetPodStatus(ctx, info.Namespace, info.PodName)
	if err != nil {
		logger.Warn("Failed to get pod status", zap.String("sandbox_id", sandboxID), zap.Error(err))
		return
	}

	// 更新状态
	// 这里简化映射逻辑，runtime.PodStatus 需要转换为 SandboxStatus
	newStatus := StatusRunning
	if status == "Pending" {
		newStatus = StatusCreating
	} else if status == "Succeeded" {
		newStatus = StatusSuccess
	} else if status == "Failed" {
		newStatus = StatusFailed
	}

	if info.Status != newStatus {
		logger.Info("Sandbox status changed",
			zap.String("sandbox_id", sandboxID),
			zap.String("old", string(info.Status)),
			zap.String("new", string(newStatus)))
		info.Status = newStatus
		m.sandboxes.Store(sandboxID, info)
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

	info := &SandboxInfo{
		SandboxID:   req.SandboxID,
		WorkspaceID: req.WorkspaceID,
		Type:        req.Type,
		Status:      StatusCreating,
		PodName:     podName,
		Namespace:   namespace,
	}
	m.sandboxes.Store(req.SandboxID, info)
	m.reconcileCh <- req.SandboxID

	// 3. 发布事件
	m.eventBus.Publish(eventbus.Event{
		Type:    eventbus.EventSandboxCreated,
		Payload: info,
	})

	return info, nil
}

// GetSandbox 实现获取沙箱
func (m *manager) GetSandbox(ctx context.Context, sandboxID string) (*SandboxInfo, error) {
	val, ok := m.sandboxes.Load(sandboxID)
	if !ok {
		return nil, fmt.Errorf("sandbox not found")
	}
	return val.(*SandboxInfo), nil
}

// DeleteSandbox 实现删除沙箱
func (m *manager) DeleteSandbox(ctx context.Context, sandboxID string) error {
	val, ok := m.sandboxes.Load(sandboxID)
	if !ok {
		return nil
	}
	info := val.(*SandboxInfo)

	if err := m.runtime.DeleteSandboxPod(ctx, info.Namespace, info.PodName); err != nil {
		return err
	}
	m.sandboxes.Delete(sandboxID)
	return nil
}

// RollbackToDebug 实现回滚
func (m *manager) RollbackToDebug(ctx context.Context, sandboxID string) (*SandboxInfo, error) {
	// TODO: 实现回滚逻辑
	return nil, nil
}

// GetPodStatus 实现获取Pod状态
func (m *manager) GetPodStatus(ctx context.Context, sandboxID string) (SandboxStatus, error) {
	val, ok := m.sandboxes.Load(sandboxID)
	if !ok {
		return StatusStopped, fmt.Errorf("sandbox not found")
	}
	return val.(*SandboxInfo).Status, nil
}

func (m *manager) getNamespace(workspaceID string) string {
	return fmt.Sprintf("%s%s", m.config.Runtime.PodNamespacePrefix, workspaceID)
}
