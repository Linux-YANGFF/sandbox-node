package main

import (
	"os"

	"github.com/privcalc/sandbox-node/cmd/agent/app"
)

var (
	// Version 版本号（编译时注入）
	Version = "dev"
	// BuildTime 构建时间（编译时注入）
	BuildTime = "unknown"
	// GitCommit Git提交ID（编译时注入）
	GitCommit = "unknown"
)

func main() {
	// 注入版本信息
	app.Version = Version
	app.BuildTime = BuildTime
	app.GitCommit = GitCommit

	cmd := app.NewCommand()
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
