package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/hy-hand/backend/internal/llm"
)

func init() {
	// 注册 OpenAI 提供商
	llm.RegisterProvider("openai", NewOpenAIClient)
	// 注册自定义提供商（OpenAI 兼容）
	llm.RegisterProvider("custom", NewOpenAIClient)
}

// OpenAIClient OpenAI 客户端
type OpenAIClient struct {
	provider string
	apiKey   string
	baseURL  string
	model    string
	wireAPI  string
	client   *http.Client
}

// NewOpenAIClient 创建 OpenAI 客户端
func NewOpenAIClient(config llm.ClientConfig) (llm.Client, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	wireAPI := ""
	if raw, ok := config.Options["wire_api"].(string); ok {
		wireAPI = strings.ToLower(strings.TrimSpace(raw))
	}

	httpClient, err := llm.NewHTTPClient(config.ProxyURL, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client with proxy: %w", err)
	}

	return &OpenAIClient{
		provider: config.Provider,
		apiKey:   config.APIKey,
		baseURL:  baseURL,
		model:    config.Model,
		wireAPI:  wireAPI,
		client:   httpClient,
	}, nil
}

// Chat 发送聊天消息
func (c *OpenAIClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	if c.useResponsesAPI(options) {
		return c.chatWithResponses(ctx, messages, nil, options)
	}

	// 构建请求
	reqBody := map[string]interface{}{
		"model":    c.getModel(options),
		"messages": messages,
	}

	if options != nil {
		if options.Temperature > 0 {
			reqBody["temperature"] = options.Temperature
		}
		if options.MaxTokens > 0 {
			reqBody["max_tokens"] = options.MaxTokens
		}
		if options.TopP > 0 {
			reqBody["top_p"] = options.TopP
		}
	}

	// 注入思考模式参数
	c.injectThinkingParams(reqBody, options)

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	// 发送 HTTP 请求
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("OpenAI API error: %s", string(body))
	}

	// 解析响应
	var apiResp OpenAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	// 转换为标准响应
	return &llm.Response{
		Message: llm.Message{
			Role:    apiResp.Choices[0].Message.Role,
			Content: apiResp.Choices[0].Message.Content,
		},
		ThinkingProcess: apiResp.Choices[0].Message.ReasoningContent,
		TokenUsage: llm.TokenUsage{
			PromptTokens:     apiResp.Usage.PromptTokens,
			CompletionTokens: apiResp.Usage.CompletionTokens,
			TotalTokens:      apiResp.Usage.TotalTokens,
		},
		Cost: calculateOpenAICost(c.getModel(options), apiResp.Usage),
	}, nil
}

// StreamChat 流式聊天（暂不实现）
func (c *OpenAIClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("streaming not implemented")
}

