package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2aclient"
	a2apkg "github.com/hy-hand/backend/internal/a2a"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/pkg/logger"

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

	// 创建业务处理器
	handler := NewAgentMessageHandler(agentID, config.Name, llmClient, config.Config, apiBaseURL, log)

	// 创建 A2A 适配器
	executor := a2apkg.NewAgentExecutorAdapter(handler, log)

	// 容器内部监听端口
	internalPort := 8080

	// Agent 外部访问 URL（通过 Traefik 路由）
	agentURL := fmt.Sprintf("%s/agents/%s", externalURLBase, agentID)
	log.Info("Agent URL (external): %s", agentURL)

	// 创建 A2A 服务端配置
	serverConfig := &a2apkg.AgentConfig{
		ID:          agentID,
		Name:        config.Name,
		Description: config.Description,
		Version:     "1.0.0",
		URL:         agentURL,
	}

	// 创建 A2A 服务端
	a2aServer := a2apkg.NewA2AServer(serverConfig, executor, log)

	// 设置 HTTP 路由
	mux := http.NewServeMux()

	// A2A JSON-RPC 端点
	mux.Handle("/a2a", a2aServer.GetHTTPHandler())

	// AgentCard 端点（用于服务发现）
	mux.Handle("/.well-known/agent-card.json", a2aServer.GetCardHandler())

	// 健康检查
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "healthy",
			"agent":  agentID,
		})
	})

	// 兼容旧的 /a2a/message 端点（用于 Traefik 路由）
	mux.Handle("/a2a/message", a2aServer.GetHTTPHandler())

	// 简易 Chat API（供主服务内部调用）
	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		log.Info("Received /api/chat request from %s", r.RemoteAddr)
		
		if r.Method != http.MethodPost {
			log.Warn("/api/chat: Method not allowed: %s", r.Method)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			log.Error("/api/chat: Failed to decode request: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		log.Info("/api/chat: Processing message (len=%d)", len(req.Message))
		
		// 调用 handler 处理消息
		ctx := r.Context()
		response, err := handler.HandleChat(ctx, req.Message)
		
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			log.Error("/api/chat: Handler error: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		log.Info("/api/chat: Response sent (len=%d)", len(response))
		json.NewEncoder(w).Encode(map[string]string{"response": response})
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

// fetchAgentConfig 从主服务 API 获取 Agent 配置
func fetchAgentConfig(apiBaseURL, agentID string, log logger.Logger) (*AgentBootstrapConfig, error) {
	url := fmt.Sprintf("%s/agents/%s/bootstrap", apiBaseURL, agentID)
	log.Info("Fetching agent config from: %s", url)

	// 重试机制
	var lastErr error
	for i := 0; i < 10; i++ {
		resp, err := http.Get(url)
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

// CallableAgent 可调用的 Agent 信息
type CallableAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// AgentMessageHandler 业务消息处理器
type AgentMessageHandler struct {
	agentID        string
	agentName      string
	llmClient      llm.Client
	config         map[string]interface{}
	apiBaseURL     string
	logger         logger.Logger
	callableAgents []CallableAgent
}

// NewAgentMessageHandler 创建业务处理器
func NewAgentMessageHandler(id, name string, llmClient llm.Client, config map[string]interface{}, apiBaseURL string, log logger.Logger) *AgentMessageHandler {
	handler := &AgentMessageHandler{
		agentID:    id,
		agentName:  name,
		llmClient:  llmClient,
		config:     config,
		apiBaseURL: apiBaseURL,
		logger:     log,
	}

	// 解析可调用的 Agent 列表
	if agents, ok := config["callable_agents"].([]interface{}); ok {
		for _, a := range agents {
			if agentMap, ok := a.(map[string]interface{}); ok {
				handler.callableAgents = append(handler.callableAgents, CallableAgent{
					ID:          getString(agentMap, "id"),
					Name:        getString(agentMap, "name"),
					Description: getString(agentMap, "description"),
				})
			}
		}
	}

	return handler
}

// getString 安全获取字符串
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// HandleMessage 实现 a2a.MessageHandler 接口
func (h *AgentMessageHandler) HandleMessage(ctx context.Context, userMessage string, contextData map[string]interface{}) (string, error) {
	h.logger.Info("Processing message: %s", userMessage)

	if userMessage == "" {
		return "", fmt.Errorf("empty message")
	}

	// 如果没有 LLM 客户端，返回简单响应
	if h.llmClient == nil {
		return fmt.Sprintf("Agent %s received: %s (No LLM configured)", h.agentName, userMessage), nil
	}

	// 使用 LLM 处理
	return h.processWithLLM(ctx, userMessage)
}

// HandleChat 处理简单的聊天请求（供主服务内部调用）
func (h *AgentMessageHandler) HandleChat(ctx context.Context, message string) (string, error) {
	h.logger.Info("Chat request: %s", message)
	return h.HandleMessage(ctx, message, nil)
}

// processWithLLM 使用 LLM 处理请求
func (h *AgentMessageHandler) processWithLLM(ctx context.Context, userInput string) (string, error) {
	// 构建 System Prompt
	systemPrompt := h.buildSystemPrompt()

	// 对话历史
	messages := []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userInput},
	}

	// 最大迭代次数
	maxIterations := 5
	var calledAgents []string

	for i := 0; i < maxIterations; i++ {
		h.logger.Info("LLM iteration %d", i+1)

		// 调用 LLM
		response, err := h.llmClient.Chat(ctx, messages, &llm.Options{})
		if err != nil {
			return "", fmt.Errorf("LLM call failed: %w", err)
		}

		llmOutput := response.Message.Content
		h.logger.Info("LLM output: %s", llmOutput)

		// 尝试解析 Agent 调用请求
		callRequest, err := h.parseAgentCallRequest(llmOutput)
		if err != nil {
			// 无法解析，说明 LLM 直接返回了响应
			return llmOutput, nil
		}

		// 根据 action 处理
		if callRequest.Action == "respond" {
			return callRequest.Response, nil
		}

		if callRequest.Action == "call_agent" {
			// 调用其他 Agent
			targetAgentID := callRequest.AgentID
			if targetAgentID == "" {
				targetAgentID = h.findAgentIDByName(callRequest.AgentName)
			}

			if targetAgentID == "" || !h.canCallAgent(targetAgentID) {
				messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: fmt.Sprintf("Error: Agent '%s' not found or not authorized. Available agents: %s", callRequest.AgentName, h.getCallableAgentNames()),
				})
				continue
			}

			// 通过 A2A 协议调用 Agent
			h.logger.Info("Calling agent: %s", targetAgentID)
			agentResult, err := h.callAgent(ctx, targetAgentID, callRequest.Message)
			calledAgents = append(calledAgents, targetAgentID)

			if err != nil {
				messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: fmt.Sprintf("Agent call failed: %v. Please try a different approach.", err),
				})
				continue
			}

			// 将结果告诉 LLM
			messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: fmt.Sprintf("Agent '%s' returned: %s\n\nPlease provide the final response based on this result.", targetAgentID, agentResult),
			})
			continue
		}

		// 未知 action，直接返回
		return llmOutput, nil
	}

	return "", fmt.Errorf("maximum iterations reached")
}

