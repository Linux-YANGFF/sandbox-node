package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/privcalc/sandbox-node/internal/app"
)

// Router 定义路由注册接口
type Router interface {
	Register(r *gin.RouterGroup, a *app.Application)
}

var (
	// routers 全局路由注册表
	routers []Router
)

// RegisterRouter 注册路由模块
func RegisterRouter(r Router) {
	routers = append(routers, r)
}

// SetupRoutes 初始化所有路由
func SetupRoutes(engine *gin.Engine, a *app.Application) {
	v1 := engine.Group("/api/v1")
	for _, r := range routers {
		r.Register(v1, a)
	}
}
