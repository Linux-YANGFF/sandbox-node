package rest

import (
	"github.com/gin-gonic/gin"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// ErrorResponse 标准错误响应
type ErrorResponse struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// ErrorHandler 错误处理中间件
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		// 检查是否有错误
		if len(c.Errors) > 0 {
			err := c.Errors.Last().Err
			var statusCode int
			var errResp ErrorResponse

			if e, ok := err.(*perr.Error); ok {
				statusCode = e.HTTPStatus()
				errResp = ErrorResponse{
					Code:    string(e.Code),
					Message: e.Message,
					Details: perr.GetDetails(e),
				}
			} else {
				// 非 pkg/errors.Error 的错误统一包装为 INTERNAL
				wrapped := perr.Wrap(err, perr.CodeInternal, "internal server error")
				statusCode = wrapped.HTTPStatus()
				errResp = ErrorResponse{
					Code:    string(wrapped.Code),
					Message: wrapped.Message,
					Details: perr.GetDetails(wrapped),
				}
				err = wrapped
			}

			// 记录错误日志
			logger.Error("API Error",
				zap.String("path", c.Request.URL.Path),
				zap.Int("status", statusCode),
				zap.Error(err),
			)

			c.JSON(statusCode, errResp)
		}
	}
}
