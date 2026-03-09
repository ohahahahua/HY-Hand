package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/pkg/logger"
)

// Step 统一的执行步骤（思考链 / 任务链）
type Step struct {
	Type         string                 `json:"type"`                // "understanding", "tool_call", "tool_result", "tool_error", "llm_call"
	Content      string                 `json:"content,omitempty"`   // 文本内容
	AgentID      string                 `json:"agent_id,omitempty"`  // 相关 Agent ID
	ToolName     string                 `json:"tool_name,omitempty"` // 工具名称
	ToolID       string                 `json:"tool_id,omitempty"`   // 工具调用 ID
	Arguments    string                 `json:"arguments,omitempty"` // 工具参数 (JSON)
	Error        string                 `json:"error,omitempty"`     // 错误信息
	Metadata     map[string]interface{} `json:"metadata,omitempty"`  // 扩展元数据
	Timestamp    time.Time              `json:"timestamp"`
	TraceID      string                 `json:"trace_id,omitempty"`       // 追踪 ID（全链路唯一）
	SpanID       string                 `json:"span_id,omitempty"`        // 当前 Span ID
	ParentSpanID string                 `json:"parent_span_id,omitempty"` // 父 Span ID
	DurationMs   int64                  `json:"duration_ms,omitempty"`    // 执行耗时（毫秒）
}

// ChatResult 统一的对话执行结果
type ChatResult struct {
	Response string `json:"response"`
	Steps    []Step `json:"steps"`
}

// CallableAgent 可调用的 Agent 信息
type CallableAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// CallAgentFunc 调用其他 Agent 的函数签名
// 由调用方注入具体实现（A2A 调用等）
type CallAgentFunc func(ctx context.Context, agentID, message string) (string, error)

// MCPToolRef 引用一个 MCP 工具及其所属服务器
// 用于将 MCP Server 上的工具映射为 LLM function calling 的 tool
type MCPToolRef struct {
	ServerURL   string                 `json:"server_url"`    // MCP Server URL
	ServerName  string                 `json:"server_name"`   // MCP Server 名称（用于显示）
	ToolName    string                 `json:"tool_name"`     // MCP Server 上的原始工具名
	LLMToolName string                 `json:"llm_tool_name"` // 注册给 LLM 的工具名（可能带前缀以消歧）
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// CallMCPToolFunc 调用 MCP 工具的函数签名
// 由调用方注入具体实现（通过 MCPClient HTTP 调用 MCP Server）
type CallMCPToolFunc func(ctx context.Context, serverURL, toolName string, arguments map[string]interface{}) (string, error)

// StepCallback 步骤回调函数，每产生一个 Step 立即调用
// 用于 SSE 流式推送等场景；不设置时 steps 仅累积在最终结果中
type StepCallback func(step Step)

// 默认历史消息上限（条数，非轮数；20 条 ≈ 10 轮对话）
const DefaultMaxHistoryMessages = 20

// ChatConfig 核心执行函数的配置
type ChatConfig struct {
	LLMClient          llm.Client
	LLMConfigInfo      *LLMConfigInfo // LLM 配置摘要（用于日志打印，可选）
	SystemPrompt       string
	History            []llm.Message // 多轮对话历史（system prompt 和当前 user message 之间的消息）
	MaxHistoryMessages int           // 历史消息上限（条数），0 使用默认值，-1 不限制
	CallableAgents     []CallableAgent
	CallAgentFn        CallAgentFunc   // 调用其他 Agent 的函数
	MCPTools           []MCPToolRef    // MCP 工具列表（来自绑定的 MCP Server）
	CallMCPToolFn      CallMCPToolFunc // 调用 MCP 工具的函数
	Logger             logger.Logger
	MaxIterations      int                 // 最大迭代次数，默认 5
	OnStep             StepCallback        // 实时步骤回调（可选，流式场景使用）
	MonitoringService  *monitoring.Service // 可选：注入后自动持久化调用链
	AgentID            string              // 当前执行的 Agent ID（用于监控记录）
	SessionID          string              // 会话 ID（用于将多轮对话聚合为一个监控会话）
	EnableThinking     *bool               // 是否开启深度思考（nil=模型默认, true=开启, false=关闭）
}

// LLMConfigInfo LLM 配置摘要信息（仅用于日志打印）
type LLMConfigInfo struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	BaseURL  string `json:"base_url,omitempty"`
	ProxyURL string `json:"proxy_url,omitempty"`
}

// ExecuteChat 核心对话执行函数（统一入口）
// 测试模式和线上 Agent 共用此函数
func ExecuteChat(ctx context.Context, cfg *ChatConfig, userMessage string) (*ChatResult, error) {
	return ExecuteChatWithMessage(ctx, cfg, llm.Message{
		Role:    "user",
		Content: userMessage,
	})
}

