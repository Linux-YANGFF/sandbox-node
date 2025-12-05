// Package task 数据处理任务领域模型
package task

import (
	"fmt"
	"time"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
)

// ID 任务唯一标识
type ID string

func (id ID) String() string {
	return string(id)
}

// Status 任务状态
type Status string

const (
	// StatusPending 待处理
	StatusPending Status = "PENDING"
	// StatusPreparing 准备数据中
	StatusPreparing Status = "PREPARING"
	// StatusRunning 执行中
	StatusRunning Status = "RUNNING"
	// StatusUploading 上传结果中
	StatusUploading Status = "UPLOADING"
	// StatusCompleted 已完成
	StatusCompleted Status = "COMPLETED"
	// StatusFailed 失败
	StatusFailed Status = "FAILED"
	// StatusCancelled 已取消
	StatusCancelled Status = "CANCELLED"
)

// IsTerminal 是否为终态
func (s Status) IsTerminal() bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled
}

// Task 数据处理任务
// 任务是沙箱执行的具体工作单元，包含数据下载、执行、结果上传
type Task struct {
	// 核心标识
	ID        ID         `json:"id"`
	SandboxID sandbox.ID `json:"sandbox_id"`

	// 状态
	Status Status `json:"status"`

	// 数据配置
	Data DataConfig `json:"data"`

	// 结果配置
	Result ResultConfig `json:"result"`

	// 执行信息
	ExitCode *int   `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`

	// 时间戳
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// DataConfig 数据配置
type DataConfig struct {
	// MinIO 路径
	DataPath string `json:"data_path"`
	// 加密的 AES 密钥（用沙箱公钥加密）
	EncryptedAESKey string `json:"encrypted_aes_key"`
	// 数据校验和
	Checksum string `json:"checksum"`
	// STS Token（临时访问凭证）
	STSToken *STSToken `json:"sts_token,omitempty"`
}

// STSToken STS 临时凭证
type STSToken struct {
	AccessKey    string    `json:"access_key"`
	SecretKey    string    `json:"secret_key"`
	SessionToken string    `json:"session_token"`
	Expiration   time.Time `json:"expiration"`
}

// IsExpired 检查 Token 是否过期
func (t *STSToken) IsExpired() bool {
	return time.Now().After(t.Expiration)
}

// ResultConfig 结果配置
type ResultConfig struct {
	// 结果上传路径
	ResultPath string `json:"result_path"`
	// 加密的 AES 发送方密钥
	EncryptedSenderKey string `json:"encrypted_sender_key,omitempty"`
	// 结果清单
	Manifest *ResultManifest `json:"manifest,omitempty"`
}

// ResultManifest 结果清单
type ResultManifest struct {
	Files     []ResultFile `json:"files"`
	Timestamp time.Time    `json:"timestamp"`
	ExitCode  int          `json:"exit_code"`
}

// ResultFile 结果文件信息
type ResultFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Checksum string `json:"checksum"`
	Path     string `json:"path"`
}

// NewTask 创建新任务
func NewTask(id ID, sandboxID sandbox.ID, dataConfig DataConfig, resultConfig ResultConfig) (*Task, error) {
	if id == "" {
		return nil, fmt.Errorf("task id is required")
	}
	if sandboxID == "" {
		return nil, fmt.Errorf("sandbox id is required")
	}

	now := time.Now()
	return &Task{
		ID:        id,
		SandboxID: sandboxID,
		Status:    StatusPending,
		Data:      dataConfig,
		Result:    resultConfig,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// MarkPreparing 标记为准备数据中
func (t *Task) MarkPreparing() {
	now := time.Now()
	t.Status = StatusPreparing
	t.StartedAt = &now
	t.UpdatedAt = now
}

// MarkRunning 标记为执行中
func (t *Task) MarkRunning() {
	t.Status = StatusRunning
	t.UpdatedAt = time.Now()
}

// MarkUploading 标记为上传结果中
func (t *Task) MarkUploading() {
	t.Status = StatusUploading
	t.UpdatedAt = time.Now()
}

// MarkCompleted 标记为已完成
func (t *Task) MarkCompleted(exitCode int, manifest *ResultManifest) {
	now := time.Now()
	t.Status = StatusCompleted
	t.ExitCode = &exitCode
	t.Result.Manifest = manifest
	t.CompletedAt = &now
	t.UpdatedAt = now
}

// MarkFailed 标记为失败
func (t *Task) MarkFailed(exitCode int, errMsg string) {
	now := time.Now()
	t.Status = StatusFailed
	t.ExitCode = &exitCode
	t.Error = errMsg
	t.CompletedAt = &now
	t.UpdatedAt = now
}

// MarkCancelled 标记为已取消
func (t *Task) MarkCancelled(reason string) {
	now := time.Now()
	t.Status = StatusCancelled
	t.Error = reason
	t.CompletedAt = &now
	t.UpdatedAt = now
}

// IsCompleted 是否已完成
func (t *Task) IsCompleted() bool {
	return t.Status.IsTerminal()
}

// Duration 获取执行时长
func (t *Task) Duration() time.Duration {
	if t.StartedAt == nil {
		return 0
	}
	if t.CompletedAt != nil {
		return t.CompletedAt.Sub(*t.StartedAt)
	}
	return time.Since(*t.StartedAt)
}
