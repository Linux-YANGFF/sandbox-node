package rest

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/privcalc/sandbox-node/internal/api/rest/routes"
	"github.com/privcalc/sandbox-node/internal/app"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// Server REST API服务器
type Server struct {
	app    *app.Application
	engine *gin.Engine
	server *http.Server
}

// NewServer 创建REST API服务器
func NewServer(a *app.Application) *Server {
	cfg := a.Config()

	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// 基础中间件
	engine.Use(LoggerMiddleware())
	engine.Use(RecoveryMiddleware())
	engine.Use(ErrorHandler())

	s := &Server{
		app:    a,
		engine: engine,
	}

	// 如果启用TLS且没有Gateway，启用 mTLS 中间件
	// 注意：如果 Gateway 启用了 mTLS，它会终结 TLS，转发 HTTP 给 API Server
	// 此时 API Server 不需要 mTLS，除非 Gateway 透传了证书信息（例如通过 Header）
	if cfg.API.REST.TLSEnabled {
		engine.Use(MTLSMiddleware())
	}

	// 使用模块化路由注册
	routes.SetupRoutes(engine, a)

	// 注册健康检查（非业务路由）
	engine.GET("/health", s.healthHandler)

	return s
}

func (s *Server) Start(ctx context.Context) error {
	addr := s.app.Config().API.REST.ListenAddr

	// 配置 TLS
	tlsConfig, err := s.setupTLSConfig()
	if err != nil {
		return err
	}

	s.server = &http.Server{
		Addr:           addr,
		Handler:        s.engine,
		ReadTimeout:    s.app.Config().API.REST.ReadTimeout,
		WriteTimeout:   s.app.Config().API.REST.WriteTimeout,
		MaxHeaderBytes: s.app.Config().API.REST.MaxHeaderBytes,
		TLSConfig:      tlsConfig,
	}

	logger.Info("Starting REST API server", zap.String("addr", addr))

	go func() {
		var err error
		if s.app.Config().API.REST.TLSEnabled {
			// 使用 CertManager 获取的证书路径，或者直接从内存加载
			// 这里简单起见，假设配置中有证书路径，或者我们需要从 CertManager 获取 PEM 并写入临时文件
			// 由于 http.ListenAndServeTLS 需要文件路径，如果证书在内存中，需要自定义 Listener
			// 或者，我们可以让 certManager 将证书写回 Config 指定的路径
			certFile := s.app.Config().Center.TLS.CertFile // 假设复用 Center 配置或新增配置
			keyFile := s.app.Config().Center.TLS.KeyFile

			// 如果配置中没有指定文件，但我们启用了 TLS，说明意图使用 CertManager 的内存证书
			// 这需要更复杂的 http.Server 配置（自定义 GetCertificate），此处暂略，假设有文件
			if certFile != "" && keyFile != "" {
				err = s.server.ListenAndServeTLS(certFile, keyFile)
			} else {
				logger.Warn("TLS enabled but cert files not specified, falling back to HTTP")
				err = s.server.ListenAndServe()
			}
		} else {
			err = s.server.ListenAndServe()
		}

		if err != nil && err != http.ErrServerClosed {
			logger.Error("REST API server failed", zap.Error(err))
		}
	}()

	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	logger.Info("Stopping REST API server")
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
}

func (s *Server) healthHandler(c *gin.Context) {
	status := "ok"
	// if s.container.NodeManager.GetStatus() != "READY" {
	// 	status = "not_ready"
	// }
	c.JSON(http.StatusOK, gin.H{
		"status":  status,
		"version": "v1.0.0",
	})
}
