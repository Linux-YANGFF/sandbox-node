package artifact

// CRD 封装：用于以自定义资源方式持久化工件元数据。
// 控制面可将 spec/status 同步到 K8s CRD，节点侧只需依赖该结构体。

// Resource 工件 CRD 资源表示（占位）
type Resource struct {
	Spec   Spec       `json:"spec"`
	Status StatusSpec `json:"status"`
}

// Spec 工件期望状态
type Spec struct {
	ID          ID     `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	SandboxID   string `json:"sandbox_id"`

	Path         string `json:"path"`          // 本地存储路径（相对或绝对）
	Checksum     string `json:"checksum"`      // SHA256
	Size         int64  `json:"size"`          // 字节
	EntryCommand string `json:"entry_command"` // 入口命令
}

// StatusSpec 工件运行态
type StatusSpec struct {
	State   Status `json:"state"`
	Message string `json:"message,omitempty"`
}
