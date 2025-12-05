// Package task 数据处理任务领域模型
package task

import (
	"context"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
)

// Repository 任务仓库接口
type Repository interface {
	// Create 创建任务记录
	Create(ctx context.Context, task *Task) error

	// Get 获取任务
	Get(ctx context.Context, id ID) (*Task, error)

	// Update 更新任务
	Update(ctx context.Context, task *Task) error

	// Delete 删除任务
	Delete(ctx context.Context, id ID) error

	// GetBySandbox 获取沙箱的任务
	GetBySandbox(ctx context.Context, sandboxID sandbox.ID) (*Task, error)

	// ListPending 列出待处理的任务
	ListPending(ctx context.Context) ([]*Task, error)

	// ListActive 列出活跃的任务
	ListActive(ctx context.Context) ([]*Task, error)
}
