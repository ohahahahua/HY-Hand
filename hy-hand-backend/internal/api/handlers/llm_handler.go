package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/agent"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/llm/capabilities"
)

// LLMHandler LLM 配置处理器
type LLMHandler struct {
	configService *llm.ConfigService
	agentService  *agent.Service
}

// NewLLMHandler 创建 LLM 处理器
func NewLLMHandler(configService *llm.ConfigService, agentService *agent.Service) *LLMHandler {
	return &LLMHandler{
		configService: configService,
		agentService:  agentService,
	}
}

// LLMConfigRequest 创建/更新 LLM 配置请求
type LLMConfigRequest struct {
	Name         string                 `json:"name"`
	Provider     string                 `json:"provider"`
	APIKey       string                 `json:"api_key"`
	BaseURL      string                 `json:"base_url"`
	ProxyURL     string                 `json:"proxy_url"`     // HTTP/SOCKS5 代理地址
	Model        string                 `json:"model"`
	ModelType    string                 `json:"model_type"`    // "standard" 或 "agent"
	Capabilities []string               `json:"capabilities"`  // 模型能力列表
	Parameters   map[string]interface{} `json:"parameters"`
	Enabled      bool                   `json:"enabled"`
	IsDefault    bool                   `json:"is_default"`
}

// CreateConfig 创建 LLM 配置
func (h *LLMHandler) CreateConfig(c *gin.Context) {
	var req LLMConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	config := models.LLMConfig{
		ID:         uuid.New().String(),
		Name:       req.Name,
		Provider:   req.Provider,
		APIKey:     req.APIKey,
		BaseURL:    req.BaseURL,
		ProxyURL:   req.ProxyURL,
		Model:      req.Model,
		Parameters: req.Parameters,
		Enabled:    req.Enabled,
		IsDefault:  req.IsDefault,
	}

	if err := h.configService.CreateConfig(&config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, config)
}

// GetConfig 获取 LLM 配置
func (h *LLMHandler) GetConfig(c *gin.Context) {
	id := c.Param("id")
	config, err := h.configService.GetConfig(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Config not found"})
		return
	}

	c.JSON(http.StatusOK, config)
}

// ListConfigs 列出所有 LLM 配置
func (h *LLMHandler) ListConfigs(c *gin.Context) {
	configs, err := h.configService.ListConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if c.GetBool(middleware.ContextKeySkillToken) {
		items := make([]gin.H, 0, len(configs))
		for _, config := range configs {
			items = append(items, gin.H{"id": config.ID, "name": config.Name, "provider": config.Provider,
				"model": config.Model, "enabled": config.Enabled, "is_default": config.IsDefault})
		}
		c.JSON(http.StatusOK, items)
		return
	}
	c.JSON(http.StatusOK, configs)
}

// UpdateConfig 更新 LLM 配置（完整更新，用于编辑表单）
func (h *LLMHandler) UpdateConfig(c *gin.Context) {
	id := c.Param("id")
	
	// 获取现有配置
	existing, err := h.configService.GetConfig(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Config not found"})
		return
	}
	
	var req LLMConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 更新所有字段
	existing.Name = req.Name
	existing.Provider = req.Provider
	existing.BaseURL = req.BaseURL
	existing.ProxyURL = req.ProxyURL
	existing.Model = req.Model
	existing.Parameters = req.Parameters
	existing.Enabled = req.Enabled
	existing.IsDefault = req.IsDefault
	
	// 只有在提供了新的 API Key 时才更新
	if req.APIKey != "" {
		existing.APIKey = req.APIKey
	}

	if err := h.configService.UpdateConfig(existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, existing)
}