// buildOpenAIContent 构建 content 字段：纯文本或多模态数组
// [关键逻辑] Qwen 要求视频用 type=video_url，图片用 image_url，否则模型可能直接停
func buildOpenAIContent(msg llm.Message) interface{} {
	if len(msg.ContentParts) > 0 {
		parts := make([]map[string]interface{}, 0, len(msg.ContentParts))
		for _, p := range msg.ContentParts {
			if p.Type == "text" && p.Text != "" {
				parts = append(parts, map[string]interface{}{"type": "text", "text": p.Text})
			} else if p.Type == "image_url" && p.ImageURL != "" {
				parts = append(parts, map[string]interface{}{
					"type":      "image_url",
					"image_url": map[string]string{"url": p.ImageURL},
				})
			} else if p.Type == "video_url" && p.VideoURL != "" {
				// DashScope 视觉 API 要求 video_url 同层级携带 fps（抽帧频率，1/fps 秒一帧）
				vm := map[string]interface{}{"url": p.VideoURL}
				part := map[string]interface{}{"type": "video_url", "video_url": vm}
				if p.FPS > 0 {
					part["fps"] = p.FPS
				} else {
					part["fps"] = 2
				}
				parts = append(parts, part)
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return msg.Content
}

// hasOSSURLInMessages 检查消息中是否包含 oss:// 形式的多模态 URL（DashScope 临时存储）
// 若有则调用时需在 Header 加 X-DashScope-OssResourceResolve: enable
func hasOSSURLInMessages(messages []llm.Message) bool {
	for _, m := range messages {
		for _, p := range m.ContentParts {
			url := ""
			if p.Type == "image_url" {
				url = p.ImageURL
			} else if p.Type == "video_url" {
				url = p.VideoURL
			}
			if strings.HasPrefix(url, "oss://") {
				return true
			}
		}
	}
	return false
}

// ChatWithTools 带工具的聊天
func (c *OpenAIClient) ChatWithTools(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options) (*llm.Response, error) {
	if c.useResponsesAPI(options) {
		return c.chatWithResponses(ctx, messages, tools, options)
	}

	// 转换消息格式（处理 tool 消息、多模态 content）
	apiMessages := make([]map[string]interface{}, 0, len(messages))
	for i, msg := range messages {
		content := buildOpenAIContent(msg)
		// 调试日志：含 ContentParts 时打印即将发送的多模态结构
		if len(msg.ContentParts) > 0 {
			var desc []string
			for _, p := range msg.ContentParts {
				if p.Type == "text" {
					desc = append(desc, fmt.Sprintf("text(len=%d)", len(p.Text)))
				} else if p.Type == "image_url" {
					desc = append(desc, fmt.Sprintf("image_url(len=%d)", len(p.ImageURL)))
				} else if p.Type == "video_url" {
					desc = append(desc, fmt.Sprintf("video_url(len=%d fps=%d)", len(p.VideoURL), p.FPS))
				}
			}
			log.Printf("[OpenAI ChatWithTools] msg[%d] role=%s ContentParts: %v", i, msg.Role, desc)
		}
		apiMsg := map[string]interface{}{
			"role":    msg.Role,
			"content": content,
		}
		// 如果是 tool 消息，需要添加 tool_call_id
		if msg.Role == "tool" {
			apiMsg["tool_call_id"] = msg.ToolCallID
			apiMsg["name"] = msg.Name
		}
		// 如果 assistant 消息包含 tool_calls
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			toolCalls := make([]map[string]interface{}, len(msg.ToolCalls))
			for i, tc := range msg.ToolCalls {
				toolCalls[i] = map[string]interface{}{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]interface{}{
						"name":      tc.Name,
						"arguments": tc.Arguments,
					},
				}
			}
			apiMsg["tool_calls"] = toolCalls
		}
		apiMessages = append(apiMessages, apiMsg)
	}

	// 转换工具格式
	apiTools := make([]OpenAITool, len(tools))
	for i, tool := range tools {
		apiTools[i] = OpenAITool{
			Type: "function",
			Function: OpenAIFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.Parameters,
			},
		}
	}

	// 构建请求
	reqBody := map[string]interface{}{
		"model":    c.getModel(options),
		"messages": apiMessages,
		"tools":    apiTools,
	}

	if options != nil {
		if options.Temperature > 0 {
			reqBody["temperature"] = options.Temperature
		}
		if options.MaxTokens > 0 {
			reqBody["max_tokens"] = options.MaxTokens
		}
		if options.TopP > 0 {
			reqBody["top_p"] = options.TopP
		}
	}

	// 注入思考模式参数
	c.injectThinkingParams(reqBody, options)

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	// 发送 HTTP 请求
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if hasOSSURLInMessages(messages) && strings.Contains(strings.ToLower(c.baseURL), "dashscope") {
		req.Header.Set("X-DashScope-OssResourceResolve", "enable")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("[OpenAI ChatWithTools] API 错误 status=%d body=%s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("OpenAI API error: %s", string(body))
	}

	// 解析响应
	var apiResp OpenAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}

	if len(apiResp.Choices) == 0 {
		log.Printf("[OpenAI ChatWithTools] 响应无 choices model=%s", c.getModel(options))
		return nil, fmt.Errorf("no choices in response")
	}
	content := apiResp.Choices[0].Message.Content
	finishReason := apiResp.Choices[0].FinishReason
	log.Printf("[OpenAI ChatWithTools] 响应 model=%s contentLen=%d finish_reason=%s tool_calls=%d",
		c.getModel(options), len(content), finishReason, len(apiResp.Choices[0].Message.ToolCalls))
	if len(content) == 0 && len(apiResp.Choices[0].Message.ToolCalls) == 0 {
		log.Printf("[OpenAI ChatWithTools] 响应内容为空且无 tool_calls，可能为 vision 解析异常或模型直接停")
	}

	// 转换 tool_calls
	var toolCalls []llm.ToolCall
	if len(apiResp.Choices[0].Message.ToolCalls) > 0 {
		toolCalls = make([]llm.ToolCall, len(apiResp.Choices[0].Message.ToolCalls))
		for i, tc := range apiResp.Choices[0].Message.ToolCalls {
			toolCalls[i] = llm.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			}
		}
	}

	// 转换为标准响应
	return &llm.Response{
		Message: llm.Message{
			Role:      apiResp.Choices[0].Message.Role,
			Content:   apiResp.Choices[0].Message.Content,
			ToolCalls: toolCalls,
		},
		ToolCalls:       toolCalls,
		ThinkingProcess: apiResp.Choices[0].Message.ReasoningContent,
		TokenUsage: llm.TokenUsage{
			PromptTokens:     apiResp.Usage.PromptTokens,
			CompletionTokens: apiResp.Usage.CompletionTokens,
			TotalTokens:      apiResp.Usage.TotalTokens,
		},
		Cost: calculateOpenAICost(c.getModel(options), apiResp.Usage),
	}, nil
}

