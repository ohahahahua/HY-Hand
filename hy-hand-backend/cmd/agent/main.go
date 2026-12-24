package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/a2aproject/a2a-go/a2a"
	a2apkg "github.com/hy-hand/backend/internal/a2a"
	"github.com/hy-hand/backend/internal/chat"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/llm/capabilities"
	"github.com/hy-hand/backend/internal/mcp"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/taskruntime"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	// 导入 providers 包以触发 init() 注册
	_ "github.com/hy-hand/backend/internal/llm/providers"
)

// AgentBootstrapConfig Agent 启动配置（从 API 获取）
type AgentBootstrapConfig struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Type        string                 `json:"type"`
	Status      string                 `json:"status"`
	Config      map[string]interface{} `json:"config"`
	LLMConfig   *llm.ClientConfig      `json:"llm_config,omitempty"`
	MCPServers  []MCPServerBootstrap   `json:"mcp_servers,omitempty"`
}

// MCPServerBootstrap MCP Server 启动信息
type MCPServerBootstrap struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	URL            string             `json:"url"`
	Tools          []MCPToolBootstrap `json:"tools"`
	ToolPolicies   *MCPToolPolicies   `json:"tool_policies,omitempty"`
	UseRenderTools bool               `json:"use_render_tools,omitempty"`
}

// MCPToolPolicies 工具白名单（与配置的 llm_tools/render_tools 对应）
type MCPToolPolicies struct {
	LLMTools    []string `json:"llm_tools,omitempty"`
	RenderTools []string `json:"render_tools,omitempty"`
}

// MCPToolBootstrap MCP 工具启动信息
type MCPToolBootstrap struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

