// Package rest REST API服务器
package rest

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/privcalc/sandbox-node/internal/container"
	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// Server REST API服务器
type Server struct {
	config    *config.Config
	container *container.Container // 注入容器
	engine    *gin.Engine
	server    *http.Server
}

// NewServer 创建REST API服务器
func NewServer(c *container.Container) *Server {
	cfg := c.Config

	// 设置Gin模式
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// 添加中间件
	engine.Use(LoggerMiddleware())
	engine.Use(RecoveryMiddleware())
	engine.Use(ErrorHandler()) // 添加错误处理中间件

	s := &Server{
		config:    cfg,
		container: c,
		engine:    engine,
	}

	// 注册路由
	s.registerRoutes()

	return s
}

// Start 启动服务器
func (s *Server) Start(ctx context.Context) error {
	addr := s.config.API.REST.ListenAddr

	s.server = &http.Server{
		Addr:           addr,
		Handler:        s.engine,
		ReadTimeout:    s.config.API.REST.ReadTimeout,
		WriteTimeout:   s.config.API.REST.WriteTimeout,
		MaxHeaderBytes: s.config.API.REST.MaxHeaderBytes,
	}

	logger.Info("Starting REST API server", zap.String("addr", addr))

	go func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("REST API server failed", zap.Error(err))
		}
	}()

	return nil
}

// Stop 停止服务器
func (s *Server) Stop(ctx context.Context) error {
	logger.Info("Stopping REST API server")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return s.server.Shutdown(ctx)
}

// registerRoutes 注册路由
func (s *Server) registerRoutes() {
	// 健康检查
	s.engine.GET("/health", s.healthHandler)

	// API v1
	v1 := s.engine.Group("/api/v1")
	{
		// 工作空间管理
		v1.POST("/workspaces", s.createWorkspace)
		v1.DELETE("/workspaces/:workspace_id", s.deleteWorkspace)

		// 沙箱管理
		v1.POST("/workspaces/:workspace_id/sandboxes", s.createSandbox)
		v1.GET("/sandboxes/:sandbox_id", s.getSandbox)
		v1.GET("/sandboxes/:sandbox_id/status", s.getSandboxStatus)
		v1.GET("/sandboxes/:sandbox_id/logs", s.getSandboxLogs)
		v1.DELETE("/sandboxes/:sandbox_id", s.deleteSandbox)

		// 工件管理
		v1.POST("/sandboxes/:sandbox_id/commit", s.commitArtifact)
		v1.POST("/sandboxes/:sandbox_id/rollback", s.rollbackSandbox)
	}
}

// healthHandler 健康检查
func (s *Server) healthHandler(c *gin.Context) {
	status := "ok"
	if s.container.NodeManager.GetStatus() != "READY" {
		status = "not_ready"
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  status,
		"version": "v1.0.0", // TODO: use version from build info
	})
}

// 以下是API处理器骨架

func (s *Server) createWorkspace(c *gin.Context) {
	// TODO: 实现创建工作空间
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) deleteWorkspace(c *gin.Context) {
	// TODO: 实现删除工作空间
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) createSandbox(c *gin.Context) {
	// TODO: 实现创建沙箱
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) getSandbox(c *gin.Context) {
	// TODO: 实现查询沙箱
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) getSandboxStatus(c *gin.Context) {
	// TODO: 实现获取沙箱状态
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) getSandboxLogs(c *gin.Context) {
	// TODO: 实现获取沙箱日志
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) deleteSandbox(c *gin.Context) {
	// TODO: 实现删除沙箱
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) commitArtifact(c *gin.Context) {
	// TODO: 实现提交工件
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}

func (s *Server) rollbackSandbox(c *gin.Context) {
	// TODO: 实现回滚沙箱
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}