// SupportsTools 是否支持工具调用
func (c *OpenAIClient) SupportsTools() bool {
	return true
}

// ChatWithToolsStream 流式带工具聊天（实现 StreamToolCapableClient 接口）
// 每收到一个内容 token 立即调用 onToken；返回完整 Response（含 tool_calls）
func (c *OpenAIClient) ChatWithToolsStream(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options, callbacks *llm.StreamCallbacks) (*llm.Response, error) {
	if c.useResponsesAPI(options) {
		resp, err := c.ChatWithTools(ctx, messages, tools, options)
		if err != nil {
			return nil, err
		}
		c.emitResponseCallbacks(resp, callbacks)
		return resp, nil
	}

	// 转换消息格式（与 ChatWithTools 相同）
	apiMessages := make([]map[string]interface{}, 0, len(messages))
	for i, msg := range messages {
		content := buildOpenAIContent(msg)
		if len(msg.ContentParts) > 0 {
			var desc []string
			for _, p := range msg.ContentParts {
				if p.Type == "text" {
					desc = append(desc, fmt.Sprintf("text(len=%d)", len(p.Text)))
				} else if p.Type == "image_url" {
					desc = append(desc, fmt.Sprintf("image_url(len=%d)", len(p.ImageURL)))
				} else if p.Type == "video_url" {
					desc = append(desc, fmt.Sprintf("video_url(len=%d fps=%d)", len(p.VideoURL), p.FPS))
				}
			}
			log.Printf("[OpenAI ChatWithToolsStream] msg[%d] role=%s ContentParts: %v", i, msg.Role, desc)
		}
		apiMsg := map[string]interface{}{
			"role":    msg.Role,
			"content": content,
		}
		if msg.Role == "tool" {
			apiMsg["tool_call_id"] = msg.ToolCallID
			apiMsg["name"] = msg.Name
		}
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			toolCalls := make([]map[string]interface{}, len(msg.ToolCalls))
			for i, tc := range msg.ToolCalls {
				toolCalls[i] = map[string]interface{}{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]interface{}{
						"name":      tc.Name,
						"arguments": tc.Arguments,
					},
				}
			}
			apiMsg["tool_calls"] = toolCalls
		}
		apiMessages = append(apiMessages, apiMsg)
	}

	// 转换工具格式
	apiTools := make([]OpenAITool, len(tools))
	for i, tool := range tools {
		apiTools[i] = OpenAITool{
			Type: "function",
			Function: OpenAIFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.Parameters,
			},
		}
	}

	// 构建请求（stream: true）
	reqBody := map[string]interface{}{
		"model":    c.getModel(options),
		"messages": apiMessages,
		"tools":    apiTools,
		"stream":   true,
	}

	if options != nil {
		if options.Temperature > 0 {
			reqBody["temperature"] = options.Temperature
		}
		if options.MaxTokens > 0 {
			reqBody["max_tokens"] = options.MaxTokens
		}
		if options.TopP > 0 {
			reqBody["top_p"] = options.TopP
		}
	}

	// 注入思考模式参数
	c.injectThinkingParams(reqBody, options)

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if hasOSSURLInMessages(messages) && strings.Contains(strings.ToLower(c.baseURL), "dashscope") {
		req.Header.Set("X-DashScope-OssResourceResolve", "enable")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("OpenAI API error: %s", string(body))
	}

	// 解析 SSE 流，累积完整响应
	return c.parseStreamResponse(resp.Body, callbacks)
}