// ToggleEnabled 切换启用状态
func (h *LLMHandler) ToggleEnabled(c *gin.Context) {
	id := c.Param("id")
	
	var req struct {
		Enabled bool `json:"enabled"`
		Force   bool `json:"force"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	
	// 获取现有配置
	existing, err := h.configService.GetConfig(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Config not found"})
		return
	}
	
	// 如果要禁用，检查是否有 Agent 在使用
	if existing.Enabled && !req.Enabled {
		agents, err := h.configService.GetAgentsUsingConfig(id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		
		if len(agents) > 0 && !req.Force {
			agentList := make([]gin.H, len(agents))
			for i, ag := range agents {
				agentList[i] = gin.H{
					"id":          ag.ID,
					"name":        ag.Name,
					"description": ag.Description,
					"status":      ag.Status,
				}
			}
			c.JSON(http.StatusConflict, gin.H{
				"error":  "该配置正在被 Agent 使用",
				"agents": agentList,
			})
			return
		}
		
		// 强制禁用：先停止相关 Agent
		if req.Force && len(agents) > 0 {
			ctx := context.Background()
			for _, ag := range agents {
				if ag.Status == "running" {
					if err := h.agentService.StopAgent(ctx, ag.ID); err != nil {
						log.Printf("Warning: failed to stop agent %s: %v", ag.ID, err)
					}
				}
			}
		}
	}
	
	// 只更新 enabled 字段
	if err := h.configService.UpdateEnabled(id, req.Enabled); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	existing.Enabled = req.Enabled
	c.JSON(http.StatusOK, existing)
}

// DeleteConfig 删除 LLM 配置
func (h *LLMHandler) DeleteConfig(c *gin.Context) {
	id := c.Param("id")
	force := c.Query("force") == "true"
	
	// 检查是否有 Agent 在使用该配置
	agents, err := h.configService.GetAgentsUsingConfig(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	if len(agents) > 0 && !force {
		// 返回使用中的 Agent 详细信息
		agentList := make([]gin.H, len(agents))
		for i, ag := range agents {
			agentList[i] = gin.H{
				"id":          ag.ID,
				"name":        ag.Name,
				"description": ag.Description,
				"status":      ag.Status,
			}
		}
		c.JSON(http.StatusConflict, gin.H{
			"error":  "该配置正在被 Agent 使用",
			"agents": agentList,
		})
		return
	}
	
	// 如果强制删除，先停止相关 Agent，再清空配置
	if force && len(agents) > 0 {
		// 停止所有使用该配置的 Agent
		ctx := context.Background()
		for _, ag := range agents {
			if ag.Status == "running" {
				if err := h.agentService.StopAgent(ctx, ag.ID); err != nil {
					log.Printf("Warning: failed to stop agent %s: %v", ag.ID, err)
				}
			}
		}
		
		// 清空 Agent 的 LLM 配置
		if err := h.configService.ClearAgentLLMConfig(id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "清空 Agent 配置失败: " + err.Error()})
			return
		}
	}
	
	if err := h.configService.DeleteConfig(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Config deleted"})
}

// GetProviders 获取支持的提供商列表
func (h *LLMHandler) GetProviders(c *gin.Context) {
	providers := llm.GetProvidersWithModels()
	c.JSON(http.StatusOK, providers)
}

// FetchModelsRequest 获取模型列表请求
type FetchModelsRequest struct {
	Provider string `json:"provider"`
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
	ProxyURL string `json:"proxy_url"`
}

// FetchModels 根据 API Key 获取可用模型列表
func (h *LLMHandler) FetchModels(c *gin.Context) {
	var req FetchModelsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.APIKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API Key is required"})
		return
	}

	// 对于自定义提供商，必须提供 Base URL
	if req.Provider == "custom" && req.BaseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Base URL is required for custom provider"})
		return
	}

	// 创建临时客户端
	config := llm.ClientConfig{
		Provider: req.Provider,
		APIKey:   req.APIKey,
		BaseURL:  req.BaseURL,
		ProxyURL: req.ProxyURL,
	}

	client, err := llm.CreateClient(config)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取模型列表
	models, err := client.GetModels(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch models: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"models": models})
}

// ExportConfigs 导出所有 LLM 配置
func (h *LLMHandler) ExportConfigs(c *gin.Context) {
	configs, err := h.configService.ListConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 导出时包含 API Key（加密或脱敏可选）
	exportData := make([]map[string]interface{}, len(configs))
	for i, cfg := range configs {
		exportData[i] = map[string]interface{}{
			"name":       cfg.Name,
			"provider":   cfg.Provider,
			"api_key":    cfg.APIKey, // 导出时包含 API Key
			"base_url":   cfg.BaseURL,
			"proxy_url":  cfg.ProxyURL,
			"model":      cfg.Model,
			"parameters": cfg.Parameters,
			"enabled":    cfg.Enabled,
			"is_default": cfg.IsDefault,
		}
	}

	c.Header("Content-Disposition", "attachment; filename=llm-configs.json")
	c.JSON(http.StatusOK, gin.H{
		"version": "1.0",
		"type":    "llm_configs",
		"data":    exportData,
	})
}

// ImportConfigs 导入 LLM 配置
func (h *LLMHandler) ImportConfigs(c *gin.Context) {
	var req struct {
		Version string                   `json:"version"`
		Type    string                   `json:"type"`
		Data    []map[string]interface{} `json:"data"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Type != "llm_configs" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid import type, expected 'llm_configs'"})
		return
	}

	imported := 0
	skipped := 0
	errors := []string{}

	for _, item := range req.Data {
		name, _ := item["name"].(string)
		provider, _ := item["provider"].(string)
		apiKey, _ := item["api_key"].(string)
		baseURL, _ := item["base_url"].(string)
		proxyURL, _ := item["proxy_url"].(string)
		model, _ := item["model"].(string)
		enabled, _ := item["enabled"].(bool)
		isDefault, _ := item["is_default"].(bool)

		if name == "" || provider == "" || model == "" {
			skipped++
			continue
		}

		// 转换 parameters
		var params models.JSONB
		if p, ok := item["parameters"].(map[string]interface{}); ok {
			params = models.JSONB(p)
		}

		config := models.LLMConfig{
			ID:         uuid.New().String(),
			Name:       name,
			Provider:   provider,
			APIKey:     apiKey,
			BaseURL:    baseURL,
			ProxyURL:   proxyURL,
			Model:      model,
			Parameters: params,
			Enabled:    enabled,
			IsDefault:  isDefault,
		}

		if err := h.configService.CreateConfig(&config); err != nil {
			errors = append(errors, name+": "+err.Error())
			continue
		}
		imported++
	}

	c.JSON(http.StatusOK, gin.H{
		"imported": imported,
		"skipped":  skipped,
		"errors":   errors,
	})
}

