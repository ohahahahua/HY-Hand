package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hy-hand/backend/internal/llm"
	"google.golang.org/genai"
)

// geminiDebug 是否输出 Gemini 详细调试日志（GEMINI_DEBUG=1 时开启）
func geminiDebug() bool { return os.Getenv("GEMINI_DEBUG") == "1" }

// GeminiClient Gemini 客户端（基于官方 SDK google.golang.org/genai）
type GeminiClient struct {
	genaiClient *genai.Client
	httpClient  *http.Client
	model       string
	baseURL     string
	apiKey      string
	config      map[string]interface{}
}

// NewGeminiClient 创建 Gemini 客户端
func NewGeminiClient(config llm.ClientConfig) (llm.Client, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}
	// 若用户配置了 /v1beta 后缀，SDK 的 APIVersion 会处理，此处保留完整 base 供 HTTPOptions 使用
	if strings.HasSuffix(baseURL, "/v1beta") {
		baseURL = strings.TrimSuffix(baseURL, "/v1beta")
	}

	httpClient, err := llm.NewHTTPClient(config.ProxyURL, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client with proxy: %w", err)
	}

	cc := &genai.ClientConfig{
		APIKey:     config.APIKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: httpClient,
		HTTPOptions: genai.HTTPOptions{
			BaseURL: baseURL,
		},
	}

	client, err := genai.NewClient(context.Background(), cc)
	if err != nil {
		return nil, fmt.Errorf("failed to create genai client: %w", err)
	}

	return &GeminiClient{
		genaiClient: client,
		httpClient:  httpClient,
		model:       config.Model,
		baseURL:     baseURL,
		apiKey:      config.APIKey,
		config:      config.Options,
	}, nil
}

// getModel 获取模型名称
func (c *GeminiClient) getModel(options *llm.Options) string {
	if options != nil && options.Model != "" {
		return options.Model
	}
	return c.model
}

// parseDataURL 解析 data:image/xxx;base64,XXX 格式
func parseDataURL(url string) (mimeType string, data []byte) {
	const prefix = "data:"
	const base64Prefix = ";base64,"
	if !strings.HasPrefix(url, prefix) {
		return "", nil
	}
	url = url[len(prefix):]
	idx := strings.Index(url, base64Prefix)
	if idx < 0 {
		return "", nil
	}
	mimeType = strings.TrimSpace(url[:idx])
	if mimeType == "" {
		mimeType = "image/png"
	}
	b64 := url[idx+len(base64Prefix):]
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", nil
	}
	return mimeType, decoded
}

