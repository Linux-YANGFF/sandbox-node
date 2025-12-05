// Package service 服务层 - 业务逻辑编排
package service

import (
	"context"
	"io"

	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/domain/task"
)

// SandboxService 沙箱服务接口
type SandboxService interface {
	// Create 创建沙箱
	Create(ctx context.Context, req *CreateSandboxRequest) (*sandbox.Sandbox, error)

	// Get 获取沙箱
	Get(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error)

	// Delete 删除沙箱
	Delete(ctx context.Context, id sandbox.ID) error

	// GetStatus 获取沙箱状态
	GetStatus(ctx context.Context, id sandbox.ID) (sandbox.Status, error)

	// GetLogs 获取沙箱日志
	GetLogs(ctx context.Context, id sandbox.ID, opts *LogOptions) (string, error)

	// Rollback 回滚到调试沙箱
	Rollback(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error)

	// ListActive 列出活跃沙箱
	ListActive(ctx context.Context) ([]*sandbox.Sandbox, error)

	// Reconcile 调和沙箱状态（与 K8s 同步）
	Reconcile(ctx context.Context, id sandbox.ID) error
}

// CreateSandboxRequest 创建沙箱请求
type CreateSandboxRequest struct {
	SandboxID   string
	WorkspaceID string
	Type        sandbox.Type
	ArtifactID  string // 自测/生产沙箱必需
	Resources   sandbox.Resources
}

// LogOptions 日志选项
type LogOptions struct {
	Tail      int  // 返回最后 N 行
	Follow    bool // 是否持续跟踪
	Timestamp bool // 是否包含时间戳
}

// ArtifactService 工件服务接口
type ArtifactService interface {
	// Commit 从调试沙箱提交工件
	Commit(ctx context.Context, req *CommitArtifactRequest) (*artifact.Artifact, error)

	// Get 获取工件
	Get(ctx context.Context, id artifact.ID) (*artifact.Artifact, error)

	// Download 下载工件
	Download(ctx context.Context, id artifact.ID) (io.ReadCloser, error)

	// Extract 解压工件到指定目录
	Extract(ctx context.Context, id artifact.ID, targetDir string) error

	// List 列出工作区的工件
	List(ctx context.Context, workspaceID string) ([]*artifact.Artifact, error)

	// Delete 删除工件
	Delete(ctx context.Context, id artifact.ID) error
}

// CommitArtifactRequest 提交工件请求
type CommitArtifactRequest struct {
	SandboxID     string
	CommitMessage string
	EntryCommand  string // 入口命令，默认 /work/code/run.sh
}

// DataService 数据服务接口
type DataService interface {
	// PrepareData 准备数据（下载并解密）
	PrepareData(ctx context.Context, t *task.Task) error

	// UploadResult 上传结果
	UploadResult(ctx context.Context, t *task.Task) error

	// CleanupData 清理数据（安全擦除）
	CleanupData(ctx context.Context, sandboxID sandbox.ID) error
}

// RegistryService 节点注册服务接口
type RegistryService interface {
	RegisterNode(ctx context.Context, req interface{}) (interface{}, error)
	Heartbeat(ctx context.Context, req interface{}) (interface{}, error)

	// Register 注册节点到中心
	// Register(ctx context.Context) error

	// Deregister 注销节点
	// Deregister(ctx context.Context) error

	// StartHeartbeat 启动心跳
	// StartHeartbeat(ctx context.Context) error

	// IsRegistered 是否已注册
	// IsRegistered() bool

	// GetNodeStatus 获取节点状态
	// GetNodeStatus() NodeStatus
}

// NodeStatus 节点状态
type NodeStatus struct {
	NodeID          string  `json:"node_id"`
	Status          string  `json:"status"`
	CPUUsage        float64 `json:"cpu_usage"`
	MemoryUsage     float64 `json:"memory_usage"`
	ActiveSandboxes int     `json:"active_sandboxes"`
	Registered      bool    `json:"registered"`
}