func main() {
	// 初始化日志
	log := logger.NewLogger("info")
	log.Info("Starting Agent Container (A2A Protocol)...")

	// 从环境变量获取启动参数
	agentID := os.Getenv("AGENT_ID")
	if agentID == "" {
		log.Error("AGENT_ID is required")
		os.Exit(1)
	}

	apiBaseURL := os.Getenv("API_BASE_URL")
	if apiBaseURL == "" {
		apiBaseURL = "http://api:8080/api"
	}

	externalURLBase := os.Getenv("AGENT_EXTERNAL_URL_BASE")
	if externalURLBase == "" {
		externalURLBase = "http://localhost:8081"
	}

	log.Info("Agent bootstrap: ID=%s", agentID)
	log.Info("  API_BASE_URL=%s", apiBaseURL)
	log.Info("  AGENT_EXTERNAL_URL_BASE=%s", externalURLBase)

	// 从主服务 API 获取完整配置
	config, err := fetchAgentConfig(apiBaseURL, agentID, log)
	if err != nil {
		log.Error("Failed to fetch agent config: %v", err)
		os.Exit(1)
	}

	log.Info("Agent config loaded: Name=%s, Type=%s", config.Name, config.Type)

	// 创建 LLM 客户端
	var llmClient llm.Client
	if config.LLMConfig != nil {
		llmClient, err = llm.CreateClient(*config.LLMConfig)
		if err != nil {
			log.Error("Failed to create LLM client: %v", err)
			os.Exit(1)
		}
		log.Info("LLM client created: provider=%s, model=%s", config.LLMConfig.Provider, config.LLMConfig.Model)
	}

	// 连接数据库（用于监控数据持久化）
	var monitoringService *monitoring.Service
	var runtimeService *taskruntime.Service
	if dbHost := os.Getenv("DB_HOST"); dbHost != "" {
		dbPort := os.Getenv("DB_PORT")
		if dbPort == "" {
			dbPort = "5432"
		}
		dbUser := os.Getenv("DB_USER")
		if dbUser == "" {
			dbUser = "postgres"
		}
		dbPassword := os.Getenv("DB_PASSWORD")
		if dbPassword == "" {
			dbPassword = "postgres"
		}
		dbName := os.Getenv("DB_NAME")
		if dbName == "" {
			dbName = "hy_hand"
		}

		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
			dbHost, dbPort, dbUser, dbPassword, dbName)
		db, dbErr := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if dbErr != nil {
			log.Warn("Failed to connect database for monitoring (non-fatal): %v", dbErr)
		} else {
			if pool, err := db.DB(); err == nil {
				pool.SetMaxOpenConns(4)
				pool.SetMaxIdleConns(1)
				pool.SetConnMaxIdleTime(time.Minute)
			}
			monitoringService = monitoring.NewService(db)
			if db.Migrator().HasTable(&models.ExecutionJob{}) && db.Migrator().HasColumn(&models.TaskExecution{}, "managed") {
				runtimeService = taskruntime.New(db)
			}
			log.Info("Monitoring service initialized (DB: %s@%s:%s/%s)", dbUser, dbHost, dbPort, dbName)
		}
	} else {
		log.Info("DB_HOST not set, monitoring persistence disabled")
	}

	// 诊断：打印 bootstrap 中的 MCP Server 信息
	log.Info("Bootstrap MCP Servers: %d servers", len(config.MCPServers))
	for i, srv := range config.MCPServers {
		log.Info("  MCP Server [%d]: name=%s, url=%s, tools=%d", i, srv.Name, srv.URL, len(srv.Tools))
		for j, tool := range srv.Tools {
			log.Info("    Tool [%d]: %s - %s", j, tool.Name, tool.Description)
		}
	}

	// 构建 LLM 配置摘要（用于日志打印）
	var llmConfigInfo *chat.LLMConfigInfo
	if config.LLMConfig != nil {
		llmConfigInfo = &chat.LLMConfigInfo{
			Provider: config.LLMConfig.Provider,
			Model:    config.LLMConfig.Model,
			BaseURL:  config.LLMConfig.BaseURL,
			ProxyURL: config.LLMConfig.ProxyURL,
		}
	}

	// DashScope 大文件上传：qwen/custom(dashscope) 时传入
	var dashScopeAPIKey, dashScopeModel string
	if config.LLMConfig != nil {
		prov := config.LLMConfig.Provider
		baseURL := strings.ToLower(config.LLMConfig.BaseURL)
		if prov == "qwen" || (prov == "custom" && strings.Contains(baseURL, "dashscope")) {
			dashScopeAPIKey = config.LLMConfig.APIKey
			dashScopeModel = config.LLMConfig.Model
		}
	}
	handler := NewAgentMessageHandler(agentID, config.Name, llmClient, llmConfigInfo, config.Config, apiBaseURL, log, config.MCPServers, monitoringService, dashScopeAPIKey, dashScopeModel)
	toolClient, _ := llmClient.(llm.ToolCapableClient)
	asyncCapable := runtimeService != nil && !strings.HasPrefix(agentID, "system-") && toolClient != nil && toolClient.SupportsTools()

	// 创建 A2A 适配器
	executor := a2apkg.NewAgentExecutorAdapter(handler, log)

	// 容器内部监听端口
	internalPort := 8080

	// Agent 外部访问 URL（通过 Traefik 路由）
	agentURL := fmt.Sprintf("%s/agents/%s", externalURLBase, agentID)
	log.Info("Agent URL (external): %s", agentURL)

	// 从 Agent 配置读取 push_notifications（可选）
	pushNotifications := false
	if pn, ok := config.Config["push_notifications"].(bool); ok {
		pushNotifications = pn
	}

	// 创建 A2A 服务端配置
	serverConfig := &a2apkg.AgentConfig{
		ID:                agentID,
		Name:              config.Name,
		Description:       config.Description,
		Version:           "1.0.0",
		URL:               agentURL,
		Skills:            a2apkg.SkillsFromCapabilities(config.Config["capabilities"]),
		PushNotifications: pushNotifications,
	}

	// 创建 A2A 服务端
	a2aServer := a2apkg.NewA2AServer(serverConfig, executor, log)

	// 设置 HTTP 路由
	mux := http.NewServeMux()

	// A2A JSON-RPC 端点（包装以记录 callback_url 接收情况）
	mux.Handle("/a2a", a2aPushConfigLoggingMiddleware(a2aServer.GetHTTPHandler(), agentID, log))

	// AgentCard 端点（用于服务发现）
	mux.Handle("/.well-known/agent-card.json", a2aServer.GetCardHandler())

	// 健康检查
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":      "healthy",
			"agent":       agentID,
			"async_tasks": asyncCapable,
		})
	})

	// 兼容旧的 /a2a/message 端点（用于 Traefik 路由）
	mux.Handle("/a2a/message", a2aPushConfigLoggingMiddleware(a2aServer.GetHTTPHandler(), agentID, log))

	// Chat API（供前端直接调用或主服务内部调用，支持流式 + 多轮）
	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		log.Info("Received /api/chat request from %s", r.RemoteAddr)

		if r.Method != http.MethodPost {
			log.Warn("/api/chat: Method not allowed: %s", r.Method)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Message   string `json:"message"`
			SessionID string `json:"session_id"`
			Stream    *bool  `json:"stream"` // 默认 true
			History   []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"history"` // 多轮对话历史
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			log.Error("/api/chat: Failed to decode request: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		req.SessionID = strings.TrimSpace(req.SessionID)
		if monitoringService == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]string{"error": "session service unavailable: DB is not configured"})
			return
		}
		resolvedSessionID, createdSession, err := ensureChatSession(monitoringService, req.SessionID, agentID)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "session not found"})
			return
		}
		req.SessionID = resolvedSessionID
		if runtimeService != nil {
			busy, busyErr := runtimeService.SessionBusy(req.SessionID)
			if busyErr != nil {
				http.Error(w, "无法检查会话任务状态", http.StatusServiceUnavailable)
				return
			}
			if busy {
				http.Error(w, "会话已有未完成的异步任务，请等待或取消后继续", http.StatusConflict)
				return
			}
		}
		w.Header().Set("X-Session-ID", req.SessionID)
		if createdSession {
			log.Info("/api/chat: Auto-created session %s for first-turn chat", req.SessionID)
		}

		// 转换历史消息
		var llmHistory []llm.Message
		for _, h := range req.History {
			llmHistory = append(llmHistory, llm.Message{
				Role:    h.Role,
				Content: h.Content,
			})
		}
		// history 为空时，自动从 session 中恢复对话历史
		if len(llmHistory) == 0 {
			restored, restoreErr := loadHistoryFromSession(monitoringService, req.SessionID)
			if restoreErr != nil {
				log.Warn("/api/chat: Failed to restore history from session %s: %v", req.SessionID, restoreErr)
			} else if len(restored) > 0 {
				llmHistory = restored
				log.Info("/api/chat: Restored %d history messages from session %s", len(llmHistory), req.SessionID)
			}
		}

		// 默认流式，只有明确传 stream=false 才走非流式
		useStream := req.Stream == nil || *req.Stream
		log.Info("/api/chat: Processing message (len=%d, stream=%v, history=%d)", len(req.Message), useStream, len(llmHistory))

		renderResult, renderErr := handler.preRenderSystemPrompt(r.Context(), req.Message, llmHistory)
		if renderErr != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": renderErr.Error()})
			return
		}
		if renderResult != nil && (renderResult.Status == "missing_params" || renderResult.Status == "failed") {
			msg := renderResult.AskMessage
			if msg == "" {
				if renderResult.Status == "failed" {
					msg = "参数渲染失败，请稍后重试。"
				} else {
					msg = "请先补充必要参数后再继续。"
				}
			}
			if useStream {
				flusher, ok := w.(http.Flusher)
				if !ok {
					http.Error(w, "Streaming not supported", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Connection", "keep-alive")
				w.Header().Set("X-Accel-Buffering", "no")
				fmt.Fprintf(w, "event: session\n")
				sessionPayload, _ := json.Marshal(map[string]string{"session_id": req.SessionID})
				fmt.Fprintf(w, "data: %s\n\n", string(sessionPayload))
				payload, _ := json.Marshal(map[string]interface{}{
					"type":    "missing_params",
					"status":  renderResult.Status,
					"content": msg,
					"data":    renderResult,
				})
				fmt.Fprintf(w, "event: missing_params\n")
				fmt.Fprintf(w, "data: %s\n\n", string(payload))
				finalPayload, _ := json.Marshal(map[string]string{"message": msg, "session_id": req.SessionID})
				fmt.Fprintf(w, "event: final\n")
				fmt.Fprintf(w, "data: %s\n\n", string(finalPayload))
				fmt.Fprintf(w, "event: done\ndata: {}\n\n")
				flusher.Flush()
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"session_id": req.SessionID,
				"response":   msg,
				"steps": []chat.Step{
					{
						Type:    "missing_params",
						Content: msg,
						Metadata: map[string]interface{}{
							"status": renderResult.Status,
							"data":   renderResult,
						},
						Timestamp: time.Now(),
					},
				},
			})
			return
		}
		overridePrompt := ""
		if renderResult != nil {
			overridePrompt = renderResult.RenderedSystemPrompt
		}
		cfg := handler.BuildChatConfigWithSystemPrompt(llmHistory, overridePrompt)
		cfg.SessionID = req.SessionID
		cfg.CallAgentFn = handler.BuildCallAgentFn(req.SessionID) // 有 session 时注入 callback_url，与实际调用场景一致

		if useStream {
			// SSE 流式响应（自定义执行，保证会话消息可持久化）
			flusher, ok := w.(http.Flusher)
			if !ok {
				http.Error(w, "Streaming not supported", http.StatusInternalServerError)
				return
			}

			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")

			writeEvent := func(event string, data interface{}) {
				payload, _ := json.Marshal(data)
				fmt.Fprintf(w, "event: %s\n", event)
				fmt.Fprintf(w, "data: %s\n\n", string(payload))
				flusher.Flush()
			}
			// 用 channel 解耦 step 写入，避免慢客户端阻塞 LLM 流读取
			stepCh := make(chan chat.Step, 64)
			done := make(chan struct{})
			go func() {
				for step := range stepCh {
					writeEvent(step.Type, step)
				}
				close(done)
			}()
			cfg.OnStep = func(step chat.Step) {
				stepCh <- step
			}
			writeEvent("session", map[string]string{"session_id": req.SessionID})

			result, execErr := chat.ExecuteChat(r.Context(), cfg, req.Message)
			close(stepCh)
			<-done

			if execErr != nil {
				writeEvent("error", map[string]string{"error": execErr.Error()})
				writeEvent("done", map[string]interface{}{})
				return
			}
			if saveErr := appendSessionExchange(monitoringService, req.SessionID, req.Message, result.Response); saveErr != nil {
				log.Warn("/api/chat: Failed to save session messages for %s: %v", req.SessionID, saveErr)
			}
			writeEvent("final", map[string]string{"message": result.Response, "session_id": req.SessionID})
			writeEvent("done", map[string]interface{}{})
			return
		}

		// 非流式 JSON 响应
		result, err := chat.ExecuteChat(r.Context(), cfg, req.Message)

		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			log.Error("/api/chat: Handler error: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		if saveErr := appendSessionExchange(monitoringService, req.SessionID, req.Message, result.Response); saveErr != nil {
			log.Warn("/api/chat: Failed to save session messages for %s: %v", req.SessionID, saveErr)
		}

		log.Info("/api/chat: Response sent (len=%d)", len(result.Response))
		json.NewEncoder(w).Encode(map[string]interface{}{
			"session_id": req.SessionID,
			"response":   result.Response,
			"steps":      result.Steps,
		})
	})

	// 创建 HTTP 服务器
	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", internalPort),
		Handler: mux,
	}

	// 注册到主服务
	go func() {
		time.Sleep(500 * time.Millisecond) // 等待服务器启动
		if err := registerAgent(apiBaseURL, a2aServer.GetAgentCard(), log); err != nil {
			log.Error("Failed to register agent: %v", err)
		}
	}()

	// 启动心跳
	ctx, cancel := context.WithCancel(context.Background())
	go heartbeatLoop(ctx, apiBaseURL, agentID, log)
	if asyncCapable {
		configBytes, digestErr := json.Marshal(struct {
			Config map[string]interface{}
			LLM    *llm.ClientConfig
			MCP    []MCPServerBootstrap
		}{config.Config, config.LLMConfig, config.MCPServers})
		if digestErr != nil {
			log.Error("无法初始化异步执行配置摘要: %v", digestErr)
		} else {
			digest := sha256.Sum256(configBytes)
			limit := int64(8)
			if value, parseErr := strconv.ParseInt(os.Getenv("HY_HAND_ASYNC_MAX_CONCURRENT"), 10, 64); parseErr == nil && value > 0 {
				limit = value
			}
			go runtimeService.RunWorker(ctx, agentID, limit, handler.managedRunner(runtimeService, hex.EncodeToString(digest[:])))
		}
	}

	// 启动服务器
	go func() {
		log.Info("A2A Server starting on port %d", internalPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("A2A server error: %v", err)
		}
	}()

	log.Info("Agent started successfully: %s (%s)", config.Name, config.ID)

	// 等待停止信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Info("Shutting down agent...")
	cancel() // 停止心跳

	// 从主服务注销
	unregisterAgent(apiBaseURL, agentID, log)

	// 关闭 HTTP 服务器
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("Failed to shutdown server: %v", err)
	}

	log.Info("Agent stopped")
}

func loadHistoryFromSession(monSvc *monitoring.Service, sessionID string) ([]llm.Message, error) {
	if monSvc == nil || strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	raw, err := monSvc.GetSessionMessages(sessionID)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return nil, err
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}

	history := make([]llm.Message, 0, len(items))
	for _, item := range items {
		role, _ := item["role"].(string)
		content, _ := item["content"].(string)
		role = strings.TrimSpace(role)
		content = strings.TrimSpace(content)
		if (role == "user" || role == "assistant") && content != "" {
			history = append(history, llm.Message{
				Role:    role,
				Content: content,
			})
		}
	}
	return history, nil
}

func appendSessionExchange(monSvc *monitoring.Service, sessionID, userMessage, assistantMessage string) error {
	if monSvc == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	raw, err := monSvc.GetSessionMessages(sessionID)
	if err != nil {
		return err
	}

	entries := []map[string]interface{}{}
	if len(raw) > 0 && string(raw) != "null" {
		if unmarshalErr := json.Unmarshal(raw, &entries); unmarshalErr != nil {
			return unmarshalErr
		}
	}

	now := time.Now().Format(time.RFC3339)
	entries = append(entries,
		map[string]interface{}{
			"role":    "user",
			"content": userMessage,
			"time":    now,
		},
		map[string]interface{}{
			"role":    "assistant",
			"content": assistantMessage,
			"time":    now,
		},
	)

	// 防止会话消息无限增长：仅保留最近 200 条
	if len(entries) > 200 {
		entries = entries[len(entries)-200:]
	}

	encoded, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return monSvc.SaveSessionMessages(sessionID, encoded)
}

// a2aPushConfigLoggingMiddleware 包装 A2A handler，在收到带 PushConfig 的请求时打日志
// [做什么] 便于排查：被调方是否收到 callback_url
func a2aPushConfigLoggingMiddleware(next http.Handler, agentID string, log logger.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		// 解析 JSON，仅检查 params.configuration.pushNotificationConfig
		var req struct {
			Method string `json:"method"`
			Params *struct {
				Config *struct {
					PushConfig *struct {
						URL string `json:"url"`
					} `json:"pushNotificationConfig"`
				} `json:"configuration"`
			} `json:"params"`
		}
		if json.Unmarshal(body, &req) == nil && req.Params != nil && req.Params.Config != nil && req.Params.Config.PushConfig != nil && req.Params.Config.PushConfig.URL != "" {
			log.Info("被调方收到带 callback_url 的请求: agent=%s url=%s", agentID, req.Params.Config.PushConfig.URL)
		} else {
			log.Info("被调方收到请求（无 callback_url）: agent=%s method=%s", agentID, req.Method)
		}

		next.ServeHTTP(w, r)
	})
}

func ensureChatSession(monSvc *monitoring.Service, sessionID, agentID string) (string, bool, error) {
	sessionID = strings.TrimSpace(sessionID)
	if monSvc == nil {
		return "", false, fmt.Errorf("monitoring service unavailable")
	}
	if sessionID == "" {
		created, err := monSvc.CreateSession(agentID, nil)
		if err != nil {
			return "", false, err
		}
		return created.ID, true, nil
	}
	if _, err := monSvc.GetSession(sessionID); err != nil {
		return "", false, err
	}
	return sessionID, false, nil
}

// fetchAgentConfig 从主服务 API 获取 Agent 配置
func fetchAgentConfig(apiBaseURL, agentID string, log logger.Logger) (*AgentBootstrapConfig, error) {
	url := fmt.Sprintf("%s/agents/%s/bootstrap", apiBaseURL, agentID)
	log.Info("Fetching agent config from: %s", url)

	// 重试机制
	var lastErr error
	for i := 0; i < 10; i++ {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Agent-Bootstrap-Token", os.Getenv("AGENT_BOOTSTRAP_TOKEN"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			log.Warn("Failed to fetch config (attempt %d): %v", i+1, err)
			time.Sleep(time.Duration(i+1) * time.Second)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			lastErr = fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
			log.Warn("Failed to fetch config (attempt %d): %v", i+1, lastErr)
			time.Sleep(time.Duration(i+1) * time.Second)
			continue
		}

		var result struct {
			Data *AgentBootstrapConfig `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, fmt.Errorf("failed to decode response: %w", err)
		}

		if result.Data == nil {
			return nil, fmt.Errorf("empty config received")
		}

		return result.Data, nil
	}

	return nil, fmt.Errorf("failed to fetch config after retries: %w", lastErr)
}

