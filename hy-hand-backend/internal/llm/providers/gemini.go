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

// GeminiClient Gemini 客户端
type GeminiClient struct {
	apiKey  string
	baseURL string
	model   string
	config  map[string]interface{}
	client  *http.Client
}

// NewGeminiClient 创建 Gemini 客户端
func NewGeminiClient(config llm.ClientConfig) (llm.Client, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta"
	}

	httpClient, err := llm.NewHTTPClient(config.ProxyURL, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client with proxy: %w", err)
	}

	return &GeminiClient{
		apiKey:  config.APIKey,
		baseURL: baseURL,
		model:   config.Model,
		config:  config.Options,
		client:  httpClient,
	}, nil
}

// getModel 获取模型名称
func (c *GeminiClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
}

// GeminiRequest Gemini API 请求
type GeminiRequest struct {
	Contents         []GeminiContent        `json:"contents"`
	GenerationConfig map[string]interface{} `json:"generationConfig,omitempty"`
}

// GeminiContent 内容
type GeminiContent struct {
	Role  string       `json:"role"`
	Parts []GeminiPart `json:"parts"`
}

// GeminiPart 内容部分
type GeminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *GeminiInlineData `json:"inline_data,omitempty"`
	FileData   *GeminiFileData   `json:"file_data,omitempty"`
}

type GeminiInlineData struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type GeminiFileData struct {
	MimeType string `json:"mime_type,omitempty"`
	FileURI  string `json:"file_uri"`
}

// GeminiResponse Gemini API 响应
type GeminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
			Role string `json:"role"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

// Chat 聊天
func (c *GeminiClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	// 转换消息格式
	var contents []GeminiContent
	for _, msg := range messages {
		role := msg.Role
		if role == "system" {
			// Gemini 不支持 system 角色，转换为 user
			role = "user"
		} else if role == "assistant" {
			role = "model"
		}
		contents = append(contents, GeminiContent{Role: role, Parts: buildGeminiParts(msg)})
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

	req := GeminiRequest{
		Contents: contents,
		GenerationConfig: map[string]interface{}{
			"temperature":     temperature,
			"maxOutputTokens": maxTokens,
		},
	}

	// 合并配置
	for k, v := range c.config {
		req.GenerationConfig[k] = v
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送请求
	model := c.getModel(options)
	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", c.baseURL, model, c.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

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
	var geminiResp GeminiResponse
	if err := json.Unmarshal(body, &geminiResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(geminiResp.Candidates) == 0 {
		return nil, fmt.Errorf("no candidates in response")
	}

	// 构建响应
	content := ""
	if len(geminiResp.Candidates[0].Content.Parts) > 0 {
		content = geminiResp.Candidates[0].Content.Parts[0].Text
	}

	// 计算成本
	cost := calculateGeminiCost(model, geminiResp.UsageMetadata.PromptTokenCount, geminiResp.UsageMetadata.CandidatesTokenCount)

	return &llm.Response{
		Message: llm.Message{
			Role:    "assistant",
			Content: content,
		},
		TokenUsage: llm.TokenUsage{
			PromptTokens:     geminiResp.UsageMetadata.PromptTokenCount,
			CompletionTokens: geminiResp.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      geminiResp.UsageMetadata.TotalTokenCount,
		},
		Cost: cost,
	}, nil
}

// StreamChat 流式聊天（暂不实现）
func (c *GeminiClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("streaming not implemented")
}

// GeminiModelsResponse 模型列表响应
type GeminiModelsResponse struct {
	Models []struct {
		Name                       string   `json:"name"`
		DisplayName                string   `json:"displayName"`
		SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
	} `json:"models"`
}

// GetModels 获取可用模型列表（调用 API）
func (c *GeminiClient) GetModels(ctx context.Context) ([]string, error) {
	url := fmt.Sprintf("%s/models?key=%s", c.baseURL, c.apiKey)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error: %s", string(body))
	}

	var modelsResp GeminiModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return nil, err
	}

	// 过滤出支持 generateContent 的模型
	models := make([]string, 0)
	for _, m := range modelsResp.Models {
		for _, method := range m.SupportedGenerationMethods {
			if method == "generateContent" {
				// 提取模型名（去掉 "models/" 前缀）
				name := m.Name
				if len(name) > 7 && name[:7] == "models/" {
					name = name[7:]
				}
				models = append(models, name)
				break
			}
		}
	}
	return models, nil
}

// GetProvider 获取提供商名称
func (c *GeminiClient) GetProvider() string {
	return "gemini"
}

// calculateGeminiCost 计算 Gemini 成本
func calculateGeminiCost(model string, inputTokens, outputTokens int) float64 {
	// Gemini 1.5 Pro 价格: $3.5/1M input, $10.5/1M output
	// Gemini 1.5 Flash 价格: $0.075/1M input, $0.30/1M output

	var inputPrice, outputPrice float64

	switch model {
	case "gemini-1.5-pro", "gemini-1.5-pro-latest":
		inputPrice = 3.5 / 1_000_000
		outputPrice = 10.5 / 1_000_000
	case "gemini-1.5-flash", "gemini-1.5-flash-latest":
		inputPrice = 0.075 / 1_000_000
		outputPrice = 0.30 / 1_000_000
	default:
		// 默认使用 Pro 价格
		inputPrice = 3.5 / 1_000_000
		outputPrice = 10.5 / 1_000_000
	}

	return float64(inputTokens)*inputPrice + float64(outputTokens)*outputPrice
}

func init() {
	llm.RegisterProvider("gemini", NewGeminiClient)
}

func buildGeminiParts(msg llm.Message) []GeminiPart {
	if len(msg.ContentParts) == 0 {
		return []GeminiPart{{Text: msg.Content}}
	}
	parts := make([]GeminiPart, 0, len(msg.ContentParts)+1)
	hasText := false
	for _, p := range msg.ContentParts {
		switch p.Type {
		case "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			hasText = true
			parts = append(parts, GeminiPart{Text: p.Text})
		case "image_url":
			if p.ImageURL == nil || strings.TrimSpace(p.ImageURL.URL) == "" {
				continue
			}
			mimeType, data, ok := parseDataURL(p.ImageURL.URL)
			if ok {
				parts = append(parts, GeminiPart{
					InlineData: &GeminiInlineData{
						MimeType: mimeType,
						Data:     data,
					},
				})
				continue
			}
			parts = append(parts, GeminiPart{
				FileData: &GeminiFileData{
					FileURI: p.ImageURL.URL,
				},
			})
		}
	}
	if strings.TrimSpace(msg.Content) != "" && !hasText {
		parts = append([]GeminiPart{{Text: msg.Content}}, parts...)
	}
	if len(parts) == 0 {
		return []GeminiPart{{Text: msg.Content}}
	}
	return parts
}

func parseDataURL(raw string) (string, string, bool) {
	if !strings.HasPrefix(raw, "data:") {
		return "", "", false
	}
	commaIdx := strings.Index(raw, ",")
	if commaIdx <= 5 {
		return "", "", false
	}
	meta := raw[5:commaIdx]
	data := raw[commaIdx+1:]
	parts := strings.Split(meta, ";")
	if len(parts) < 2 || parts[len(parts)-1] != "base64" || data == "" {
		return "", "", false
	}
	return parts[0], data, true
}
