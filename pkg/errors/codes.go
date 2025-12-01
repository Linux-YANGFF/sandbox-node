package errors

// ErrorCode 错误码类型
type ErrorCode string

const (
	// CodeOK 成功
	CodeOK ErrorCode = "OK"

	// CodeUnknown 未知错误
	CodeUnknown ErrorCode = "UNKNOWN"

	// CodeInvalidArgument 无效参数
	CodeInvalidArgument ErrorCode = "INVALID_ARGUMENT"

	// CodeInvalidRequest 无效请求
	CodeInvalidRequest ErrorCode = "INVALID_REQUEST"

	// CodeNotFound 资源不存在
	CodeNotFound ErrorCode = "NOT_FOUND"

	// CodeAlreadyExists 资源已存在
	CodeAlreadyExists ErrorCode = "ALREADY_EXISTS"

	// CodeUnauthorized 未认证
	CodeUnauthorized ErrorCode = "UNAUTHORIZED"

	// CodeForbidden 无权限
	CodeForbidden ErrorCode = "FORBIDDEN"

	// CodeResourceExhausted 资源耗尽
	CodeResourceExhausted ErrorCode = "RESOURCE_EXHAUSTED"

	// CodeFailedPrecondition 前置条件失败
	CodeFailedPrecondition ErrorCode = "FAILED_PRECONDITION"

	// CodeAborted 操作中止
	CodeAborted ErrorCode = "ABORTED"

	// CodeOutOfRange 超出范围
	CodeOutOfRange ErrorCode = "OUT_OF_RANGE"

	// CodeUnimplemented 未实现
	CodeUnimplemented ErrorCode = "UNIMPLEMENTED"

	// CodeInternal 内部错误
	CodeInternal ErrorCode = "INTERNAL"

	// CodeUnavailable 服务不可用
	CodeUnavailable ErrorCode = "UNAVAILABLE"

	// CodeDeadlineExceeded 超时
	CodeDeadlineExceeded ErrorCode = "DEADLINE_EXCEEDED"

	// CodeConflict 冲突
	CodeConflict ErrorCode = "CONFLICT"

	// --- 业务错误码 ---

	// CodeSandboxNotFound 沙箱不存在
	CodeSandboxNotFound ErrorCode = "SANDBOX_NOT_FOUND"

	// CodeSandboxAlreadyExists 沙箱已存在
	CodeSandboxAlreadyExists ErrorCode = "SANDBOX_ALREADY_EXISTS"

	// CodeSandboxNotRunning 沙箱未运行
	CodeSandboxNotRunning ErrorCode = "SANDBOX_NOT_RUNNING"

	// CodeSandboxCreateFailed 沙箱创建失败
	CodeSandboxCreateFailed ErrorCode = "SANDBOX_CREATE_FAILED"

	// CodeSandboxDeleteFailed 沙箱删除失败
	CodeSandboxDeleteFailed ErrorCode = "SANDBOX_DELETE_FAILED"

	// CodePodNotFound Pod不存在
	CodePodNotFound ErrorCode = "POD_NOT_FOUND"

	// CodePodCreateFailed Pod创建失败
	CodePodCreateFailed ErrorCode = "POD_CREATE_FAILED"

	// CodePodDeleteFailed Pod删除失败
	CodePodDeleteFailed ErrorCode = "POD_DELETE_FAILED"

	// CodeNamespaceNotFound Namespace不存在
	CodeNamespaceNotFound ErrorCode = "NAMESPACE_NOT_FOUND"

	// CodeNamespaceCreateFailed Namespace创建失败
	CodeNamespaceCreateFailed ErrorCode = "NAMESPACE_CREATE_FAILED"

	// CodeArtifactNotFound 工件不存在
	CodeArtifactNotFound ErrorCode = "ARTIFACT_NOT_FOUND"

	// CodeArtifactUploadFailed 工件上传失败
	CodeArtifactUploadFailed ErrorCode = "ARTIFACT_UPLOAD_FAILED"

	// CodeArtifactDownloadFailed 工件下载失败
	CodeArtifactDownloadFailed ErrorCode = "ARTIFACT_DOWNLOAD_FAILED"

	// CodeDataNotFound 数据不存在
	CodeDataNotFound ErrorCode = "DATA_NOT_FOUND"

	// CodeDataDecryptFailed 数据解密失败
	CodeDataDecryptFailed ErrorCode = "DATA_DECRYPT_FAILED"

	// CodeDataEncryptFailed 数据加密失败
	CodeDataEncryptFailed ErrorCode = "DATA_ENCRYPT_FAILED"

	// CodeCertGenerateFailed 证书生成失败
	CodeCertGenerateFailed ErrorCode = "CERT_GENERATE_FAILED"

	// CodeCertNotFound 证书不存在
	CodeCertNotFound ErrorCode = "CERT_NOT_FOUND"

	// CodeCertInvalid 证书无效
	CodeCertInvalid ErrorCode = "CERT_INVALID"

	// CodeCertExpired 证书过期
	CodeCertExpired ErrorCode = "CERT_EXPIRED"

	// CodeK8sClientError K8s客户端错误
	CodeK8sClientError ErrorCode = "K8S_CLIENT_ERROR"

	// CodeMinioClientError MinIO客户端错误
	CodeMinioClientError ErrorCode = "MINIO_CLIENT_ERROR"

	// CodeConfigLoadFailed 配置加载失败
	CodeConfigLoadFailed ErrorCode = "CONFIG_LOAD_FAILED"

	// CodeConfigInvalid 配置无效
	CodeConfigInvalid ErrorCode = "CONFIG_INVALID"

	// CodeGRPCConnectionFailed gRPC连接失败
	CodeGRPCConnectionFailed ErrorCode = "GRPC_CONNECTION_FAILED"

	// CodeTerminalSessionFailed Terminal会话失败
	CodeTerminalSessionFailed ErrorCode = "TERMINAL_SESSION_FAILED"
)

// String 返回错误码字符串
func (c ErrorCode) String() string {
	return string(c)
}