// parseStreamResponse 解析 OpenAI SSE 流式响应
func (c *OpenAIClient) parseStreamResponse(body io.Reader, callbacks *llm.StreamCallbacks) (*llm.Response, error) {
	scanner := bufio.NewScanner(body)
	// 增大缓冲区，防止大 JSON 行被截断
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var contentBuilder strings.Builder
	var reasoningBuilder strings.Builder // 思考过程累积
	var role string
	var emittedThinkingDone bool
	var emittedToolCallStart = make(map[int]bool)
	var toolCallChunkCount int
	var chunkSeq int
	// tool calls 按 index 累积
	toolCallMap := map[int]*openAIStreamToolCall{}

	emitThinkingDoneIfNeeded := func() {
		if emittedThinkingDone || reasoningBuilder.Len() == 0 {
			return
		}
		emittedThinkingDone = true
		if callbacks != nil && callbacks.OnThinkingDone != nil {
			callbacks.OnThinkingDone()
		}
	}

	for scanner.Scan() {
		line := scanner.Text()

		// 跳过空行和注释
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		// SSE data 行
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")

		// 流结束标记
		if data == "[DONE]" {
			break
		}

		chunkSeq++
		if chunkSeq <= 20 || chunkSeq%50 == 0 {
			log.Printf("[OpenAI Stream] chunk #%d 原始内容: %s", chunkSeq, data)
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue // 跳过解析失败的行
		}

		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta

		// 角色（通常第一个 chunk 才有）
		if delta.Role != "" {
			role = delta.Role
		}

		// 思考过程 token（reasoning_content，DeepSeek/Qwen/GLM 等）
		if delta.ReasoningContent != "" {
			reasoningBuilder.WriteString(delta.ReasoningContent)
			if callbacks != nil && callbacks.OnThinking != nil {
				callbacks.OnThinking(delta.ReasoningContent)
			}
		}

		// 内容 token：thinking→content 切换时先发 OnThinkingDone
		if delta.Content != "" {
			emitThinkingDoneIfNeeded()
			contentBuilder.WriteString(delta.Content)
			if callbacks != nil && callbacks.OnToken != nil {
				callbacks.OnToken(delta.Content)
			}
		}

		// tool_calls：thinking→tool_calls 切换时先发 OnThinkingDone，每个 tool 首个 delta 发 OnToolCallStart
		if len(delta.ToolCalls) > 0 {
			toolCallChunkCount++
			if toolCallChunkCount <= 3 || toolCallChunkCount%20 == 0 {
				log.Printf("[OpenAI Stream] 第 %d 个 tool_calls chunk（仍在接收 arguments，等待流结束）", toolCallChunkCount)
			}
		}
		for _, tc := range delta.ToolCalls {
			emitThinkingDoneIfNeeded()
			existing, ok := toolCallMap[tc.Index]
			if !ok {
				existing = &openAIStreamToolCall{}
				toolCallMap[tc.Index] = existing
			}
			if tc.ID != "" {
				existing.ID = tc.ID
			}
			if tc.Type != "" {
				existing.Type = tc.Type
			}
			if tc.Function.Name != "" {
				existing.FuncName += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				existing.FuncArgs += tc.Function.Arguments
				if emittedToolCallStart[tc.Index] && existing.ID != "" && callbacks != nil && callbacks.OnToolCallArguments != nil {
					callbacks.OnToolCallArguments(existing.ID, existing.FuncArgs)
				}
			}
			if !emittedToolCallStart[tc.Index] {
				emittedToolCallStart[tc.Index] = true
				if callbacks != nil && callbacks.OnToolCallStart != nil {
					callbacks.OnToolCallStart(llm.ToolCall{
						ID:        existing.ID,
						Name:      existing.FuncName,
						Arguments: existing.FuncArgs,
					})
				}
			}
		}
	}

	// 诊断：流式接收完成时机（OnToolCallStart 至此的间隔 = 等待后续 tool_calls/arguments 流式传输）
	if len(toolCallMap) > 0 {
		log.Printf("[OpenAI Stream] 流式接收完成 tool_calls=%d（OnToolCallStart 已发出，此期间在接收后续 chunk）", len(toolCallMap))
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("stream read error: %w", err)
	}

	if role == "" {
		role = "assistant"
	}

	// 组装 tool calls
	var toolCalls []llm.ToolCall
	for i := 0; i < len(toolCallMap); i++ {
		tc, ok := toolCallMap[i]
		if !ok {
			continue
		}
		toolCalls = append(toolCalls, llm.ToolCall{
			ID:        tc.ID,
			Name:      tc.FuncName,
			Arguments: tc.FuncArgs,
		})
	}

	return &llm.Response{
		Message: llm.Message{
			Role:      role,
			Content:   contentBuilder.String(),
			ToolCalls: toolCalls,
		},
		ToolCalls:       toolCalls,
		ThinkingProcess: reasoningBuilder.String(),
	}, nil
}

