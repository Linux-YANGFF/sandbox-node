package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// ErrorResponse 标准错误响应
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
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

			// 判断是否为自定义错误
			if e, ok := err.(*errors.Error); ok {
				statusCode = e.HTTPStatus()
				errResp = ErrorResponse{
					Code:    string(e.Code),
					Message: e.Message,
					// Detail:  e.Detail, // Details 是 map，需要序列化或取特定字段
				}
			} else {
				// 默认内部错误
				statusCode = http.StatusInternalServerError
				errResp = ErrorResponse{
					Code:    "INTERNAL_ERROR",
					Message: "Internal server error",
					Detail:  err.Error(), // 生产环境可能需要隐藏
				}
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