func ExecuteChatWithMessage(ctx context.Context, cfg *ChatConfig, userMessage llm.Message) (*ChatResult, error) {
	if cfg.LLMClient == nil {
		return nil, fmt.Errorf("LLM client is not configured")
	}
	if userMessage.Role == "" {
		userMessage.Role = "user"
	}

	maxIterations := cfg.MaxIterations
	if maxIterations <= 0 {
		maxIterations = 20 // 默认 20 轮，支持复杂多步推理
	}

	log := cfg.Logger
	monSvc := cfg.MonitoringService // 可选：不为 nil 时自动持久化

	// === 监控入口：创建/复用 TraceContext + StartTask ===
	var taskID string
	var traceCtx *monitoring.TraceContext
	// 优先复用上游传入的 TraceContext（跨 Agent 追踪场景）
	if existing := monitoring.GetTraceContextIfExists(ctx); existing != nil {
		traceCtx = existing
		if log != nil {
			log.Info("[Monitoring] Reusing upstream trace context: traceID=%s, spanID=%s", traceCtx.TraceID, traceCtx.SpanID)
		}
	} else {
		ctx, traceCtx = monitoring.NewTraceContext(ctx)
	}

	if monSvc != nil {
		task, err := monSvc.StartTask(extractMessageText(userMessage), cfg.SessionID)
		if err != nil {
			if log != nil {
				log.Error("[Monitoring] StartTask failed: %v", err)
			}
		} else {
			taskID = task.TaskID
			if log != nil {
				log.Info("[Monitoring] Task started: taskID=%s, traceID=%s", taskID, traceCtx.TraceID)
			}
		}
	}

	// 打印 LLM 模型配置信息
	if cfg.LLMConfigInfo != nil {
		info := cfg.LLMConfigInfo
		log.Info("[LLM Config] Provider: %s, Model: %s, BaseURL: %s, Proxy: %s",
			info.Provider, info.Model, info.BaseURL, info.ProxyURL)
	} else {
		log.Info("[LLM Config] Provider: %s (detail config info not available)", cfg.LLMClient.GetProvider())
	}

	steps := []Step{}

	// emitStep 记录步骤并触发实时回调（自动注入 trace 字段）
	emitStep := func(s Step) {
		if traceCtx != nil {
			s.TraceID = traceCtx.TraceID
			s.SpanID = traceCtx.SpanID
			if traceCtx.ParentSpanID != nil {
				s.ParentSpanID = *traceCtx.ParentSpanID
			}
		}
		steps = append(steps, s)
		if cfg.OnStep != nil {
			cfg.OnStep(s)
		}
	}

	// endTaskMonitoring 在函数退出时结束任务监控
	endTaskMonitoring := func(status string, result *ChatResult, execErr error) {
		if monSvc == nil || taskID == "" {
			return
		}
		var resultMap map[string]interface{}
		if result != nil {
			resultMap = map[string]interface{}{
				"response":    result.Response,
				"steps_count": len(result.Steps),
			}
		}
		if err := monSvc.EndTask(taskID, status, resultMap, execErr); err != nil {
			if log != nil {
				log.Error("[Monitoring] EndTask failed: %v", err)
			}
		}
	}

	// LLM 调用监控辅助函数
	monitorLLMCall := func(messages []llm.Message, callFn func() (*llm.Response, error)) (*llm.Response, error) {
		if monSvc == nil || taskID == "" {
			return callFn()
		}

		// 创建子 Span
		childCtx, childTrace := monitoring.CreateChildSpan(ctx)
		_ = childCtx // 子 context 用于后续如果需要嵌套 span

		// 获取 provider / model
		provider := cfg.LLMClient.GetProvider()
		model := ""
		if cfg.LLMConfigInfo != nil {
			provider = cfg.LLMConfigInfo.Provider
			model = cfg.LLMConfigInfo.Model
		}

		// 转换消息格式
		dbMessages := make([]models.Message, len(messages))
		for i, msg := range messages {
			dbMessages[i] = models.Message{Role: msg.Role, Content: msg.Content}
		}

		llmCall, err := monSvc.StartLLMCall(childCtx, taskID, cfg.AgentID, provider, model, dbMessages)
		if err != nil {
			if log != nil {
				log.Error("[Monitoring] StartLLMCall failed: %v", err)
			}
			return callFn()
		}

		// 执行 LLM 调用
		resp, callErr := callFn()

		// 记录结果
		var outputMessage *models.Message
		var thinking string
		var tokenUsage models.TokenUsage
		var cost float64

		if resp != nil {
			outputMessage = &models.Message{
				Role:    resp.Message.Role,
				Content: resp.Message.Content,
			}
			thinking = resp.ThinkingProcess
			tokenUsage = models.TokenUsage{
				PromptTokens:     resp.TokenUsage.PromptTokens,
				CompletionTokens: resp.TokenUsage.CompletionTokens,
				TotalTokens:      resp.TokenUsage.TotalTokens,
			}
			cost = resp.Cost
		}

		if endErr := monSvc.EndLLMCall(llmCall.ID, outputMessage, thinking, tokenUsage, cost, callErr); endErr != nil {
			if log != nil {
				log.Error("[Monitoring] EndLLMCall failed: %v", endErr)
			}
		}

		// 将 LLM span 信息注入到后续步骤
		_ = childTrace
		return resp, callErr
	}

	// 工具调用监控辅助函数
	monitorToolCall := func(toolType, toolName, serverURL, agentID string, input map[string]interface{}, callFn func() (string, error)) (string, int64) {
		startTime := time.Now()
		if monSvc == nil || taskID == "" {
			result, _ := callFn()
			return result, time.Since(startTime).Milliseconds()
		}

		// 创建子 Span
		childCtx, _ := monitoring.CreateChildSpan(ctx)

		toolCall, err := monSvc.StartToolCall(childCtx, taskID, toolType, toolName, serverURL, agentID, input)
		if err != nil {
			if log != nil {
				log.Error("[Monitoring] StartToolCall failed: %v", err)
			}
			result, _ := callFn()
			return result, time.Since(startTime).Milliseconds()
		}

		result, callErr := callFn()

		status := "completed"
		if callErr != nil {
			status = "failed"
		}

		if endErr := monSvc.EndToolCall(toolCall.ID, status, result, callErr); endErr != nil {
			if log != nil {
				log.Error("[Monitoring] EndToolCall failed: %v", endErr)
			}
		}

		durationMs := time.Since(startTime).Milliseconds()
		return result, durationMs
	}

	// 构建增强的 System Prompt
	supportsTools := false
	if toolClient, ok := cfg.LLMClient.(llm.ToolCapableClient); ok && toolClient.SupportsTools() {
		supportsTools = true
	}
	enhancedPrompt := BuildEnhancedSystemPrompt(cfg.SystemPrompt, cfg.CallableAgents, cfg.MCPTools, supportsTools)
	if log != nil {
		if cfg.SystemPrompt == "" {
			log.Info("ChatConfig.SystemPrompt: empty")
		} else {
			log.Info("ChatConfig.SystemPrompt: len=%d", len(cfg.SystemPrompt))
		}
		log.Info("Enhanced prompt: len=%d (supportsTools=%v)", len(enhancedPrompt), supportsTools)
		if enhancedPrompt != "" {
			log.Info("Enhanced prompt content:\n%s", enhancedPrompt)
		}
	}

	// 构建消息：system prompt → 历史消息（截断） → 当前 user message
	messages := []llm.Message{}
	if enhancedPrompt != "" {
		messages = append(messages, llm.Message{
			Role:    "system",
			Content: enhancedPrompt,
		})
	}

	// 过滤并截断历史消息
	var validHistory []llm.Message
	for _, h := range cfg.History {
		if h.Role == "user" || h.Role == "assistant" {
			validHistory = append(validHistory, llm.Message{
				Role:         h.Role,
				Content:      h.Content,
				ContentParts: h.ContentParts,
			})
		}
	}

	// 应用历史长度限制：只保留最近的 N 条消息
	maxHistory := cfg.MaxHistoryMessages
	if maxHistory == 0 {
		maxHistory = DefaultMaxHistoryMessages
	}
	originalLen := len(validHistory)
	if maxHistory > 0 && len(validHistory) > maxHistory {
		validHistory = validHistory[len(validHistory)-maxHistory:]
		// 确保截断后从 user 消息开始（避免孤立的 assistant 开头）
		for len(validHistory) > 0 && validHistory[0].Role != "user" {
			validHistory = validHistory[1:]
		}
	}

	messages = append(messages, validHistory...)
	messages = append(messages, userMessage)
	if log != nil {
		truncated := originalLen - len(validHistory)
		if truncated > 0 {
			log.Info("LLM history truncated: %d → %d messages (dropped %d oldest)", originalLen, len(validHistory), truncated)
		}
		log.Info("LLM messages count: %d (history: %d)", len(messages), len(validHistory))
		for i, msg := range messages {
			if len(msg.ContentParts) > 0 {
				log.Info("LLM message[%d] role=%s content:\n%s (content_parts=%d)", i, msg.Role, msg.Content, len(msg.ContentParts))
			} else {
				log.Info("LLM message[%d] role=%s content:\n%s", i, msg.Role, msg.Content)
			}
		}
	}

	// 主循环
	for i := 0; i < maxIterations; i++ {
		if log != nil {
			log.Info("LLM iteration %d", i+1)
		}

		// 优先使用 tool calling（如果模型支持）
		if toolClient, ok := cfg.LLMClient.(llm.ToolCapableClient); ok && toolClient.SupportsTools() {
			tools, mcpToolMap := buildAllTools(cfg.CallableAgents, cfg.MCPTools)

			var response *llm.Response
			var err error
			var thinkingStreamed bool // 标记思考过程是否已通过流式逐 token 推送

			// 如果支持流式且设置了 OnStep，走流式路径（逐 token 推送）
			if streamClient, ok2 := cfg.LLMClient.(llm.StreamToolCapableClient); ok2 && cfg.OnStep != nil {
				thinkingStreamed = true // 标记思考过程已通过流式推送，避免后续重复发送
				response, err = monitorLLMCall(messages, func() (*llm.Response, error) {
					return callWithRetry(ctx, log, "ChatWithToolsStream", func() (*llm.Response, error) {
						return streamClient.ChatWithToolsStream(ctx, messages, tools, &llm.Options{EnableThinking: cfg.EnableThinking}, &llm.StreamCallbacks{
							OnToken: func(token string) {
								emitStep(Step{
									Type:      "token",
									Content:   token,
									Timestamp: time.Now(),
								})
							},
							OnThinking: func(token string) {
								emitStep(Step{
									Type:      "thinking",
									Content:   token,
									Timestamp: time.Now(),
								})
							},
						})
					})
				})
			} else {
				response, err = monitorLLMCall(messages, func() (*llm.Response, error) {
					return callWithRetry(ctx, log, "ChatWithTools", func() (*llm.Response, error) {
						return toolClient.ChatWithTools(ctx, messages, tools, &llm.Options{EnableThinking: cfg.EnableThinking})
					})
				})
			}
			if err != nil {
				endTaskMonitoring("failed", nil, err)
				return nil, fmt.Errorf("LLM call failed: %w", err)
			}
			logLLMResponse(log, response)
			if log != nil {
				log.Info("LLM response content:\n%s", response.Message.Content)
				if len(response.ToolCalls) > 0 {
					log.Info("LLM tool_calls count: %d", len(response.ToolCalls))
					for i, tc := range response.ToolCalls {
						log.Info("LLM tool_call[%d] name=%s id=%s args=%s", i, tc.Name, tc.ID, tc.Arguments)
					}
				}
			}

			// 推送模型原生思考过程（仅限支持 thinking 的模型，如 DeepSeek <think>）
			// 流式路径下，thinking tokens 已通过 OnThinking 回调逐 token 推送，无需重复发送
			if !thinkingStreamed && response.ThinkingProcess != "" {
				emitStep(Step{
					Type:      "thinking",
					Content:   strings.TrimSpace(response.ThinkingProcess),
					Timestamp: time.Now(),
				})
			}

			// 没有 tool calls，说明是最终回复
			if len(response.ToolCalls) == 0 {
				// 推送结论
				emitStep(Step{
					Type:      "conclusion",
					Content:   response.Message.Content,
					Timestamp: time.Now(),
				})
				result := &ChatResult{
					Response: response.Message.Content,
					Steps:    steps,
				}
				endTaskMonitoring("completed", result, nil)
				return result, nil
			}

			// LLM 在调用工具的同时可能输出了思考内容（非流式场景）
			// 这里不再直接透传原始内容，避免输出 tool_code / JSON 指令

			// 记录 assistant 的 tool_calls
			messages = append(messages, llm.Message{
				Role:      "assistant",
				Content:   response.Message.Content,
				ToolCalls: response.ToolCalls,
			})

			// 执行每个 tool_call（支持 call_agent + MCP 工具）
			for _, tc := range response.ToolCalls {
				var toolResult string
				var step Step

				if tc.Name == "call_agent" {
					// Agent 调用
					var args callAgentToolArgs
					agentName := tc.Name
					targetAgentID := ""
					if tc.ParseArguments(&args) == nil {
						targetAgentID = strings.TrimSpace(args.AgentID)
						if args.AgentName != "" {
							agentName = args.AgentName
						} else if targetAgentID != "" {
							agentName = resolveAgentNameByID(targetAgentID, cfg.CallableAgents)
						}
					}
					emitStep(Step{
						Type:      "tool_call",
						ToolName:  agentName,
						ToolID:    tc.ID,
						Arguments: tc.Arguments,
						Timestamp: time.Now(),
					})

					// 带监控的 Agent 工具调用
					var inputMap map[string]interface{}
					json.Unmarshal([]byte(tc.Arguments), &inputMap)
					monResult, durationMs := monitorToolCall("a2a", agentName, "", targetAgentID, inputMap, func() (string, error) {
						r, s := executeCallAgentTool(ctx, tc, cfg.CallableAgents, cfg.CallAgentFn)
						step = s
						if s.Type == "tool_error" {
							return r, fmt.Errorf("%s", s.Error)
						}
						return r, nil
					})
					toolResult = monResult
					step.DurationMs = durationMs
				} else if ref, ok := mcpToolMap[tc.Name]; ok {
					// MCP 工具调用
					displayName := ref.ToolName
					if ref.ServerName != "" {
						displayName = ref.ServerName + "/" + ref.ToolName
					}
					emitStep(Step{
						Type:      "tool_call",
						ToolName:  displayName,
						ToolID:    tc.ID,
						Arguments: tc.Arguments,
						Timestamp: time.Now(),
					})

					// 带监控的 MCP 工具调用
					var inputMap map[string]interface{}
					json.Unmarshal([]byte(tc.Arguments), &inputMap)
					monResult, durationMs := monitorToolCall("mcp", ref.ToolName, ref.ServerURL, "", inputMap, func() (string, error) {
						r, s := executeMCPTool(ctx, tc, ref, cfg.CallMCPToolFn)
						step = s
						if s.Type == "tool_error" {
							return r, fmt.Errorf("%s", s.Error)
						}
						return r, nil
					})
					toolResult = monResult
					step.DurationMs = durationMs
				} else {
					// 未知工具
					errMsg := fmt.Sprintf("unsupported tool: %s", tc.Name)
					emitStep(Step{
						Type:      "tool_call",
						ToolName:  tc.Name,
						ToolID:    tc.ID,
						Arguments: tc.Arguments,
						Timestamp: time.Now(),
					})
					toolResult = errMsg
					step = Step{Type: "tool_error", ToolName: tc.Name, ToolID: tc.ID, Error: errMsg, Timestamp: time.Now()}
				}

				emitStep(step)
				messages = append(messages, llm.Message{
					Role:       "tool",
					Name:       tc.Name,
					ToolCallID: tc.ID,
					Content:    toolResult,
				})
			}
			continue
		}

		// 不支持 tools 时，退回到文本解析流程
		var response *llm.Response
		var err error
		response, err = monitorLLMCall(messages, func() (*llm.Response, error) {
			return callWithRetry(ctx, log, "Chat", func() (*llm.Response, error) {
				return cfg.LLMClient.Chat(ctx, messages, &llm.Options{EnableThinking: cfg.EnableThinking})
			})
		})
		if err != nil {
			endTaskMonitoring("failed", nil, err)
			return nil, fmt.Errorf("LLM call failed: %w", err)
		}
		logLLMResponse(log, response)
		if log != nil {
			log.Info("LLM response content:\n%s", response.Message.Content)
			if len(response.ToolCalls) > 0 {
				log.Info("LLM tool_calls count: %d", len(response.ToolCalls))
				for i, tc := range response.ToolCalls {
					log.Info("LLM tool_call[%d] name=%s id=%s args=%s", i, tc.Name, tc.ID, tc.Arguments)
				}
			}
		}

		// 推送思考过程
		if response.ThinkingProcess != "" {
			emitStep(Step{
				Type:      "thinking",
				Content:   response.ThinkingProcess,
				Timestamp: time.Now(),
			})
		}

		llmOutput := response.Message.Content

		agentCall := ParseAgentCallRequest(llmOutput)

		if agentCall != nil && agentCall.Action == "call_agent" {
			// LLM 输出中包含调用指令
			emitStep(Step{
				Type:      "understanding",
				Content:   fmt.Sprintf("决定调用 Agent: %s", agentCall.AgentID),
				Timestamp: time.Now(),
			})
			emitStep(Step{
				Type:      "tool_call",
				AgentID:   agentCall.AgentID,
				Content:   agentCall.Message,
				Timestamp: time.Now(),
			})

			if cfg.CallAgentFn == nil {
				errMsg := "no call_agent function configured"
				emitStep(Step{Type: "tool_error", Error: errMsg, Timestamp: time.Now()})
				messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: fmt.Sprintf("调用 Agent 失败: %s\n请尝试自己回答用户的问题，不要再调用 Agent。", errMsg),
				})
				continue
			}

			// 带监控的 Agent 调用（非 tool calling 路径）
			toolCallStart := time.Now()
			var agentResult string
			var agentErr error
			if monSvc != nil && taskID != "" {
				childCtx, _ := monitoring.CreateChildSpan(ctx)
				inputMap := map[string]interface{}{"agent_id": agentCall.AgentID, "message": agentCall.Message}
				toolCallRec, startErr := monSvc.StartToolCall(childCtx, taskID, "a2a", agentCall.AgentID, "", agentCall.AgentID, inputMap)
				agentResult, agentErr = cfg.CallAgentFn(ctx, agentCall.AgentID, agentCall.Message)
				if startErr == nil {
					st := "completed"
					if agentErr != nil {
						st = "failed"
					}
					monSvc.EndToolCall(toolCallRec.ID, st, agentResult, agentErr)
				}
			} else {
				agentResult, agentErr = cfg.CallAgentFn(ctx, agentCall.AgentID, agentCall.Message)
			}
			toolCallDuration := time.Since(toolCallStart).Milliseconds()

			if agentErr != nil {
				emitStep(Step{Type: "tool_error", Error: agentErr.Error(), DurationMs: toolCallDuration, Timestamp: time.Now()})
				messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: fmt.Sprintf("调用 Agent 失败: %v\n请尝试自己回答用户的问题，不要再调用 Agent。", agentErr),
				})
				continue
			}

			emitStep(Step{Type: "tool_result", Content: agentResult, DurationMs: toolCallDuration, Timestamp: time.Now()})
			messages = append(messages, llm.Message{Role: "assistant", Content: llmOutput})
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: fmt.Sprintf("Agent '%s' 返回了结果: %s\n\n请根据这个结果，为用户提供最终回复。", agentCall.AgentID, agentResult),
			})
			continue
		}

		if agentCall != nil && agentCall.Action == "respond" {
			emitStep(Step{
				Type:      "conclusion",
				Content:   agentCall.Response,
				Timestamp: time.Now(),
			})
			result := &ChatResult{
				Response: agentCall.Response,
				Steps:    steps,
			}
			endTaskMonitoring("completed", result, nil)
			return result, nil
		}

		// 普通文本回复
		emitStep(Step{
			Type:      "conclusion",
			Content:   llmOutput,
			Timestamp: time.Now(),
		})
		result := &ChatResult{
			Response: llmOutput,
			Steps:    steps,
		}
		endTaskMonitoring("completed", result, nil)
		return result, nil
	}

	result := &ChatResult{
		Response: "处理超过最大迭代次数，请简化请求后重试。",
		Steps:    steps,
	}
	endTaskMonitoring("completed", result, nil)
	return result, nil
}

