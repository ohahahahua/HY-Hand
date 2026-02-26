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
	"github.com/a2aproject/a2a-go/a2asrv/push"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/pkg/logger"
)

// AgentConfig Agent 配置
type AgentConfig struct {
	ID                string
	Name              string
	Description       string
	Version           string
	Skills            []SkillConfig
	URL               string // Agent 服务端点
	PushNotifications bool   // 是否启用 Push Notification 模式
}

// SkillConfig Agent 能力配置
type SkillConfig struct {
	ID          string
	Name        string
	Description string
	Tags        []string
}

// HistoryMessage 多轮对话历史中的单条消息
type HistoryMessage struct {
	Role    string // "user" 或 "assistant"
	Content string
}

// A2AMessageHandler 消息处理器接口（业务层实现）
// 注意：与 server.go 中的 MessageHandler 不同，此接口专门为 A2A SDK 适配器设计
type A2AMessageHandler interface {
	// HandleMessage 处理用户消息，返回响应文本
	// history 包含之前的对话历史（由 A2A TaskStore 自动维护）
	HandleMessage(ctx context.Context, userMessage string, history []HistoryMessage) (string, error)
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
	e.logger.Info("A2A Execute: processing request (taskID=%s, hasStoredTask=%v)",
		reqCtx.TaskID, reqCtx.StoredTask != nil)

	// 从 metadata 中提取 TraceID（跨 Agent 分布式追踪）
	if reqCtx.Metadata != nil {
		if traceID, ok := reqCtx.Metadata["trace_id"].(string); ok && traceID != "" {
			parentSpanID, _ := reqCtx.Metadata["parent_span_id"].(string)
			ctx, _ = monitoring.NewTraceContextWithIDs(ctx, traceID, parentSpanID)
			e.logger.Info("A2A Execute: restored trace context (traceID=%s, parentSpanID=%s)", traceID, parentSpanID)
		}
	}

	// 发送 working 状态
	workingEvent := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, nil)
	if err := queue.Write(ctx, workingEvent); err != nil {
		return fmt.Errorf("failed to write working state: %w", err)
	}

	// 从请求中提取用户消息
	userMessage := extractUserMessage(reqCtx)
	e.logger.Info("A2A Execute: user message: %s", userMessage)

	// 从 StoredTask.History 中提取多轮对话历史
	// SDK 自动维护 History：每次收到新消息时追加到 Task.History
	// 历史中最后一条就是当前消息，需要排除
	var history []HistoryMessage
	if reqCtx.StoredTask != nil && len(reqCtx.StoredTask.History) > 1 {
		// 排除最后一条（当前消息），取之前的历史
		for _, msg := range reqCtx.StoredTask.History[:len(reqCtx.StoredTask.History)-1] {
			role := ""
			switch msg.Role {
			case a2a.MessageRoleUser:
				role = "user"
			case a2a.MessageRoleAgent:
				role = "assistant"
			default:
				continue
			}
			text := extractTextFromParts(msg.Parts)
			if text != "" {
				history = append(history, HistoryMessage{Role: role, Content: text})
			}
		}
		e.logger.Info("A2A Execute: loaded %d history messages from StoredTask", len(history))
	}

	// 调用业务处理器（带历史 + 可能带有 trace 的 context）
	response, err := e.handler.HandleMessage(ctx, userMessage, history)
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

