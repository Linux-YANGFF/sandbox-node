// Package artifact 工件领域模型
package artifact

import (
	"fmt"
	"time"
)

// ID 工件唯一标识
type ID string

func (id ID) String() string {
	return string(id)
}

// Status 工件状态
type Status string

const (
	// StatusPending 待上传
	StatusPending Status = "PENDING"
	// StatusUploading 上传中
	StatusUploading Status = "UPLOADING"
	// StatusReady 就绪可用
	StatusReady Status = "READY"
	// StatusFailed 上传失败
	StatusFailed Status = "FAILED"
	// StatusDeleted 已删除
	StatusDeleted Status = "DELETED"
)

// IsReady 是否就绪
func (s Status) IsReady() bool {
	return s == StatusReady
}

// Artifact 工件聚合根
// 工件是从调试沙箱提交的代码包，用于创建自测/生产沙箱
type Artifact struct {
	// 核心标识
	ID          ID     `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	SandboxID   string `json:"sandbox_id"` // 来源沙箱

	// 状态
	Status Status `json:"status"`

	// 存储信息
	MinioPath string `json:"minio_path"` // MinIO 存储路径
	Size      int64  `json:"size"`       // 文件大小（字节）
	Checksum  string `json:"checksum"`   // SHA256 校验和

	// 元数据
	CommitMessage string `json:"commit_message,omitempty"` // 提交信息
	EntryCommand  string `json:"entry_command,omitempty"`  // 入口命令，默认 run.sh
	Version       int    `json:"version"`                  // 版本号（同一沙箱的提交序号）

	// 时间戳
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewArtifact 创建新工件
func NewArtifact(id ID, workspaceID, sandboxID string) (*Artifact, error) {
	if id == "" {
		return nil, fmt.Errorf("artifact id is required")
	}
	if workspaceID == "" {
		return nil, fmt.Errorf("workspace id is required")
	}
	if sandboxID == "" {
		return nil, fmt.Errorf("sandbox id is required")
	}

	now := time.Now()
	return &Artifact{
		ID:           id,
		WorkspaceID:  workspaceID,
		SandboxID:    sandboxID,
		Status:       StatusPending,
		EntryCommand: "/work/code/run.sh",
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// SetStorageInfo 设置存储信息
func (a *Artifact) SetStorageInfo(minioPath string, size int64, checksum string) {
	a.MinioPath = minioPath
	a.Size = size
	a.Checksum = checksum
	a.UpdatedAt = time.Now()
}

// SetCommitInfo 设置提交信息
func (a *Artifact) SetCommitInfo(message, entryCommand string) {
	a.CommitMessage = message
	if entryCommand != "" {
		a.EntryCommand = entryCommand
	}
	a.UpdatedAt = time.Now()
}

// MarkUploading 标记为上传中
func (a *Artifact) MarkUploading() {
	a.Status = StatusUploading
	a.UpdatedAt = time.Now()
}

// MarkReady 标记为就绪
func (a *Artifact) MarkReady() {
	a.Status = StatusReady
	a.UpdatedAt = time.Now()
}

// MarkFailed 标记为失败
func (a *Artifact) MarkFailed() {
	a.Status = StatusFailed
	a.UpdatedAt = time.Now()
}

// MarkDeleted 标记为删除
func (a *Artifact) MarkDeleted() {
	a.Status = StatusDeleted
	a.UpdatedAt = time.Now()
}

// IsReady 是否就绪可用
func (a *Artifact) IsReady() bool {
	return a.Status.IsReady()
}

// GetMinioKey 获取 MinIO 存储键
// 格式: {workspace_id}/{artifact_id}.tar.gz
func (a *Artifact) GetMinioKey() string {
	if a.MinioPath != "" {
		return a.MinioPath
	}
	return fmt.Sprintf("%s/%s.tar.gz", a.WorkspaceID, a.ID)
}

// GetLocalPath 获取本地解压路径
// 格式: {sandbox_root}/{sandbox_id}/code
func (a *Artifact) GetLocalPath(sandboxRoot, sandboxID string) string {
	return fmt.Sprintf("%s/%s/code", sandboxRoot, sandboxID)
}
