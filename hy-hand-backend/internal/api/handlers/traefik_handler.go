package handlers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/registry"
)

// TraefikHandler Traefik 配置处理器
type TraefikHandler struct {
	registryService *registry.Service
}

// NewTraefikHandler 创建 Traefik 配置处理器
func NewTraefikHandler(registryService *registry.Service) *TraefikHandler {
	return &TraefikHandler{registryService: registryService}
}

// TraefikConfig Traefik 动态配置结构
type TraefikConfig struct {
	HTTP TraefikHTTP `json:"http"`
}

// TraefikHTTP HTTP 配置
type TraefikHTTP struct {
	Routers     map[string]TraefikRouter     `json:"routers"`
	Services    map[string]TraefikService    `json:"services"`
	Middlewares map[string]TraefikMiddleware `json:"middlewares,omitempty"`
}

// TraefikMiddleware 中间件配置
type TraefikMiddleware struct {
	StripPrefix *TraefikStripPrefix `json:"stripPrefix,omitempty"`
}

// TraefikStripPrefix StripPrefix 中间件配置
type TraefikStripPrefix struct {
	Prefixes []string `json:"prefixes"`
}

// TraefikRouter 路由配置
type TraefikRouter struct {
	Rule        string   `json:"rule"`
	Service     string   `json:"service"`
	EntryPoints []string `json:"entryPoints"`
	Middlewares []string `json:"middlewares,omitempty"`
	Priority    int      `json:"priority,omitempty"`
}

// TraefikService 服务配置
type TraefikService struct {
	LoadBalancer TraefikLoadBalancer `json:"loadBalancer"`
}

// TraefikLoadBalancer 负载均衡配置
type TraefikLoadBalancer struct {
	Servers []TraefikServer `json:"servers"`
}

// TraefikServer 服务器配置
type TraefikServer struct {
	URL string `json:"url"`
}

// GetConfig 获取 Traefik 动态配置
// [已弃用] 原用于 Traefik HTTP Provider，现已改用 File Provider（每个 Agent 独立文件）
// 保留此端点用于调试和兼容性
func (h *TraefikHandler) GetConfig(c *gin.Context) {
	// 获取所有注册的路由
	routes := h.registryService.ListRoutes()
	
	// 如果没有路由，返回空配置（Traefik 要求特定格式）
	if len(routes) == 0 {
		// 返回空但有效的配置
		c.JSON(http.StatusOK, map[string]interface{}{})
		return
	}
	
	config := TraefikConfig{
		HTTP: TraefikHTTP{
			Routers:     make(map[string]TraefikRouter),
			Services:    make(map[string]TraefikService),
			Middlewares: make(map[string]TraefikMiddleware),
		},
	}
	
	// 为每个 Agent 创建路由和服务配置
	for _, route := range routes {
		routerName := fmt.Sprintf("agent-%s-router", route.AgentID)
		serviceName := fmt.Sprintf("agent-%s-service", route.AgentID)
		middlewareName := fmt.Sprintf("agent-%s-stripprefix", route.AgentID)
		
		// StripPrefix 中间件（去掉 /agents/{id} 前缀）
		config.HTTP.Middlewares[middlewareName] = TraefikMiddleware{
			StripPrefix: &TraefikStripPrefix{
				Prefixes: []string{fmt.Sprintf("/agents/%s", route.AgentID)},
			},
		}
		
		// 路由规则：/agents/{agent_id}/*
		config.HTTP.Routers[routerName] = TraefikRouter{
			Rule:        fmt.Sprintf("PathPrefix(`/agents/%s`)", route.AgentID),
			Service:     serviceName,
			EntryPoints: []string{"web"},
			Middlewares: []string{middlewareName},
			Priority:    100, // 高优先级
		}
		
		// 服务配置 - 使用容器内部地址
		internalURL := fmt.Sprintf("http://agent-%s:8080", route.AgentID)
		config.HTTP.Services[serviceName] = TraefikService{
			LoadBalancer: TraefikLoadBalancer{
				Servers: []TraefikServer{
					{URL: internalURL},
				},
			},
		}
	}
	
	c.JSON(http.StatusOK, config)
}

// ListAgentRoutes 列出所有 Agent 路由（供前端显示）
func (h *TraefikHandler) ListAgentRoutes(c *gin.Context) {
	routes := h.registryService.ListRoutes()
	
	result := make([]map[string]interface{}, 0, len(routes))
	for _, route := range routes {
		result = append(result, map[string]interface{}{
			"agent_id":    route.AgentID,
			"path":        fmt.Sprintf("/agents/%s", route.AgentID),
			"target_url":  route.TargetURL,
			"description": route.Description,
			"created_at":  route.CreatedAt,
		})
	}
	
	c.JSON(http.StatusOK, result)
}