// ========== 工具相关 ==========

type callAgentToolArgs struct {
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name"`
	Message   string `json:"message"`
}

func buildCallAgentTool() llm.Tool {
	return llm.Tool{
		Name:        "call_agent",
		Description: "Call another agent by ID (or by name if ID is unknown).",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"agent_id": map[string]interface{}{
					"type":        "string",
					"description": "Target agent ID",
				},
				"agent_name": map[string]interface{}{
					"type":        "string",
					"description": "Target agent name (optional)",
				},
				"message": map[string]interface{}{
					"type":        "string",
					"description": "Message to send to the agent",
				},
			},
			"required": []string{"message"},
		},
	}
}

func executeCallAgentTool(ctx context.Context, tc llm.ToolCall, callableAgents []CallableAgent, callFn CallAgentFunc) (string, Step) {
	if tc.Name != "call_agent" {
		errMsg := "unsupported tool: " + tc.Name
		return errMsg, Step{Type: "tool_error", Error: errMsg, Timestamp: time.Now()}
	}

	var args callAgentToolArgs
	if err := tc.ParseArguments(&args); err != nil {
		errMsg := "invalid tool arguments: " + err.Error()
		return errMsg, Step{Type: "tool_error", Error: errMsg, Timestamp: time.Now()}
	}

	agentID := strings.TrimSpace(args.AgentID)
	agentName := args.AgentName
	if agentID == "" && agentName != "" {
		agentID = resolveAgentIDByName(agentName, callableAgents)
	}
	if agentID == "" {
		errMsg := "agent_id is empty"
		return errMsg, Step{Type: "tool_error", Error: errMsg, Timestamp: time.Now()}
	}

	// 解析 Agent 名字（用于前端显示）
	if agentName == "" {
		agentName = resolveAgentNameByID(agentID, callableAgents)
	}

	if callFn == nil {
		errMsg := "no call_agent function configured"
		return errMsg, Step{Type: "tool_error", Error: errMsg, AgentID: agentID, ToolName: agentName, Timestamp: time.Now()}
	}

	result, err := callFn(ctx, agentID, args.Message)
	if err != nil {
		return err.Error(), Step{Type: "tool_error", Error: err.Error(), AgentID: agentID, ToolName: agentName, Timestamp: time.Now()}
	}

	return result, Step{Type: "tool_result", Content: result, AgentID: agentID, ToolName: agentName, Timestamp: time.Now()}
}