// callAgent 通过 A2A 协议调用其他 Agent
func (h *AgentMessageHandler) callAgent(ctx context.Context, targetAgentID, message string) (string, error) {
	// 获取目标 Agent 的信息
	agentURL := fmt.Sprintf("http://agent-%s:8080/a2a", targetAgentID)

	// 创建 A2A 客户端
	client, err := a2aclient.NewFromEndpoints(ctx, []a2a.AgentInterface{
		{
			URL:       agentURL,
			Transport: a2a.TransportProtocolJSONRPC,
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to create client: %w", err)
	}
	defer client.Destroy()

	// 发送消息
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: message})
	result, err := client.SendMessage(ctx, &a2a.MessageSendParams{
		Message: msg,
	})
	if err != nil {
		return "", fmt.Errorf("failed to send message: %w", err)
	}

	// 提取响应
	return extractResponseText(result), nil
}

// extractResponseText 从响应中提取文本
func extractResponseText(result a2a.SendMessageResult) string {
	switch r := result.(type) {
	case *a2a.Task:
		// Status 是值类型（不是指针），直接检查其 Message 字段
		if r.Status.Message != nil {
			for _, part := range r.Status.Message.Parts {
				if textPart, ok := part.(a2a.TextPart); ok {
					return textPart.Text
				}
			}
		}
		for _, artifact := range r.Artifacts {
			for _, part := range artifact.Parts {
				if textPart, ok := part.(a2a.TextPart); ok {
					return textPart.Text
				}
			}
		}
	case *a2a.Message:
		for _, part := range r.Parts {
			if textPart, ok := part.(a2a.TextPart); ok {
				return textPart.Text
			}
		}
	}
	return ""
}

