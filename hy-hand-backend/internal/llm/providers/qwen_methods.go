package providers

import (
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

// StreamChat 流式聊天（暂不实现）
func (c *QwenClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("streaming not implemented")
}

// ChatWithTools 带工具的聊天（使用 DashScope 原生 API）
func (c *QwenClient) ChatWithTools(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options) (*llm.Response, error) {
	// 转换消息格式
	qwenMessages := make([]QwenMessage, 0, len(messages))
	for _, msg := range messages {
		qm := QwenMessage{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
			Name:       msg.Name,
		}
		// assistant 消息中携带 tool_calls
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			qm.ToolCalls = make([]QwenToolCall, len(msg.ToolCalls))
			for i, tc := range msg.ToolCalls {
				qm.ToolCalls[i] = QwenToolCall{
					ID:   tc.ID,
					Type: "function",
				}
				qm.ToolCalls[i].Function.Name = tc.Name
				qm.ToolCalls[i].Function.Arguments = tc.Arguments
			}
		}
		qwenMessages = append(qwenMessages, qm)
	}

	// 转换工具格式
	qwenTools := make([]QwenTool, len(tools))
	for i, tool := range tools {
		qwenTools[i] = QwenTool{
			Type: "function",
			Function: QwenFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.Parameters,
			},
		}
	}

	// 构建请求
	temperature := 0.7
	if options != nil && options.Temperature > 0 {
		temperature = options.Temperature
	}
	maxTokens := 2048
	if options != nil && options.MaxTokens > 0 {
		maxTokens = options.MaxTokens
	}

	reqBody := map[string]interface{}{
		"model": c.getModel(options),
		"input": map[string]interface{}{
			"messages": qwenMessages,
		},
		"parameters": map[string]interface{}{
			"temperature":   temperature,
			"max_tokens":    maxTokens,
			"result_format": "message",
		},
		"tools": qwenTools,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送请求
	url := fmt.Sprintf("%s/services/aigc/text-generation/generation", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	// 调试日志：打印请求信息
	maskedKey := c.apiKey
	if len(maskedKey) > 8 {
		maskedKey = maskedKey[:4] + "****" + maskedKey[len(maskedKey)-4:]
	}
	log.Printf("[Qwen ChatWithTools] URL: %s", url)
	log.Printf("[Qwen ChatWithTools] Model: %s, BaseURL: %s", c.model, c.baseURL)
	log.Printf("[Qwen ChatWithTools] API Key (masked): %s (len=%d)", maskedKey, len(c.apiKey))
	log.Printf("[Qwen ChatWithTools] Authorization header: Bearer %s", maskedKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	log.Printf("[Qwen ChatWithTools] Response status: %d", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		log.Printf("[Qwen ChatWithTools] Response body: %s", string(body))
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var qwenResp QwenResponse
	if err := json.Unmarshal(body, &qwenResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// 提取内容和 tool_calls
	content := ""
	var toolCalls []llm.ToolCall
	if len(qwenResp.Output.Choices) > 0 {
		choice := qwenResp.Output.Choices[0]
		content = choice.Message.Content
		if len(choice.Message.ToolCalls) > 0 {
			toolCalls = make([]llm.ToolCall, len(choice.Message.ToolCalls))
			for i, tc := range choice.Message.ToolCalls {
				toolCalls[i] = llm.ToolCall{
					ID:        tc.ID,
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				}
			}
		}
	} else {
		content = qwenResp.Output.Text
	}

	model := c.getModel(options)
	cost := calculateQwenCost(model, qwenResp.Usage.InputTokens, qwenResp.Usage.OutputTokens)

	return &llm.Response{
		Message: llm.Message{
			Role:      "assistant",
			Content:   content,
			ToolCalls: toolCalls,
		},
		ToolCalls: toolCalls,
		TokenUsage: llm.TokenUsage{
			PromptTokens:     qwenResp.Usage.InputTokens,
			CompletionTokens: qwenResp.Usage.OutputTokens,
			TotalTokens:      qwenResp.Usage.TotalTokens,
		},
		Cost: cost,
	}, nil
}

// SupportsTools 是否支持工具调用
func (c *QwenClient) SupportsTools() bool {
	return true
}

// QwenModelsResponse 模型列表响应（OpenAI 兼容格式）
type QwenModelsResponse struct {
	Data []struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		OwnedBy string `json:"owned_by"`
	} `json:"data"`
}

// GetModels 获取可用模型列表（调用 API）
func (c *QwenClient) GetModels(ctx context.Context) ([]string, error) {
	// 阿里云 DashScope 支持 OpenAI 兼容模式
	// 尝试使用兼容模式端点获取模型列表
	compatibleURL := "https://dashscope.aliyuncs.com/compatible-mode/v1/models"
	
	// 如果用户自定义了 base_url，尝试用它
	if c.baseURL != "" && !strings.Contains(c.baseURL, "dashscope.aliyuncs.com/api") {
		compatibleURL = strings.TrimSuffix(c.baseURL, "/") + "/models"
	}

	req, err := http.NewRequestWithContext(ctx, "GET", compatibleURL, nil)
	if err != nil {
		return c.getDefaultModels(), nil
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return c.getDefaultModels(), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.getDefaultModels(), nil
	}

	var modelsResp QwenModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return c.getDefaultModels(), nil
	}

	if len(modelsResp.Data) == 0 {
		return c.getDefaultModels(), nil
	}

	models := make([]string, 0, len(modelsResp.Data))
	for _, m := range modelsResp.Data {
		models = append(models, m.ID)
	}
	return models, nil
}

// getDefaultModels 返回预定义的模型列表
func (c *QwenClient) getDefaultModels() []string {
	return []string{
		"qwen-max",
		"qwen-max-latest",
		"qwen-plus",
		"qwen-plus-latest",
		"qwen-turbo",
		"qwen-turbo-latest",
		"qwen-long",
		"qwen-vl-max",
		"qwen-vl-plus",
		"qwen-math-plus",
		"qwen-coder-plus",
	}
}
