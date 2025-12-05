// Package sandbox 沙箱领域模型
package sandbox

import "fmt"

// ID 沙箱唯一标识
type ID string

func (id ID) String() string {
	return string(id)
}

// Type 沙箱类型
type Type string

const (
	// TypeDebug 调试沙箱 - 支持 Terminal 交互，/work/code 可读写
	TypeDebug Type = "DEBUG"
	// TypeSelfTest 自测沙箱 - 自动执行 run.sh，/work/code 只读
	TypeSelfTest Type = "SELF_TEST"
	// TypeProduction 生产沙箱 - 处理生产数据，/work/code 只读
	TypeProduction Type = "PRODUCTION"
)

// IsValid 验证沙箱类型是否有效
func (t Type) IsValid() bool {
	switch t {
	case TypeDebug, TypeSelfTest, TypeProduction:
		return true
	default:
		return false
	}
}

// SupportsTerminal 是否支持 Terminal 连接
func (t Type) SupportsTerminal() bool {
	return t == TypeDebug
}

// IsAutoRun 是否自动执行
func (t Type) IsAutoRun() bool {
	return t == TypeSelfTest || t == TypeProduction
}

// Status 沙箱状态
type Status string

const (
	// StatusPending 等待创建
	StatusPending Status = "PENDING"
	// StatusCreating 创建中
	StatusCreating Status = "CREATING"
	// StatusRunning 运行中
	StatusRunning Status = "RUNNING"
	// StatusSuccess 执行成功
	StatusSuccess Status = "SUCCESS"
	// StatusFailed 执行失败
	StatusFailed Status = "FAILED"
	// StatusStopped 已停止
	StatusStopped Status = "STOPPED"
	// StatusDeleted 已删除
	StatusDeleted Status = "DELETED"
)

// IsTerminal 是否为终态
func (s Status) IsTerminal() bool {
	switch s {
	case StatusSuccess, StatusFailed, StatusStopped, StatusDeleted:
		return true
	default:
		return false
	}
}

// IsRunning 是否正在运行
func (s Status) IsRunning() bool {
	return s == StatusRunning
}

// CanTransitionTo 检查状态转换是否合法
func (s Status) CanTransitionTo(target Status) bool {
	validTransitions := map[Status][]Status{
		StatusPending:  {StatusCreating, StatusDeleted},
		StatusCreating: {StatusRunning, StatusFailed, StatusDeleted},
		StatusRunning:  {StatusSuccess, StatusFailed, StatusStopped},
		StatusSuccess:  {StatusDeleted},
		StatusFailed:   {StatusDeleted},
		StatusStopped:  {StatusDeleted},
	}

	allowed, ok := validTransitions[s]
	if !ok {
		return false
	}
	for _, t := range allowed {
		if t == target {
			return true
		}
	}
	return false
}

// RuntimeClass 运行时类别
type RuntimeClass string

const (
	// RuntimeKata Kata Containers 运行时
	RuntimeKata RuntimeClass = "kata"
	// RuntimeTEE TEE (可信执行环境) 运行时
	RuntimeTEE RuntimeClass = "tee"
)

// Resources 资源配置
type Resources struct {
	CPU     string `json:"cpu"`     // CPU 配额，如 "2", "500m"
	Memory  string `json:"memory"`  // 内存配额，如 "4Gi", "512Mi"
	Storage string `json:"storage"` // 存储配额，如 "10Gi"
}

// Validate 验证资源配置
func (r Resources) Validate() error {
	if r.CPU == "" {
		return fmt.Errorf("cpu is required")
	}
	if r.Memory == "" {
		return fmt.Errorf("memory is required")
	}
	return nil
}

// DefaultResources 返回默认资源配置
func DefaultResources() Resources {
	return Resources{
		CPU:     "2",
		Memory:  "4Gi",
		Storage: "10Gi",
	}
}

// PodInfo Pod 相关信息
type PodInfo struct {
	PodName   string `json:"pod_name"`
	Namespace string `json:"namespace"`
	NodeName  string `json:"node_name,omitempty"`
	PodIP     string `json:"pod_ip,omitempty"`
}

// CertInfo 证书信息
type CertInfo struct {
	Fingerprint string `json:"fingerprint"`
	NotBefore   int64  `json:"not_before"`
	NotAfter    int64  `json:"not_after"`
}
