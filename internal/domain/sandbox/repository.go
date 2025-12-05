// Package sandbox 沙箱领域模型
package sandbox

import (
	"context"
)

// Repository 沙箱仓库接口
// 定义了沙箱持久化的抽象，具体实现在 infrastructure 层
type Repository interface {
	// Create 创建沙箱记录
	Create(ctx context.Context, sandbox *Sandbox) error

	// Get 根据 ID 获取沙箱
	Get(ctx context.Context, id ID) (*Sandbox, error)

	// Update 更新沙箱
	Update(ctx context.Context, sandbox *Sandbox) error

	// Delete 删除沙箱记录
	Delete(ctx context.Context, id ID) error

	// List 列出指定工作区的所有沙箱
	List(ctx context.Context, workspaceID string) ([]*Sandbox, error)

	// ListByStatus 根据状态列出沙箱
	ListByStatus(ctx context.Context, status Status) ([]*Sandbox, error)

	// ListActive 列出所有活跃（非终态）的沙箱
	ListActive(ctx context.Context) ([]*Sandbox, error)
}

// ListOptions 列表查询选项
type ListOptions struct {
	WorkspaceID string
	Status      Status
	Type        Type
	Limit       int
	Offset      int
}

// QueryRepository 扩展的查询接口
type QueryRepository interface {
	Repository

	// Query 通用查询
	Query(ctx context.Context, opts ListOptions) ([]*Sandbox, int64, error)

	// Count 统计数量
	Count(ctx context.Context, opts ListOptions) (int64, error)
}