// registerAgent 注册 Agent 到主服务
func registerAgent(apiBaseURL string, card *a2a.AgentCard, log logger.Logger) error {
	url := fmt.Sprintf("%s/registry/agents", apiBaseURL)

	data, err := json.Marshal(card)
	if err != nil {
		return fmt.Errorf("failed to marshal card: %w", err)
	}

	log.Info("Registering agent to: %s", url)
	log.Info("  Request Body: %s", string(data))

	resp, err := http.Post(url, "application/json", io.NopCloser(jsonReader(data)))
	if err != nil {
		return fmt.Errorf("failed to register: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Info("Register response: status=%d, body=%s", resp.StatusCode, string(body))

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}

	log.Info("Agent registered successfully")
	return nil
}

// unregisterAgent 从主服务注销 Agent
func unregisterAgent(apiBaseURL, agentID string, log logger.Logger) {
	url := fmt.Sprintf("%s/registry/agents/%s", apiBaseURL, agentID)

	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		log.Warn("Failed to create unregister request: %v", err)
		return
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Warn("Failed to unregister: %v", err)
		return
	}
	defer resp.Body.Close()

	log.Info("Agent unregistered")
}

// heartbeatLoop 心跳循环
func heartbeatLoop(ctx context.Context, apiBaseURL, agentID string, log logger.Logger) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	failCount := 0
	maxFails := 3

	heartbeatURL := fmt.Sprintf("%s/registry/agents/%s/heartbeat", apiBaseURL, agentID)
	log.Info("Heartbeat loop started, URL: %s", heartbeatURL)

	for {
		select {
		case <-ticker.C:
			req, _ := http.NewRequest(http.MethodPost, heartbeatURL, nil)

			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Do(req)

			if err != nil || resp.StatusCode != http.StatusOK {
				failCount++
				if err != nil {
					log.Warn("Heartbeat failed (%d/%d): URL=%s, error: %v", failCount, maxFails, heartbeatURL, err)
				} else {
					body, _ := io.ReadAll(resp.Body)
					log.Warn("Heartbeat failed (%d/%d): URL=%s, status=%d, body=%s", failCount, maxFails, heartbeatURL, resp.StatusCode, string(body))
				}
				if resp != nil {
					resp.Body.Close()
				}

				if failCount >= maxFails {
					log.Error("Too many heartbeat failures, exiting...")
					os.Exit(1)
				}
			} else {
				if failCount > 0 {
					log.Info("Heartbeat recovered after %d failures", failCount)
				}
				failCount = 0
				resp.Body.Close()
			}

		case <-ctx.Done():
			return
		}
	}
}

