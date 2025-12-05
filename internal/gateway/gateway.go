package gateway

import (
	"context"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/privcalc/sandbox-node/internal/cert"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"github.com/privcalc/sandbox-node/pkg/module"
	"go.uber.org/zap"
)

// Gateway 网关模块接口
type Gateway interface {
	module.Module
}

type gateway struct {
	module.BaseModule
	config      *config.Config
	certManager cert.Manager
	server      *http.Server
}

// NewGateway 创建网关模块
func NewGateway(cfg *config.Config, certMgr cert.Manager) Gateway {
	return &gateway{
		BaseModule:  module.BaseModule{ModuleName: "gateway"},
		config:      cfg,
		certManager: certMgr,
	}
}

func (g *gateway) Run(ctx context.Context) error {
	if !g.config.Gateway.Enabled {
		logger.Info("Gateway module is disabled")
		return nil
	}

	logger.Info("Starting gateway module", zap.String("addr", g.config.Gateway.ListenAddr))

	// 初始化反向代理
	targetURL, err := url.Parse("http://" + g.config.API.REST.ListenAddr)
	if err != nil {
		return err
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	// 构建处理链
	handler := g.chainMiddleware(proxy)

	g.server = &http.Server{
		Addr:         g.config.Gateway.ListenAddr,
		Handler:      handler,
		ReadTimeout:  g.config.Gateway.ReadTimeout,
		WriteTimeout: g.config.Gateway.WriteTimeout,
	}

	go func() {
		if err := g.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Gateway server failed", zap.Error(err))
		}
	}()

	return nil
}

func (g *gateway) Stop(ctx context.Context) error {
	if g.server != nil {
		logger.Info("Stopping gateway module")
		return g.server.Shutdown(ctx)
	}
	return nil
}
