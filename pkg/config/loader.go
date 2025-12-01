package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// LoadFromFile 从指定文件加载配置
func LoadFromFile(path string) (*Config, error) {
	// 检查文件是否存在
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("config file not found: %s", path)
	}

	return Load(path)
}

// LoadDefault 加载默认配置
func LoadDefault() (*Config, error) {
	// 按优先级搜索配置文件
	searchPaths := []string{
		"./configs/config.yaml",
		"./config.yaml",
		"/etc/sandbox/config.yaml",
		filepath.Join(os.Getenv("HOME"), ".sandbox/config.yaml"),
	}

	for _, path := range searchPaths {
		if _, err := os.Stat(path); err == nil {
			return LoadFromFile(path)
		}
	}

	return nil, fmt.Errorf("no config file found in default locations")
}

// Validate 验证配置
func Validate(cfg *Config) error {
	return validate.Struct(cfg)
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		Node: NodeConfig{
			NodeID:      "",
			DeployToken: "",
			Labels:      make(map[string]string),
		},
		Center: CenterConfig{
			Endpoint: "grpcs://center.privcalc.com:7443",
			Timeout:  30000000000, // 30s
			TLS: TLSConfig{
				Enabled:  true,
				CAFile:   "/etc/sandbox/ca/ca.crt",
				CertFile: "/etc/sandbox/certs/node.crt",
				KeyFile:  "/etc/sandbox/certs/node.key",
			},
			Retry: RetryConfig{
				MaxAttempts: 5,
				Backoff: []time.Duration{
					1000000000,  // 1s
					2000000000,  // 2s
					4000000000,  // 4s
					8000000000,  // 8s
					16000000000, // 16s
				},
			},
		},
		API: APIConfig{
			REST: RESTConfig{
				ListenAddr:     ":9000",
				TLSEnabled:     false,
				ReadTimeout:    30000000000, // 30s
				WriteTimeout:   30000000000, // 30s
				MaxHeaderBytes: 1048576,     // 1MB
			},
			GRPC: GRPCConfig{
				ListenAddr:     ":9001",
				MaxRecvMsgSize: 16777216, // 16MB
				MaxSendMsgSize: 16777216, // 16MB
			},
		},
		Runtime: RuntimeConfig{
			KataRuntimeClass:   "kata-qemu",
			TEERuntimeClass:    "tdx-qemu",
			DefaultRuntime:     "kata",
			PodNamespacePrefix: "sandbox-ws-",
			Kubeconfig:         "",
			SandboxRoot:        "/opt/sandbox",
		},
		Storage: StorageConfig{
			MinioEndpoint:  "https://minio.privcalc.com:9000",
			MinioUseSSL:    true,
			MinioRegion:    "us-east-1",
			ArtifactBucket: "sandbox-artifacts",
			DataBucket:     "sandbox-data",
			ResultBucket:   "sandbox-results",
		},
		Logging: LoggingConfig{
			Level:        "info",
			Format:       "json",
			Output:       "/var/log/sandbox/agent.log",
			MaxSize:      100,
			MaxBackups:   10,
			MaxAge:       30,
			Compress:     true,
			AuditEnabled: true,
			AuditFile:    "/var/log/sandbox/audit.log",
		},
		Metrics: MetricsConfig{
			Enabled:   true,
			Port:      9090,
			Path:      "/metrics",
			Namespace: "sandbox_agent",
		},
		Heartbeat: HeartbeatConfig{
			Interval: 30000000000, // 30s
			Timeout:  90000000000, // 90s
		},
		Cert: CertConfig{
			CAKeySize:        4096,
			CertKeySize:      4096,
			CertValidityDays: 365,
			CADir:            "/etc/sandbox/ca",
			CertDir:          "/mnt/certs",
		},
		Terminal: TerminalConfig{
			Enabled:               false,
			ListenAddr:            ":8080",
			TokenSecret:           "",
			MaxSessionsPerSandbox: 3,
			SessionTimeout:        1800000000000, // 30min
			ReadBufferSize:        1024,
			WriteBufferSize:       1024,
		},
		Performance: PerformanceConfig{
			MaxConcurrentTasks: 10,
			WorkerPoolSize:     5,
			PodWatchBufferSize: 100,
		},
	}
}
