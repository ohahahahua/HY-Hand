package api

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/agent"
	"github.com/hy-hand/backend/internal/api/handlers"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/mcp"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/registry"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/gorm"
)

// SetupRoutes 设置路由
func SetupRoutes(db *gorm.DB) *gin.Engine {
	// 创建日志器
	log := logger.NewLogger("info")

	// 设置 Gin 模式
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// 全局中间件
	r.Use(middleware.Recovery())     // Panic 恢复
	r.Use(middleware.Logger(log))    // 日志记录
	r.Use(middleware.CORS())         // 跨域处理
	r.Use(middleware.ErrorHandler()) // 错误处理

	// 速率限制：每分钟 200 个请求
	rateLimiter := middleware.NewRateLimiter(200, time.Minute)
	r.Use(rateLimiter.Middleware())

	// 初始化服务
	llmConfigService := llm.NewConfigService(db)
	mcpService := mcp.NewService(db)
	monitoringService := monitoring.NewService(db)
	registryService := registry.NewService(logger.NewLogger("info"))

	// Registry URL (当前服务器地址，需要包含 /api 前缀)
	apiPort := os.Getenv("API_PORT")
	if apiPort == "" {
		apiPort = "8081"
	}
	registryURL := fmt.Sprintf("http://localhost:%s/api", apiPort)
	agentService := agent.NewService(db, llmConfigService, monitoringService, logger.NewLogger("info"), registryURL)

	// 设置 Registry 的 Agent 过期回调，同步数据库状态
	registryService.SetAgentExpiredCallback(func(agentID string) {
		agentService.MarkAgentStopped(agentID)
	})

	// 启动 Registry 服务（心跳超时清理）
	registryService.Start(context.Background())

	// 启动 MCP 心跳超时检测
	heartbeatTimeout := 180
	if v := os.Getenv("MCP_HEARTBEAT_TIMEOUT"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			heartbeatTimeout = parsed
		}
	}
	mcpService.StartHeartbeatChecker(context.Background(), heartbeatTimeout)

	// 服务启动后，自动尝试上线所有系统 Agent（异步执行）
	// - 仅对标记为 is_system=true 的 Agent 生效
	// - 且要求 Agent config 中已配置 llm_config_id
	go agentService.AutoStartSystemAgents(context.Background())

	// 初始化处理器
	llmHandler := handlers.NewLLMHandler(llmConfigService, agentService)
	mcpHandler := handlers.NewMCPHandler(mcpService)
	mcpExternalHandler := handlers.NewMCPExternalHandler(mcpService)
	monitoringHandler := handlers.NewMonitoringHandler(monitoringService)
	registryHandler := handlers.NewRegistryHandler(registryService)
	gatewayHandler := handlers.NewGatewayHandler(registryService)
	traefikHandler := handlers.NewTraefikHandler(registryService)
	agentHandler := handlers.NewAgentHandler(agentService, llmConfigService, registryService, mcpService, monitoringService)
	deepResearchHandler := handlers.NewDeepResearchHandler(llmConfigService)

	// API 路由
	api := r.Group("/api")
	{
		// Registry 管理
		registryGroup := api.Group("/registry")
		{
			registryGroup.GET("/agents", registryHandler.ListAgents)
			registryGroup.POST("/agents", registryHandler.RegisterAgent)
			registryGroup.GET("/agents/:id", registryHandler.GetAgent)
			registryGroup.PUT("/agents/:id", registryHandler.UpdateAgent)
			registryGroup.DELETE("/agents/:id", registryHandler.UnregisterAgent)
			registryGroup.POST("/agents/:id/heartbeat", registryHandler.Heartbeat)
			registryGroup.GET("/capabilities/:capability", registryHandler.QueryCapability)
			registryGroup.GET("/stats", registryHandler.GetStats)
		}

		// Gateway 网关 - 路由转发（保留用于直接访问，生产环境建议使用 Traefik）
		gateway := api.Group("/gateway")
		{
			gateway.GET("/routes", gatewayHandler.ListRoutes)         // 列出所有路由
			gateway.GET("/:agent_id", gatewayHandler.GetAgentInfo)    // 获取 Agent 信息
			gateway.POST("/:agent_id", gatewayHandler.ForwardMessage) // 转发消息到 Agent
			gateway.Any("/:agent_id/*path", gatewayHandler.Forward)   // 转发任意请求
		}

		// Traefik 配置查询（HTTP Provider 已弃用，改用 File Provider）
		// 保留这些端点用于调试和前端显示
		traefik := api.Group("/traefik")
		{
			traefik.GET("/config", traefikHandler.GetConfig)       // [已弃用] 原 HTTP Provider 端点，现仅用于调试
			traefik.GET("/routes", traefikHandler.ListAgentRoutes) // 列出 Agent 路由（供前端）
		}

		// Agent 管理
		agents := api.Group("/agents")
		{
			agents.GET("", agentHandler.ListAgents)
			agents.POST("", agentHandler.CreateAgent)
			agents.GET("/:id", agentHandler.GetAgent)
			agents.PUT("/:id", agentHandler.UpdateAgent)
			agents.DELETE("/:id", agentHandler.DeleteAgent)
			agents.POST("/:id/start", agentHandler.StartAgent)
			agents.POST("/:id/stop", agentHandler.StopAgent)
			agents.POST("/:id/execute", agentHandler.ExecuteTask)
			agents.POST("/:id/test", agentHandler.TestChat)
			agents.GET("/:id/bootstrap", agentHandler.GetAgentBootstrap)                     // Agent 容器启动配置
			agents.GET("/export", agentHandler.ExportAgents)                                 // 导出所有 Agent
			agents.POST("/import", agentHandler.ImportAgents)                                // 导入 Agent
			agents.POST("/extract-capabilities", agentHandler.ExtractCapabilities)           // 从提示词提取能力（使用系统 Agent）
			agents.GET("/model-capabilities", agentHandler.GetModelCapabilities)             // 获取模型预定义能力（无需调用 LLM）
			agents.POST("/capabilities-combined", agentHandler.GetAgentCapabilitiesCombined) // 综合获取能力
			agents.GET("/system-agent/status", agentHandler.GetSystemAgentStatus)            // 获取系统 Agent 状态
			agents.POST("/system-agent/reset", agentHandler.ResetSystemAgentConfig)          // 恢复系统 Agent 默认配置
		}

		// LLM 配置管理
		llm := api.Group("/llm")
		{
			llm.GET("/configs", llmHandler.ListConfigs)
			llm.POST("/configs", llmHandler.CreateConfig)
			llm.GET("/configs/:id", llmHandler.GetConfig)
			llm.PUT("/configs/:id", llmHandler.UpdateConfig)
			llm.PATCH("/configs/:id/enabled", llmHandler.ToggleEnabled)
			llm.DELETE("/configs/:id", llmHandler.DeleteConfig)
			llm.GET("/providers", llmHandler.GetProviders)
			llm.POST("/fetch-models", llmHandler.FetchModels)
			llm.POST("/test-proxy", llmHandler.TestProxy)
			llm.GET("/configs/export", llmHandler.ExportConfigs)                   // 导出所有 LLM 配置
			llm.POST("/configs/import", llmHandler.ImportConfigs)                  // 导入 LLM 配置
			llm.GET("/configs/:id/capabilities", llmHandler.GetConfigCapabilities) // 获取配置的能力
			llm.GET("/capabilities", llmHandler.GetCapabilities)                   // 获取所有能力定义
			llm.GET("/model-capabilities", llmHandler.GetModelCapabilities)        // 获取模型能力
		}

		// Deep Research（Gemini 深度研究）
		research := api.Group("/research")
		{
			research.POST("/start", deepResearchHandler.StartResearch)                  // 启动研究任务
			research.POST("/stream", deepResearchHandler.StreamResearch)                // 流式研究（SSE）
			research.GET("/tasks", deepResearchHandler.ListResearchTasks)               // 列出所有任务
			research.GET("/tasks/:task_id", deepResearchHandler.GetResearchStatus)      // 获取任务状态
			research.POST("/tasks/:task_id/cancel", deepResearchHandler.CancelResearch) // 取消任务
			research.DELETE("/tasks/:task_id", deepResearchHandler.DeleteResearchTask)  // 删除任务
		}

		// MCP Server 管理（内部管理接口）
		mcpGroup := api.Group("/mcp")
		{
			mcpGroup.GET("/servers", mcpHandler.ListMCPServers)
			mcpGroup.POST("/servers", mcpHandler.CreateMCPServer)
			mcpGroup.POST("/servers/parse-url", mcpHandler.ParseServerFromURL) // 从 URL 解析 MCP Server
			mcpGroup.GET("/servers/:id", mcpHandler.GetMCPServer)
			mcpGroup.GET("/servers/:id/tools/live", mcpHandler.GetMCPServerToolsLive) // 实时调用 MCP 获取工具列表
			mcpGroup.PUT("/servers/:id", mcpHandler.UpdateMCPServer)
			mcpGroup.DELETE("/servers/:id", mcpHandler.DeleteMCPServer)
			mcpGroup.POST("/servers/:id/refresh", mcpHandler.RefreshMCPServer) // 手动刷新 MCP Server 信息

			// Agent 绑定
			mcpGroup.POST("/bindings", mcpHandler.BindAgent)
			mcpGroup.DELETE("/bindings", mcpHandler.UnbindAgent)
			mcpGroup.GET("/agents/:agent_id/servers", mcpHandler.GetAgentMCPServers)
			mcpGroup.GET("/agents/:agent_id/bindings", mcpHandler.GetAgentBindings)
		}

		// 外部 MCP 注册接口（Push 模式）
		externalMCP := api.Group("/external/mcp")
		{
			// API 文档（无需认证）
			externalMCP.GET("/docs", mcpExternalHandler.APIDocs)

			// 注册接口（需要 API Key）
			externalMCP.POST("/register", middleware.APIKeyAuth(), mcpExternalHandler.Register)

			// 以下接口需要 MCP Token 认证
			tokenAuth := externalMCP.Group("", middleware.MCPTokenAuth(mcpService))
			{
				tokenAuth.POST("/heartbeat", mcpExternalHandler.Heartbeat)
				tokenAuth.GET("/info", mcpExternalHandler.GetInfo)
				tokenAuth.DELETE("/unregister", mcpExternalHandler.Unregister)
			}
		}

		// 任务监控
		monitoring := api.Group("/monitoring")
		{
			// 会话管理
			monitoring.POST("/sessions", monitoringHandler.CreateSession)
			monitoring.GET("/sessions", monitoringHandler.ListSessions)
			monitoring.GET("/sessions/:session_id", monitoringHandler.GetSession)
			monitoring.PATCH("/sessions/:session_id/metadata", monitoringHandler.UpdateSessionMetadata)
			monitoring.POST("/sessions/:session_id/close", monitoringHandler.CloseSession)
			monitoring.PUT("/sessions/:session_id/messages", monitoringHandler.SaveSessionMessages)
			monitoring.GET("/sessions/:session_id/messages", monitoringHandler.GetSessionMessages)
			monitoring.GET("/sessions/:session_id/graph", monitoringHandler.GetSessionGraph)

			// 任务查询
			monitoring.GET("/tasks", monitoringHandler.ListTasks)
			monitoring.GET("/tasks/:task_id", monitoringHandler.GetTask)
			monitoring.GET("/tasks/:task_id/agent-calls", monitoringHandler.GetAgentCalls)
			monitoring.GET("/tasks/:task_id/llm-calls", monitoringHandler.GetLLMCalls)
			monitoring.GET("/tasks/:task_id/tool-calls", monitoringHandler.GetToolCalls)
			// 查询接口（不需要 task_id）
			monitoring.GET("/agent-calls", monitoringHandler.QueryAgentCalls)
			monitoring.GET("/llm-calls", monitoringHandler.QueryLLMCalls)
			monitoring.GET("/tool-calls", monitoringHandler.QueryToolCalls)
		}
	}

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"version": "1.0.0",
			"service": "hy-hand-backend",
		})
	})

	// 系统信息
	r.GET("/info", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"name":        "HY-Hand Backend API",
			"version":     "1.1.0",
			"description": "Agent 管理平台后端服务",
			"endpoints": map[string]int{
				"agent":        8,
				"registry":     8,
				"llm":          6,
				"mcp":          9,
				"mcp_external": 4,
				"monitoring":   11,
				"system":       3,
			},
		})
	})

	return r
}
