package middleware

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// APIKeyAuth API Key 认证中间件
// 从 X-API-Key 请求头提取 Key，与环境变量中的 MCP_REGISTER_API_KEY 比对
func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("X-API-Key")
		if apiKey == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    1001,
				"message": "缺少 X-API-Key 请求头",
			})
			c.Abort()
			return
		}

		expectedKey := os.Getenv("MCP_REGISTER_API_KEY")
		if expectedKey == "" {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    1099,
				"message": "服务端未配置 MCP_REGISTER_API_KEY",
			})
			c.Abort()
			return
		}

		if apiKey != expectedKey {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    1001,
				"message": "API Key 无效",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
