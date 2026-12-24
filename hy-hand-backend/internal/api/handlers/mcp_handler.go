package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/mcp"
)

// MCPHandler MCP 管理处理器
type MCPHandler struct {
	mcpService *mcp.Service
}

// NewMCPHandler 创建 MCP 处理器
func NewMCPHandler(mcpService *mcp.Service) *MCPHandler {
	return &MCPHandler{mcpService: mcpService}
}

// CreateMCPServer 创建 MCP Server
func (h *MCPHandler) CreateMCPServer(c *gin.Context) {
	var server models.MCPServer
	if err := c.ShouldBindJSON(&server); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	server.ID = uuid.New().String()
	if err := h.mcpService.CreateMCPServer(&server); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, server)
}

// GetMCPServer 获取 MCP Server
func (h *MCPHandler) GetMCPServer(c *gin.Context) {
	id := c.Param("id")
	server, err := h.mcpService.GetMCPServer(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Server not found"})
		return
	}

	if c.GetBool(middleware.ContextKeySkillToken) {
		c.JSON(http.StatusOK, gin.H{"id": server.ID, "url": server.URL})
		return
	}
	c.JSON(http.StatusOK, server)
}

// ListMCPServers 列出所有 MCP Server
func (h *MCPHandler) ListMCPServers(c *gin.Context) {
	servers, err := h.mcpService.ListMCPServers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if c.GetBool(middleware.ContextKeySkillToken) {
		items := make([]gin.H, 0, len(servers))
		for _, server := range servers {
			items = append(items, gin.H{"id": server.ID, "name": server.Name, "enabled": server.Enabled})
		}
		c.JSON(http.StatusOK, items)
		return
	}
	c.JSON(http.StatusOK, servers)
}

// UpdateMCPServer 更新 MCP Server
func (h *MCPHandler) UpdateMCPServer(c *gin.Context) {
	id := c.Param("id")
	var server models.MCPServer
	if err := c.ShouldBindJSON(&server); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	server.ID = id
	if err := h.mcpService.UpdateMCPServer(&server); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, server)
}

// DeleteMCPServer 删除 MCP Server
func (h *MCPHandler) DeleteMCPServer(c *gin.Context) {
	id := c.Param("id")
	if err := h.mcpService.DeleteMCPServer(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Server deleted"})
}

// BindAgent 绑定 Agent 到 MCP Server
func (h *MCPHandler) BindAgent(c *gin.Context) {
	var binding models.AgentMCPServerBinding
	if err := c.ShouldBindJSON(&binding); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	binding.ID = uuid.New().String()
	if err := h.mcpService.BindAgentToMCPServer(&binding); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, binding)
}

// UnbindAgent 解绑 Agent 和 MCP Server
func (h *MCPHandler) UnbindAgent(c *gin.Context) {
	agentID := c.Query("agent_id")
	mcpServerID := c.Query("mcp_server_id")

	if err := h.mcpService.UnbindAgentFromMCPServer(agentID, mcpServerID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Unbound successfully"})
}

// GetAgentMCPServers 获取 Agent 绑定的所有 MCP Server
func (h *MCPHandler) GetAgentMCPServers(c *gin.Context) {
	agentID := c.Param("agent_id")
	servers, err := h.mcpService.GetAgentMCPServers(agentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, servers)
}

// GetAgentBindings 获取 Agent 的 MCP 绑定详情（含绑定 config）
func (h *MCPHandler) GetAgentBindings(c *gin.Context) {
	agentID := c.Param("agent_id")
	bindings, err := h.mcpService.GetBindings(agentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, bindings)
}

// RefreshMCPServer 手动刷新 MCP Server 信息
// POST /api/mcp/servers/:id/refresh
func (h *MCPHandler) RefreshMCPServer(c *gin.Context) {
	id := c.Param("id")

	server, changed, err := h.mcpService.RefreshMCPServer(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "refreshed",
		"data": gin.H{
			"changed":     changed,
			"name":        server.Name,
			"tools_count": server.ToolsCount,
		},
	})
}

// ParseServerFromURL 从 URL 解析 MCP Server 信息
func (h *MCPHandler) ParseServerFromURL(c *gin.Context) {
	var req struct {
		URL string `json:"url" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "URL is required"})
		return
	}

	// 解析 MCP Server
	parsed, err := mcp.ParseServerFromURL(req.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Failed to parse MCP server",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, parsed)
}

// GetMCPServerToolsLive 实时获取 MCP Server 工具列表（直接调用 MCP tools/list）
// GET /api/mcp/servers/:id/tools/live
func (h *MCPHandler) GetMCPServerToolsLive(c *gin.Context) {
	id := c.Param("id")
	server, err := h.mcpService.GetMCPServer(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Server not found"})
		return
	}
	if server.URL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Server URL is empty"})
		return
	}

	client := mcp.NewMCPClientWithTimeout(server.URL, 30*time.Second)
	tools, listErr := client.ListTools()
	if listErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Failed to list tools from MCP server",
			"details": listErr.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"server_id": server.ID,
		"name":      server.Name,
		"url":       server.URL,
		"tools":     tools,
	})
}
