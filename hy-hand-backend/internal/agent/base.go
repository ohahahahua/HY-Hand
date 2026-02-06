package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/hy-hand/backend/internal/a2a"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/pkg/logger"
)

// BaseAgent Agent 基础实现
type BaseAgent struct {
	config       *AgentConfig
	status       AgentStatus
	statusMu     sync.RWMutex
	llmClient    llm.Client
	monitor      *monitoring.Interceptor
	logger       logger.Logger
	capabilities []Capability
	a2aServer    *a2a.Server
	registryURL  string
	port         int
	onAutoStop   a2a.OnStopCallback // 自动停止回调
}

// NewBaseAgent 创建基础 Agent
func NewBaseAgent(
	config *AgentConfig,
	llmClient llm.Client,
	monitor *monitoring.Interceptor,
	logger logger.Logger,
	registryURL string,
	port int,
) *BaseAgent {
	return &BaseAgent{
		config:      config,
		status:      StatusStopped,
		llmClient:   llmClient,
		monitor:     monitor,
		logger:      logger,
		registryURL: registryURL,
		port:        port,
	}
}

// GetID 获取 Agent ID
func (a *BaseAgent) GetID() string {
	return a.config.ID
}

// GetName 获取 Agent 名称
func (a *BaseAgent) GetName() string {
	return a.config.Name
}

// GetType 获取 Agent 类型
func (a *BaseAgent) GetType() string {
	return a.config.Type
}

// GetCapabilities 获取能力列表
func (a *BaseAgent) GetCapabilities() []Capability {
	return a.capabilities
}

// SetCapabilities 设置能力列表
func (a *BaseAgent) SetCapabilities(capabilities []Capability) {
	a.capabilities = capabilities
}

// SetOnAutoStop 设置自动停止回调
func (a *BaseAgent) SetOnAutoStop(callback a2a.OnStopCallback) {
	a.onAutoStop = callback
}

// GetStatus 获取状态
func (a *BaseAgent) GetStatus() AgentStatus {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.status
}

// SetStatus 设置状态
func (a *BaseAgent) setStatus(status AgentStatus) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	a.status = status
	a.logger.Info("Agent %s status changed to: %s", a.config.ID, status)
}

// Start 启动 Agent
func (a *BaseAgent) Start(ctx context.Context) error {
	a.logger.Info("Starting agent: %s (%s)", a.config.Name, a.config.ID)
	
	if a.GetStatus() == StatusRunning {
		return fmt.Errorf("agent already running")
	}
	
	a.setStatus(StatusStarting)
	
	// 创建 Agent Card
	card := &a2a.AgentCard{
		ID:           a.config.ID,
		Name:         a.config.Name,
		Type:         a.config.Type,
		Description:  a.config.Description,
		Version:      "1.0.0",
		Capabilities: a.convertCapabilities(),
		Status:       "running",
		Endpoint:     fmt.Sprintf("http://localhost:%d", a.port),
	}
	
	// 初始化 A2A Server
	a.a2aServer = a2a.NewServer(&a2a.ServerConfig{
		AgentID:     a.config.ID,
		Port:        a.port,
		Card:        card,
		Handler:     a,
		RegistryURL: a.registryURL,
		Logger:      a.logger,
	})
	
	// 设置自动停止回调
	if a.onAutoStop != nil {
		a.a2aServer.SetOnStopCallback(a.onAutoStop)
	}
	
	// 启动 A2A Server（会自动注册到 Registry）
	if err := a.a2aServer.Start(ctx); err != nil {
		a.setStatus(StatusError)
		return fmt.Errorf("failed to start A2A server: %w", err)
	}
	
	a.setStatus(StatusRunning)
	a.logger.Info("Agent started successfully: %s", a.config.ID)
	
	return nil
}