// buildAllTools 构建完整的 LLM 工具列表（call_agent + MCP 工具）
// 返回工具列表和 MCP 工具名 → MCPToolRef 的映射
func buildAllTools(callableAgents []CallableAgent, mcpTools []MCPToolRef) ([]llm.Tool, map[string]*MCPToolRef) {
	tools := []llm.Tool{}
	mcpToolMap := map[string]*MCPToolRef{}
	usedNames := map[string]bool{}

	// 1. 如果有可调用的 Agent，添加 call_agent 工具
	if len(callableAgents) > 0 {
		tools = append(tools, buildCallAgentTool())
		usedNames["call_agent"] = true
	}

	// 2. 添加 MCP 工具
	for i := range mcpTools {
		ref := &mcpTools[i]
		name := ref.LLMToolName
		if name == "" {
			name = ref.ToolName
		}

		// 处理名称冲突：用 ServerName 前缀消歧
		if usedNames[name] {
			name = ref.ServerName + "_" + ref.ToolName
		}
		if usedNames[name] {
			// 仍然冲突，跳过并记录
			continue
		}
		usedNames[name] = true
		ref.LLMToolName = name

		tools = append(tools, llm.Tool{
			Name:        name,
			Description: ref.Description,
			Parameters:  ref.InputSchema,
		})
		mcpToolMap[name] = ref
	}

	return tools, mcpToolMap
}

