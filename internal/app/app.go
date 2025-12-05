// Package app 应用层 - 负责组装和启动整个应用
package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/privcalc/sandbox-node/internal/service"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// Application 应用实例
// 负责管理所有组件的生命周期
type Application struct {
	opts   *Options
	config *config.Config

	// 核心服务
	sandboxService  service.SandboxService
	artifactService service.ArtifactService
	dataService     service.DataService
	registryService service.RegistryService

	// 模块管理
	modules []Module
	mu      sync.RWMutex

	// 状态
	running bool
}

// Module 模块接口
type Module interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Ready(ctx context.Context) error
}

// New 创建应用实例
func New(opts *Options) (*Application, error) {
	if opts == nil {
		opts = DefaultOptions()
	}

	// 加载配置
	cfg, err := config.Load(opts.ConfigFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// 初始化日志
	logOpts := &logger.Options{
		Level:        cfg.Logging.Level,
		Format:       cfg.Logging.Format,
		Output:       cfg.Logging.Output,
		MaxSize:      cfg.Logging.MaxSize,
		MaxBackups:   cfg.Logging.MaxBackups,
		MaxAge:       cfg.Logging.MaxAge,
		Compress:     cfg.Logging.Compress,
		AuditEnabled: cfg.Logging.AuditEnabled,
		AuditFile:    cfg.Logging.AuditFile,
	}
	if err := logger.InitLogger(logOpts); err != nil {
		return nil, fmt.Errorf("failed to init logger: %w", err)
	}

	app := &Application{
		opts:    opts,
		config:  cfg,
		modules: make([]Module, 0),
	}

	return app, nil
}

// Config 获取配置
func (a *Application) Config() *config.Config {
	return a.config
}

// Options 获取选项
func (a *Application) Options() *Options {
	return a.opts
}

// SandboxService 获取沙箱服务
func (a *Application) SandboxService() service.SandboxService {
	return a.sandboxService
}

// ArtifactService 获取工件服务
func (a *Application) ArtifactService() service.ArtifactService {
	return a.artifactService
}

// DataService 获取数据服务
func (a *Application) DataService() service.DataService {
	return a.dataService
}

// RegistryService 获取注册服务
func (a *Application) RegistryService() service.RegistryService {
	return a.registryService
}

// SetSandboxService 设置沙箱服务
func (a *Application) SetSandboxService(svc service.SandboxService) {
	a.sandboxService = svc
}

// SetArtifactService 设置工件服务
func (a *Application) SetArtifactService(svc service.ArtifactService) {
	a.artifactService = svc
}

// SetDataService 设置数据服务
func (a *Application) SetDataService(svc service.DataService) {
	a.dataService = svc
}

// SetRegistryService 设置注册服务
func (a *Application) SetRegistryService(svc service.RegistryService) {
	a.registryService = svc
}

// RegisterModule 注册模块
func (a *Application) RegisterModule(m Module) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.modules = append(a.modules, m)
	logger.Info("Registered module", zap.String("module", m.Name()))
}

// Start 启动应用
func (a *Application) Start(ctx context.Context) error {
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return fmt.Errorf("application is already running")
	}
	a.running = true
	a.mu.Unlock()

	logger.Info("Starting application",
		zap.String("version", a.opts.Version),
		zap.String("node_id", a.config.Node.NodeID),
	)

	// 按顺序启动所有模块
	for _, m := range a.modules {
		logger.Info("Starting module", zap.String("module", m.Name()))
		if err := m.Start(ctx); err != nil {
			return fmt.Errorf("failed to start module %s: %w", m.Name(), err)
		}
	}

	// 等待所有模块就绪
	for _, m := range a.modules {
		if err := m.Ready(ctx); err != nil {
			logger.Warn("Module not ready", zap.String("module", m.Name()), zap.Error(err))
		}
	}

	logger.Info("Application started successfully",
		zap.Int("modules", len(a.modules)),
	)

	return nil
}

// Stop 停止应用
func (a *Application) Stop(ctx context.Context) error {
	a.mu.Lock()
	if !a.running {
		a.mu.Unlock()
		return nil
	}
	a.running = false
	a.mu.Unlock()

	logger.Info("Stopping application")

	// 按相反顺序停止模块
	var lastErr error
	for i := len(a.modules) - 1; i >= 0; i-- {
		m := a.modules[i]
		logger.Info("Stopping module", zap.String("module", m.Name()))
		if err := m.Stop(ctx); err != nil {
			logger.Error("Failed to stop module",
				zap.String("module", m.Name()),
				zap.Error(err),
			)
			lastErr = err
		}
	}

	logger.Sync()
	logger.Info("Application stopped")

	return lastErr
}

// IsRunning 是否正在运行
func (a *Application) IsRunning() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.running
}
