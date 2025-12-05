package container

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/cert"
	"github.com/privcalc/sandbox-node/internal/data"
	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/gateway"
	"github.com/privcalc/sandbox-node/internal/lifecycle"
	"github.com/privcalc/sandbox-node/internal/node"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/module"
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
	GatewayModule    gateway.Gateway
	Storage          storage.Storage
	Runtime          runtime.Runtime
	ModuleManager    *module.Manager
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
	// 初始化网关模块
	gatewayMod := gateway.NewGateway(cfg, certMgr)

	// 5. 初始化模块管理器
	mm := module.NewManager()
	mm.Register(nodeMgr)
	mm.Register(lifecycleMgr)
	mm.Register(dataMgr)
	mm.Register(gatewayMod)

	// 6. 组装容器
	c := &Container{
		Config:           cfg,
		EventBus:         bus,
		NodeManager:      nodeMgr,
		LifecycleManager: lifecycleMgr,
		CertManager:      certMgr,
		DataManager:      dataMgr,
		GatewayModule:    gatewayMod,
		Storage:          store,
		Runtime:          rt,
		ModuleManager:    mm,
	}

	return c, nil
}

// Start 启动所有服务
func (c *Container) Start(ctx context.Context) error {
	logger.Info("Starting container services")
	return c.ModuleManager.Run(ctx)
}

// Stop 停止所有服务
func (c *Container) Stop(ctx context.Context) {
	logger.Info("Stopping container services")
	if err := c.ModuleManager.Stop(ctx); err != nil {
		logger.Error("Failed to stop modules", zap.Error(err))
	}
	logger.Sync()
}