// GetCapabilities 获取所有能力定义
func (h *LLMHandler) GetCapabilities(c *gin.Context) {
	// 可选：按分类或提供商筛选
	category := c.Query("category")
	provider := c.Query("provider")

	var caps []*capabilities.Capability

	if category != "" {
		caps = capabilities.GetCapabilitiesByCategory(category)
	} else if provider != "" {
		caps = capabilities.GetCapabilitiesByProvider(provider)
	} else {
		// 返回所有能力
		for _, cap := range capabilities.AllCapabilities {
			caps = append(caps, cap)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"capabilities": caps,
	})
}

// GetModelCapabilities 获取指定模型的能力
func (h *LLMHandler) GetModelCapabilities(c *gin.Context) {
	provider := c.Query("provider")
	model := c.Query("model")

	if provider == "" || model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider and model are required"})
		return
	}

	caps := capabilities.GetCapabilitiesByModel(provider, model)
	description := capabilities.GenerateAgentCapabilityDescription(provider, model)

	c.JSON(http.StatusOK, gin.H{
		"capabilities": caps,
		"description":  description,
	})
}

// GetConfigCapabilities 获取 LLM 配置的能力
func (h *LLMHandler) GetConfigCapabilities(c *gin.Context) {
	id := c.Param("id")

	config, err := h.configService.GetConfig(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Config not found"})
		return
	}

	caps := capabilities.GetCapabilitiesByModel(config.Provider, config.Model)
	description := capabilities.GenerateAgentCapabilityDescription(config.Provider, config.Model)

	c.JSON(http.StatusOK, gin.H{
		"config_id":    id,
		"provider":     config.Provider,
		"model":        config.Model,
		"capabilities": caps,
		"description":  description,
	})
}

// TestProxyRequest 测试代理连通性请求
type TestProxyRequest struct {
	ProxyURLs []string `json:"proxy_urls"` // 要测试的代理地址列表
	TargetURL string   `json:"target_url"` // 可选，测试目标地址，默认 https://www.google.com
}

// TestProxyResult 单个代理测试结果
type TestProxyResult struct {
	ProxyURL string `json:"proxy_url"`
	Success  bool   `json:"success"`
	Latency  int64  `json:"latency_ms"` // 延迟（毫秒）
	Error    string `json:"error,omitempty"`
}

// TestProxy 测试代理连通性
// [做什么] 批量测试多个代理地址的连通性
// [关键逻辑] 并发测试所有代理地址，通过代理访问目标 URL，返回每个代理的成功/失败和延迟
// [陷阱提示] 超时设置为 10 秒，避免长时间阻塞
func (h *LLMHandler) TestProxy(c *gin.Context) {
	var req TestProxyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.ProxyURLs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "proxy_urls is required"})
		return
	}

	targetURL := req.TargetURL
	if targetURL == "" {
		targetURL = "https://www.google.com"
	}

	// 并发测试所有代理
	results := make([]TestProxyResult, len(req.ProxyURLs))
	done := make(chan int, len(req.ProxyURLs))

	for i, proxyURL := range req.ProxyURLs {
		go func(idx int, pURL string) {
			result := TestProxyResult{ProxyURL: pURL}

			httpClient, err := llm.NewHTTPClient(pURL, 10*time.Second)
			if err != nil {
				result.Error = fmt.Sprintf("创建代理客户端失败: %v", err)
				results[idx] = result
				done <- idx
				return
			}

			start := time.Now()
			resp, err := httpClient.Get(targetURL)
			latency := time.Since(start).Milliseconds()

			if err != nil {
				result.Error = fmt.Sprintf("连接失败: %v", err)
				result.Latency = latency
			} else {
				resp.Body.Close()
				result.Success = true
				result.Latency = latency
			}

			results[idx] = result
			done <- idx
		}(i, proxyURL)
	}

	// 等待所有测试完成
	for range req.ProxyURLs {
		<-done
	}

	c.JSON(http.StatusOK, gin.H{"results": results})
}