// ========== 流式响应结构 ==========

// openAIStreamChunk SSE 流中的单个 chunk
type openAIStreamChunk struct {
	ID      string `json:"id"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role             string                      `json:"role,omitempty"`
			Content          string                      `json:"content,omitempty"`
			ReasoningContent string                      `json:"reasoning_content,omitempty"` // DeepSeek/Qwen/GLM 思考过程
			ToolCalls        []openAIStreamToolCallDelta `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
}

// openAIStreamToolCallDelta 流式 tool_call 增量
type openAIStreamToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

// openAIStreamToolCall 累积的 tool_call
type openAIStreamToolCall struct {
	ID       string
	Type     string
	FuncName string
	FuncArgs string
}

// GetModels 获取可用模型列表（调用 API）
func (c *OpenAIClient) GetModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %s", string(body))
	}

	var modelsResp ModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return nil, err
	}

	models := make([]string, 0, len(modelsResp.Data))
	for _, m := range modelsResp.Data {
		models = append(models, m.ID)
	}
	return models, nil
}

// ModelsResponse 模型列表响应
type ModelsResponse struct {
	Data []struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	} `json:"data"`
}

// GetProvider 获取提供商名称
func (c *OpenAIClient) GetProvider() string {
	if c.provider != "" {
		return c.provider
	}
	return "openai"
}

func (c *OpenAIClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
}

func (c *OpenAIClient) useResponsesAPI(options *llm.Options) bool {
	if c.wireAPI == "responses" {
		return true
	}

	// 官方 OpenAI 的推理模型默认走 Responses API。
	return c.GetProvider() == "openai" &&
		llm.DetectThinking(c.GetProvider(), c.getModel(options)).Protocol == llm.ProtocolOpenAIReasoning
}

func (c *OpenAIClient) emitResponseCallbacks(resp *llm.Response, callbacks *llm.StreamCallbacks) {
	if callbacks == nil || resp == nil {
		return
	}

	if resp.ThinkingProcess != "" && callbacks.OnThinking != nil {
		callbacks.OnThinking(resp.ThinkingProcess)
	}
	if resp.ThinkingProcess != "" && callbacks.OnThinkingDone != nil {
		callbacks.OnThinkingDone()
	}
	for _, tc := range resp.ToolCalls {
		if callbacks.OnToolCallStart != nil {
			callbacks.OnToolCallStart(tc)
		}
		if callbacks.OnToolCallArguments != nil {
			callbacks.OnToolCallArguments(tc.ID, tc.Arguments)
		}
	}
	if resp.Message.Content != "" && callbacks.OnToken != nil {
		callbacks.OnToken(resp.Message.Content)
	}
}

