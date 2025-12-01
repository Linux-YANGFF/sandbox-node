// Package artifact 工件管理
package artifact

import (
	"context"

	"github.com/privcalc/sandbox-node/pkg/config"
)

// Manager 工件管理器接口
type Manager interface {
	// CommitArtifact 提交工件
	CommitArtifact(ctx context.Context, sandboxID string, message string) (*ArtifactInfo, error)

	// DownloadArtifact 下载工件
	DownloadArtifact(ctx context.Context, artifactID string, targetDir string) error

	// GetArtifact 获取工件信息
	GetArtifact(ctx context.Context, artifactID string) (*ArtifactInfo, error)
}

// ArtifactInfo 工件信息
type ArtifactInfo struct {
	ArtifactID string
	SandboxID  string
	Size       int64
	Checksum   string
	MinioPath  string
}

type manager struct {
	config *config.Config
}

// NewManager 创建工件管理器
func NewManager(cfg *config.Config) Manager {
	return &manager{config: cfg}
}

func (m *manager) CommitArtifact(ctx context.Context, sandboxID string, message string) (*ArtifactInfo, error) {
	// TODO: 实现工件提交
	return nil, nil
}

func (m *manager) DownloadArtifact(ctx context.Context, artifactID string, targetDir string) error {
	// TODO: 实现工件下载
	return nil
}

func (m *manager) GetArtifact(ctx context.Context, artifactID string) (*ArtifactInfo, error) {
	// TODO: 实现工件查询
	return nil, nil
}
