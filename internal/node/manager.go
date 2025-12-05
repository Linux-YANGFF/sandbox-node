package node

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/privcalc/sandbox-node/internal/cert"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/module"
	"go.uber.org/zap"
)

// NodeStatus 节点状态
type NodeStatus string

const (
	NodeStatusUnknown     NodeStatus = "UNKNOWN"
	NodeStatusReady       NodeStatus = "READY"
	NodeStatusNotReady    NodeStatus = "NOT_READY"
	NodeStatusMaintenance NodeStatus = "MAINTENANCE"
)

// Manager 节点管理器接口
type Manager interface {
	module.Module
	GetStatus() NodeStatus
}

type manager struct {
	module.BaseModule
	config      *config.Config
	certManager cert.Manager
	status      NodeStatus
	mu          sync.RWMutex
	// TODO: gRPC Client for Center
}

// NewManager 创建节点管理器
func NewManager(cfg *config.Config, certMgr cert.Manager) Manager {
	return &manager{
		BaseModule:  module.BaseModule{ModuleName: "node"},
		config:      cfg,
		certManager: certMgr,
		status:      NodeStatusUnknown,
	}
}

func (m *manager) Run(ctx context.Context) error {
	logger.Info("Starting node manager")

	// 1. 生成或加载节点CA
	caCert, err := m.certManager.GenerateNodeCA(ctx)
	if err != nil {
		return err
	}
	logger.Info("Node CA ready", zap.String("fingerprint", caCert.Fingerprint))

	// 2. 向中心注册 (Mock)
	if err := m.registerNode(ctx, caCert); err != nil {
		logger.Error("Failed to register node", zap.Error(err))
		// 这里可以选择是否阻塞启动，或者在后台重试
	}

	// 3. 启动心跳
	go m.heartbeatLoop(ctx)

	m.setStatus(NodeStatusReady)
	return nil
}

func (m *manager) Stop(ctx context.Context) error {
	logger.Info("Stopping node manager")
	return nil
}

func (m *manager) Ready(ctx context.Context) error {
	if m.GetStatus() != NodeStatusReady {
		return fmt.Errorf("node manager is not ready (status: %s)", m.GetStatus())
	}
	return nil
}

func (m *manager) GetStatus() NodeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

func (m *manager) setStatus(status NodeStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = status
}

func (m *manager) registerNode(ctx context.Context, caCert *cert.CertInfo) error {
	// TODO: 调用中心 gRPC RegisterNode 接口
	logger.Info("Registering node to center",
		zap.String("endpoint", m.config.Center.Endpoint),
		zap.String("node_id", m.config.Node.NodeID))
	return nil
}

func (m *manager) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(m.config.Heartbeat.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// TODO: 调用中心 gRPC Heartbeat 接口
			logger.Debug("Sending heartbeat", zap.String("status", string(m.GetStatus())))
		}
	}
}
