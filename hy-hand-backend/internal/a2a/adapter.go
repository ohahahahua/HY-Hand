package a2a

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2aclient"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/hy-hand/backend/pkg/logger"
)

// AgentConfig Agent 配置
type AgentConfig struct {
	ID          string
	Name        string
	Description string
	Version     string
	Skills      []SkillConfig
	URL         string // Agent 服务端点
}

// SkillConfig Agent 能力配置
type SkillConfig struct {
	ID          string
	Name        string
	Description string
	Tags        []string
}

// A2AMessageHandler 消息处理器接口（业务层实现）
// 注意：与 server.go 中的 MessageHandler 不同，此接口专门为 A2A SDK 适配器设计
type A2AMessageHandler interface {
	// HandleMessage 处理用户消息，返回响应文本
	HandleMessage(ctx context.Context, userMessage string, contextData map[string]interface{}) (string, error)
}

// AgentExecutorAdapter 将业务处理器适配为 A2A AgentExecutor
type AgentExecutorAdapter struct {
	handler A2AMessageHandler
	logger  logger.Logger
}

// NewAgentExecutorAdapter 创建适配器
func NewAgentExecutorAdapter(handler A2AMessageHandler, log logger.Logger) *AgentExecutorAdapter {
	return &AgentExecutorAdapter{
		handler: handler,
		logger:  log,
	}
}

// Execute 实现 a2asrv.AgentExecutor 接口
func (e *AgentExecutorAdapter) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, queue eventqueue.Queue) error {
	e.logger.Info("A2A Execute: processing request")

	// 发送 working 状态
	workingEvent := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, nil)
	if err := queue.Write(ctx, workingEvent); err != nil {
		return fmt.Errorf("failed to write working state: %w", err)
	}

	// 从请求中提取用户消息
	userMessage := extractUserMessage(reqCtx)
	e.logger.Info("A2A Execute: user message: %s", userMessage)

	// 调用业务处理器
	response, err := e.handler.HandleMessage(ctx, userMessage, nil)
	if err != nil {
		e.logger.Error("A2A Execute: handler error: %v", err)
		// 发送失败状态
		failedMsg := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: fmt.Sprintf("Error: %v", err)})
		failedEvent := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateFailed, failedMsg)
		if err := queue.Write(ctx, failedEvent); err != nil {
			return fmt.Errorf("failed to write failed state: %w", err)
		}
		return nil
	}

	// 创建响应消息
	responseMsg := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: response})

	// 发送完成状态
	completedEvent := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateCompleted, responseMsg)
	completedEvent.Final = true
	if err := queue.Write(ctx, completedEvent); err != nil {
		return fmt.Errorf("failed to write completed state: %w", err)
	}

	e.logger.Info("A2A Execute: completed successfully")
	return nil
}

// Cancel 实现 a2asrv.AgentExecutor 接口
func (e *AgentExecutorAdapter) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, queue eventqueue.Queue) error {
	e.logger.Info("A2A Cancel: canceling task")

	// 发送取消状态
	canceledEvent := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateCanceled, nil)
	canceledEvent.Final = true
	if err := queue.Write(ctx, canceledEvent); err != nil {
		return fmt.Errorf("failed to write canceled state: %w", err)
	}

	return nil
}

// extractUserMessage 从请求上下文中提取用户消息
func extractUserMessage(reqCtx *a2asrv.RequestContext) string {
	// RequestContext 直接有 Message 字段
	if reqCtx.Message == nil {
		return ""
	}

	// 遍历消息 parts，提取文本
	for _, part := range reqCtx.Message.Parts {
		if textPart, ok := part.(a2a.TextPart); ok {
			return textPart.Text
		}
	}

	return ""
}

// A2AServer 封装官方 SDK 的服务端
type A2AServer struct {
	config      *AgentConfig
	executor    a2asrv.AgentExecutor
	handler     a2asrv.RequestHandler
	httpHandler http.Handler
	cardHandler http.Handler
	logger      logger.Logger
}

// NewA2AServer 创建 A2A 服务端
func NewA2AServer(config *AgentConfig, executor a2asrv.AgentExecutor, log logger.Logger) *A2AServer {
	// 创建请求处理器
	handler := a2asrv.NewHandler(executor)

	// 创建 JSON-RPC HTTP 处理器
	httpHandler := a2asrv.NewJSONRPCHandler(handler)

	// 创建 AgentCard
	card := buildAgentCard(config)
	cardHandler := a2asrv.NewStaticAgentCardHandler(card)

	return &A2AServer{
		config:      config,
		executor:    executor,
		handler:     handler,
		httpHandler: httpHandler,
		cardHandler: cardHandler,
		logger:      log,
	}
}

