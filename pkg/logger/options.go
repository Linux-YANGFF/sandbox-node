package logger

// Options 日志配置选项
type Options struct {
	// Level 日志级别: debug, info, warn, error, fatal
	Level string `json:"level" yaml:"level"`

	// Format 日志格式: json, console
	Format string `json:"format" yaml:"format"`

	// Output 日志输出路径，stdout表示标准输出
	Output string `json:"output" yaml:"output"`

	// MaxSize 单个日志文件最大大小(MB)
	MaxSize int `json:"max_size" yaml:"max_size"`

	// MaxBackups 保留的旧日志文件数量
	MaxBackups int `json:"max_backups" yaml:"max_backups"`

	// MaxAge 保留日志文件的最大天数
	MaxAge int `json:"max_age" yaml:"max_age"`

	// Compress 是否压缩旧日志文件
	Compress bool `json:"compress" yaml:"compress"`

	// AuditEnabled 是否启用审计日志
	AuditEnabled bool `json:"audit_enabled" yaml:"audit_enabled"`

	// AuditFile 审计日志文件路径
	AuditFile string `json:"audit_file" yaml:"audit_file"`
}

// DefaultOptions 返回默认日志配置
func DefaultOptions() *Options {
	return &Options{
		Level:        "info",
		Format:       "console",
		Output:       "stdout",
		MaxSize:      100,
		MaxBackups:   10,
		MaxAge:       30,
		Compress:     true,
		AuditEnabled: false,
		AuditFile:    "/var/log/sandbox/audit.log",
	}
}

// Validate 验证配置
func (o *Options) Validate() error {
	// 验证日志级别
	validLevels := map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
		"fatal": true,
		"panic": true,
	}
	if !validLevels[o.Level] {
		o.Level = "info"
	}

	// 验证日志格式
	if o.Format != "json" && o.Format != "console" {
		o.Format = "console"
	}

	// 验证日志文件配置
	if o.MaxSize <= 0 {
		o.MaxSize = 100
	}
	if o.MaxBackups < 0 {
		o.MaxBackups = 10
	}
	if o.MaxAge < 0 {
		o.MaxAge = 30
	}

	return nil
}

// Apply 应用选项修改器
func (o *Options) Apply(opts ...Option) {
	for _, opt := range opts {
		opt(o)
	}
}

// Option 选项修改器函数
type Option func(*Options)

// WithLevel 设置日志级别
func WithLevel(level string) Option {
	return func(o *Options) {
		o.Level = level
	}
}

// WithFormat 设置日志格式
func WithFormat(format string) Option {
	return func(o *Options) {
		o.Format = format
	}
}

// WithOutput 设置日志输出
func WithOutput(output string) Option {
	return func(o *Options) {
		o.Output = output
	}
}

// WithMaxSize 设置单个日志文件最大大小
func WithMaxSize(size int) Option {
	return func(o *Options) {
		o.MaxSize = size
	}
}

// WithMaxBackups 设置保留的旧日志文件数量
func WithMaxBackups(backups int) Option {
	return func(o *Options) {
		o.MaxBackups = backups
	}
}

// WithMaxAge 设置保留日志文件的最大天数
func WithMaxAge(age int) Option {
	return func(o *Options) {
		o.MaxAge = age
	}
}

// WithCompress 设置是否压缩旧日志文件
func WithCompress(compress bool) Option {
	return func(o *Options) {
		o.Compress = compress
	}
}

// WithAudit 启用审计日志
func WithAudit(enabled bool, file string) Option {
	return func(o *Options) {
		o.AuditEnabled = enabled
		o.AuditFile = file
	}
}

