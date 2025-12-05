package module

import (
	"context"
)

// Module 定义了所有模块必须实现的接口
type Module interface {
	// Name 返回模块名称
	Name() string

	// Run 启动模块，应该是非阻塞的或者在后台运行
	Run(ctx context.Context) error

	// Ready 检查模块是否准备就绪
	Ready(ctx context.Context) error

	// Stop 停止模块
	Stop(ctx context.Context) error
}

// BaseModule 提供Module接口的基础实现
type BaseModule struct {
	ModuleName string
}

func (b *BaseModule) Name() string {
	return b.ModuleName
}

func (b *BaseModule) Run(ctx context.Context) error {
	return nil
}

func (b *BaseModule) Ready(ctx context.Context) error {
	return nil
}

func (b *BaseModule) Stop(ctx context.Context) error {
	return nil
}
