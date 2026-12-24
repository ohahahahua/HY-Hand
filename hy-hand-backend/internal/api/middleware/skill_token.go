package middleware

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/user"
)

const ContextKeySkillToken = "skill_token"

func SafeSkillTransport(c *gin.Context) bool {
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		return true
	}
	host := c.Request.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

func skillRouteAllowed(method, path string) bool {
	switch method {
	case http.MethodGet:
		switch path {
		case "/api/agents", "/api/agents/:id", "/api/llm/configs", "/api/builder/knowledge/:revision",
			"/api/mcp/servers", "/api/mcp/servers/:id", "/api/mcp/servers/:id/tools/live",
			"/api/mcp/agents/:agent_id/bindings", "/api/monitoring/sessions/:session_id",
			"/api/monitoring/tasks", "/api/monitoring/tasks/:task_id/graph", "/api/monitoring/tasks/:task_id/tool-calls",
			"/api/monitoring/tasks/:task_id/llm-calls", "/api/schedules", "/api/schedules/:id/runs":
			return true
		}
	case http.MethodPost:
		switch path {
		case "/api/agents", "/api/agents/:id/start", "/api/agents/:id/stop", "/api/builder/knowledge",
			"/api/mcp/bindings", "/api/schedules", "/api/builder/agents/:agent_id/chat":
			return true
		}
	case http.MethodPut, http.MethodPatch:
		return path == "/api/schedules/:id"
	}
	return false
}

func authenticateSkill(c *gin.Context, service *user.Service, token string) {
	if !SafeSkillTransport(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Skill Token 需要 HTTPS 或本机连接"})
		return
	}
	owner, err := service.AuthenticateSkillToken(c.Request.Context(), token)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Skill Token 无效、已过期或已撤销"})
		return
	}
	if !skillRouteAllowed(c.Request.Method, c.FullPath()) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "此接口不允许使用 Skill Token"})
		return
	}
	c.Set(ContextKeyUserID, owner.ID)
	c.Set(ContextKeyUsername, owner.Username)
	c.Set(ContextKeyRole, owner.Role)
	c.Set(ContextKeySkillToken, true)
	c.Next()
}
