package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hy-hand/backend/internal/llm"
)

// AnthropicClient Anthropic (Claude) 客户端
type AnthropicClient struct {
	apiKey  string
	baseURL string
	model   string
	config  map[string]interface{}
	client  *http.Client
}

// NewAnthropicClient 创建 Anthropic 客户端
func NewAnthropicClient(config llm.ClientConfig) (llm.Client, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.anthropic.com/v1"
	}

	httpClient, err := llm.NewHTTPClient(config.ProxyURL, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client with proxy: %w", err)
	}

	return &AnthropicClient{
		apiKey:  config.APIKey,
		baseURL: baseURL,
		model:   config.Model,
		config:  config.Options,
		client:  httpClient,
	}, nil
}

// getModel 获取模型名称
func (c *AnthropicClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
}

// AnthropicRequest Anthropic API 请求
type AnthropicRequest struct {
	Model       string             `json:"model"`
	Messages    []AnthropicMessage `json:"messages"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature float64            `json:"temperature,omitempty"`
	System      string             `json:"system,omitempty"`
}

// AnthropicMessage 消息
type AnthropicMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

// AnthropicResponse Anthropic API 响应
type AnthropicResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Chat 聊天
func (c *AnthropicClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	// 提取 system 消息
	var systemMsg string
	var anthropicMessages []AnthropicMessage

	for _, msg := range messages {
		if msg.Role == "system" {
			systemMsg = msg.Content
		} else {
			anthropicMessages = append(anthropicMessages, AnthropicMessage{
				Role:    msg.Role,
				Content: buildAnthropicContent(msg),
			})
		}
	}

	// 构建请求
	maxTokens := 2048
	if options.MaxTokens > 0 {
		maxTokens = options.MaxTokens
	}

	req := AnthropicRequest{
		Model:     c.getModel(options),
		Messages:  anthropicMessages,
		MaxTokens: maxTokens,
		System:    systemMsg,
	}

	if options.Temperature > 0 {
		req.Temperature = options.Temperature
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送请求
	url := fmt.Sprintf("%s/messages", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var anthropicResp AnthropicResponse
	if err := json.Unmarshal(body, &anthropicResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// 构建响应
	content := ""
	if len(anthropicResp.Content) > 0 {
		content = anthropicResp.Content[0].Text
	}

	// 计算成本（Claude 3.5 Sonnet 价格）
	cost := calculateAnthropicCost(options.Model, anthropicResp.Usage.InputTokens, anthropicResp.Usage.OutputTokens)

	return &llm.Response{
		Message: llm.Message{
			Role:    "assistant",
			Content: content,
		},
		TokenUsage: llm.TokenUsage{
			PromptTokens:     anthropicResp.Usage.InputTokens,
			CompletionTokens: anthropicResp.Usage.OutputTokens,
			TotalTokens:      anthropicResp.Usage.InputTokens + anthropicResp.Usage.OutputTokens,
		},
		Cost: cost,
	}, nil
}

// GetProvider 获取提供商名称
func (c *AnthropicClient) GetProvider() string {
	return "anthropic"
}

// calculateAnthropicCost 计算 Anthropic 成本
func calculateAnthropicCost(model string, inputTokens, outputTokens int) float64 {
	// Claude 3.5 Sonnet 价格: $3/1M input, $15/1M output
	// Claude 3 Opus 价格: $15/1M input, $75/1M output
	// Claude 3 Haiku 价格: $0.25/1M input, $1.25/1M output

	var inputPrice, outputPrice float64

	switch model {
	case "claude-3-5-sonnet-20241022", "claude-3-5-sonnet-latest":
		inputPrice = 3.0 / 1_000_000
		outputPrice = 15.0 / 1_000_000
	case "claude-3-opus-20240229", "claude-3-opus-latest":
		inputPrice = 15.0 / 1_000_000
		outputPrice = 75.0 / 1_000_000
	case "claude-3-haiku-20240307", "claude-3-haiku-latest":
		inputPrice = 0.25 / 1_000_000
		outputPrice = 1.25 / 1_000_000
	default:
		// 默认使用 Sonnet 价格
		inputPrice = 3.0 / 1_000_000
		outputPrice = 15.0 / 1_000_000
	}

	return float64(inputTokens)*inputPrice + float64(outputTokens)*outputPrice
}

func init() {
	llm.RegisterProvider("anthropic", NewAnthropicClient)
}

func buildAnthropicContent(msg llm.Message) interface{} {
	if len(msg.ContentParts) == 0 {
		return msg.Content
	}
	blocks := make([]map[string]interface{}, 0, len(msg.ContentParts)+1)
	hasText := false
	for _, part := range msg.ContentParts {
		switch part.Type {
		case "text":
			if strings.TrimSpace(part.Text) == "" {
				continue
			}
			hasText = true
			blocks = append(blocks, map[string]interface{}{
				"type": "text",
				"text": part.Text,
			})
		case "image_url":
			if part.ImageURL == nil || strings.TrimSpace(part.ImageURL.URL) == "" {
				continue
			}
			mimeType, data, ok := parseDataURL(part.ImageURL.URL)
			if ok {
				blocks = append(blocks, map[string]interface{}{
					"type": "image",
					"source": map[string]interface{}{
						"type":       "base64",
						"media_type": mimeType,
						"data":       data,
					},
				})
				continue
			}
			blocks = append(blocks, map[string]interface{}{
				"type": "text",
				"text": fmt.Sprintf("Image URL: %s", part.ImageURL.URL),
			})
		}
	}
	if strings.TrimSpace(msg.Content) != "" && !hasText {
		blocks = append([]map[string]interface{}{
			{
				"type": "text",
				"text": msg.Content,
			},
		}, blocks...)
	}
	if len(blocks) == 0 {
		return msg.Content
	}
	return blocks
}