// jsonReader 创建 JSON Reader
func jsonReader(data []byte) io.Reader {
	return &jsonReaderImpl{data: data}
}

type jsonReaderImpl struct {
	data []byte
	pos  int
}

func (r *jsonReaderImpl) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

// ========== 业务处理器 ==========

// AgentMessageHandler 业务消息处理器
type AgentMessageHandler struct {
	agentID                   string
	agentName                 string
	llmClient                 llm.Client
	llmConfigInfo             *chat.LLMConfigInfo // LLM 配置摘要（用于日志打印）
	config                    map[string]interface{}
	apiBaseURL                string
	logger                    logger.Logger
	callableAgents            []chat.CallableAgent
	mcpClients                map[string]*mcp.MCPClient // serverURL -> initialized MCP client
	mcpTools                  []chat.MCPToolRef         // 所有可用的 MCP 工具
	monitoringService         *monitoring.Service       // 可选：监控服务（用于持久化调用链）
	fetchMediaDashScopeAPIKey string                    // DashScope 大文件上传用
	fetchMediaDashScopeModel  string
}

// NewAgentMessageHandler 创建业务处理器
func NewAgentMessageHandler(id, name string, llmClient llm.Client, llmConfigInfo *chat.LLMConfigInfo, config map[string]interface{}, apiBaseURL string, log logger.Logger, mcpServers []MCPServerBootstrap, monSvc *monitoring.Service, dashScopeAPIKey, dashScopeModel string) *AgentMessageHandler {
	h := &AgentMessageHandler{
		agentID:                   id,
		agentName:                 name,
		llmClient:                 llmClient,
		llmConfigInfo:             llmConfigInfo,
		config:                    config,
		apiBaseURL:                apiBaseURL,
		logger:                    log,
		callableAgents:            chat.ParseCallableAgentsFromConfig(config),
		mcpClients:                make(map[string]*mcp.MCPClient),
		mcpTools:                  []chat.MCPToolRef{},
		monitoringService:         monSvc,
		fetchMediaDashScopeAPIKey: dashScopeAPIKey,
		fetchMediaDashScopeModel:  dashScopeModel,
	}

	// 初始化 MCP 工具
	h.initMCPTools(mcpServers)

	return h
}