// AgentCallRequest LLM 输出的 Agent 调用请求
type AgentCallRequest struct {
	Action    string `json:"action"`
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name"`
	Message   string `json:"message"`
	Response  string `json:"response"`
}

// buildSystemPrompt 构建 System Prompt
func (h *AgentMessageHandler) buildSystemPrompt() string {
	basePrompt := "You are a helpful assistant."
	if sp, ok := h.config["system_prompt"].(string); ok && sp != "" {
		basePrompt = sp
	}

	if len(h.callableAgents) == 0 {
		return basePrompt
	}

	agentListStr := ""
	for _, agent := range h.callableAgents {
		agentListStr += fmt.Sprintf("- **%s** (ID: %s): %s\n", agent.Name, agent.ID, agent.Description)
	}

	return fmt.Sprintf(`%s

## Available Agents (A2A Protocol)

You can call the following agents:

%s
## How to Call an Agent

When you need help from another agent, respond with JSON:

`+"```json"+`
{
  "action": "call_agent",
  "agent_id": "<agent_id>",
  "message": "<message to send>"
}
`+"```"+`

## How to Respond Directly

When you have the final answer:

`+"```json"+`
{
  "action": "respond",
  "response": "<your response>"
}
`+"```"+`

Or simply respond directly without JSON if you don't need to call any agent.
`, basePrompt, agentListStr)
}

// parseAgentCallRequest 解析 Agent 调用请求
func (h *AgentMessageHandler) parseAgentCallRequest(output string) (*AgentCallRequest, error) {
	var request AgentCallRequest
	if err := json.Unmarshal([]byte(output), &request); err == nil {
		if request.Action != "" {
			return &request, nil
		}
	}

	// 从 markdown 中提取 JSON
	jsonStr := extractJSONFromMarkdown(output)
	if jsonStr != "" {
		if err := json.Unmarshal([]byte(jsonStr), &request); err == nil {
			if request.Action != "" {
				return &request, nil
			}
		}
	}

	return nil, fmt.Errorf("not a valid agent call request")
}

// extractJSONFromMarkdown 从 markdown 中提取 JSON
func extractJSONFromMarkdown(text string) string {
	start := -1
	jsonStart := "```json"
	for i := 0; i <= len(text)-len(jsonStart); i++ {
		if text[i:i+len(jsonStart)] == jsonStart {
			start = i + len(jsonStart)
			break
		}
	}
	if start == -1 {
		for i := 0; i <= len(text)-3; i++ {
			if text[i:i+3] == "```" {
				start = i + 3
				break
			}
		}
	}
	if start == -1 {
		return ""
	}

	for start < len(text) && (text[start] == '\n' || text[start] == '\r') {
		start++
	}

	remaining := text[start:]
	for i := 0; i <= len(remaining)-3; i++ {
		if remaining[i:i+3] == "```" {
			return text[start : start+i]
		}
	}

	return ""
}

// findAgentIDByName 通过名称查找 Agent ID
func (h *AgentMessageHandler) findAgentIDByName(name string) string {
	for _, agent := range h.callableAgents {
		if agent.Name == name {
			return agent.ID
		}
	}
	return ""
}

// canCallAgent 检查是否可以调用指定 Agent
func (h *AgentMessageHandler) canCallAgent(agentID string) bool {
	for _, agent := range h.callableAgents {
		if agent.ID == agentID {
			return true
		}
	}
	return false
}

// getCallableAgentNames 获取可调用 Agent 名称列表
func (h *AgentMessageHandler) getCallableAgentNames() string {
	names := ""
	for i, agent := range h.callableAgents {
		if i > 0 {
			names += ", "
		}
		names += agent.Name
	}
	return "[" + names + "]"
}
