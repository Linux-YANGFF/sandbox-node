package types

// 占位类型：在未接入真实 proto 生成代码前用于编译

// ---- Node service placeholders ----

type RegisterNodeRequest struct {
	NodeId string
}

type RegisterNodeResponse struct {
	Status string
}

type HeartbeatRequest struct {
	NodeId string
}

type HeartbeatResponse struct {
	Alive bool
}

// ---- Storage service placeholders ----

// StorageType 存储类型枚举（占位，后续可扩展）
type StorageType string

const (
	StorageTypeMinio StorageType = "MINIO"
)

// SecretRef 用于引用 K8s Secret 中的字段
type SecretRef struct {
	Name string
	Key  string
}

// RegisterStorageRequest 注册/更新存储的请求
type RegisterStorageRequest struct {
	NodeId        string
	StorageId     string
	StorageType   StorageType
	Endpoint      string
	Region        string
	UseSSL        bool
	PathStyle     bool
	Bucket        string
	Prefix        string
	TimeoutMs     int64
	Metadata      map[string]string
	AccessKey     string     // 可选：直接传入静态 AK
	SecretKey     string     // 可选：直接传入静态 SK
	SessionToken  string     // 可选：STS token
	CredentialRef *SecretRef // 推荐：引用 Secret 存储凭证
	TLSSkipVerify bool       // 仅测试环境使用
}

type RegisterStorageResponse struct {
	Status   string
	Healthy  bool
	Message  string
	Endpoint string
}

type GetStorageStatusRequest struct {
	StorageId string
}

type GetStorageStatusResponse struct {
	StorageId     string
	StorageType   StorageType
	Healthy       bool
	Message       string
	LastCheckedAt int64
	Endpoint      string
	Bucket        string
}