// buildGenaiParts 从 Message 构建 genai Part（支持多模态）
func buildGenaiParts(msg llm.Message) []*genai.Part {
	if len(msg.ContentParts) > 0 {
		parts := make([]*genai.Part, 0, len(msg.ContentParts))
		for _, p := range msg.ContentParts {
			if p.Type == "text" && p.Text != "" {
				parts = append(parts, &genai.Part{Text: p.Text})
			} else if (p.Type == "image_url" && p.ImageURL != "") || (p.Type == "video_url" && p.VideoURL != "") {
				url := p.ImageURL
				if url == "" {
					url = p.VideoURL
				}
				mime, data := parseDataURL(url)
				if mime != "" && len(data) > 0 {
					parts = append(parts, &genai.Part{
						InlineData: &genai.Blob{MIMEType: mime, Data: data},
					})
				}
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	if msg.Content != "" {
		return []*genai.Part{{Text: msg.Content}}
	}
	return []*genai.Part{{Text: ""}}
}

// buildGenaiContentsFromMessages 将 llm.Message 转为 genai Content 列表 + systemInstruction
func buildGenaiContentsFromMessages(messages []llm.Message) ([]*genai.Content, *genai.Content) {
	var systemInstruction *genai.Content
	var contents []*genai.Content

	for i := 0; i < len(messages); i++ {
		msg := messages[i]
		switch msg.Role {
		case "system":
			if strings.TrimSpace(msg.Content) != "" {
				systemInstruction = &genai.Content{
					Role:  genai.RoleUser,
					Parts: []*genai.Part{{Text: msg.Content}},
				}
			}
		case "user":
			contents = append(contents, &genai.Content{
				Role:  genai.RoleUser,
				Parts: buildGenaiParts(msg),
			})
		case "assistant":
			if len(msg.ToolCalls) > 0 {
				parts := make([]*genai.Part, 0, len(msg.ToolCalls))
				for _, tc := range msg.ToolCalls {
					var args map[string]interface{}
					_ = json.Unmarshal([]byte(tc.Arguments), &args)
					if args == nil {
						args = make(map[string]interface{})
					}
					part := &genai.Part{
						FunctionCall: &genai.FunctionCall{
							Name: tc.Name,
							Args: args,
							ID:   tc.ID,
						},
					}
					if len(tc.ThoughtSignature) > 0 {
						part.ThoughtSignature = tc.ThoughtSignature
					}
					parts = append(parts, part)
				}
				contents = append(contents, &genai.Content{
					Role:  genai.RoleModel,
					Parts: parts,
				})
				var frParts []*genai.Part
				for j := i + 1; j < len(messages) && messages[j].Role == "tool"; j++ {
					var resp map[string]interface{}
					_ = json.Unmarshal([]byte(messages[j].Content), &resp)
					if resp == nil {
						resp = map[string]interface{}{"result": messages[j].Content}
					}
					frParts = append(frParts, &genai.Part{
						FunctionResponse: &genai.FunctionResponse{
							Name:     messages[j].Name,
							Response: resp,
							ID:       messages[j].ToolCallID,
						},
					})
					i = j
				}
				if len(frParts) > 0 {
					contents = append(contents, &genai.Content{
						Role:  genai.RoleUser,
						Parts: frParts,
					})
				}
			} else {
				text := msg.Content
				if text == "" {
					text = " "
				}
				contents = append(contents, &genai.Content{
					Role:  genai.RoleModel,
					Parts: []*genai.Part{{Text: text}},
				})
			}
		case "tool":
			// 已在 assistant+tool 分支处理
		}
	}
	return contents, systemInstruction
}

// buildGenaiConfig 构建 GenerateContentConfig
func (c *GeminiClient) buildGenaiConfig(systemInstruction *genai.Content, tools []llm.Tool, options *llm.Options, model string) *genai.GenerateContentConfig {
	temperature := float32(0.7)
	maxTokens := int32(2048)
	modelLower := strings.ToLower(model)
	isThinkingModel := strings.Contains(modelLower, "gemini-3") || strings.Contains(modelLower, "gemini-2.5")

	if options != nil {
		if options.Temperature > 0 {
			temperature = float32(options.Temperature)
		}
		if options.MaxTokens > 0 {
			maxTokens = int32(options.MaxTokens)
		}
	}
	// 思考模型：thought tokens 计入输出限额，默认提高至 8192 避免思考后无余额生成结论
	if isThinkingModel && (options == nil || options.MaxTokens == 0) {
		maxTokens = 8192
	}

	cfg := &genai.GenerateContentConfig{
		SystemInstruction: systemInstruction,
		Temperature:      genai.Ptr(temperature),
		MaxOutputTokens: maxTokens,
	}

	// Gemini 3/2.5 思考模型
	if isThinkingModel {
		tc := &genai.ThinkingConfig{}
		if options == nil || options.EnableThinking == nil || *options.EnableThinking {
			tc.IncludeThoughts = true
		}
		if strings.Contains(modelLower, "gemini-3") {
			level := genai.ThinkingLevelHigh
			if options != nil && options.EnableThinking != nil && !*options.EnableThinking {
				level = genai.ThinkingLevelLow
			}
			tc.ThinkingLevel = level
		} else {
			budget := int32(2048)
			if options != nil && options.EnableThinking != nil && !*options.EnableThinking {
				budget = 0
			}
			tc.ThinkingBudget = &budget
		}
		cfg.ThinkingConfig = tc
	}

	// 工具声明（Gemini 要求 name 以字母/下划线开头，仅含 a-zA-Z0-9_.:-，最长 64）
	if len(tools) > 0 {
		decls := make([]*genai.FunctionDeclaration, 0, len(tools))
		for i, t := range tools {
			params := t.Parameters
			if params == nil {
				params = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
			}
			if geminiDebug() {
				log.Printf("[Gemini] tool[%d] name=%q (len=%d)", i, t.Name, len(t.Name))
			}
			decls = append(decls, &genai.FunctionDeclaration{
				Name:                 t.Name,
				Description:          t.Description,
				ParametersJsonSchema: params,
			})
		}
		cfg.Tools = []*genai.Tool{{FunctionDeclarations: decls}}
	}

	// 合并自定义配置
	for k, v := range c.config {
		switch k {
		case "temperature":
			if f, ok := toFloat32(v); ok {
				cfg.Temperature = genai.Ptr(f)
			}
		case "maxOutputTokens":
			if i, ok := toInt32(v); ok {
				cfg.MaxOutputTokens = i
			}
		}
	}

	return cfg
}

func toFloat32(v interface{}) (float32, bool) {
	switch x := v.(type) {
	case float64:
		return float32(x), true
	case float32:
		return x, true
	case int:
		return float32(x), true
	case int32:
		return float32(x), true
	default:
		return 0, false
	}
}

func toInt32(v interface{}) (int32, bool) {
	switch x := v.(type) {
	case float64:
		return int32(x), true
	case int:
		return int32(x), true
	case int32:
		return x, true
	default:
		return 0, false
	}
}

// genaiResponseToLLM 将 genai.GenerateContentResponse 转为 llm.Response
func genaiResponseToLLM(resp *genai.GenerateContentResponse, model string) *llm.Response {
	content := ""
	var toolCalls []llm.ToolCall

	if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
		if geminiDebug() {
			log.Printf("[Gemini] PromptFeedback.BlockReason=%s", resp.PromptFeedback.BlockReason)
		}
	}

	if len(resp.Candidates) > 0 && resp.Candidates[0].Content != nil {
		var lastThoughtSig []byte
		for _, p := range resp.Candidates[0].Content.Parts {
			if geminiDebug() && (p.Text != "" || p.Thought || p.FunctionCall != nil) {
				log.Printf("[Gemini] Part: thought=%v text_len=%d funcCall=%v", p.Thought, len(p.Text), p.FunctionCall != nil)
			}
			if p.Thought && len(p.ThoughtSignature) > 0 {
				lastThoughtSig = p.ThoughtSignature
			}
			if p.Text != "" && !p.Thought {
				content += p.Text
			}
			if p.FunctionCall != nil {
				argsBytes, _ := json.Marshal(p.FunctionCall.Args)
				id := p.FunctionCall.ID
				if id == "" {
					id = fmt.Sprintf("call_%s_%d", p.FunctionCall.Name, len(toolCalls))
				}
				sig := p.ThoughtSignature
				if len(sig) == 0 && len(lastThoughtSig) > 0 {
					sig = lastThoughtSig
				}
				toolCalls = append(toolCalls, llm.ToolCall{
					ID:               id,
					Name:             p.FunctionCall.Name,
					Arguments:        string(argsBytes),
					ThoughtSignature: sig,
				})
			}
		}
	}
	if content == "" {
		content = resp.Text()
		if geminiDebug() {
			log.Printf("[Gemini] genaiResponseToLLM: content empty from Parts, resp.Text()=%q", content)
		}
	}

	promptTok, outputTok := 0, 0
	if resp.UsageMetadata != nil {
		promptTok = int(resp.UsageMetadata.PromptTokenCount)
		outputTok = int(resp.UsageMetadata.CandidatesTokenCount)
	}
	cost := calculateGeminiCost(model, promptTok, outputTok)

	return &llm.Response{
		Message:    llm.Message{Role: "assistant", Content: content, ToolCalls: toolCalls},
		ToolCalls:  toolCalls,
		TokenUsage: llm.TokenUsage{PromptTokens: promptTok, CompletionTokens: outputTok, TotalTokens: promptTok + outputTok},
		Cost:       cost,
	}
}

// Chat 聊天
func (c *GeminiClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	var contents []*genai.Content
	for _, msg := range messages {
		role := msg.Role
		if role == "system" {
			role = "user"
		} else if role == "assistant" {
			role = "model"
		}
		parts := buildGenaiParts(msg)
		contents = append(contents, &genai.Content{
			Role:  role,
			Parts: parts,
		})
	}

	model := c.getModel(options)
	cfg := c.buildGenaiConfig(nil, nil, options, model)

	resp, err := c.genaiClient.Models.GenerateContent(ctx, model, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini generate: %w", err)
	}

	return genaiResponseToLLM(resp, model), nil
}

// StreamChat 流式聊天（通过 ChatWithToolsStream 实现）
func (c *GeminiClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("use ChatWithToolsStream for streaming")
}

// SupportsTools 是否支持工具调用
func (c *GeminiClient) SupportsTools() bool {
	return true
}

// ChatWithTools 带工具的聊天（非流式）
func (c *GeminiClient) ChatWithTools(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options) (*llm.Response, error) {
	contents, systemInstruction := buildGenaiContentsFromMessages(messages)
	model := c.getModel(options)
	cfg := c.buildGenaiConfig(systemInstruction, tools, options, model)

	resp, err := c.genaiClient.Models.GenerateContent(ctx, model, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini generate: %w", err)
	}

	return genaiResponseToLLM(resp, model), nil
}

// ChatWithToolsStream 流式带工具聊天（使用官方 SDK GenerateContentStream）
func (c *GeminiClient) ChatWithToolsStream(ctx context.Context, messages []llm.Message, tools []llm.Tool, options *llm.Options, callbacks *llm.StreamCallbacks) (*llm.Response, error) {
	contents, systemInstruction := buildGenaiContentsFromMessages(messages)
	model := c.getModel(options)
	cfg := c.buildGenaiConfig(systemInstruction, tools, options, model)

	var contentBuilder strings.Builder
	var toolCallMap map[int]*genaiStreamToolCall
	var lastUsage *genai.GenerateContentResponseUsageMetadata
	chunkCount := 0
	var chunkStats []string    // 用于空输出时诊断
	var lastThoughtSig []byte // 跨 chunk 保留，供后续 FunctionCall Part 使用
	var hadThought bool
	var emittedThinkingDone bool

	emitThinkingDoneIfNeeded := func() {
		if emittedThinkingDone || !hadThought {
			return
		}
		emittedThinkingDone = true
		if callbacks != nil && callbacks.OnThinkingDone != nil {
			callbacks.OnThinkingDone()
		}
	}

	for resp, err := range c.genaiClient.Models.GenerateContentStream(ctx, model, contents, cfg) {
		if err != nil {
			return nil, fmt.Errorf("gemini stream: %w", err)
		}

		chunkCount++
		if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
			log.Printf("[Gemini Stream] chunk#%d PromptFeedback.BlockReason=%s", chunkCount, resp.PromptFeedback.BlockReason)
		}

		if resp.UsageMetadata != nil {
			lastUsage = resp.UsageMetadata
		}

		if len(resp.Candidates) == 0 {
			if chunkCount <= 10 {
				chunkStats = append(chunkStats, fmt.Sprintf("#%d:no_candidates", chunkCount))
			}
			if geminiDebug() && chunkCount <= 3 {
				log.Printf("[Gemini Stream] chunk#%d: no candidates", chunkCount)
			}
			continue
		}

		cand := resp.Candidates[0]
		if cand.Content == nil {
			if chunkCount <= 10 {
				chunkStats = append(chunkStats, fmt.Sprintf("#%d:content_nil", chunkCount))
			}
			if geminiDebug() && chunkCount <= 3 {
				log.Printf("[Gemini Stream] chunk#%d: cand.Content=nil", chunkCount)
			}
			continue
		}

		parts := cand.Content.Parts
		if geminiDebug() && chunkCount <= 5 {
			log.Printf("[Gemini Stream] chunk#%d: parts=%d", chunkCount, len(parts))
		}

		// 统计本 chunk 的 part 类型，空输出时用于诊断
		var withText, withThought, withFunc int
		for _, p := range parts {
			if p.Text != "" {
				if p.Thought {
					withThought++
				} else {
					withText++
				}
			}
			if p.FunctionCall != nil {
				withFunc++
			}
		}
		if chunkCount <= 10 {
			chunkStats = append(chunkStats, fmt.Sprintf("#%d:p=%d,t=%d,th=%d,f=%d", chunkCount, len(parts), withText, withThought, withFunc))
		}

		for _, p := range parts {
			if p.Thought {
				if len(p.ThoughtSignature) > 0 {
					lastThoughtSig = p.ThoughtSignature
				}
				if p.Text != "" {
					hadThought = true
					if callbacks != nil && callbacks.OnThinking != nil {
						callbacks.OnThinking(p.Text)
					}
				}
				continue
			}
			if p.Text != "" {
				emitThinkingDoneIfNeeded()
				contentBuilder.WriteString(p.Text)
				if callbacks != nil && callbacks.OnToken != nil {
					callbacks.OnToken(p.Text)
				}
			}
			if p.FunctionCall != nil {
				emitThinkingDoneIfNeeded()
				if toolCallMap == nil {
					toolCallMap = make(map[int]*genaiStreamToolCall)
				}
				idx := len(toolCallMap)
				id := p.FunctionCall.ID
				if id == "" {
					id = fmt.Sprintf("call_%s_%d", p.FunctionCall.Name, idx)
				}
				sig := p.ThoughtSignature
				if len(sig) == 0 && len(lastThoughtSig) > 0 {
					sig = lastThoughtSig
				}
				tc := &genaiStreamToolCall{
					ID:               id,
					Name:             p.FunctionCall.Name,
					Args:             p.FunctionCall.Args,
					ThoughtSignature: sig,
				}
				toolCallMap[idx] = tc
				if callbacks != nil && callbacks.OnToolCallStart != nil {
					argsBytes, _ := json.Marshal(tc.Args)
					callbacks.OnToolCallStart(llm.ToolCall{
						ID:        tc.ID,
						Name:      tc.Name,
						Arguments: string(argsBytes),
					})
				}
			}
		}
	}

	// 诊断：流式接收完成时机
	if toolCallMap != nil && len(toolCallMap) > 0 {
		log.Printf("[Gemini Stream] 流式接收完成 tool_calls=%d", len(toolCallMap))
	}

	// 空输出时打印 chunk 统计，便于排查
	if contentBuilder.Len() == 0 && chunkCount > 0 {
		log.Printf("[Gemini Stream] WARN: empty output - chunks=%d, model=%s", chunkCount, model)
		if len(chunkStats) > 0 {
			log.Printf("[Gemini Stream] chunk stats (p=parts,t=text,th=thought,f=func): %s", strings.Join(chunkStats, " "))
		}
	} else if geminiDebug() {
		log.Printf("[Gemini Stream] done: chunks=%d content_len=%d", chunkCount, contentBuilder.Len())
	}

	var toolCalls []llm.ToolCall
	for i := 0; toolCallMap != nil && i < len(toolCallMap); i++ {
		if tc, ok := toolCallMap[i]; ok {
			argsBytes, _ := json.Marshal(tc.Args)
			toolCalls = append(toolCalls, llm.ToolCall{
				ID:               tc.ID,
				Name:             tc.Name,
				Arguments:        string(argsBytes),
				ThoughtSignature: tc.ThoughtSignature,
			})
		}
	}

	promptTok, outputTok := 0, 0
	if lastUsage != nil {
		promptTok = int(lastUsage.PromptTokenCount)
		outputTok = int(lastUsage.CandidatesTokenCount)
	}
	cost := calculateGeminiCost(model, promptTok, outputTok)

	return &llm.Response{
		Message:    llm.Message{Role: "assistant", Content: contentBuilder.String(), ToolCalls: toolCalls},
		ToolCalls:  toolCalls,
		TokenUsage: llm.TokenUsage{PromptTokens: promptTok, CompletionTokens: outputTok},
		Cost:       cost,
	}, nil
}

type genaiStreamToolCall struct {
	ID               string
	Name             string
	Args             map[string]interface{}
	ThoughtSignature []byte
}

// GeminiModelsResponse 模型列表响应
type GeminiModelsResponse struct {
	Models []struct {
		Name                       string   `json:"name"`
		DisplayName                string   `json:"displayName"`
		SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
	} `json:"models"`
}

// GetModels 获取可用模型列表
func (c *GeminiClient) GetModels(ctx context.Context) ([]string, error) {
	url := fmt.Sprintf("%s/v1beta/models?key=%s", c.baseURL, c.apiKey)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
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

	models := make([]string, 0)
	for _, m := range modelsResp.Models {
		for _, method := range m.SupportedGenerationMethods {
			if method == "generateContent" {
				name := m.Name
				if strings.HasPrefix(name, "models/") {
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
	var inputPrice, outputPrice float64
	switch model {
	case "gemini-1.5-pro", "gemini-1.5-pro-latest":
		inputPrice = 3.5 / 1_000_000
		outputPrice = 10.5 / 1_000_000
	case "gemini-1.5-flash", "gemini-1.5-flash-latest":
		inputPrice = 0.075 / 1_000_000
		outputPrice = 0.30 / 1_000_000
	default:
		inputPrice = 3.5 / 1_000_000
		outputPrice = 10.5 / 1_000_000
	}
	return float64(inputTokens)*inputPrice + float64(outputTokens)*outputPrice
}

func init() {
	llm.RegisterProvider("gemini", NewGeminiClient)
}
