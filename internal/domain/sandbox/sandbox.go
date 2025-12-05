// Package sandbox 沙箱领域模型
package sandbox

import (
	"fmt"
	"time"
)

// Sandbox 沙箱聚合根
type Sandbox struct {
	// 核心标识
	ID          ID     `json:"id"`
	WorkspaceID string `json:"workspace_id"`

	// 类型与状态
	Type   Type   `json:"type"`
	Status Status `json:"status"`

	// Pod 信息
	Pod PodInfo `json:"pod"`

	// 工件关联
	ArtifactID string `json:"artifact_id,omitempty"`

	// 资源配置
	Resources Resources `json:"resources"`

	// 运行时
	RuntimeClass RuntimeClass `json:"runtime_class"`

	// 证书信息
	Cert CertInfo `json:"cert,omitempty"`

	// 执行结果
	ExitCode *int   `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`

	// 时间戳
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// NewSandbox 创建新的沙箱实例
func NewSandbox(id ID, workspaceID string, sandboxType Type, resources Resources) (*Sandbox, error) {
	if id == "" {
		return nil, fmt.Errorf("sandbox id is required")
	}
	if workspaceID == "" {
		return nil, fmt.Errorf("workspace id is required")
	}
	if !sandboxType.IsValid() {
		return nil, fmt.Errorf("invalid sandbox type: %s", sandboxType)
	}
	if err := resources.Validate(); err != nil {
		return nil, fmt.Errorf("invalid resources: %w", err)
	}

	now := time.Now()
	return &Sandbox{
		ID:           id,
		WorkspaceID:  workspaceID,
		Type:         sandboxType,
		Status:       StatusPending,
		Resources:    resources,
		RuntimeClass: RuntimeKata, // 默认使用 Kata
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// NewDebugSandbox 创建调试沙箱
func NewDebugSandbox(id ID, workspaceID string, resources Resources) (*Sandbox, error) {
	return NewSandbox(id, workspaceID, TypeDebug, resources)
}

// NewAutoSandbox 创建自动执行沙箱（自测或生产）
func NewAutoSandbox(id ID, workspaceID string, sandboxType Type, artifactID string, resources Resources) (*Sandbox, error) {
	if sandboxType != TypeSelfTest && sandboxType != TypeProduction {
		return nil, fmt.Errorf("auto sandbox must be SELF_TEST or PRODUCTION, got: %s", sandboxType)
	}
	if artifactID == "" {
		return nil, fmt.Errorf("artifact id is required for auto sandbox")
	}

	sb, err := NewSandbox(id, workspaceID, sandboxType, resources)
	if err != nil {
		return nil, err
	}
	sb.ArtifactID = artifactID
	return sb, nil
}

// SetPodInfo 设置 Pod 信息
func (s *Sandbox) SetPodInfo(podName, namespace string) {
	s.Pod = PodInfo{
		PodName:   podName,
		Namespace: namespace,
	}
	s.UpdatedAt = time.Now()
}

// SetCertInfo 设置证书信息
func (s *Sandbox) SetCertInfo(fingerprint string, notBefore, notAfter int64) {
	s.Cert = CertInfo{
		Fingerprint: fingerprint,
		NotBefore:   notBefore,
		NotAfter:    notAfter,
	}
	s.UpdatedAt = time.Now()
}

// TransitionTo 状态转换
func (s *Sandbox) TransitionTo(newStatus Status) error {
	if !s.Status.CanTransitionTo(newStatus) {
		return fmt.Errorf("invalid state transition: %s -> %s", s.Status, newStatus)
	}

	now := time.Now()
	s.Status = newStatus
	s.UpdatedAt = now

	// 设置特殊时间戳
	switch newStatus {
	case StatusRunning:
		s.StartedAt = &now
	case StatusSuccess, StatusFailed, StatusStopped:
		s.CompletedAt = &now
	}

	return nil
}

// MarkCreating 标记为创建中
func (s *Sandbox) MarkCreating() error {
	return s.TransitionTo(StatusCreating)
}

// MarkRunning 标记为运行中
func (s *Sandbox) MarkRunning() error {
	return s.TransitionTo(StatusRunning)
}

// MarkSuccess 标记为成功完成
func (s *Sandbox) MarkSuccess(exitCode int) error {
	s.ExitCode = &exitCode
	return s.TransitionTo(StatusSuccess)
}

// MarkFailed 标记为失败
func (s *Sandbox) MarkFailed(exitCode int, errMsg string) error {
	s.ExitCode = &exitCode
	s.Error = errMsg
	return s.TransitionTo(StatusFailed)
}

// MarkStopped 标记为已停止
func (s *Sandbox) MarkStopped() error {
	return s.TransitionTo(StatusStopped)
}

// MarkDeleted 标记为已删除
func (s *Sandbox) MarkDeleted() error {
	return s.TransitionTo(StatusDeleted)
}

// CanConnect 是否可以连接 Terminal
func (s *Sandbox) CanConnect() bool {
	return s.Type.SupportsTerminal() && s.Status.IsRunning()
}

// IsCompleted 是否已完成（终态）
func (s *Sandbox) IsCompleted() bool {
	return s.Status.IsTerminal()
}

// GetNamespace 获取沙箱所属 Namespace
func (s *Sandbox) GetNamespace(prefix string) string {
	return fmt.Sprintf("%s%s", prefix, s.WorkspaceID)
}

// GetPodName 获取 Pod 名称
func (s *Sandbox) GetPodName() string {
	if s.Pod.PodName != "" {
		return s.Pod.PodName
	}
	return fmt.Sprintf("sandbox-%s", s.ID)
}
