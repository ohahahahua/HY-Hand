package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ErrorResponse 错误响应
type ErrorResponse struct {
	Error   string                 `json:"error"`
	Message string                 `json:"message,omitempty"`
	Details map[string]interface{} `json:"details,omitempty"`
	Code    int                    `json:"code"`
}

// ErrorHandler 全局错误处理中间件
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		// 检查是否有错误
		if len(c.Errors) > 0 {
			err := c.Errors.Last()
			
			// 构建错误响应
			response := ErrorResponse{
				Error:   err.Error(),
				Message: err.Meta.(string),
				Code:    c.Writer.Status(),
			}

			// 如果状态码未设置，设置为 500
			if response.Code == 0 {
				response.Code = http.StatusInternalServerError
			}

			c.JSON(response.Code, response)
		}
	}
}

// Recovery 从 panic 恢复的中间件
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		if err, ok := recovered.(error); ok {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error:   "Internal Server Error",
				Message: err.Error(),
				Code:    http.StatusInternalServerError,
			})
		} else {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error:   "Internal Server Error",
				Message: "Unknown error occurred",
				Code:    http.StatusInternalServerError,
			})
		}
		c.Abort()
	})
}
