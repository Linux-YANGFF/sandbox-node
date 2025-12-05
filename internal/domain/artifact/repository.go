// Package artifact 工件领域模型
package artifact

import (
	"context"
	"io"
)

// Repository 工件仓库接口（元数据存储）
type Repository interface {
	// Create 创建工件记录
	Create(ctx context.Context, artifact *Artifact) error

	// Get 获取工件
	Get(ctx context.Context, id ID) (*Artifact, error)

	// Update 更新工件
	Update(ctx context.Context, artifact *Artifact) error

	// Delete 删除工件记录
	Delete(ctx context.Context, id ID) error

	// List 列出工作区的所有工件
	List(ctx context.Context, workspaceID string) ([]*Artifact, error)

	// ListBySandbox 列出指定沙箱的所有工件
	ListBySandbox(ctx context.Context, sandboxID string) ([]*Artifact, error)

	// GetLatestBySandbox 获取沙箱的最新工件
	GetLatestBySandbox(ctx context.Context, sandboxID string) (*Artifact, error)
}

// Storage 工件存储接口（文件存储）
type Storage interface {
	// Upload 上传工件
	Upload(ctx context.Context, artifact *Artifact, reader io.Reader) error

	// Download 下载工件
	Download(ctx context.Context, artifact *Artifact) (io.ReadCloser, error)

	// Delete 删除工件文件
	Delete(ctx context.Context, artifact *Artifact) error

	// Exists 检查工件是否存在
	Exists(ctx context.Context, artifact *Artifact) (bool, error)
}

// Packager 工件打包接口
type Packager interface {
	// Package 打包沙箱代码目录
	// 从沙箱 Pod 的 /work/code 目录打包成 tar.gz
	Package(ctx context.Context, sandboxID, namespace, podName string) (io.ReadCloser, error)

	// Extract 解压工件到目标目录
	Extract(ctx context.Context, reader io.Reader, targetDir string) error
}