// extractTextFromParts 从消息 Parts 中提取文本
func extractTextFromParts(parts a2a.ContentParts) string {
	for _, part := range parts {
		if textPart, ok := part.(a2a.TextPart); ok {
			return textPart.Text
		}
	}
	return ""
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
// [做什么] 根据 AgentConfig 创建完整的 A2A 服务端，支持可选的 Push Notification 模式
// [关键逻辑] 当 config.PushNotifications=true 时，注入 SDK 内置的 InMemoryPushConfigStore 和 HTTPPushSender
// [陷阱提示] Push 模式使用内存存储，Agent 重启后 PushConfig 会丢失；生产环境可替换为持久化实现
func NewA2AServer(config *AgentConfig, executor a2asrv.AgentExecutor, log logger.Logger) *A2AServer {
	// 构建 Handler 选项
	var handlerOpts []a2asrv.RequestHandlerOption

	// 如果启用 Push Notification，注入 PushConfigStore 和 PushSender
	if config.PushNotifications {
		pushStore := push.NewInMemoryStore()
		pushSender := push.NewHTTPPushSender(nil) // 默认 30s 超时
		handlerOpts = append(handlerOpts, a2asrv.WithPushNotifications(pushStore, pushSender))
		log.Info("A2A Server: Push Notifications enabled for agent %s", config.ID)
	}

	// 创建请求处理器
	handler := a2asrv.NewHandler(executor, handlerOpts...)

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
			Streaming:         false,
			PushNotifications: config.PushNotifications,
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

// SendMessageResult A2A 发送消息的返回结果（包含 taskId 用于多轮）
type SendMessageResult struct {
	Text      string       // 响应文本
	TaskID    a2a.TaskID   // Task ID（用于多轮对话续轮）
	ContextID string       // Context ID（用于多轮对话续轮）
}

// SendMessage 发送消息给远程 Agent（带重试，单轮兼容）
func (c *A2AClient) SendMessage(ctx context.Context, message string) (string, error) {
	result, err := c.SendMessageMultiTurn(ctx, message, "", "")
	if err != nil {
		return "", err
	}
	return result.Text, nil
}

// SendMessageOptions 发送消息的可选配置
type SendMessageOptions struct {
	PushConfig *a2a.PushConfig // 可选：Push Notification 回调配置
}

// SendMessageMultiTurn 发送消息给远程 Agent（支持多轮，带重试）
// taskID/contextID 为空则开始新对话，非空则续轮
// 自动从 context 中提取 TraceContext 并通过 metadata 传播给远程 Agent
// opts 为可选配置，传 nil 表示不使用额外配置
func (c *A2AClient) SendMessageMultiTurn(ctx context.Context, message string, taskID a2a.TaskID, contextID string, opts ...*SendMessageOptions) (*SendMessageResult, error) {
	c.logger.Info("A2A Client: sending message (taskID=%s, contextID=%s)", taskID, contextID)

	// 创建消息：如果有 taskID 则关联已有 Task
	var msg *a2a.Message
	if taskID != "" {
		msg = a2a.NewMessageForTask(a2a.MessageRoleUser,
			a2a.TaskInfo{TaskID: taskID, ContextID: contextID},
			a2a.TextPart{Text: message})
	} else {
		msg = a2a.NewMessage(a2a.MessageRoleUser, a2a.TextPart{Text: message})
	}

	// 从 context 中提取 TraceContext，通过 metadata 传播给远程 Agent
	metadata := map[string]interface{}{}
	if traceCtx := monitoring.GetTraceContextIfExists(ctx); traceCtx != nil {
		metadata["trace_id"] = traceCtx.TraceID
		metadata["parent_span_id"] = traceCtx.SpanID // 当前 SpanID 成为远程的 ParentSpanID
		c.logger.Info("A2A Client: propagating trace (traceID=%s, parentSpanID=%s)", traceCtx.TraceID, traceCtx.SpanID)
	}

	var lastErr error
	currentDelay := c.retryDelay

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			c.logger.Info("A2A Client: retry attempt %d/%d after %v", attempt, c.maxRetries, currentDelay)

			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("context canceled during retry: %w", ctx.Err())
			case <-time.After(currentDelay):
			}

			currentDelay = time.Duration(float64(currentDelay) * c.retryBackoff)
		}

		params := &a2a.MessageSendParams{
			Message: msg,
		}
		// 注入 metadata（包含 trace 信息）
		if len(metadata) > 0 {
			params.Metadata = metadata
		}
		// 注入 PushConfig（从 session metadata 获取的回调 URL）
		if len(opts) > 0 && opts[0] != nil && opts[0].PushConfig != nil {
			params.Config = &a2a.MessageSendConfig{
				PushConfig: opts[0].PushConfig,
			}
			c.logger.Info("A2A Client: injecting PushConfig (url=%s)", opts[0].PushConfig.URL)
		}

		result, err := c.client.SendMessage(ctx, params)
		if err != nil {
			lastErr = err
			c.logger.Warn("A2A Client: attempt %d failed: %v", attempt+1, err)
			continue
		}

		c.logger.Info("A2A Client: message sent successfully on attempt %d", attempt+1)
		return extractSendResult(result), nil
	}

	return nil, fmt.Errorf("failed to send message after %d retries: %w", c.maxRetries+1, lastErr)
}

// Close 关闭客户端
func (c *A2AClient) Close() error {
	return c.client.Destroy()
}

// extractSendResult 从响应中提取文本和 Task 信息
func extractSendResult(result a2a.SendMessageResult) *SendMessageResult {
	r := &SendMessageResult{}
	switch v := result.(type) {
	case *a2a.Task:
		r.TaskID = v.ID
		r.ContextID = v.ContextID
		// 优先从 Status.Message 提取文本
		if v.Status.Message != nil {
			r.Text = extractTextFromParts(v.Status.Message.Parts)
		}
		// 回退：从 artifacts 提取
		if r.Text == "" {
			for _, artifact := range v.Artifacts {
				if t := extractTextFromParts(artifact.Parts); t != "" {
					r.Text = t
					break
				}
			}
		}
	case *a2a.Message:
		r.TaskID = v.TaskID
		r.ContextID = v.ContextID
		r.Text = extractTextFromParts(v.Parts)
	}
	return r
}
