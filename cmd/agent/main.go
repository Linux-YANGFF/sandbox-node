package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/privcalc/sandbox-node/internal/api/rest"
	"github.com/privcalc/sandbox-node/internal/container"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/metrics"
	"go.uber.org/zap"
)

var (
	// Version 版本号（编译时注入）
	Version = "dev"
	// BuildTime 构建时间（编译时注入）
	BuildTime = "unknown"
	// GitCommit Git提交ID（编译时注入）
	GitCommit = "unknown"

	// 命令行参数
	configFile  = flag.String("config", "", "配置文件路径")
	showVersion = flag.Bool("version", false, "显示版本信息")
)

func main() {
	flag.Parse()

	// 显示版本信息
	if *showVersion {
		fmt.Printf("Sandbox Agent\n")
		fmt.Printf("Version:    %s\n", Version)
		fmt.Printf("BuildTime:  %s\n", BuildTime)
		fmt.Printf("GitCommit:  %s\n", GitCommit)
		os.Exit(0)
	}

	// 1. 初始化容器（加载配置、日志、组件）
	c, err := container.NewContainer(*configFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize container: %v\n", err)
		os.Exit(1)
	}
	defer c.Stop()

	logger.Info("Starting Sandbox Agent",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
		zap.String("git_commit", GitCommit),
		zap.String("node_id", c.Config.Node.NodeID),
	)

	// 创建上下文
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 2. 启动监控服务
	if c.Config.Metrics.Enabled {
		go startMetricsServer(c.Config.Metrics.Port, c.Config.Metrics.Path)
	}

	// 3. 启动容器内服务
	if err := c.Start(); err != nil {
		logger.Fatal("Failed to start container services", zap.Error(err))
	}

	// 4. 启动REST API服务器
	apiServer := rest.NewServer(c)
	if err := apiServer.Start(ctx); err != nil {
		logger.Fatal("Failed to start REST API server", zap.Error(err))
	}
	defer apiServer.Stop(context.Background())

	logger.Info("Sandbox Agent started successfully",
		zap.String("node_id", c.Config.Node.NodeID),
		zap.String("api_addr", c.Config.API.REST.ListenAddr),
	)

	// 5. 等待退出信号
	waitForShutdown(ctx, cancel, c)
}

// startMetricsServer 启动监控服务器
func startMetricsServer(port int, path string) {
	addr := fmt.Sprintf(":%d", port)
	http.Handle(path, metrics.Handler())

	logger.Info("Starting metrics server", zap.String("addr", addr))

	if err := http.ListenAndServe(addr, nil); err != nil {
		logger.Error("Metrics server failed", zap.Error(err))
	}
}

// waitForShutdown 等待退出信号
func waitForShutdown(ctx context.Context, cancel context.CancelFunc, c *container.Container) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("Received shutdown signal", zap.String("signal", sig.String()))
		cancel()
	case <-ctx.Done():
		logger.Info("Context cancelled")
	}

	// 优雅关闭：等待最多30秒
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// 执行容器的清理工作
	c.Stop()

	<-shutdownCtx.Done()
	logger.Info("Shutdown complete")
}