// executeMCPTool 执行 MCP 工具调用
func executeMCPTool(ctx context.Context, tc llm.ToolCall, ref *MCPToolRef, callFn CallMCPToolFunc) (string, Step) {
	displayName := ref.ToolName
	if ref.ServerName != "" {
		displayName = ref.ServerName + "/" + ref.ToolName
	}

	if callFn == nil {
		errMsg := "MCP tool calling not configured"
		return errMsg, Step{Type: "tool_error", ToolName: displayName, ToolID: tc.ID, Error: errMsg, Timestamp: time.Now()}
	}

	// 解析参数
	var args map[string]interface{}
	if err := tc.ParseArguments(&args); err != nil {
		errMsg := "invalid tool arguments: " + err.Error()
		return errMsg, Step{Type: "tool_error", ToolName: displayName, ToolID: tc.ID, Error: errMsg, Timestamp: time.Now()}
	}

	result, err := callFn(ctx, ref.ServerURL, ref.ToolName, args)
	if err != nil {
		return err.Error(), Step{Type: "tool_error", ToolName: displayName, ToolID: tc.ID, Error: err.Error(), Timestamp: time.Now()}
	}

	return result, Step{Type: "tool_result", ToolName: displayName, ToolID: tc.ID, Content: result, Timestamp: time.Now()}
}