// allowToolByPolicies 按 tool_policies 白名单判断工具是否允许（与 agent_handler 的 allowToolForLLM/allowToolForRender 逻辑一致）
func allowToolByPolicies(toolName string, p *MCPToolPolicies, useRenderTools bool) bool {
	if p == nil {
		return true
	}
	list := p.LLMTools
	if useRenderTools {
		list = p.RenderTools
	}
	if len(list) == 0 {
		return true // 白名单为空时默认允许所有
	}
	for _, n := range list {
		if n == toolName {
			return true
		}
	}
	return false
}

// initMCPTools 从 bootstrap 配置初始化 MCP 工具
// 为每个 MCP Server 创建客户端，并将其工具注册到工具列表
// 如果 bootstrap 中工具列表为空，会实时向 MCP Server 发 tools/list 获取
func (h *AgentMessageHandler) initMCPTools(servers []MCPServerBootstrap) {
	for _, srv := range servers {
		if srv.URL == "" {
			h.logger.Warn("MCP Server '%s' has empty URL, skipping", srv.Name)
			continue
		}

		// 创建 MCP 客户端（较长超时，适用于工具调用场景）
		client := mcp.NewMCPClientWithTimeout(srv.URL, 60*time.Second)
		h.mcpClients[srv.URL] = client

		// 获取工具列表：优先用 bootstrap 带回的（已按配置过滤），为空则实时发现
		tools := srv.Tools
		if len(tools) == 0 {
			h.logger.Info("MCP Server '%s' bootstrap tools empty, discovering via tools/list...", srv.Name)
			discovered, err := client.ListTools()
			if err != nil {
				h.logger.Error("MCP Server '%s' (%s) tool discovery failed: %v", srv.Name, srv.URL, err)
				continue
			}
			// 按配置的 tool_policies 过滤，与页面 loadMCPToolsForAgent 行为一致
			for _, t := range discovered {
				if allowToolByPolicies(t.Name, srv.ToolPolicies, srv.UseRenderTools) {
					tools = append(tools, MCPToolBootstrap{
						Name:        t.Name,
						Description: t.Description,
						InputSchema: t.InputSchema,
					})
				}
			}
			h.logger.Info("MCP Server '%s' discovered %d tools via tools/list (after policy filter: %d)", srv.Name, len(discovered), len(tools))
		}

		h.logger.Info("MCP client registered: %s (%s, %d tools)", srv.Name, srv.URL, len(tools))

		for _, tool := range tools {
			h.mcpTools = append(h.mcpTools, chat.MCPToolRef{
				ServerID:    srv.ID,
				ServerURL:   srv.URL,
				ServerName:  srv.Name,
				ToolName:    tool.Name,
				LLMToolName: tool.Name, // buildAllTools 会处理消歧
				Description: tool.Description,
				InputSchema: tool.InputSchema,
			})
		}
	}

	h.logger.Info("MCP tools initialized: %d tools from %d servers", len(h.mcpTools), len(h.mcpClients))
}

