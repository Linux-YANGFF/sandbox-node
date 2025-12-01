// Package logger 提供基于zap的结构化日志功能
package logger

import (
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	// globalLogger 全局日志实例
	globalLogger *zap.Logger
	// globalSugar 全局Sugar日志实例（用于更友好的API）
	globalSugar *zap.SugaredLogger
	// auditLogger 审计日志实例
	auditLogger *zap.Logger
)

// InitLogger 初始化全局日志器
func InitLogger(opts *Options) error {
	// 创建主日志器
	logger, err := newLogger(opts, false)
	if err != nil {
		return err
	}
	globalLogger = logger
	globalSugar = logger.Sugar()

	// 创建审计日志器（如果启用）
	if opts.AuditEnabled {
		auditOpts := &Options{
			Level:      "info",
			Format:     "json",
			Output:     opts.AuditFile,
			MaxSize:    opts.MaxSize,
			MaxBackups: opts.MaxBackups,
			MaxAge:     opts.MaxAge,
			Compress:   opts.Compress,
		}
		audit, err := newLogger(auditOpts, true)
		if err != nil {
			return err
		}
		auditLogger = audit
	}

	return nil
}

// newLogger 创建新的日志器实例
func newLogger(opts *Options, isAudit bool) (*zap.Logger, error) {
	// 解析日志级别
	level := parseLevel(opts.Level)

	// 创建编码器配置
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "timestamp",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	// 对于审计日志，添加额外字段
	if isAudit {
		encoderConfig.TimeKey = "audit_time"
		encoderConfig.MessageKey = "audit_msg"
	}

	// 选择编码器
	var encoder zapcore.Encoder
	if opts.Format == "json" {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		encoderConfig.EncodeTime = customTimeEncoder
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	}

	// 创建写入器
	writer := getWriter(opts)

	// 创建核心
	core := zapcore.NewCore(encoder, writer, level)

	// 创建日志器
	logger := zap.New(core,
		zap.AddCaller(),
		zap.AddCallerSkip(1),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)

	return logger, nil
}

// getWriter 获取日志写入器
func getWriter(opts *Options) zapcore.WriteSyncer {
	if opts.Output == "" || opts.Output == "stdout" {
		return zapcore.AddSync(os.Stdout)
	}

	// 使用 lumberjack 实现日志轮转
	lumberJackLogger := &lumberjack.Logger{
		Filename:   opts.Output,
		MaxSize:    opts.MaxSize,
		MaxBackups: opts.MaxBackups,
		MaxAge:     opts.MaxAge,
		Compress:   opts.Compress,
	}

	return zapcore.AddSync(lumberJackLogger)
}

// parseLevel 解析日志级别
func parseLevel(level string) zapcore.Level {
	switch level {
	case "debug":
		return zapcore.DebugLevel
	case "info":
		return zapcore.InfoLevel
	case "warn", "warning":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	case "dpanic":
		return zapcore.DPanicLevel
	case "panic":
		return zapcore.PanicLevel
	case "fatal":
		return zapcore.FatalLevel
	default:
		return zapcore.InfoLevel
	}
}

// customTimeEncoder 自定义时间编码器
func customTimeEncoder(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
	enc.AppendString(t.Format("2006-01-02 15:04:05.000"))
}

// GetLogger 获取全局日志器
func GetLogger() *zap.Logger {
	if globalLogger == nil {
		// 如果未初始化，使用默认配置
		_ = InitLogger(DefaultOptions())
	}
	return globalLogger
}

// GetSugar 获取全局Sugar日志器
func GetSugar() *zap.SugaredLogger {
	if globalSugar == nil {
		// 如果未初始化，使用默认配置
		_ = InitLogger(DefaultOptions())
	}
	return globalSugar
}

// GetAuditLogger 获取审计日志器
func GetAuditLogger() *zap.Logger {
	if auditLogger == nil {
		return GetLogger()
	}
	return auditLogger
}

// Sync 同步缓冲区
func Sync() error {
	if globalLogger != nil {
		_ = globalLogger.Sync()
	}
	if auditLogger != nil {
		_ = auditLogger.Sync()
	}
	return nil
}

// 便捷方法
func Debug(msg string, fields ...zap.Field) {
	GetLogger().Debug(msg, fields...)
}

func Info(msg string, fields ...zap.Field) {
	GetLogger().Info(msg, fields...)
}

func Warn(msg string, fields ...zap.Field) {
	GetLogger().Warn(msg, fields...)
}

func Error(msg string, fields ...zap.Field) {
	GetLogger().Error(msg, fields...)
}

func Fatal(msg string, fields ...zap.Field) {
	GetLogger().Fatal(msg, fields...)
}

func Panic(msg string, fields ...zap.Field) {
	GetLogger().Panic(msg, fields...)
}

// Sugar风格便捷方法
func Debugf(template string, args ...interface{}) {
	GetSugar().Debugf(template, args...)
}

func Infof(template string, args ...interface{}) {
	GetSugar().Infof(template, args...)
}

func Warnf(template string, args ...interface{}) {
	GetSugar().Warnf(template, args...)
}

func Errorf(template string, args ...interface{}) {
	GetSugar().Errorf(template, args...)
}

func Fatalf(template string, args ...interface{}) {
	GetSugar().Fatalf(template, args...)
}

func Panicf(template string, args ...interface{}) {
	GetSugar().Panicf(template, args...)
}

// Audit 记录审计日志
func Audit(msg string, fields ...zap.Field) {
	GetAuditLogger().Info(msg, fields...)
}

// With 添加字段到日志器
func With(fields ...zap.Field) *zap.Logger {
	return GetLogger().With(fields...)
}

// WithFields 添加字段（Sugar风格）
func WithFields(fields ...interface{}) *zap.SugaredLogger {
	return GetSugar().With(fields...)
}