func resolveAgentIDByName(name string, agents []CallableAgent) string {
	for _, a := range agents {
		if a.Name == name {
			return a.ID
		}
	}
	return ""
}

func resolveAgentNameByID(id string, agents []CallableAgent) string {
	for _, a := range agents {
		if a.ID == id {
			return a.Name
		}
	}
	return id
}

// ========== System Prompt 构建 ==========

// BuildEnhancedSystemPrompt 构建包含可调用 Agent / MCP 工具信息的 System Prompt
// supportsTools 为 true 时，不写 JSON 调用格式（由 tool calling 处理）
func BuildEnhancedSystemPrompt(basePrompt string, callableAgents []CallableAgent, mcpTools []MCPToolRef, supportsTools bool) string {
	if basePrompt == "" {
		basePrompt = "You are a helpful assistant."
	}

	agentListStr := ""
	for _, agent := range callableAgents {
		if agent.Name == "" {
			continue
		}
		agentListStr += fmt.Sprintf("- **%s** (ID: %s): %s\n", agent.Name, agent.ID, agent.Description)
	}

	toolListStr := ""
	for _, tool := range mcpTools {
		displayName := tool.ToolName
		if tool.ServerName != "" {
			displayName = fmt.Sprintf("%s/%s", tool.ServerName, tool.ToolName)
		}
		toolListStr += fmt.Sprintf("- **%s**\n", displayName)
	}

	if agentListStr == "" && toolListStr == "" {
		return basePrompt
	}

	if supportsTools {
		// 模型支持 function calling，提供可调用资源列表
		return fmt.Sprintf(`%s

## 可调用资源

你可以通过工具调用以下资源来协助完成任务。

%s
%s
当你需要某个 Agent 协助时，请使用 call_agent 工具，传入对应的 agent_id 和消息。
当你需要生成文件或执行外部能力时，请优先使用已提供的 MCP 工具。
当用户询问你能调用哪些 Agent 时，请直接列出上面的 Agent 信息。
当用户询问你能调用哪些 MCP 工具时，请直接列出上面的 MCP 工具信息。
不要自己编造 JSON 格式来调用 Agent，必须使用 call_agent 工具。
不要声称“无法调用工具”或“没有 MCP”，如果上面存在可调用工具，请按列表如实回答。
`, basePrompt, sectionOrFallback("## 可调用的 Agent", agentListStr, "（无）"), sectionOrFallback("## 可调用的 MCP 工具", toolListStr, "（无）"))
	}

	// 模型不支持 function calling，用 JSON 文本格式引导
	return fmt.Sprintf(`%s

## 可调用的 Agent (A2A 协议)

你可以调用以下 Agent 来协助完成任务：

%s
当用户询问你能调用哪些 Agent 时，请直接列出上面的 Agent 信息。

### 如何调用 Agent

当你需要其他 Agent 协助时，请严格使用以下 JSON 格式回复（不要添加任何其他文本）：

`+"```json"+`
{
  "action": "call_agent",
  "agent_id": "<agent_id>",
  "message": "<要发送的消息>"
}
`+"```"+`

### 如何直接回复

当你有最终答案时：

`+"```json"+`
{
  "action": "respond",
  "response": "<你的回复>"
}
`+"```"+`

如果不需要调用其他 Agent，也可以直接回复，不使用 JSON 格式。
`, basePrompt, sectionOrFallback("## 可调用的 Agent", agentListStr, "（无）"))
}

