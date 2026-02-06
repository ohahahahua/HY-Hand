package handlers

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/registry"
)

// GatewayHandler 网关处理器
type GatewayHandler struct {
	registryService *registry.Service
	httpClient      *http.Client
}

// NewGatewayHandler 创建网关处理器
func NewGatewayHandler(registryService *registry.Service) *GatewayHandler {
	return &GatewayHandler{
		registryService: registryService,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// ListRoutes 列出所有路由
func (h *GatewayHandler) ListRoutes(c *gin.Context) {
	routes := h.registryService.ListRoutes()
	c.JSON(http.StatusOK, routes)
}

// Forward 转发请求到目标 Agent
func (h *GatewayHandler) Forward(c *gin.Context) {
	agentID := c.Param("agent_id")
	
	// 获取目标 URL
	targetURL, err := h.registryService.GetTargetURL(agentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Agent not found or not running",
			"agent_id": agentID,
		})
		return
	}
	
	// 解析目标 URL
	target, err := url.Parse(targetURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid target URL"})
		return
	}
	
	// 获取子路径
	subPath := c.Param("path")
	if subPath != "" {
		target.Path = target.Path + subPath
	}
	
	// 创建反向代理
	proxy := httputil.NewSingleHostReverseProxy(target)
	
	// 自定义错误处理
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Failed to forward request",
			"detail": err.Error(),
		})
	}
	
	// 修改请求
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.URL.Path = target.Path
		req.Host = target.Host
		
		// 保留原始查询参数
		req.URL.RawQuery = c.Request.URL.RawQuery
		
		// 添加转发头
		req.Header.Set("X-Forwarded-For", c.ClientIP())
		req.Header.Set("X-Forwarded-Host", c.Request.Host)
		req.Header.Set("X-Gateway-Agent-ID", agentID)
	}
	
	// 执行转发
	proxy.ServeHTTP(c.Writer, c.Request)
}

// ForwardMessage 转发消息到目标 Agent (JSON API)
func (h *GatewayHandler) ForwardMessage(c *gin.Context) {
	agentID := c.Param("agent_id")
	
	// 获取目标 URL
	targetURL, err := h.registryService.GetTargetURL(agentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Agent not found or not running",
			"agent_id": agentID,
		})
		return
	}
	
	// 读取请求体
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read request body"})
		return
	}
	
	// 创建转发请求
	req, err := http.NewRequestWithContext(
		c.Request.Context(),
		c.Request.Method,
		targetURL,
		bytes.NewBuffer(body),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create forward request"})
		return
	}
	
	// 复制请求头
	for key, values := range c.Request.Header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Header.Set("X-Forwarded-For", c.ClientIP())
	req.Header.Set("X-Gateway-Agent-ID", agentID)
	
	// 发送请求
	resp, err := h.httpClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Failed to forward request to agent",
			"detail": err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	
	// 读取响应
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read agent response"})
		return
	}
	
	// 复制响应头
	for key, values := range resp.Header {
		for _, value := range values {
			c.Header(key, value)
		}
	}
	
	// 返回响应
	c.Data(resp.StatusCode, resp.Header.Get("Content-Type"), respBody)
}

// GetAgentInfo 获取 Agent 信息
func (h *GatewayHandler) GetAgentInfo(c *gin.Context) {
	agentID := c.Param("agent_id")
	
	// 获取路由信息
	route, err := h.registryService.GetRoute(agentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Agent not found",
			"agent_id": agentID,
		})
		return
	}
	
	// 获取 Agent 详情
	card, err := h.registryService.GetAgent(agentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Agent info not found",
			"agent_id": agentID,
		})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"agent":  card,
		"route":  route,
		"status": "available",
	})
}
