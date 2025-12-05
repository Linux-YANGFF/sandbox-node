package module

import (
	"context"
	"fmt"
	"sync"

	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// Manager 模块管理器
type Manager struct {
	modules map[string]Module
	order   []string // 启动顺序
	mu      sync.RWMutex
}

// NewManager 创建模块管理器
func NewManager() *Manager {
	return &Manager{
		modules: make(map[string]Module),
		order:   make([]string, 0),
	}
}

// Register 注册模块
func (m *Manager) Register(mod Module) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := mod.Name()
	if _, exists := m.modules[name]; exists {
		logger.Warn("Module already registered, overwriting", zap.String("module", name))
	} else {
		m.order = append(m.order, name)
	}
	m.modules[name] = mod
}

// Run 启动所有模块
func (m *Manager) Run(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, name := range m.order {
		mod := m.modules[name]
		logger.Info("Starting module", zap.String("module", name))
		if err := mod.Run(ctx); err != nil {
			return fmt.Errorf("failed to start module %s: %w", name, err)
		}
	}
	return nil
}

// Stop 停止所有模块（按注册相反顺序）
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for i := len(m.order) - 1; i >= 0; i-- {
		name := m.order[i]
		mod := m.modules[name]
		logger.Info("Stopping module", zap.String("module", name))
		if err := mod.Stop(ctx); err != nil {
			logger.Error("Failed to stop module", zap.String("module", name), zap.Error(err))
			// 继续停止其他模块，不立即返回错误
		}
	}
	return nil
}

// Ready 检查所有模块是否就绪
func (m *Manager) Ready(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, name := range m.order {
		mod := m.modules[name]
		if err := mod.Ready(ctx); err != nil {
			return fmt.Errorf("module %s not ready: %w", name, err)
		}
	}
	return nil
}
