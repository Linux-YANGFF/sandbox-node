// Package metrics 提供Prometheus指标收集功能
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// SandboxTotal 沙箱总数
	SandboxTotal = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "sandbox_agent",
			Name:      "sandbox_total",
			Help:      "Total number of sandboxes",
		},
		[]string{"node_id", "type", "status"},
	)

	// SandboxCreated 沙箱创建次数
	SandboxCreated = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "sandbox_created_total",
			Help:      "Total number of sandboxes created",
		},
		[]string{"node_id", "type"},
	)

	// SandboxDeleted 沙箱删除次数
	SandboxDeleted = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "sandbox_deleted_total",
			Help:      "Total number of sandboxes deleted",
		},
		[]string{"node_id", "type"},
	)

	// SandboxDuration 沙箱运行时长
	SandboxDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "sandbox_agent",
			Name:      "sandbox_duration_seconds",
			Help:      "Duration of sandbox execution in seconds",
			Buckets:   []float64{60, 300, 600, 1800, 3600, 7200},
		},
		[]string{"node_id", "type", "status"},
	)

	// PodStartupLatency Pod启动延迟
	PodStartupLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "sandbox_agent",
			Name:      "pod_startup_latency_seconds",
			Help:      "Pod startup latency in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"node_id", "runtime_class"},
	)

	// APIRequestDuration API请求耗时
	APIRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "sandbox_agent",
			Name:      "api_request_duration_seconds",
			Help:      "API request duration in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method", "path", "status"},
	)

	// APIRequestTotal API请求总数
	APIRequestTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "api_request_total",
			Help:      "Total number of API requests",
		},
		[]string{"method", "path", "status"},
	)

	// GRPCRequestDuration gRPC请求耗时
	GRPCRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "sandbox_agent",
			Name:      "grpc_request_duration_seconds",
			Help:      "gRPC request duration in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"method", "status"},
	)

	// HeartbeatLatency 心跳延迟
	HeartbeatLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "sandbox_agent",
			Name:      "heartbeat_latency_seconds",
			Help:      "Heartbeat latency in seconds",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1.0},
		},
		[]string{"node_id"},
	)

	// ConnectionStatus 连接状态（1=连接，0=断开）
	ConnectionStatus = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "sandbox_agent",
			Name:      "connection_status",
			Help:      "Connection status (1=connected, 0=disconnected)",
		},
		[]string{"node_id", "target"},
	)

	// DataTransferBytes 数据传输字节数
	DataTransferBytes = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "data_transfer_bytes_total",
			Help:      "Total bytes transferred",
		},
		[]string{"node_id", "direction", "type"},
	)

	// ArtifactOperations 工件操作次数
	ArtifactOperations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "artifact_operations_total",
			Help:      "Total number of artifact operations",
		},
		[]string{"node_id", "operation", "status"},
	)

	// CertOperations 证书操作次数
	CertOperations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "sandbox_agent",
			Name:      "cert_operations_total",
			Help:      "Total number of certificate operations",
		},
		[]string{"node_id", "operation", "status"},
	)

	// TerminalSessions 活跃Terminal会话数
	TerminalSessions = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "sandbox_agent",
			Name:      "terminal_sessions_active",
			Help:      "Number of active terminal sessions",
		},
		[]string{"node_id"},
	)
)

// RecordSandboxCreation 记录沙箱创建
func RecordSandboxCreation(nodeID, sandboxType string) {
	SandboxCreated.WithLabelValues(nodeID, sandboxType).Inc()
	SandboxTotal.WithLabelValues(nodeID, sandboxType, "CREATING").Inc()
}

// RecordSandboxDeletion 记录沙箱删除
func RecordSandboxDeletion(nodeID, sandboxType string) {
	SandboxDeleted.WithLabelValues(nodeID, sandboxType).Inc()
	SandboxTotal.WithLabelValues(nodeID, sandboxType, "DELETED").Dec()
}

// UpdateSandboxStatus 更新沙箱状态
func UpdateSandboxStatus(nodeID, sandboxType, oldStatus, newStatus string) {
	if oldStatus != "" {
		SandboxTotal.WithLabelValues(nodeID, sandboxType, oldStatus).Dec()
	}
	if newStatus != "" {
		SandboxTotal.WithLabelValues(nodeID, sandboxType, newStatus).Inc()
	}
}

// RecordPodStartup 记录Pod启动
func RecordPodStartup(nodeID, runtimeClass string, duration float64) {
	PodStartupLatency.WithLabelValues(nodeID, runtimeClass).Observe(duration)
}

// RecordAPIRequest 记录API请求
func RecordAPIRequest(method, path, status string, duration float64) {
	APIRequestTotal.WithLabelValues(method, path, status).Inc()
	APIRequestDuration.WithLabelValues(method, path, status).Observe(duration)
}

// RecordHeartbeat 记录心跳
func RecordHeartbeat(nodeID string, latency float64) {
	HeartbeatLatency.WithLabelValues(nodeID).Observe(latency)
}

// SetConnectionStatus 设置连接状态
func SetConnectionStatus(nodeID, target string, connected bool) {
	status := 0.0
	if connected {
		status = 1.0
	}
	ConnectionStatus.WithLabelValues(nodeID, target).Set(status)
}

// RecordDataTransfer 记录数据传输
func RecordDataTransfer(nodeID, direction, dataType string, bytes int64) {
	DataTransferBytes.WithLabelValues(nodeID, direction, dataType).Add(float64(bytes))
}