func (c *OpenAIClient) chatWithResponses(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options) (*llm.Response, error) {
	reqBody := map[string]interface{}{
		"model": c.getModel(options),
		"input": buildResponsesInput(messages),
	}
	if len(tools) > 0 {
		reqBody["tools"] = buildResponsesTools(tools)
	}
	c.injectResponsesReasoningParams(reqBody, options)

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/responses", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("OpenAI Responses API error: %s", string(body))
	}

	var apiResp responsesAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	if apiResp.Error != nil && apiResp.Error.Message != "" {
		return nil, fmt.Errorf("OpenAI Responses API error: %s", apiResp.Error.Message)
	}

	return convertResponsesAPIResponse(apiResp), nil
}

func buildResponsesInput(messages []llm.Message) []interface{} {
	input := make([]interface{}, 0, len(messages))
	for _, msg := range messages {
		switch msg.Role {
		case "system", "user", "assistant":
			content := buildResponsesContent(msg)
			if len(content) > 0 {
				input = append(input, map[string]interface{}{
					"role":    msg.Role,
					"content": content,
				})
			}
			if msg.Role == "assistant" {
				for _, tc := range msg.ToolCalls {
					input = append(input, map[string]interface{}{
						"type":      "function_call",
						"call_id":   tc.ID,
						"name":      tc.Name,
						"arguments": defaultJSON(tc.Arguments),
					})
				}
			}
		case "tool":
			if msg.ToolCallID == "" {
				continue
			}
			input = append(input, map[string]interface{}{
				"type":    "function_call_output",
				"call_id": msg.ToolCallID,
				"output":  msg.Content,
			})
		}
	}
	return input
}

func buildResponsesContent(msg llm.Message) []map[string]interface{} {
	content := make([]map[string]interface{}, 0, len(msg.ContentParts)+1)
	if len(msg.ContentParts) > 0 {
		for _, part := range msg.ContentParts {
			switch part.Type {
			case "text":
				if part.Text != "" {
					content = append(content, map[string]interface{}{
						"type": "input_text",
						"text": part.Text,
					})
				}
			case "image_url":
				if part.ImageURL != "" {
					content = append(content, map[string]interface{}{
						"type":      "input_image",
						"image_url": part.ImageURL,
					})
				}
			}
		}
	}
	if len(content) == 0 && msg.Content != "" {
		content = append(content, map[string]interface{}{
			"type": "input_text",
			"text": msg.Content,
		})
	}
	return content
}

func buildResponsesTools(tools []llm.Tool) []map[string]interface{} {
	apiTools := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		apiTools = append(apiTools, map[string]interface{}{
			"type":        "function",
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  tool.Parameters,
		})
	}
	return apiTools
}

func (c *OpenAIClient) injectResponsesReasoningParams(reqBody map[string]interface{}, options *llm.Options) {
	if options == nil || options.EnableThinking == nil {
		return
	}

	effort := "none"
	if *options.EnableThinking {
		effort = "medium"
	}
	reqBody["reasoning"] = map[string]interface{}{
		"effort": effort,
	}
}

func defaultJSON(value string) string {
	if strings.TrimSpace(value) == "" {
		return "{}"
	}
	return value
}

type responsesAPIResponse struct {
	Model  string                   `json:"model"`
	Output []responsesAPIOutputItem `json:"output"`
	Usage  struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type responsesAPIOutputItem struct {
	Type      string                     `json:"type"`
	Role      string                     `json:"role"`
	Name      string                     `json:"name"`
	CallID    string                     `json:"call_id"`
	Arguments string                     `json:"arguments"`
	Content   []responsesAPIContentBlock `json:"content"`
	Summary   []responsesAPIContentBlock `json:"summary"`
}

type responsesAPIContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func convertResponsesAPIResponse(apiResp responsesAPIResponse) *llm.Response {
	resp := &llm.Response{
		Message: llm.Message{
			Role: "assistant",
		},
		TokenUsage: llm.TokenUsage{
			PromptTokens:     apiResp.Usage.InputTokens,
			CompletionTokens: apiResp.Usage.OutputTokens,
			TotalTokens:      apiResp.Usage.TotalTokens,
		},
	}

	var textBuilder strings.Builder
	var thinkingBuilder strings.Builder

	for _, item := range apiResp.Output {
		switch item.Type {
		case "message":
			if item.Role != "" {
				resp.Message.Role = item.Role
			}
			for _, block := range item.Content {
				if block.Text != "" {
					textBuilder.WriteString(block.Text)
				}
			}
		case "function_call":
			resp.ToolCalls = append(resp.ToolCalls, llm.ToolCall{
				ID:        item.CallID,
				Name:      item.Name,
				Arguments: defaultJSON(item.Arguments),
			})
		case "reasoning":
			for _, block := range item.Summary {
				if block.Text != "" {
					if thinkingBuilder.Len() > 0 {
						thinkingBuilder.WriteString("\n")
					}
					thinkingBuilder.WriteString(block.Text)
				}
			}
		}
	}

	resp.Message.Content = textBuilder.String()
	resp.Message.ToolCalls = resp.ToolCalls
	resp.ThinkingProcess = thinkingBuilder.String()
	resp.Cost = calculateOpenAICost(apiResp.Model, struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	}{
		PromptTokens:     resp.TokenUsage.PromptTokens,
		CompletionTokens: resp.TokenUsage.CompletionTokens,
		TotalTokens:      resp.TokenUsage.TotalTokens,
	})

	return resp
}

