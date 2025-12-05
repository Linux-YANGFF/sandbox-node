// Package config 提供基于viper的配置管理功能
package config

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/go-playground/validator/v10"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Config 应用配置结构
type Config struct {
	Node        NodeConfig        `mapstructure:"node" validate:"required"`
	Center      CenterConfig      `mapstructure:"center" validate:"required"`
	API         APIConfig         `mapstructure:"api" validate:"required"`
	Gateway     GatewayConfig     `mapstructure:"gateway" validate:"required"`
	Runtime     RuntimeConfig     `mapstructure:"runtime" validate:"required"`
	Storage     StorageConfig     `mapstructure:"storage" validate:"required"`
	Logging     LoggingConfig     `mapstructure:"logging" validate:"required"`
	Metrics     MetricsConfig     `mapstructure:"metrics"`
	Heartbeat   HeartbeatConfig   `mapstructure:"heartbeat" validate:"required"`
	Cert        CertConfig        `mapstructure:"cert"`
	Terminal    TerminalConfig    `mapstructure:"terminal"`
	Performance PerformanceConfig `mapstructure:"performance"`
	Database    DatabaseConfig    `mapstructure:"database"`
}

// GatewayConfig 网关配置
type GatewayConfig struct {
	Enabled      bool          `mapstructure:"enabled"`
	ListenAddr   string        `mapstructure:"listen_addr"`
	TLSEnabled   bool          `mapstructure:"tls_enabled"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

// NodeConfig 节点配置
type NodeConfig struct {
	NodeID      string            `mapstructure:"node_id" validate:"required"`
	DeployToken string            `mapstructure:"deploy_token"`
	Labels      map[string]string `mapstructure:"labels"`
}

// CenterConfig 中心节点配置
type CenterConfig struct {
	Endpoint string        `mapstructure:"endpoint" validate:"required,url"`
	Timeout  time.Duration `mapstructure:"timeout" validate:"required"`
	TLS      TLSConfig     `mapstructure:"tls"`
	Retry    RetryConfig   `mapstructure:"retry"`
}

// TLSConfig TLS配置
type TLSConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	CAFile   string `mapstructure:"ca_file"`
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
}

// RetryConfig 重试配置
type RetryConfig struct {
	MaxAttempts int             `mapstructure:"max_attempts" validate:"min=1,max=10"`
	Backoff     []time.Duration `mapstructure:"backoff"`
}

// APIConfig API服务配置
type APIConfig struct {
	REST RESTConfig `mapstructure:"rest"`
	GRPC GRPCConfig `mapstructure:"grpc"`
}

// RESTConfig REST API配置
type RESTConfig struct {
	ListenAddr     string        `mapstructure:"listen_addr" validate:"required"`
	TLSEnabled     bool          `mapstructure:"tls_enabled"`
	ReadTimeout    time.Duration `mapstructure:"read_timeout"`
	WriteTimeout   time.Duration `mapstructure:"write_timeout"`
	MaxHeaderBytes int           `mapstructure:"max_header_bytes"`
}

// GRPCConfig gRPC配置
type GRPCConfig struct {
	ListenAddr     string `mapstructure:"listen_addr"`
	MaxRecvMsgSize int    `mapstructure:"max_recv_msg_size"`
	MaxSendMsgSize int    `mapstructure:"max_send_msg_size"`
}

// RuntimeConfig 运行时配置
type RuntimeConfig struct {
	KataRuntimeClass   string `mapstructure:"kata_runtime_class" validate:"required"`
	TEERuntimeClass    string `mapstructure:"tee_runtime_class"`
	DefaultRuntime     string `mapstructure:"default_runtime" validate:"required,oneof=kata tee"`
	PodNamespacePrefix string `mapstructure:"pod_namespace_prefix" validate:"required"`
	Kubeconfig         string `mapstructure:"kubeconfig"`
	SandboxRoot        string `mapstructure:"sandbox_root" validate:"required"`
}

// StorageConfig 存储配置
type StorageConfig struct {
	MinioEndpoint  string `mapstructure:"minio_endpoint" validate:"required"`
	MinioUseSSL    bool   `mapstructure:"minio_use_ssl"`
	MinioRegion    string `mapstructure:"minio_region"`
	ArtifactBucket string `mapstructure:"artifact_bucket" validate:"required"`
	DataBucket     string `mapstructure:"data_bucket" validate:"required"`
	ResultBucket   string `mapstructure:"result_bucket"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Level        string `mapstructure:"level" validate:"required,oneof=debug info warn error fatal"`
	Format       string `mapstructure:"format" validate:"required,oneof=json console"`
	Output       string `mapstructure:"output" validate:"required"`
	MaxSize      int    `mapstructure:"max_size" validate:"min=1"`
	MaxBackups   int    `mapstructure:"max_backups" validate:"min=0"`
	MaxAge       int    `mapstructure:"max_age" validate:"min=0"`
	Compress     bool   `mapstructure:"compress"`
	AuditEnabled bool   `mapstructure:"audit_enabled"`
	AuditFile    string `mapstructure:"audit_file"`
}

