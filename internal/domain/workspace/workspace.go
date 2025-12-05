// Package workspace 工作空间领域模型
package workspace

import (
	"fmt"
	"time"
)

// ID 工作空间唯一标识
type ID string

func (id ID) String() string {
	return string(id)
}

// Status 工作空间状态
type Status string

const (
	// StatusActive 活跃
	StatusActive Status = "ACTIVE"
	// StatusSuspended 暂停
	StatusSuspended Status = "SUSPENDED"
	// StatusDeleted 已删除
	StatusDeleted Status = "DELETED"
)

// Workspace 工作空间
// 工作空间是沙箱的容器，一个工作空间可以包含多个沙箱
type Workspace struct {
	// 核心标识
	ID   ID     `json:"id"`
	Name string `json:"name"`

	// 状态
	Status Status `json:"status"`

	// 关联的 Kubernetes Namespace
	Namespace string `json:"namespace"`

	// 资源配额
	Quota ResourceQuota `json:"quota"`

	// 统计
	ActiveSandboxCount int `json:"active_sandbox_count"`
	TotalSandboxCount  int `json:"total_sandbox_count"`

	// 时间戳
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ResourceQuota 资源配额
type ResourceQuota struct {
	MaxSandboxes int    `json:"max_sandboxes"` // 最大沙箱数
	MaxCPU       string `json:"max_cpu"`       // 最大 CPU
	MaxMemory    string `json:"max_memory"`    // 最大内存
	MaxStorage   string `json:"max_storage"`   // 最大存储
}

// NewWorkspace 创建新工作空间
func NewWorkspace(id ID, name string, namespacePrefix string) (*Workspace, error) {
	if id == "" {
		return nil, fmt.Errorf("workspace id is required")
	}
	if name == "" {
		return nil, fmt.Errorf("workspace name is required")
	}

	now := time.Now()
	return &Workspace{
		ID:        id,
		Name:      name,
		Status:    StatusActive,
		Namespace: fmt.Sprintf("%s%s", namespacePrefix, id),
		Quota:     DefaultQuota(),
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// DefaultQuota 默认配额
func DefaultQuota() ResourceQuota {
	return ResourceQuota{
		MaxSandboxes: 10,
		MaxCPU:       "20",
		MaxMemory:    "40Gi",
		MaxStorage:   "100Gi",
	}
}

// IsActive 是否活跃
func (w *Workspace) IsActive() bool {
	return w.Status == StatusActive
}

// CanCreateSandbox 是否可以创建新沙箱
func (w *Workspace) CanCreateSandbox() bool {
	return w.IsActive() && w.ActiveSandboxCount < w.Quota.MaxSandboxes
}

// IncrementSandboxCount 增加沙箱计数
func (w *Workspace) IncrementSandboxCount() {
	w.ActiveSandboxCount++
	w.TotalSandboxCount++
	w.UpdatedAt = time.Now()
}

// DecrementSandboxCount 减少活跃沙箱计数
func (w *Workspace) DecrementSandboxCount() {
	if w.ActiveSandboxCount > 0 {
		w.ActiveSandboxCount--
	}
	w.UpdatedAt = time.Now()
}

// Suspend 暂停工作空间
func (w *Workspace) Suspend() {
	w.Status = StatusSuspended
	w.UpdatedAt = time.Now()
}

// Activate 激活工作空间
func (w *Workspace) Activate() {
	w.Status = StatusActive
	w.UpdatedAt = time.Now()
}

// Delete 删除工作空间
func (w *Workspace) Delete() {
	w.Status = StatusDeleted
	w.UpdatedAt = time.Now()
}