// callMCPTool 调用 MCP 工具（通过 MCP 协议 tools/call）
func (h *AgentMessageHandler) callMCPTool(ctx context.Context, serverURL, toolName string, arguments map[string]interface{}) (string, error) {
	client, ok := h.mcpClients[serverURL]
	if !ok {
		return "", fmt.Errorf("MCP client not found for server: %s", serverURL)
	}

	h.logger.Info("Calling MCP tool '%s' on %s", toolName, serverURL)

	result, err := client.CallTool(toolName, arguments)
	if err != nil {
		h.logger.Error("MCP tool '%s' call failed: %v", toolName, err)
		return "", fmt.Errorf("MCP tool '%s' failed: %w", toolName, err)
	}

	text := mcp.CallToolResultToString(result)
	h.logger.Info("MCP tool '%s' result (len=%d): %s", toolName, len(text), text)
	return text, nil
}

// BuildChatConfig 构建统一聊天配置（测试和线上共用）
// history 为多轮对话历史，可为 nil（单轮对话）
func (h *AgentMessageHandler) BuildChatConfig(history []llm.Message) *chat.ChatConfig {
	return h.BuildChatConfigWithSystemPrompt(history, "")
}

func (h *AgentMessageHandler) BuildChatConfigWithSystemPrompt(history []llm.Message, systemPromptOverride string) *chat.ChatConfig {
	systemPrompt := ""
	if strings.TrimSpace(systemPromptOverride) != "" {
		systemPrompt = systemPromptOverride
	} else if sp, ok := h.config["system_prompt"].(string); ok && sp != "" {
		systemPrompt = sp
	}
	if h.logger != nil {
		if systemPrompt == "" {
			h.logger.Info("System prompt: empty")
		} else {
			h.logger.Info("System prompt: len=%d", len(systemPrompt))
			h.logger.Info("System prompt content:\n%s", systemPrompt)
		}
	}

	// 从 Agent 配置读取 max_iterations（可选）
	maxIterations := 0
	if mi, ok := h.config["max_iterations"].(float64); ok && mi > 0 {
		maxIterations = int(mi)
	}

	// 从 Agent 配置读取 enable_thinking（可选）
	// - true: 显式开启深度思考
	// - false: 显式关闭
	// - 未设置: nil，由模型默认行为决定
	var enableThinking *bool
	if et, ok := h.config["enable_thinking"].(bool); ok {
		enableThinking = &et
	}

	// 上下文总结：max_context_tokens（-1=禁用, 0=默认32000, >0=自定义）, keep_recent_messages（默认14）
	maxContextTokens := 0
	if mct, ok := h.config["max_context_tokens"].(float64); ok {
		maxContextTokens = int(mct)
	}
	keepRecentMessages := 0
	if krm, ok := h.config["keep_recent_messages"].(float64); ok && krm > 0 {
		keepRecentMessages = int(krm)
	}

	visionSupported := false
	fetchMediaProxyURL := ""
	if h.llmConfigInfo != nil {
		caps := capabilities.GetCapabilitiesByModel(h.llmConfigInfo.Provider, h.llmConfigInfo.Model)
		for _, cap := range caps {
			if cap != nil && cap.ID == "vision" {
				visionSupported = true
				fetchMediaProxyURL = h.llmConfigInfo.ProxyURL
				break
			}
		}
	}

	cfg := &chat.ChatConfig{
		LLMClient:                 h.llmClient,
		LLMConfigInfo:             h.llmConfigInfo,
		SystemPrompt:              systemPrompt,
		History:                   history,
		CallableAgents:            h.callableAgents,
		PromptParams:              chat.ParsePromptParamsFromConfig(h.config),
		CallAgentFn:               h.callAgent,
		Logger:                    h.logger,
		MaxIterations:             maxIterations,
		MonitoringService:         h.monitoringService,
		AgentID:                   h.agentID,
		EnableThinking:            enableThinking,
		VisionSupported:           visionSupported,
		FetchMediaProxyURL:        fetchMediaProxyURL,
		FetchMediaDashScopeAPIKey: h.fetchMediaDashScopeAPIKey,
		FetchMediaDashScopeModel:  h.fetchMediaDashScopeModel,
		MaxContextTokens:          maxContextTokens,
		KeepRecentMessages:        keepRecentMessages,
	}

	// 注入 MCP 工具（如果有绑定的 MCP Server）
	if len(h.mcpTools) > 0 {
		cfg.MCPTools = h.mcpTools
		cfg.CallMCPToolFn = h.callMCPTool
		h.logger.Info("MCP tools injected: %d tools", len(h.mcpTools))
	}

	return cfg
}