// buildAgentCard 构建 AgentCard
func buildAgentCard(config *AgentConfig) *a2a.AgentCard {
	skills := make([]a2a.AgentSkill, len(config.Skills))
	for i, s := range config.Skills {
		skills[i] = a2a.AgentSkill{
			ID:          s.ID,
			Name:        s.Name,
			Description: s.Description,
			Tags:        s.Tags,
		}
	}

	// 如果没有配置技能，添加一个默认技能
	if len(skills) == 0 {
		skills = []a2a.AgentSkill{
			{
				ID:          "chat",
				Name:        "Chat",
				Description: "General conversation and task assistance",
				Tags:        []string{"chat", "assistant"},
			},
		}
	}

	return &a2a.AgentCard{
		Name:        config.Name,
		Description: config.Description,
		URL:         config.URL,
		Version:     config.Version,
		Capabilities: a2a.AgentCapabilities{
			Streaming:        false,
			PushNotifications: false,
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills:             skills,
	}
}

// GetHTTPHandler 获取 JSON-RPC HTTP 处理器
func (s *A2AServer) GetHTTPHandler() http.Handler {
	return s.httpHandler
}

// GetCardHandler 获取 AgentCard HTTP 处理器
func (s *A2AServer) GetCardHandler() http.Handler {
	return s.cardHandler
}

// GetAgentCard 获取 AgentCard
func (s *A2AServer) GetAgentCard() *a2a.AgentCard {
	return buildAgentCard(s.config)
}

// A2AClient 封装官方 SDK 的客户端
type A2AClient struct {
	client       *a2aclient.Client
	logger       logger.Logger
	maxRetries   int           // 最大重试次数
	retryDelay   time.Duration // 重试间隔
	retryBackoff float64       // 退避系数
}

// 默认重试配置
const (
	DefaultMaxRetries   = 3
	DefaultRetryDelay   = 500 * time.Millisecond
	DefaultRetryBackoff = 2.0
)

// NewA2AClient 创建 A2A 客户端
func NewA2AClient(ctx context.Context, agentURL string, log logger.Logger) (*A2AClient, error) {
	// 创建客户端（使用 JSON-RPC 传输）
	client, err := a2aclient.NewFromEndpoints(ctx, []a2a.AgentInterface{
		{
			URL:       agentURL,
			Transport: a2a.TransportProtocolJSONRPC,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create A2A client: %w", err)
	}

	return &A2AClient{
		client:       client,
		logger:       log,
		maxRetries:   DefaultMaxRetries,
		retryDelay:   DefaultRetryDelay,
		retryBackoff: DefaultRetryBackoff,
	}, nil
}

// WithRetry 设置重试配置
func (c *A2AClient) WithRetry(maxRetries int, retryDelay time.Duration, backoff float64) *A2AClient {
	c.maxRetries = maxRetries
	c.retryDelay = retryDelay
	c.retryBackoff = backoff
	return c
}

// NewA2AClientFromCard 从 AgentCard 创建客户端
func NewA2AClientFromCard(ctx context.Context, card *a2a.AgentCard, log logger.Logger) (*A2AClient, error) {
	client, err := a2aclient.NewFromCard(ctx, card)
	if err != nil {
		return nil, fmt.Errorf("failed to create A2A client from card: %w", err)
	}

	return &A2AClient{
		client:       client,
		logger:       log,
		maxRetries:   DefaultMaxRetries,
		retryDelay:   DefaultRetryDelay,
		retryBackoff: DefaultRetryBackoff,
	}, nil
}

// SendMessage 发送消息给远程 Agent（带重试）
func (c *A2AClient) SendMessage(ctx context.Context, message string) (string, error) {
	c.logger.Info("A2A Client: sending message")

	// 创建消息
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: message})

	var lastErr error
	currentDelay := c.retryDelay

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			c.logger.Info("A2A Client: retry attempt %d/%d after %v", attempt, c.maxRetries, currentDelay)
			
			// 等待重试间隔
			select {
			case <-ctx.Done():
				return "", fmt.Errorf("context canceled during retry: %w", ctx.Err())
			case <-time.After(currentDelay):
			}
			
			// 指数退避
			currentDelay = time.Duration(float64(currentDelay) * c.retryBackoff)
		}

		// 发送消息
		result, err := c.client.SendMessage(ctx, &a2a.MessageSendParams{
			Message: msg,
		})
		if err != nil {
			lastErr = err
			c.logger.Warn("A2A Client: attempt %d failed: %v", attempt+1, err)
			continue
		}

		// 成功，解析响应
		c.logger.Info("A2A Client: message sent successfully on attempt %d", attempt+1)
		return extractResponseText(result), nil
	}

	return "", fmt.Errorf("failed to send message after %d retries: %w", c.maxRetries+1, lastErr)
}

// Close 关闭客户端
func (c *A2AClient) Close() error {
	return c.client.Destroy()
}

// extractResponseText 从响应中提取文本
func extractResponseText(result a2a.SendMessageResult) string {
	// SendMessageResult 可能是 Task 或 Message
	switch r := result.(type) {
	case *a2a.Task:
		// Status 是值类型，检查其 Message 字段（指针类型）
		if r.Status.Message != nil {
			for _, part := range r.Status.Message.Parts {
				if textPart, ok := part.(a2a.TextPart); ok {
					return textPart.Text
				}
			}
		}
		// 检查 artifacts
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
