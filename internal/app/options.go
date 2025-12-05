// Package app 应用层 - 负责组装和启动整个应用
package app

import (
	"time"
)

// Options 应用启动选项
type Options struct {
	// ConfigFile 配置文件路径
	ConfigFile string

	// Version 版本信息
	Version   string
	BuildTime string
	GitCommit string

	// 优雅关闭超时
	ShutdownTimeout time.Duration
}

// DefaultOptions 返回默认选项
func DefaultOptions() *Options {
	return &Options{
		ConfigFile:      "",
		Version:         "dev",
		BuildTime:       "unknown",
		GitCommit:       "unknown",
		ShutdownTimeout: 30 * time.Second,
	}
}

// WithConfigFile 设置配置文件路径
func (o *Options) WithConfigFile(path string) *Options {
	o.ConfigFile = path
	return o
}

// WithVersion 设置版本信息
func (o *Options) WithVersion(version, buildTime, gitCommit string) *Options {
	o.Version = version
	o.BuildTime = buildTime
	o.GitCommit = gitCommit
	return o
}

// WithShutdownTimeout 设置关闭超时
func (o *Options) WithShutdownTimeout(timeout time.Duration) *Options {
	o.ShutdownTimeout = timeout
	return o
}
