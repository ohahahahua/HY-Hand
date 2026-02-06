package monitoring

import (
	"context"

	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
)

// Interceptor 监控拦截器
type Interceptor struct {
	service *Service
}

// NewInterceptor 创建监控拦截器
func NewInterceptor(service *Service) *Interceptor {
	return &Interceptor{service: service}
}

// InterceptAgentCall 拦截 Agent 调用
func (i *Interceptor) InterceptAgentCall(
	ctx context.Context,
	taskID string,
	agentID string,
	agentName string,
	input map[string]interface{},
	next func(ctx context.Context) (map[string]interface{}, *string, error),
) (map[string]interface{}, error) {
	// 1. 创建子 Span
	ctx, _ = CreateChildSpan(ctx)

	// 2. 开始记录 Agent 调用
	call, err := i.service.StartAgentCall(ctx, taskID, agentID, agentName, input)
	if err != nil {
		return nil, err
	}

	// 3. 执行 Agent 逻辑
	output, handoffTo, execErr := next(ctx)

	// 4. 结束记录 Agent 调用
	status := "completed"
	if execErr != nil {
		status = "failed"
	}

	if err := i.service.EndAgentCall(call.SpanID, status, output, handoffTo, execErr); err != nil {
		// 记录监控错误，但不影响主流程
		// log.Error("Failed to end agent call monitoring: %v", err)
	}

	return output, execErr
}

// InterceptLLMCall 拦截 LLM 调用
func (i *Interceptor) InterceptLLMCall(
	ctx context.Context,
	taskID string,
	agentID string,
	provider string,
	model string,
	messages []llm.Message,
	next func(ctx context.Context) (*llm.Response, error),
) (*llm.Response, error) {
	// 1. 转换消息格式
	dbMessages := make([]models.Message, len(messages))
	for idx, msg := range messages {
		dbMessages[idx] = models.Message{
			Role:    msg.Role,
			Content: msg.Content,
		}
	}

	// 2. 开始记录 LLM 调用
	call, err := i.service.StartLLMCall(ctx, taskID, agentID, provider, model, dbMessages)
	if err != nil {
		return nil, err
	}

	// 3. 执行 LLM 调用
	response, execErr := next(ctx)

	// 4. 结束记录 LLM 调用
	var outputMessage *models.Message
	var thinking string
	var tokenUsage models.TokenUsage
	var cost float64

	if response != nil {
		outputMessage = &models.Message{
			Role:    response.Message.Role,
			Content: response.Message.Content,
		}
		thinking = response.ThinkingProcess
		tokenUsage = models.TokenUsage{
			PromptTokens:     response.TokenUsage.PromptTokens,
			CompletionTokens: response.TokenUsage.CompletionTokens,
			TotalTokens:      response.TokenUsage.TotalTokens,
		}
		cost = response.Cost
	}

	if err := i.service.EndLLMCall(call.ID, outputMessage, thinking, tokenUsage, cost, execErr); err != nil {
		// 记录监控错误，但不影响主流程
		// log.Error("Failed to end LLM call monitoring: %v", err)
	}

	return response, execErr
}
