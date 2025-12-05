package data

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/lifecycle"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/module"
	"go.uber.org/zap"
)

// Manager 数据管理器接口
type Manager interface {
	module.Module
	// PrepareData 准备数据（下载并解密）
	PrepareData(ctx context.Context, req *PrepareDataRequest) error

	// EncryptResult 加密结果
	EncryptResult(ctx context.Context, req *EncryptResultRequest) error

	// UploadResult 上传结果
	UploadResult(ctx context.Context, sandboxID string, resultPath string) error
}

// PrepareDataRequest 准备数据请求
type PrepareDataRequest struct {
	SandboxID        string
	EncryptedDataKey []byte
	DataPath         string
	Checksum         string
}

// EncryptResultRequest 加密结果请求
type EncryptResultRequest struct {
	SandboxID          string
	EncryptedSenderKey []byte
	ResultPath         string
	OutputPath         string
}

type manager struct {
	module.BaseModule
	config   *config.Config
	storage  storage.Storage
	eventBus eventbus.EventBus
}

// NewManager 创建数据管理器
func NewManager(cfg *config.Config, store storage.Storage, eb eventbus.EventBus) Manager {
	m := &manager{
		BaseModule: module.BaseModule{ModuleName: "data"},
		config:     cfg,
		storage:    store,
		eventBus:   eb,
	}

	return m
}

func (m *manager) Run(ctx context.Context) error {
	logger.Info("Starting data manager")
	// 注册事件监听
	m.eventBus.Subscribe(eventbus.EventSandboxCreated, m.onSandboxCreated)
	return nil
}

func (m *manager) Stop(ctx context.Context) error {
	logger.Info("Stopping data manager")
	return nil
}

func (m *manager) Ready(ctx context.Context) error {
	// 简单检查存储是否可用
	// 同样，实际应调用Storage的HealthCheck
	return nil
}

// onSandboxCreated 处理沙箱创建事件
func (m *manager) onSandboxCreated(event eventbus.Event) error {
	sandboxInfo, ok := event.Payload.(*lifecycle.SandboxInfo)
	if !ok {
		return fmt.Errorf("invalid payload type for SandboxCreated event")
	}

	logger.Info("Received SandboxCreated event", zap.String("sandbox_id", sandboxInfo.SandboxID))

	// 在实际业务中，这里可能需要根据SandboxID去查询是否有待处理的数据请求
	// 或者等待中心下发StartTask指令。
	// 这里仅作为示例，演示事件驱动流程。
	// 例如：预热数据、检查存储配额等。

	return nil
}

func (m *manager) PrepareData(ctx context.Context, req *PrepareDataRequest) error {
	// TODO: 实现数据准备
	// 1. 从MinIO下载加密数据
	// 2. 校验Checksum
	// 3. 解密数据 (需要调用Sandbox内部或通过Shared Volume)
	// 注意：根据架构文档，解密是在Pod内部进行的，Node Agent只负责协调或准备加密数据

	// 如果是Node Agent负责下载到Shared Volume：
	// reader, err := m.storage.Download(ctx, m.config.Storage.DataBucket, req.DataPath)
	// ...

	logger.Info("Preparing data", zap.String("sandbox_id", req.SandboxID))
	return nil
}

func (m *manager) EncryptResult(ctx context.Context, req *EncryptResultRequest) error {
	// TODO: 实现结果加密
	// 同样，加密通常在Pod内部完成
	return nil
}

func (m *manager) UploadResult(ctx context.Context, sandboxID string, resultPath string) error {
	// TODO: 实现结果上传
	// Pod加密后的结果可能存放在Shared Volume，Agent负责上传
	logger.Info("Uploading result", zap.String("sandbox_id", sandboxID))
	return nil
}
