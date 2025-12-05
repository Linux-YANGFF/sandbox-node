package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/privcalc/sandbox-node/internal/api/rest"
	"github.com/privcalc/sandbox-node/internal/app"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/metrics"
	"github.com/privcalc/sandbox-node/pkg/module"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

var (
	configFile string
	Version    = "dev"
	BuildTime  = "unknown"
	GitCommit  = "unknown"
)

// APIServerModule REST API服务器模块封装
type APIServerModule struct {
	module.BaseModule
	server *rest.Server
}

func NewAPIServerModule(server *rest.Server) *APIServerModule {
	return &APIServerModule{
		BaseModule: module.BaseModule{ModuleName: "api-server"},
		server:     server,
	}
}

func (m *APIServerModule) Start(ctx context.Context) error {
	return m.server.Start(ctx)
}

func (m *APIServerModule) Stop(ctx context.Context) error {
	return m.server.Stop(ctx)
}

func (m *APIServerModule) Ready(ctx context.Context) error {
	return nil
}

// NewCommand 创建根命令
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sandbox-agent",
		Short: "Sandbox Node Agent",
		Long:  `Sandbox Node Agent is a daemon process that manages the lifecycle of secure sandboxes.`,
	}

	cmd.AddCommand(newStartCommand())
	cmd.AddCommand(newVersionCommand())

	return cmd
}

func newStartCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start the agent",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStart(cmd.Context())
		},
	}

	cmd.Flags().StringVarP(&configFile, "config", "c", "", "config file path")
	return cmd
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version number",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Sandbox Agent\n")
			fmt.Printf("Version:    %s\n", Version)
			fmt.Printf("BuildTime:  %s\n", BuildTime)
			fmt.Printf("GitCommit:  %s\n", GitCommit)
		},
	}
}

func runStart(ctx context.Context) error {
	// 1. 初始化构建器
	builder := app.NewBuilder(
		app.DefaultOptions().
			WithConfigFile(configFile).
			WithVersion(Version, BuildTime, GitCommit),
	)

	// 2. 构建应用
	application, err := builder.Build(ctx)
	if err != nil {
		return fmt.Errorf("failed to build application: %w", err)
	}

	// 3. 创建并注册 API Server 模块
	apiServer := rest.NewServer(application)
	application.RegisterModule(NewAPIServerModule(apiServer))

	// 4. 启动应用
	if err := application.Start(ctx); err != nil {
		return fmt.Errorf("failed to start application: %w", err)
	}

	// 5. 等待上下文取消（信号触发）
	// 创建上下文，并注册信号处理
	runCtx, cancel := context.WithCancel(ctx)
	// 这里的信号处理逻辑将在 SetupSignalHandler 中完善，这里保留基本结构
	stopCh := SetupSignalHandler()

	// 启动监控协程监听停止信号
	go func() {
		<-stopCh
		cancel()
	}()

	<-runCtx.Done()

	// 6. 优雅关闭
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), application.Options().ShutdownTimeout)
	defer shutdownCancel()

	if err := application.Stop(shutdownCtx); err != nil {
		logger.Error("Failed to stop application gracefully", zap.Error(err))
		return err
	}

	logger.Info("Shutdown complete")
	return nil
}

// SetupSignalHandler 注册 SIGTERM 和 SIGINT 信号
// 参考 Kuscia 实现，返回一个 stop channel
func SetupSignalHandler() (stopCh <-chan struct{}) {
	stop := make(chan struct{})
	c := make(chan os.Signal, 2)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-c
		logger.Info("Caught signal. Shutting down...", zap.String("signal", sig.String()))
		close(stop)
		sig2 := <-c
		logger.Info("Caught second signal. Exit directly.", zap.String("signal", sig2.String()))
		os.Exit(1)
	}()
	return stop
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