// MetricsConfig 监控配置
type MetricsConfig struct {
	Enabled   bool   `mapstructure:"enabled"`
	Port      int    `mapstructure:"port" validate:"min=1,max=65535"`
	Path      string `mapstructure:"path" validate:"required"`
	Namespace string `mapstructure:"namespace"`
}

// HeartbeatConfig 心跳配置
type HeartbeatConfig struct {
	Interval time.Duration `mapstructure:"interval" validate:"required"`
	Timeout  time.Duration `mapstructure:"timeout" validate:"required,gtfield=Interval"`
}

// CertConfig 证书配置
type CertConfig struct {
	CAKeySize        int    `mapstructure:"ca_key_size" validate:"min=2048"`
	CertKeySize      int    `mapstructure:"cert_key_size" validate:"min=2048"`
	CertValidityDays int    `mapstructure:"cert_validity_days" validate:"min=1"`
	CADir            string `mapstructure:"ca_dir" validate:"required"`
	CertDir          string `mapstructure:"cert_dir" validate:"required"`
}

// TerminalConfig Terminal代理配置
type TerminalConfig struct {
	Enabled               bool          `mapstructure:"enabled"`
	ListenAddr            string        `mapstructure:"listen_addr"`
	TokenSecret           string        `mapstructure:"token_secret"`
	MaxSessionsPerSandbox int           `mapstructure:"max_sessions_per_sandbox" validate:"min=1"`
	SessionTimeout        time.Duration `mapstructure:"session_timeout"`
	ReadBufferSize        int           `mapstructure:"read_buffer_size" validate:"min=512"`
	WriteBufferSize       int           `mapstructure:"write_buffer_size" validate:"min=512"`
}

// PerformanceConfig 性能配置
type PerformanceConfig struct {
	MaxConcurrentTasks int `mapstructure:"max_concurrent_tasks" validate:"min=1"`
	WorkerPoolSize     int `mapstructure:"worker_pool_size" validate:"min=1"`
	PodWatchBufferSize int `mapstructure:"pod_watch_buffer_size" validate:"min=1"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	Driver       string `mapstructure:"driver"` // sqlite
	DSN          string `mapstructure:"dsn"`    // e.g. file:/var/lib/sandbox-node/sandbox.db?cache=shared&_fk=1
	MaxOpenConns int    `mapstructure:"max_open_conns"`
	MaxIdleConns int    `mapstructure:"max_idle_conns"`
}

var (
	// globalConfig 全局配置实例
	globalConfig *Config
	// validate 验证器实例
	validate = validator.New()
	// mu 保护全局配置
	mu sync.RWMutex
	// listeners 配置变更监听器
	listeners []func(*Config)
)

// Load 从文件加载配置
func Load(configFile string) (*Config, error) {
	v := viper.New()

	// 设置配置文件
	if configFile != "" {
		v.SetConfigFile(configFile)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("./configs")
		v.AddConfigPath(".")
		v.AddConfigPath("/etc/sandbox")
	}

	// 支持环境变量
	v.SetEnvPrefix("SANDBOX")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// 读取配置文件
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// 解析配置
	var config Config
	if err := v.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// 验证配置
	if err := validate.Struct(&config); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// 保存到全局变量
	mu.Lock()
	globalConfig = &config
	mu.Unlock()

	// 启用热加载
	v.WatchConfig()
	v.OnConfigChange(func(e fsnotify.Event) {
		logger.Info("Config file changed", zap.String("name", e.Name))
		var newConfig Config
		if err := v.Unmarshal(&newConfig); err != nil {
			logger.Error("Failed to unmarshal new config", zap.Error(err))
			return
		}
		if err := validate.Struct(&newConfig); err != nil {
			logger.Error("New config validation failed", zap.Error(err))
			return
		}

		// 更新全局配置
		mu.Lock()
		globalConfig = &newConfig
		mu.Unlock()

		// 通知监听器
		notifyListeners(&newConfig)
	})

	return &config, nil
}

// Get 获取全局配置
func Get() *Config {
	mu.RLock()
	defer mu.RUnlock()
	return globalConfig
}

// RegisterListener 注册配置变更监听器
func RegisterListener(l func(*Config)) {
	mu.Lock()
	defer mu.Unlock()
	listeners = append(listeners, l)
}

func notifyListeners(c *Config) {
	mu.RLock()
	defer mu.RUnlock()
	for _, l := range listeners {
		go l(c) // 异步通知
	}
}