// OpenAI API 响应结构
type OpenAIResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role             string           `json:"role"`
			Content          string           `json:"content"`
			ReasoningContent string           `json:"reasoning_content,omitempty"` // DeepSeek 等模型的思考过程
			ToolCalls        []OpenAIToolCall `json:"tool_calls,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// OpenAIToolCall OpenAI 工具调用结构
type OpenAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// OpenAITool OpenAI 工具定义结构
type OpenAITool struct {
	Type     string         `json:"type"`
	Function OpenAIFunction `json:"function"`
}

// OpenAIFunction OpenAI 函数定义
type OpenAIFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// injectThinkingParams 根据模型思考能力自动注入思考模式参数
// 用于 Qwen（enable_thinking）、DeepSeek（thinking.type）等走 OpenAI 兼容接口的模型
func (c *OpenAIClient) injectThinkingParams(reqBody map[string]interface{}, options *llm.Options) {
	model := c.getModel(options)
	// 尝试多种 provider 检测（因为 Qwen3 会被路由到 OpenAI client 作为 "custom"）
	var cap llm.ThinkingCapability
	for _, provider := range []string{"openai", "deepseek", "qwen", "glm", "moonshot", "custom"} {
		cap = llm.DetectThinking(provider, model)
		if cap.Mode != llm.ThinkingNotSupported {
			break
		}
	}

	if cap.Mode == llm.ThinkingNotSupported {
		return
	}

	// 仅处理 reasoning_content 协议的模型（走 OpenAI Chat Completions 兼容接口）
	if cap.Protocol != llm.ProtocolReasoningContent {
		return
	}

	// 确定是否需要开启思考
	enableThinking := true // 默认开启
	if options != nil && options.EnableThinking != nil {
		enableThinking = *options.EnableThinking
	} else if cap.Mode == llm.ThinkingAlways {
		enableThinking = true // 始终思考模型，强制开启
	}
	// 混合模式且用户未指定时，默认开启思考

	switch cap.EnableParam {
	case "enable_thinking":
		// Qwen / GLM: {"enable_thinking": true}
		reqBody["enable_thinking"] = enableThinking
	case "thinking.type":
		// DeepSeek: {"thinking": {"type": "enabled"}}
		if enableThinking {
			reqBody["thinking"] = map[string]interface{}{"type": "enabled"}
		} else {
			reqBody["thinking"] = map[string]interface{}{"type": "disabled"}
		}
	}
}

// 计算 OpenAI 成本（简化版）
func calculateOpenAICost(model string, usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}) float64 {
	// 价格表（每 1K tokens）
	prices := map[string]struct{ input, output float64 }{
		"gpt-4":               {0.03, 0.06},
		"gpt-4-turbo-preview": {0.01, 0.03},
		"gpt-3.5-turbo":       {0.0005, 0.0015},
	}

	price, ok := prices[model]
	if !ok {
		return 0
	}

	inputCost := float64(usage.PromptTokens) / 1000 * price.input
	outputCost := float64(usage.CompletionTokens) / 1000 * price.output
	return inputCost + outputCost
}
