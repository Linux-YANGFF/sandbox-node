package container

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/cert"
	"github.com/privcalc/sandbox-node/internal/data"
	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/lifecycle"
	"github.com/privcalc/sandbox-node/internal/node"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// Container 依赖注入容器
type Container struct {
	Config           *config.Config
	EventBus         eventbus.EventBus
	NodeManager      node.Manager
	LifecycleManager lifecycle.Manager
	CertManager      cert.Manager
	DataManager      data.Manager
	Storage          storage.Storage
	Runtime          runtime.Runtime
}

// NewContainer 初始化容器
func NewContainer(cfgPath string) (*Container, error) {
	// 1. 加载配置
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// 2. 初始化日志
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

	// 3. 初始化基础组件
	bus := eventbus.NewEventBus()

	// 初始化存储
	store, err := storage.NewMinIOStorage(&cfg.Storage)
	if err != nil {
		return nil, fmt.Errorf("failed to create storage: %w", err)
	}

	// 初始化运行时
	rt, err := runtime.NewKubernetesRuntime(&cfg.Runtime)
	if err != nil {
		return nil, fmt.Errorf("failed to create runtime: %w", err)
	}

	// 4. 初始化业务管理器
	certMgr := cert.NewManager(cfg)
	nodeMgr := node.NewManager(cfg, certMgr)
	// 注入依赖
	dataMgr := data.NewManager(cfg, store, bus)
	lifecycleMgr := lifecycle.NewManager(cfg, rt, bus)

	// 5. 组装容器
	c := &Container{
		Config:           cfg,
		EventBus:         bus,
		NodeManager:      nodeMgr,
		LifecycleManager: lifecycleMgr,
		CertManager:      certMgr,
		DataManager:      dataMgr,
		Storage:          store,
		Runtime:          rt,
	}

	return c, nil
}

// Start 启动所有服务
func (c *Container) Start() error {
	logger.Info("Starting container services")

	// 启动 Node Manager (包含注册和心跳)
	if err := c.NodeManager.Start(context.Background()); err != nil {
		return fmt.Errorf("failed to start node manager: %w", err)
	}

	// 启动 Lifecycle Manager
	if err := c.LifecycleManager.Start(context.Background()); err != nil {
		return fmt.Errorf("failed to start lifecycle manager: %w", err)
	}

	return nil
}

// Stop 停止所有服务
func (c *Container) Stop() {
	logger.Info("Stopping container services")

	if c.LifecycleManager != nil {
		if err := c.LifecycleManager.Stop(context.Background()); err != nil {
			logger.Error("Failed to stop lifecycle manager", zap.Error(err))
		}
	}

	if c.NodeManager != nil {
		if err := c.NodeManager.Stop(context.Background()); err != nil {
			logger.Error("Failed to stop node manager", zap.Error(err))
		}
	}

	logger.Sync()
}
