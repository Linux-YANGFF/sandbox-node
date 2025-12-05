// Package app 应用层 - 负责组装和启动整个应用
package app

import (
	"context"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/eventbus"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
)

// Builder 应用构建器
// 负责组装所有依赖并创建 Application
type Builder struct {
	opts *Options
	cfg  *config.Config

	// 基础设施组件
	runtime  runtime.Runtime
	storage  storage.Storage
	eventBus eventbus.EventBus

	// 自定义模块
	modules []Module
}

// NewBuilder 创建构建器
func NewBuilder(opts *Options) *Builder {
	return &Builder{
		opts:    opts,
		modules: make([]Module, 0),
	}
}

// Build 构建应用
func (b *Builder) Build(ctx context.Context) (*Application, error) {
	// 1. 创建基础 Application
	app, err := New(b.opts)
	if err != nil {
		return nil, err
	}
	b.cfg = app.Config()

	// 2. 初始化基础设施层
	if err := b.initInfrastructure(ctx); err != nil {
		return nil, fmt.Errorf("failed to init infrastructure: %w", err)
	}

	// 3. 初始化服务层
	if err := b.initServices(ctx, app); err != nil {
		return nil, fmt.Errorf("failed to init services: %w", err)
	}

	// 4. 注册模块
	for _, m := range b.modules {
		app.RegisterModule(m)
	}

	return app, nil
}

// WithModule 添加自定义模块
func (b *Builder) WithModule(m Module) *Builder {
	b.modules = append(b.modules, m)
	return b
}

// WithRuntime 设置自定义运行时
func (b *Builder) WithRuntime(rt runtime.Runtime) *Builder {
	b.runtime = rt
	return b
}

// WithStorage 设置自定义存储
func (b *Builder) WithStorage(s storage.Storage) *Builder {
	b.storage = s
	return b
}

// WithEventBus 设置自定义事件总线
func (b *Builder) WithEventBus(eb eventbus.EventBus) *Builder {
	b.eventBus = eb
	return b
}

// initInfrastructure 初始化基础设施层
func (b *Builder) initInfrastructure(ctx context.Context) error {
	var err error

	// 初始化运行时（如果未自定义）
	if b.runtime == nil {
		b.runtime, err = runtime.NewKubernetesRuntime(&b.cfg.Runtime)
		if err != nil {
			return fmt.Errorf("failed to create runtime: %w", err)
		}
	}

	// 初始化存储（如果未自定义）
	if b.storage == nil {
		b.storage, err = storage.NewMinIOStorage(&b.cfg.Storage)
		if err != nil {
			return fmt.Errorf("failed to create storage: %w", err)
		}
	}

	// 初始化事件总线（如果未自定义）
	if b.eventBus == nil {
		b.eventBus = eventbus.NewEventBus()
	}

	logger.Info("Infrastructure initialized")
	return nil
}

// Runtime 获取运行时（供外部模块使用）
func (b *Builder) Runtime() runtime.Runtime {
	return b.runtime
}

// Storage 获取存储（供外部模块使用）
func (b *Builder) Storage() storage.Storage {
	return b.storage
}

// EventBus 获取事件总线（供外部模块使用）
func (b *Builder) EventBus() eventbus.EventBus {
	return b.eventBus
}

// Config 获取配置
func (b *Builder) Config() *config.Config {
	return b.cfg
}
