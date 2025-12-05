package routes

import (
    "net/http"

    "github.com/gin-gonic/gin"
    "github.com/privcalc/sandbox-node/internal/app"
    "github.com/privcalc/sandbox-node/internal/domain/sandbox"
    "github.com/privcalc/sandbox-node/internal/service"
    perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type sandboxRouter struct{}

func init() {
	RegisterRouter(&sandboxRouter{})
}

func (r *sandboxRouter) Register(g *gin.RouterGroup, a *app.Application) {
	sandboxes := g.Group("/workspaces/:workspace_id/sandboxes")
	{
		sandboxes.POST("", func(ctx *gin.Context) {
			createSandbox(ctx, a)
		})
	}

	// 单个沙箱操作
	sandbox := g.Group("/sandboxes/:sandbox_id")
	{
		sandbox.GET("", func(ctx *gin.Context) {
			getSandbox(ctx, a)
		})
		sandbox.DELETE("", func(ctx *gin.Context) {
			deleteSandbox(ctx, a)
		})
		sandbox.GET("/status", func(ctx *gin.Context) {
			getSandboxStatus(ctx, a)
		})
	}
}

func createSandbox(c *gin.Context, a *app.Application) {
    var req service.CreateSandboxRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.Error(perr.InvalidArgument("invalid request body").WithDetails("reason", err.Error()))
        return
    }

	// 注入WorkspaceID
	req.WorkspaceID = c.Param("workspace_id")

    sb, err := a.SandboxService().Create(c.Request.Context(), &req)
    if err != nil {
        c.Error(err)
        return
    }
    c.JSON(http.StatusOK, sb)
}

func getSandbox(c *gin.Context, a *app.Application) {
	id := c.Param("sandbox_id")
    sb, err := a.SandboxService().Get(c.Request.Context(), sandbox.ID(id))
    if err != nil {
        c.Error(perr.Wrap(err, perr.CodeSandboxNotFound, "sandbox get failed").WithDetails("sandbox_id", id))
        return
    }
    c.JSON(http.StatusOK, sb)
}

func deleteSandbox(c *gin.Context, a *app.Application) {
	id := c.Param("sandbox_id")
    if err := a.SandboxService().Delete(c.Request.Context(), sandbox.ID(id)); err != nil {
        c.Error(perr.Wrap(err, perr.CodeSandboxDeleteFailed, "sandbox delete failed").WithDetails("sandbox_id", id))
        return
    }
    c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func getSandboxStatus(c *gin.Context, a *app.Application) {
	id := c.Param("sandbox_id")
	// 直接调用 GetStatus
    status, err := a.SandboxService().GetStatus(c.Request.Context(), sandbox.ID(id))
    if err != nil {
        c.Error(perr.Wrap(err, perr.CodeInternal, "get sandbox status failed").WithDetails("sandbox_id", id))
        return
    }
    c.JSON(http.StatusOK, gin.H{"status": status})
}
