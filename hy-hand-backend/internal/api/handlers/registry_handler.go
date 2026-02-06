package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/a2a"
	"github.com/hy-hand/backend/internal/registry"
)

// RegistryHandler Registry 处理器
type RegistryHandler struct {
	registryService *registry.Service
}

// NewRegistryHandler 创建 Registry 处理器
func NewRegistryHandler(registryService *registry.Service) *RegistryHandler {
	return &RegistryHandler{registryService: registryService}
}

// RegisterAgent 注册 Agent
// 支持两种格式：内部 AgentCard 和官方 SDK AgentCard
func (h *RegistryHandler) RegisterAgent(c *gin.Context) {
	// 首先尝试读取原始 JSON
	var rawJSON map[string]interface{}
	if err := c.ShouldBindJSON(&rawJSON); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var card *a2a.AgentCard

	// 检查是否是官方 SDK 格式（有 url 字段而不是 endpoint）
	if _, hasURL := rawJSON["url"]; hasURL {
		// 官方 SDK 格式，需要转换
		var sdkRequest a2a.SDKAgentCardRequest
		data, _ := json.Marshal(rawJSON)
		if err := json.Unmarshal(data, &sdkRequest); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid SDK AgentCard format: " + err.Error()})
			return
		}
		card = sdkRequest.ToInternalAgentCard()
	} else {
		// 内部格式
		var internalCard a2a.AgentCard
		data, _ := json.Marshal(rawJSON)
		if err := json.Unmarshal(data, &internalCard); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid AgentCard format: " + err.Error()})
			return
		}
		card = &internalCard
	}

	if err := h.registryService.Register(card); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Agent registered successfully"})
}

// UnregisterAgent 注销 Agent
func (h *RegistryHandler) UnregisterAgent(c *gin.Context) {
	agentID := c.Param("id")
	
	if err := h.registryService.Unregister(agentID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Agent unregistered successfully"})
}

// GetAgent 获取 Agent
func (h *RegistryHandler) GetAgent(c *gin.Context) {
	agentID := c.Param("id")
	
	card, err := h.registryService.GetAgent(agentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, card)
}

// ListAgents 列出所有 Agent
func (h *RegistryHandler) ListAgents(c *gin.Context) {
	agents := h.registryService.ListAgents()
	c.JSON(http.StatusOK, agents)
}

// QueryCapability 查询能力
func (h *RegistryHandler) QueryCapability(c *gin.Context) {
	capability := c.Param("capability")
	
	agents := h.registryService.QueryCapability(capability)
	c.JSON(http.StatusOK, agents)
}

// UpdateAgent 更新 Agent
func (h *RegistryHandler) UpdateAgent(c *gin.Context) {
	agentID := c.Param("id")
	
	var card a2a.AgentCard
	if err := c.ShouldBindJSON(&card); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	
	card.ID = agentID
	
	if err := h.registryService.UpdateAgent(&card); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, card)
}

// Heartbeat 心跳
func (h *RegistryHandler) Heartbeat(c *gin.Context) {
	agentID := c.Param("id")
	
	if err := h.registryService.Heartbeat(agentID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Heartbeat received"})
}

// GetStats 获取统计信息
func (h *RegistryHandler) GetStats(c *gin.Context) {
	stats := h.registryService.GetStats()
	c.JSON(http.StatusOK, stats)
}