func sectionOrFallback(title, content, fallback string) string {
	if strings.TrimSpace(content) == "" {
		return fmt.Sprintf("%s\n\n%s\n", title, fallback)
	}
	return fmt.Sprintf("%s\n\n%s", title, content)
}

// ========== JSON 解析 ==========

// AgentCallRequest LLM 输出的 Agent 调用请求
type AgentCallRequest struct {
	Action   string `json:"action"`
	AgentID  string `json:"agent_id"`
	Message  string `json:"message"`
	Response string `json:"response"`
}

// ParseAgentCallRequest 解析 Agent 调用请求
func ParseAgentCallRequest(output string) *AgentCallRequest {
	var request AgentCallRequest

	if err := json.Unmarshal([]byte(output), &request); err == nil {
		if request.Action != "" {
			return &request
		}
	}

	jsonStr := ExtractJSONFromMarkdown(output)
	if jsonStr != "" {
		if err := json.Unmarshal([]byte(jsonStr), &request); err == nil {
			if request.Action != "" {
				return &request
			}
		}
	}

	return nil
}

// ExtractJSONFromMarkdown 从 markdown 中提取 JSON
func ExtractJSONFromMarkdown(text string) string {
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

// ========== SSE 流式执行 ==========

// SSEWriter SSE 事件写入接口
// 由 gin.ResponseWriter 和 http.ResponseWriter 均可满足
type SSEWriter interface {
	Write(p []byte) (n int, err error)
	Flush()
}

// FlusherWriter 将 io.Writer + Flush 函数组合为 SSEWriter
// 用于标准库 http.ResponseWriter + http.Flusher 的场景
type FlusherWriter struct {
	W       io.Writer
	FlushFn func()
}

func (fw *FlusherWriter) Write(p []byte) (int, error) { return fw.W.Write(p) }
func (fw *FlusherWriter) Flush()                      { fw.FlushFn() }

// ExecuteChatSSE 以 SSE 流式方式执行对话
// 自动设置 OnStep 回调，实时推送 steps，最后推送 final + done
func ExecuteChatSSE(ctx context.Context, cfg *ChatConfig, userMessage string, w SSEWriter) {
	ExecuteChatSSEWithMessage(ctx, cfg, llm.Message{
		Role:    "user",
		Content: userMessage,
	}, w)
}

func ExecuteChatSSEWithMessage(ctx context.Context, cfg *ChatConfig, userMessage llm.Message, w SSEWriter) {
	writeEvent := func(event string, data interface{}) {
		payload, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\n", event)
		fmt.Fprintf(w, "data: %s\n\n", string(payload))
		w.Flush()
	}

	cfg.OnStep = func(step Step) {
		writeEvent(step.Type, step)
	}

	result, err := ExecuteChatWithMessage(ctx, cfg, userMessage)
	if err != nil {
		writeEvent("error", map[string]string{"error": err.Error()})
		return
	}

	writeEvent("final", map[string]string{"message": result.Response})
	writeEvent("done", map[string]interface{}{})
}

func extractMessageText(msg llm.Message) string {
	text := strings.TrimSpace(msg.Content)
	if text != "" {
		return text
	}
	for _, part := range msg.ContentParts {
		if part.Type == "text" {
			partText := strings.TrimSpace(part.Text)
			if partText != "" {
				return partText
			}
		}
	}
	if len(msg.ContentParts) > 0 {
		return "[multimodal message]"
	}
	return "[empty message]"
}

// ========== 工具函数 ==========

// ParseCallableAgentsFromConfig 从 config map 解析 callable_agents
func ParseCallableAgentsFromConfig(config map[string]interface{}) []CallableAgent {
	agents := []CallableAgent{}
	if config == nil {
		return agents
	}

	rawAgents, ok := config["callable_agents"].([]interface{})
	if !ok {
		return agents
	}

	for _, a := range rawAgents {
		if agentMap, ok := a.(map[string]interface{}); ok {
			agents = append(agents, CallableAgent{
				ID:          getStringFromMap(agentMap, "id"),
				Name:        getStringFromMap(agentMap, "name"),
				Description: getStringFromMap(agentMap, "description"),
			})
		}
	}
	return agents
}

// CallableAgentsFromMaps 从 []map[string]interface{} 转换为 []CallableAgent
func CallableAgentsFromMaps(maps []map[string]interface{}) []CallableAgent {
	agents := make([]CallableAgent, 0, len(maps))
	for _, m := range maps {
		agents = append(agents, CallableAgent{
			ID:          getStringFromMap(m, "id"),
			Name:        getStringFromMap(m, "name"),
			Description: getStringFromMap(m, "description"),
		})
	}
	return agents
}

func getStringFromMap(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// ========== LLM 调用重试和日志 ==========

// callWithRetry 带重试的 LLM 调用
func callWithRetry(ctx context.Context, log logger.Logger, callType string, fn func() (*llm.Response, error)) (*llm.Response, error) {
	maxRetries := 3
	retryDelay := time.Second

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if log != nil && attempt > 1 {
			log.Info("%s attempt %d/%d", callType, attempt, maxRetries)
		}

		resp, err := fn()
		if err == nil {
			return resp, nil
		}

		// 最后一次尝试失败
		if attempt == maxRetries {
			if log != nil {
				log.Error("%s failed after %d attempts: %v", callType, maxRetries, err)
			}
			return nil, err
		}

		// 等待后重试
		if log != nil {
			log.Info("%s attempt %d failed: %v, retrying in %v...", callType, attempt, err, retryDelay)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryDelay):
			// 指数退避
			retryDelay *= 2
		}
	}

	return nil, fmt.Errorf("unreachable")
}

// logLLMResponse 打印 LLM 响应
func logLLMResponse(log logger.Logger, resp *llm.Response) {
	if log == nil || resp == nil {
		return
	}

	log.Info("LLM Response - role=%s, content_len=%d, tool_calls=%d",
		resp.Message.Role,
		len(resp.Message.Content),
		len(resp.ToolCalls))

	if resp.Message.Content != "" {
		log.Info("LLM Response content:\n%s", resp.Message.Content)
	}

	if resp.ThinkingProcess != "" {
		log.Info("LLM Response thinking:\n%s", resp.ThinkingProcess)
	}

	for i, tc := range resp.ToolCalls {
		log.Info("LLM Response tool_call[%d]: name=%s, id=%s, args=%s",
			i, tc.Name, tc.ID, tc.Arguments)
	}
}
