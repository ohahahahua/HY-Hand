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
	"github.com/hy-hand/backend/internal/config"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/mcp"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/registry"
	"github.com/hy-hand/backend/internal/scheduling"
	"github.com/hy-hand/backend/internal/taskruntime"
	"github.com/hy-hand/backend/internal/user"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/gorm"
)

// SetupRoutes 设置路由
func SetupRoutes(db *gorm.DB, cfg *config.Config) *gin.Engine {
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
	scheduler := scheduling.New(db, monitoringService, registryService.GetTargetURL)
	scheduler.Start(context.Background())
	scheduleHandler := handlers.NewScheduleHandler(scheduler)
	runtime := taskruntime.New(db)
	go runtime.RunReaper(context.Background())
	runtimeHandler := handlers.NewTaskRuntimeHandler(runtime, registryService.GetTargetURL)
	userService := user.NewService(db, cfg.JWT)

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
	authHandler := handlers.NewAuthHandler(userService)
	userHandler := handlers.NewUserHandler(userService)
	skillTokenHandler := handlers.NewSkillTokenHandler(userService)

	// JWT 认证中间件
	jwtAuth := middleware.JWTAuth(userService)
	adminOnly := middleware.RequireRole(models.RoleAdmin)

	// API 路由
	api := r.Group("/api")
	{
		// ===== 公开端点（无需认证） =====
		// External callback authorization is scoped to the individual waiting task.
		api.POST("/callbacks/:callback_id/events", runtimeHandler.ExternalEvent)

		// 认证接口
		auth := api.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/register", authHandler.Register)
			auth.POST("/refresh", authHandler.RefreshToken)
		}

		// Registry 管理（Agent 容器内部调用，不加 JWT）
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

		// Gateway 网关（内部服务调用，不加 JWT）
		gateway := api.Group("/gateway")
		{
			gateway.GET("/routes", gatewayHandler.ListRoutes)
			gateway.GET("/:agent_id", gatewayHandler.GetAgentInfo)
			gateway.POST("/:agent_id", gatewayHandler.ForwardMessage)
			gateway.Any("/:agent_id/*path", gatewayHandler.Forward)
		}

		// 外部 MCP 注册接口（Push 模式，使用自有认证）
		externalMCP := api.Group("/external/mcp")
		{
			externalMCP.GET("/docs", mcpExternalHandler.APIDocs)
			externalMCP.POST("/register", middleware.APIKeyAuth(), mcpExternalHandler.Register)

			tokenAuth := externalMCP.Group("", middleware.MCPTokenAuth(mcpService))
			{
				tokenAuth.POST("/heartbeat", mcpExternalHandler.Heartbeat)
				tokenAuth.GET("/info", mcpExternalHandler.GetInfo)
				tokenAuth.DELETE("/unregister", mcpExternalHandler.Unregister)
			}
		}

		// 启动配置包含模型凭证，仅允许本容器或管理员读取。
		api.GET("/agents/:id/bootstrap", func(c *gin.Context) {
			if agentService.ValidBootstrapToken(c.Param("id"), c.GetHeader("X-Agent-Bootstrap-Token")) {
				agentHandler.GetAgentBootstrap(c)
				c.Abort()
				return
			}
		}, jwtAuth, adminOnly, agentHandler.GetAgentBootstrap)

		// ===== 需要登录的端点 =====
		authenticated := api.Group("", jwtAuth)
		{
			managedTasks := authenticated.Group("/tasks", adminOnly)
			knowledge := handlers.NewKnowledgeHandler(db)
			authenticated.POST("/builder/knowledge", adminOnly, knowledge.Store)
			authenticated.GET("/builder/knowledge/:revision", adminOnly, knowledge.Get)
			managedTasks.POST("", runtimeHandler.Submit)
			managedTasks.GET("/:task_id", runtimeHandler.Get)
			managedTasks.POST("/:task_id/cancel", runtimeHandler.Cancel)
			managedCallbacks := authenticated.Group("/task-callbacks", adminOnly)
			managedCallbacks.POST("/:callback_id/token", runtimeHandler.IssueToken)
			managedCallbacks.POST("/:callback_id/events", runtimeHandler.AdminEvent)
			approvals := authenticated.Group("/approvals", adminOnly)
			approvals.GET("", runtimeHandler.ListApprovals)
			approvals.POST("/:approval_id/decision", runtimeHandler.DecideApproval)
			// 认证用户自身操作
			authMe := authenticated.Group("/auth")
			{
				authMe.GET("/me", authHandler.GetMe)
				authMe.PUT("/profile", authHandler.UpdateProfile)
				authMe.PUT("/password", authHandler.ChangePassword)
				authMe.GET("/skill-tokens", adminOnly, skillTokenHandler.List)
				authMe.POST("/skill-tokens", adminOnly, skillTokenHandler.Create)
				authMe.DELETE("/skill-tokens/:id", adminOnly, skillTokenHandler.Revoke)
			}

			authenticated.POST("/builder/agents/:agent_id/chat", adminOnly, func(c *gin.Context) {
				c.Request.Header.Del("Authorization")
				c.AddParam("path", "/api/chat")
				gatewayHandler.Forward(c)
			})

			// Traefik 配置查询（只读）
			traefik := authenticated.Group("/traefik")
			{
				traefik.GET("/config", traefikHandler.GetConfig)
				traefik.GET("/routes", traefikHandler.ListAgentRoutes)
			}

			// Agent 管理 - 读取和测试对所有用户开放
			agentsRead := authenticated.Group("/agents")
			{
				agentsRead.GET("", agentHandler.ListAgents)
				agentsRead.GET("/:id", agentHandler.GetAgent)
				agentsRead.POST("/:id/test", agentHandler.TestChat)
				agentsRead.GET("/model-capabilities", agentHandler.GetModelCapabilities)
				agentsRead.GET("/system-agent/status", agentHandler.GetSystemAgentStatus)
			}

			// Agent 管理 - 写操作仅管理员
			agentsWrite := authenticated.Group("/agents", adminOnly)
			{
				agentsWrite.POST("", agentHandler.CreateAgent)
				agentsWrite.PUT("/:id", agentHandler.UpdateAgent)
				agentsWrite.DELETE("/:id", agentHandler.DeleteAgent)
				agentsWrite.POST("/:id/start", agentHandler.StartAgent)
				agentsWrite.POST("/:id/stop", agentHandler.StopAgent)
				agentsWrite.POST("/:id/execute", agentHandler.ExecuteTask)
				agentsWrite.GET("/export", agentHandler.ExportAgents)
				agentsWrite.POST("/import", agentHandler.ImportAgents)
				agentsWrite.POST("/extract-capabilities", agentHandler.ExtractCapabilities)
				agentsWrite.POST("/capabilities-combined", agentHandler.GetAgentCapabilitiesCombined)
				agentsWrite.POST("/system-agent/reset", agentHandler.ResetSystemAgentConfig)
			}

			// LLM 配置 - 读取对所有用户开放
			llmRead := authenticated.Group("/llm")
			{
				llmRead.GET("/configs", llmHandler.ListConfigs)
				llmRead.GET("/configs/:id", llmHandler.GetConfig)
				llmRead.GET("/providers", llmHandler.GetProviders)
				llmRead.GET("/configs/:id/capabilities", llmHandler.GetConfigCapabilities)
				llmRead.GET("/capabilities", llmHandler.GetCapabilities)
				llmRead.GET("/model-capabilities", llmHandler.GetModelCapabilities)
			}

			// LLM 配置 - 写操作仅管理员
			llmWrite := authenticated.Group("/llm", adminOnly)
			{
				llmWrite.POST("/configs", llmHandler.CreateConfig)
				llmWrite.PUT("/configs/:id", llmHandler.UpdateConfig)
				llmWrite.PATCH("/configs/:id/enabled", llmHandler.ToggleEnabled)
				llmWrite.DELETE("/configs/:id", llmHandler.DeleteConfig)
				llmWrite.POST("/fetch-models", llmHandler.FetchModels)
				llmWrite.POST("/test-proxy", llmHandler.TestProxy)
				llmWrite.GET("/configs/export", llmHandler.ExportConfigs)
				llmWrite.POST("/configs/import", llmHandler.ImportConfigs)
			}

			// Deep Research（所有用户可用）
			research := authenticated.Group("/research")
			{
				research.POST("/start", deepResearchHandler.StartResearch)
				research.POST("/stream", deepResearchHandler.StreamResearch)
				research.GET("/tasks", deepResearchHandler.ListResearchTasks)
				research.GET("/tasks/:task_id", deepResearchHandler.GetResearchStatus)
				research.POST("/tasks/:task_id/cancel", deepResearchHandler.CancelResearch)
				research.DELETE("/tasks/:task_id", deepResearchHandler.DeleteResearchTask)
			}

			// MCP Server 管理 - 读取对所有用户开放
			mcpRead := authenticated.Group("/mcp")
			{
				mcpRead.GET("/servers", mcpHandler.ListMCPServers)
				mcpRead.GET("/servers/:id", mcpHandler.GetMCPServer)
				mcpRead.GET("/servers/:id/tools/live", mcpHandler.GetMCPServerToolsLive)
				mcpRead.GET("/agents/:agent_id/servers", mcpHandler.GetAgentMCPServers)
				mcpRead.GET("/agents/:agent_id/bindings", mcpHandler.GetAgentBindings)
			}

			// MCP Server 管理 - 写操作仅管理员
			mcpWrite := authenticated.Group("/mcp", adminOnly)
			{
				mcpWrite.POST("/servers", mcpHandler.CreateMCPServer)
				mcpWrite.POST("/servers/parse-url", mcpHandler.ParseServerFromURL)
				mcpWrite.PUT("/servers/:id", mcpHandler.UpdateMCPServer)
				mcpWrite.DELETE("/servers/:id", mcpHandler.DeleteMCPServer)
				mcpWrite.POST("/servers/:id/refresh", mcpHandler.RefreshMCPServer)
				mcpWrite.POST("/bindings", mcpHandler.BindAgent)
				mcpWrite.DELETE("/bindings", mcpHandler.UnbindAgent)
			}

			// 任务监控（所有用户可读）
			monitoringGroup := authenticated.Group("/monitoring")
			{
				monitoringGroup.GET("/sessions", monitoringHandler.ListSessions)
				monitoringGroup.GET("/sessions/:session_id", monitoringHandler.GetSession)
				monitoringGroup.GET("/sessions/:session_id/messages", monitoringHandler.GetSessionMessages)
				monitoringGroup.GET("/sessions/:session_id/graph", monitoringHandler.GetSessionGraph)
				monitoringGroup.GET("/tasks", monitoringHandler.ListTasks)
				monitoringGroup.GET("/tasks/:task_id", monitoringHandler.GetTask)
				monitoringGroup.GET("/tasks/:task_id/graph", monitoringHandler.GetTaskGraph)
				monitoringGroup.GET("/tasks/:task_id/agent-calls", monitoringHandler.GetAgentCalls)
				monitoringGroup.GET("/tasks/:task_id/llm-calls", monitoringHandler.GetLLMCalls)
				monitoringGroup.GET("/tasks/:task_id/tool-calls", monitoringHandler.GetToolCalls)
				monitoringGroup.GET("/agent-calls", monitoringHandler.QueryAgentCalls)
				monitoringGroup.GET("/llm-calls", monitoringHandler.QueryLLMCalls)
				monitoringGroup.GET("/tool-calls", monitoringHandler.QueryToolCalls)
			}

			// 监控写操作仅管理员
			monitoringWrite := authenticated.Group("/monitoring", adminOnly)
			{
				monitoringWrite.POST("/sessions", monitoringHandler.CreateSession)
				monitoringWrite.PATCH("/sessions/:session_id/metadata", monitoringHandler.UpdateSessionMetadata)
				monitoringWrite.POST("/sessions/:session_id/close", monitoringHandler.CloseSession)
				monitoringWrite.PUT("/sessions/:session_id/messages", monitoringHandler.SaveSessionMessages)
			}

			// ===== 管理员专用端点 =====
			schedules := authenticated.Group("/schedules", adminOnly)
			schedules.GET("", scheduleHandler.List)
			schedules.POST("", scheduleHandler.Save)
			schedules.PUT("/:id", scheduleHandler.Save)
			schedules.PATCH("/:id", scheduleHandler.SetEnabled)
			schedules.GET("/:id/runs", scheduleHandler.Runs)

			adminGroup := authenticated.Group("/users", adminOnly)
			{
				adminGroup.GET("", userHandler.ListUsers)
				adminGroup.POST("", userHandler.CreateUser)
				adminGroup.GET("/:id", userHandler.GetUser)
				adminGroup.PUT("/:id", userHandler.UpdateUser)
				adminGroup.DELETE("/:id", userHandler.DeleteUser)
				adminGroup.POST("/:id/reset-password", userHandler.ResetPassword)
			}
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
			"version":     "1.2.0",
			"description": "Agent 管理平台后端服务",
			"endpoints": map[string]int{
				"auth":         6,
				"agent":        16,
				"registry":     8,
				"llm":          14,
				"mcp":          12,
				"mcp_external": 4,
				"monitoring":   16,
				"users":        6,
				"system":       2,
			},
		})
	})

	return r
}
