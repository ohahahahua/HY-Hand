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
	"time"

	"github.com/hy-hand/backend/internal/llm"
)

// QwenClient 通义千问客户端
type QwenClient struct {
	apiKey  string
	baseURL string
	model   string
	config  map[string]interface{}
	client  *http.Client
}

// NewQwenClient 创建通义千问客户端
func NewQwenClient(config llm.ClientConfig) (llm.Client, error) {
	// 调试日志：打印客户端创建参数
	maskedKey := config.APIKey
	if len(maskedKey) > 8 {
		maskedKey = maskedKey[:4] + "****" + maskedKey[len(maskedKey)-4:]
	}
	log.Printf("[NewQwenClient] Provider: %s, Model: %s, BaseURL: %q, ProxyURL: %q, APIKey(masked): %s (len=%d)",
		config.Provider, config.Model, config.BaseURL, config.ProxyURL, maskedKey, len(config.APIKey))

	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://dashscope.aliyuncs.com/api/v1"
	}

	// Qwen3 使用 OpenAI 兼容模式以获得稳定的 tool_calls 行为
	if isQwen3Model(config.Model) {
		compatibleURL := "https://dashscope.aliyuncs.com/compatible-mode/v1"
		// 仅在未显式指定非默认 base_url 时自动切换
		if config.BaseURL == "" || strings.Contains(baseURL, "dashscope.aliyuncs.com/api/v1") {
			compatConfig := config
			compatConfig.Provider = "custom"
			compatConfig.BaseURL = compatibleURL
			return NewOpenAIClient(compatConfig)
		}
	}
	httpClient, err := llm.NewHTTPClient(config.ProxyURL, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client with proxy: %w", err)
	}

	return &QwenClient{
		apiKey:  config.APIKey,
		baseURL: baseURL,
		model:   config.Model,
		config:  config.Options,
		client:  httpClient,
	}, nil
}

func isQwen3Model(model string) bool {
	if model == "" {
		return false
	}
	m := strings.ToLower(model)
	return strings.HasPrefix(m, "qwen3") || strings.HasPrefix(m, "qwen-3")
}

// getModel 获取模型名称
func (c *QwenClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
}

// QwenRequest 通义千问 API 请求
type QwenRequest struct {
	Model      string        `json:"model"`
	Input      QwenInput     `json:"input"`
	Parameters QwenParameters `json:"parameters,omitempty"`
}

// QwenInput 输入
type QwenInput struct {
	Messages []QwenMessage `json:"messages"`
}

// QwenMessage 消息
type QwenMessage struct {
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	ToolCalls  []QwenToolCall  `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Name       string          `json:"name,omitempty"`
}

// QwenToolCall 工具调用
type QwenToolCall struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// QwenTool 工具定义
type QwenTool struct {
	Type     string       `json:"type"`
	Function QwenFunction `json:"function"`
}

// QwenFunction 函数定义
type QwenFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// QwenParameters 参数
type QwenParameters struct {
	Temperature  float64 `json:"temperature,omitempty"`
	MaxTokens    int     `json:"max_tokens,omitempty"`
	ResultFormat string  `json:"result_format,omitempty"`
	EnableSearch bool    `json:"enable_search,omitempty"`
}

// QwenResponse 通义千问 API 响应
type QwenResponse struct {
	Output struct {
		Text         string `json:"text"`
		FinishReason string `json:"finish_reason"`
		Choices      []struct {
			Message struct {
				Role      string         `json:"role"`
				Content   string         `json:"content"`
				ToolCalls []QwenToolCall `json:"tool_calls,omitempty"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	} `json:"output"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
	RequestID string `json:"request_id"`
}

// Chat 聊天
func (c *QwenClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	// 转换消息格式
	var qwenMessages []QwenMessage
	for _, msg := range messages {
		qwenMessages = append(qwenMessages, QwenMessage{
			Role:    msg.Role,
			Content: msg.Content,
		})
	}

	// 构建请求
	temperature := 0.7
	if options.Temperature > 0 {
		temperature = options.Temperature
	}
	maxTokens := 2048
	if options.MaxTokens > 0 {
		maxTokens = options.MaxTokens
	}
	
	req := QwenRequest{
		Model: c.getModel(options),
		Input: QwenInput{
			Messages: qwenMessages,
		},
		Parameters: QwenParameters{
			Temperature:  temperature,
			MaxTokens:    maxTokens,
			ResultFormat: "message",
		},
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送请求
	url := fmt.Sprintf("%s/services/aigc/text-generation/generation", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(reqBody))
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
	log.Printf("[Qwen Chat] URL: %s", url)
	log.Printf("[Qwen Chat] Model: %s, BaseURL: %s", c.model, c.baseURL)
	log.Printf("[Qwen Chat] API Key (masked): %s (len=%d)", maskedKey, len(c.apiKey))

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	log.Printf("[Qwen Chat] Response status: %d", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		log.Printf("[Qwen Chat] Response body: %s", string(body))
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var qwenResp QwenResponse
	if err := json.Unmarshal(body, &qwenResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// 构建响应
	content := ""
	if len(qwenResp.Output.Choices) > 0 {
		content = qwenResp.Output.Choices[0].Message.Content
	} else {
		content = qwenResp.Output.Text
	}

	// 计算成本（通义千问价格）
	cost := calculateQwenCost(options.Model, qwenResp.Usage.InputTokens, qwenResp.Usage.OutputTokens)

	return &llm.Response{
		Message: llm.Message{
			Role:    "assistant",
			Content: content,
		},
		TokenUsage: llm.TokenUsage{
			PromptTokens:     qwenResp.Usage.InputTokens,
			CompletionTokens: qwenResp.Usage.OutputTokens,
			TotalTokens:      qwenResp.Usage.TotalTokens,
		},
		Cost: cost,
	}, nil
}

// GetProvider 获取提供商名称
func (c *QwenClient) GetProvider() string {
	return "qwen"
}

// calculateQwenCost 计算通义千问成本
func calculateQwenCost(model string, inputTokens, outputTokens int) float64 {
	// Qwen-Max 价格: ¥0.04/1k tokens
	// Qwen-Plus 价格: ¥0.008/1k tokens
	// Qwen-Turbo 价格: ¥0.002/1k tokens
	
	var pricePerK float64
	
	switch model {
	case "qwen-max", "qwen-max-0428", "qwen-max-0403", "qwen-max-0107":
		pricePerK = 0.04
	case "qwen-plus", "qwen-plus-0806", "qwen-plus-0723":
		pricePerK = 0.008
	case "qwen-turbo", "qwen-turbo-0624":
		pricePerK = 0.002
	case "qwen-long":
		pricePerK = 0.0005
	default:
		// 默认使用 Plus 价格
		pricePerK = 0.008
	}
	
	totalTokens := inputTokens + outputTokens
	// 转换人民币到美元（假设汇率 1:7）
	return float64(totalTokens) / 1000 * pricePerK / 7
}

func init() {
	llm.RegisterProvider("qwen", NewQwenClient)
}