// Stop 停止 Agent
func (a *BaseAgent) Stop(ctx context.Context) error {
	a.logger.Info("Stopping agent: %s (%s)", a.config.Name, a.config.ID)
	
	if a.GetStatus() == StatusStopped {
		return fmt.Errorf("agent already stopped")
	}
	
	a.setStatus(StatusStopping)
	
	// 停止 A2A Server（会自动从 Registry 注销）
	if a.a2aServer != nil {
		if err := a.a2aServer.Stop(ctx); err != nil {
			a.logger.Warn("Failed to stop A2A server: %v", err)
		}
	}
	
	a.setStatus(StatusStopped)
	a.logger.Info("Agent stopped successfully: %s", a.config.ID)
	
	return nil
}

// Execute 执行任务
func (a *BaseAgent) Execute(ctx context.Context, input *TaskInput) (*TaskOutput, error) {
	a.logger.Info("Executing task in agent: %s, task type: %s", a.config.ID, input.Type)
	
	// 使用监控拦截器
	output, err := a.monitor.InterceptAgentCall(
		ctx,
		input.TaskID,
		a.config.ID,
		a.config.Name,
		input.Data,
		func(ctx context.Context) (map[string]interface{}, *string, error) {
			// 处理聊天请求
			if input.Type == "chat" {
				return a.handleChat(ctx, input.Data)
			}
			return nil, nil, fmt.Errorf("unsupported task type: %s", input.Type)
		},
	)
	
	if err != nil {
		a.logger.Error("Agent execution failed: %v", err)
		return &TaskOutput{
			Success: false,
			Error:   err.Error(),
		}, err
	}
	
	return &TaskOutput{
		Success: true,
		Data:    output,
	}, nil
}

// handleChat 处理聊天请求
func (a *BaseAgent) handleChat(ctx context.Context, data map[string]interface{}) (map[string]interface{}, *string, error) {
	// 获取用户消息
	message, ok := data["message"].(string)
	if !ok || message == "" {
		return nil, nil, fmt.Errorf("message is required")
	}
	
	// 构建消息列表
	messages := []llm.Message{}
	
	// 添加系统提示词
	if systemPrompt, ok := a.config.Config["system_prompt"].(string); ok && systemPrompt != "" {
		messages = append(messages, llm.Message{
			Role:    "system",
			Content: systemPrompt,
		})
	}
	
	// 添加用户消息
	messages = append(messages, llm.Message{
		Role:    "user",
		Content: message,
	})
	
	// 调用 LLM（使用客户端默认模型）
	response, err := a.llmClient.Chat(ctx, messages, &llm.Options{})
	if err != nil {
		return nil, nil, fmt.Errorf("LLM call failed: %w", err)
	}
	
	result := map[string]interface{}{
		"message": response.Message.Content,
	}
	
	return result, nil, nil
}

// CanHandle 判断是否能处理任务
func (a *BaseAgent) CanHandle(taskType string) bool {
	for _, cap := range a.capabilities {
		if cap.Name == taskType {
			return true
		}
	}
	return false
}

// CallLLM 调用 LLM
func (a *BaseAgent) CallLLM(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	a.logger.Debug("Agent %s calling LLM", a.config.ID)
	
	// 使用监控拦截器
	taskID := ctx.Value("task_id").(string)
	
	response, err := a.monitor.InterceptLLMCall(
		ctx,
		taskID,
		a.config.ID,
		a.llmClient.GetProvider(),
		options.Model,
		messages,
		func(ctx context.Context) (*llm.Response, error) {
			return a.llmClient.Chat(ctx, messages, options)
		},
	)
	
	if err != nil {
		a.logger.Error("LLM call failed in agent %s: %v", a.config.ID, err)
		return nil, fmt.Errorf("LLM call failed: %w", err)
	}
	
	a.logger.Debug("LLM call successful in agent %s", a.config.ID)
	return response, nil
}

// RequestHandoff 请求 Handoff 到其他 Agent
func (a *BaseAgent) RequestHandoff(targetAgent, reason string, context map[string]interface{}) *HandoffRequest {
	a.logger.Info("Agent %s requesting handoff to %s: %s", a.config.ID, targetAgent, reason)
	
	return &HandoffRequest{
		TargetAgent: targetAgent,
		Reason:      reason,
		Context:     context,
	}
}
