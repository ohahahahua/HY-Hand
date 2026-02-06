package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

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
	apiKey  string
	baseURL string
	model   string
	client  *http.Client
}

// NewOpenAIClient 创建 OpenAI 客户端
func NewOpenAIClient(config llm.ClientConfig) (llm.Client, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	return &OpenAIClient{
		apiKey:  config.APIKey,
		baseURL: baseURL,
		model:   config.Model,
		client:  &http.Client{},
	}, nil
}

// Chat 发送聊天消息
func (c *OpenAIClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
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

// ChatWithTools 带工具的聊天
func (c *OpenAIClient) ChatWithTools(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options) (*llm.Response, error) {
	// 转换消息格式（处理 tool 消息）
	apiMessages := make([]map[string]interface{}, 0, len(messages))
	for _, msg := range messages {
		apiMsg := map[string]interface{}{
			"role":    msg.Role,
			"content": msg.Content,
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
		ToolCalls: toolCalls,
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
	return "openai"
}

func (c *OpenAIClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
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
			Role      string            `json:"role"`
			Content   string            `json:"content"`
			ToolCalls []OpenAIToolCall  `json:"tool_calls,omitempty"`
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

// 计算 OpenAI 成本（简化版）
func calculateOpenAICost(model string, usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}) float64 {
	// 价格表（每 1K tokens）
	prices := map[string]struct{ input, output float64 }{
		"gpt-4":                {0.03, 0.06},
		"gpt-4-turbo-preview":  {0.01, 0.03},
		"gpt-3.5-turbo":        {0.0005, 0.0015},
	}

	price, ok := prices[model]
	if !ok {
		return 0
	}

	inputCost := float64(usage.PromptTokens) / 1000 * price.input
	outputCost := float64(usage.CompletionTokens) / 1000 * price.output
	return inputCost + outputCost
}
