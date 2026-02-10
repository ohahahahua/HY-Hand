package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/mcp"
)

// MCPTokenAuth MCP Token 认证中间件
// 从 Authorization: Bearer <token> 提取 Token，查数据库验证有效性
// 验证通过后将 MCPServer 信息注入 Gin Context（key: "mcp_server"）
func MCPTokenAuth(mcpService *mcp.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    2001,
				"message": "缺少 Authorization 请求头",
			})
			c.Abort()
			return
		}

		// 解析 Bearer Token
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    2001,
				"message": "Authorization 格式无效，应为 Bearer <token>",
			})
			c.Abort()
			return
		}

		token := parts[1]
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    2001,
				"message": "MCP Token 不能为空",
			})
			c.Abort()
			return
		}

		// 根据 Token 查找对应的 MCP Server
		server, err := mcpService.GetMCPServerByToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    2001,
				"message": "MCP Token 无效",
			})
			c.Abort()
			return
		}

		// 将 MCP Server 信息注入 Context
		c.Set("mcp_server", server)
		c.Set("mcp_server_id", server.ID)

		c.Next()
	}
}