// HandleMessage 实现 a2a.A2AMessageHandler 接口（支持多轮对话）
func (h *AgentMessageHandler) HandleMessage(ctx context.Context, userMessage string, history []a2apkg.HistoryMessage) (string, error) {
	h.logger.Info("Processing message (history=%d): %s", len(history), userMessage)

	if userMessage == "" {
		return "", fmt.Errorf("empty message")
	}

	if h.llmClient == nil {
		return fmt.Sprintf("Agent %s received: %s (No LLM configured)", h.agentName, userMessage), nil
	}

	// 将 A2A 历史消息转换为 LLM 消息格式
	var llmHistory []llm.Message
	for _, msg := range history {
		llmHistory = append(llmHistory, llm.Message{
			Role:    msg.Role,
			Content: msg.Content,
		})
	}

	renderResult, renderErr := h.preRenderSystemPrompt(ctx, userMessage, llmHistory)
	if renderErr != nil {
		return "", renderErr
	}
	if renderResult != nil && (renderResult.Status == "missing_params" || renderResult.Status == "failed") {
		msg := strings.TrimSpace(renderResult.AskMessage)
		if msg == "" {
			if renderResult.Status == "failed" {
				msg = "参数渲染失败，请稍后重试。"
			} else {
				msg = "请先补充必要参数后再继续。"
			}
		}
		return msg, nil
	}
	overridePrompt := ""
	if renderResult != nil {
		overridePrompt = renderResult.RenderedSystemPrompt
	}

	result, err := chat.ExecuteChat(ctx, h.BuildChatConfigWithSystemPrompt(llmHistory, overridePrompt), userMessage)
	if err != nil {
		return "", err
	}
	return result.Response, nil
}

func (h *AgentMessageHandler) preRenderSystemPrompt(ctx context.Context, userMessage string, history []llm.Message) (*chat.PromptRenderResult, error) {
	if h.agentID == models.SystemAgentIDPromptRenderer {
		return &chat.PromptRenderResult{
			Status:               "completed",
			RenderedSystemPrompt: getString(h.config, "system_prompt"),
		}, nil
	}
	systemPrompt := getString(h.config, "system_prompt")
	promptParams := chat.ParsePromptParamsFromConfig(h.config)
	if strings.TrimSpace(systemPrompt) == "" || len(promptParams) == 0 {
		return &chat.PromptRenderResult{
			Status:               "completed",
			RenderedSystemPrompt: systemPrompt,
		}, nil
	}

	reqMsg := chat.BuildPromptRenderRequestMessage(systemPrompt, promptParams, userMessage, history)
	out, err := h.callAgent(ctx, models.SystemAgentIDPromptRenderer, reqMsg)
	if err != nil {
		return nil, fmt.Errorf("prompt renderer call failed: %w", err)
	}
	result, err := chat.ParsePromptRenderResult(out)
	if err != nil {
		return nil, fmt.Errorf("invalid prompt renderer response: %w", err)
	}
	if result.Status == "" {
		result.Status = "failed"
	}
	if result.Status == "completed" && strings.TrimSpace(result.RenderedSystemPrompt) == "" {
		result.Status = "failed"
		result.Error = "rendered_system_prompt is empty"
	}
	return result, nil
}

// BuildCallAgentFn 根据 sessionID 构建 call_agent 闭包：有 callback_url 时注入 PushConfig，与实际调用场景一致
// [做什么] /api/chat 和 A2A 场景共用：session 有 callback_url 则用 Push，被调方不支持时自动降级
func (h *AgentMessageHandler) BuildCallAgentFn(sessionID string) chat.CallAgentFunc {
	return func(ctx context.Context, targetAgentID, message string) (string, error) {
		return h.callAgentWithOptionalPush(ctx, targetAgentID, message, sessionID)
	}
}

// callAgentWithOptionalPush 根据 session 的 callback_url 决定是否使用 Push，按 callableAgents 的 block 配置决定是否非阻塞+轮询
func (h *AgentMessageHandler) callAgentWithOptionalPush(ctx context.Context, targetAgentID, message, sessionID string) (string, error) {
	agentURL := fmt.Sprintf("http://agent-%s:8080/a2a", targetAgentID)

	var pushConfig *a2a.PushConfig
	if sessionID != "" && h.monitoringService != nil {
		session, err := h.monitoringService.GetSession(sessionID)
		if err == nil && session != nil && session.Metadata != nil {
			if callbackURL, ok := session.Metadata["callback_url"].(string); ok && callbackURL != "" {
				pushConfig = &a2a.PushConfig{URL: callbackURL}
				if token, ok := session.Metadata["callback_token"].(string); ok && token != "" {
					pushConfig.Token = token
				}
				if authScheme, ok := session.Metadata["callback_auth_scheme"].(string); ok && authScheme != "" {
					if authCredentials, ok := session.Metadata["callback_auth_credentials"].(string); ok && authCredentials != "" {
						pushConfig.Auth = &a2a.PushAuthInfo{
							Schemes:     []string{authScheme},
							Credentials: authCredentials,
						}
					}
				}
				h.logger.Info("容器 call_agent 使用 callback_url: session=%s url=%s", sessionID, callbackURL)
			}
		}
	}

	useBlocking := true
	usePoll := true
	for _, ca := range h.callableAgents {
		if ca.ID == targetAgentID {
			useBlocking = chat.IsCallableAgentBlocking(ca)
			usePoll = chat.IsCallableAgentPoll(ca)
			break
		}
	}

	opts := &a2apkg.CallAgentOptions{PushConfig: pushConfig}
	if !useBlocking {
		blockingFalse := false
		opts.Blocking = &blockingFalse
		opts.Poll = &usePoll
		if usePoll {
			h.logger.Info("容器 call_agent block=false poll=true: %s，非阻塞+轮询", targetAgentID)
		} else {
			h.logger.Info("容器 call_agent block=false poll=false: %s，仅发起不轮询", targetAgentID)
		}
	}

	result, err := a2apkg.CallAgentWithOptions(ctx, agentURL, message, opts, h.logger)
	if err == nil {
		h.logger.Info("Calling agent via A2A: %s -> %s", targetAgentID, agentURL)
		return result, nil
	}
	if errors.Is(err, a2a.ErrPushNotificationNotSupported) && pushConfig != nil {
		h.logger.Info("被调方不支持 Push，降级为同步调用: %s", targetAgentID)
		opts.PushConfig = nil
		return a2apkg.CallAgentWithOptions(ctx, agentURL, message, opts, h.logger)
	}
	return "", fmt.Errorf("failed to send message: %w", err)
}

// callAgent 默认实现（无 session 时使用，保持向后兼容）
func (h *AgentMessageHandler) callAgent(ctx context.Context, targetAgentID, message string) (string, error) {
	return h.callAgentWithOptionalPush(ctx, targetAgentID, message, "")
}

func getString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}
