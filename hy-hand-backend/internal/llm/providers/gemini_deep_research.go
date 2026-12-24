package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hy-hand/backend/internal/llm"
)

// DeepResearchClient Gemini Deep Research 客户端
type DeepResearchClient struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewDeepResearchClient 创建 Deep Research 客户端
func NewDeepResearchClient(apiKey string) *DeepResearchClient {
	baseURL := "https://generativelanguage.googleapis.com/v1beta"
	
	// 支持 Mock 模式
	// 方式1: GEMINI_MOCK_ENABLED=true 自动使用默认 Mock 地址
	// 方式2: 直接设置 GEMINI_MOCK_URL 指定 Mock 服务地址
	if os.Getenv("GEMINI_MOCK_ENABLED") == "true" {
		mockURL := os.Getenv("GEMINI_MOCK_URL")
		if mockURL == "" {
			mockURL = "http://localhost:8090/v1beta"
		}
		baseURL = mockURL
	} else if mockURL := os.Getenv("GEMINI_MOCK_URL"); mockURL != "" {
		baseURL = mockURL
	}
	
	return &DeepResearchClient{
		apiKey:  apiKey,
		baseURL: baseURL,
		client:  &http.Client{Timeout: 120 * time.Second},
	}
}

// ===== 请求/响应结构体 =====

// InteractionRequest Interactions API 请求
type InteractionRequest struct {
	Input       string            `json:"input"`
	Agent       string            `json:"agent"`
	Background  bool              `json:"background"`
	Stream      bool              `json:"stream,omitempty"`
	AgentConfig *AgentConfig      `json:"agent_config,omitempty"`
	Tools       []InteractionTool `json:"tools,omitempty"`
}

// AgentConfig Agent 配置
type AgentConfig struct {
	Type              string `json:"type"`
	ThinkingSummaries string `json:"thinking_summaries,omitempty"`
}

// InteractionTool 工具配置
type InteractionTool struct {
	Type                 string   `json:"type"`
	FileSearchStoreNames []string `json:"file_search_store_names,omitempty"`
}

// InteractionResponse Interactions API 响应
type InteractionResponse struct {
	ID          string             `json:"id"`
	Status      string             `json:"status"` // "in_progress", "completed", "failed"
	CreatedAt   string             `json:"created_at,omitempty"`
	CompletedAt string             `json:"completed_at,omitempty"`
	FailedAt    string             `json:"failed_at,omitempty"`
	Outputs     []InteractionOutput `json:"outputs,omitempty"`
	Error       *InteractionError   `json:"error,omitempty"`
	Usage       *InteractionUsage   `json:"usage,omitempty"`
}

// InteractionOutput 输出内容
type InteractionOutput struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// InteractionError 错误信息
type InteractionError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// InteractionUsage 使用量统计
type InteractionUsage struct {
	InputTokens       int `json:"input_tokens"`
	OutputTokens      int `json:"output_tokens"`
	CachedInputTokens int `json:"cached_input_tokens"`
	SearchQueries     int `json:"search_queries"`
	URLsRead          int `json:"urls_read"`
}

// ===== Deep Research 特有结构体 =====

// ResearchTask 研究任务
type ResearchTask struct {
	ID               string              `json:"id"`
	Status           string              `json:"status"`
	Progress         *ResearchProgress   `json:"progress,omitempty"`
	ThinkingSummaries []ThinkingSummary  `json:"thinking_summaries,omitempty"`
	Report           string              `json:"report,omitempty"`
	Citations        []Citation          `json:"citations,omitempty"`
	Usage            *InteractionUsage   `json:"usage,omitempty"`
	Error            *InteractionError   `json:"error,omitempty"`
	CreatedAt        string              `json:"created_at"`
	CompletedAt      string              `json:"completed_at,omitempty"`
	DurationSeconds  int                 `json:"duration_seconds,omitempty"`
}

// ResearchProgress 研究进度
type ResearchProgress struct {
	CurrentStep        string `json:"current_step"`
	StepsCompleted     int    `json:"steps_completed"`
	TotalStepsEstimate int    `json:"total_steps_estimate"`
	Percentage         int    `json:"percentage"`
}

// ThinkingSummary 思考摘要
type ThinkingSummary struct {
	Timestamp string `json:"timestamp"`
	Content   string `json:"content"`
}

// Citation 引用
type Citation struct {
	Index   int    `json:"index"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// ===== 流式事件结构体 =====

// StreamEvent 流式事件
type StreamEvent struct {
	EventType   string              `json:"event_type"`
	EventID     string              `json:"event_id,omitempty"`
	Interaction *InteractionResponse `json:"interaction,omitempty"`
	Delta       *StreamDelta         `json:"delta,omitempty"`
}

// StreamDelta 增量内容
type StreamDelta struct {
	Type    string        `json:"type"` // "text" or "thought_summary"
	Text    string        `json:"text,omitempty"`
	Content *DeltaContent `json:"content,omitempty"`
}

// DeltaContent 增量内容详情
type DeltaContent struct {
	Text string `json:"text"`
}

// ===== API 方法 =====

// StartResearch 启动研究任务
func (c *DeepResearchClient) StartResearch(ctx context.Context, query string, options *ResearchOptions) (*ResearchTask, error) {
	req := InteractionRequest{
		Input:      query,
		Agent:      "deep-research-pro-preview-12-2025",
		Background: true,
		AgentConfig: &AgentConfig{
			Type:              "deep-research",
			ThinkingSummaries: "auto",
		},
	}

	// 添加文件搜索工具（如果有）
	if options != nil && len(options.FileStores) > 0 {
		req.Tools = []InteractionTool{{
			Type:                 "file_search",
			FileSearchStoreNames: options.FileStores,
		}}
	}

	// 如果需要流式，通过另一个方法处理
	if options != nil && options.Stream {
		req.Stream = true
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/interactions?key=%s", c.baseURL, c.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var interactionResp InteractionResponse
	if err := json.Unmarshal(respBody, &interactionResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &ResearchTask{
		ID:        interactionResp.ID,
		Status:    interactionResp.Status,
		CreatedAt: interactionResp.CreatedAt,
	}, nil
}

// GetResearchStatus 获取研究任务状态
func (c *DeepResearchClient) GetResearchStatus(ctx context.Context, interactionID string) (*ResearchTask, error) {
	url := fmt.Sprintf("%s/interactions/%s?key=%s", c.baseURL, interactionID, c.apiKey)
	
	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var interactionResp InteractionResponse
	if err := json.Unmarshal(respBody, &interactionResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	task := &ResearchTask{
		ID:          interactionResp.ID,
		Status:      interactionResp.Status,
		CreatedAt:   interactionResp.CreatedAt,
		CompletedAt: interactionResp.CompletedAt,
		Usage:       interactionResp.Usage,
		Error:       interactionResp.Error,
	}

	// 提取报告内容
	if len(interactionResp.Outputs) > 0 {
		task.Report = interactionResp.Outputs[len(interactionResp.Outputs)-1].Text
	}

	return task, nil
}

// StreamResearch 流式获取研究进度
func (c *DeepResearchClient) StreamResearch(ctx context.Context, query string, options *ResearchOptions) (<-chan *StreamEvent, error) {
	req := InteractionRequest{
		Input:      query,
		Agent:      "deep-research-pro-preview-12-2025",
		Background: true,
		Stream:     true,
		AgentConfig: &AgentConfig{
			Type:              "deep-research",
			ThinkingSummaries: "auto",
		},
	}

	// 添加文件搜索工具（如果有）
	if options != nil && len(options.FileStores) > 0 {
		req.Tools = []InteractionTool{{
			Type:                 "file_search",
			FileSearchStoreNames: options.FileStores,
		}}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/interactions?key=%s&alt=sse", c.baseURL, c.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	eventChan := make(chan *StreamEvent, 100)

	go func() {
		defer close(eventChan)
		defer resp.Body.Close()

		reader := bufio.NewReader(resp.Body)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			line, err := reader.ReadString('\n')
			if err != nil {
				if err != io.EOF {
					eventChan <- &StreamEvent{
						EventType: "error",
						Delta: &StreamDelta{
							Type: "error",
							Text: err.Error(),
						},
					}
				}
				return
			}

			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, ":") {
				continue
			}

			if strings.HasPrefix(line, "data: ") {
				data := strings.TrimPrefix(line, "data: ")
				var event StreamEvent
				if err := json.Unmarshal([]byte(data), &event); err != nil {
					continue
				}
				eventChan <- &event

				// 检查是否完成
				if event.EventType == "interaction.complete" || event.EventType == "error" {
					return
				}
			}
		}
	}()

	return eventChan, nil
}

// ResumeStream 恢复流式连接
func (c *DeepResearchClient) ResumeStream(ctx context.Context, interactionID string, lastEventID string) (<-chan *StreamEvent, error) {
	url := fmt.Sprintf("%s/interactions/%s?key=%s&stream=true&alt=sse", c.baseURL, interactionID, c.apiKey)
	if lastEventID != "" {
		url += "&last_event_id=" + lastEventID
	}

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	eventChan := make(chan *StreamEvent, 100)

	go func() {
		defer close(eventChan)
		defer resp.Body.Close()

		reader := bufio.NewReader(resp.Body)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			line, err := reader.ReadString('\n')
			if err != nil {
				if err != io.EOF {
					eventChan <- &StreamEvent{
						EventType: "error",
						Delta: &StreamDelta{
							Type: "error",
							Text: err.Error(),
						},
					}
				}
				return
			}

			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, ":") {
				continue
			}

			if strings.HasPrefix(line, "data: ") {
				data := strings.TrimPrefix(line, "data: ")
				var event StreamEvent
				if err := json.Unmarshal([]byte(data), &event); err != nil {
					continue
				}
				eventChan <- &event

				if event.EventType == "interaction.complete" || event.EventType == "error" {
					return
				}
			}
		}
	}()

	return eventChan, nil
}

// ResearchOptions 研究选项
type ResearchOptions struct {
	Stream     bool     // 是否流式返回
	FileStores []string // 文件存储（可选）
}

// ===== 集成到 LLM 接口 =====

// GeminiAgentClient 实现 llm.Client 接口的 Agent 客户端
type GeminiAgentClient struct {
	deepResearch *DeepResearchClient
	model        string
}

// NewGeminiAgentClient 创建 Gemini Agent 客户端
func NewGeminiAgentClient(config llm.ClientConfig) (llm.Client, error) {
	return &GeminiAgentClient{
		deepResearch: NewDeepResearchClient(config.APIKey),
		model:        config.Model,
	}, nil
}

// Chat 聊天（对于 Agent 模型，启动异步任务并轮询结果）
func (c *GeminiAgentClient) Chat(ctx context.Context, messages []llm.Message, options *llm.Options) (*llm.Response, error) {
	// 提取最后一条用户消息作为研究查询
	var query string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			query = messages[i].Content
			break
		}
	}
	if query == "" {
		return nil, fmt.Errorf("no user message found")
	}

	// 启动研究任务
	task, err := c.deepResearch.StartResearch(ctx, query, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to start research: %w", err)
	}

	// 轮询等待完成（最多 60 分钟）
	timeout := time.After(60 * time.Minute)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout:
			return nil, fmt.Errorf("research timeout")
		case <-ticker.C:
			task, err = c.deepResearch.GetResearchStatus(ctx, task.ID)
			if err != nil {
				return nil, fmt.Errorf("failed to get research status: %w", err)
			}

			switch task.Status {
			case "completed":
				return &llm.Response{
					Message: llm.Message{
						Role:    "assistant",
						Content: task.Report,
					},
					TokenUsage: llm.TokenUsage{
						PromptTokens:     task.Usage.InputTokens,
						CompletionTokens: task.Usage.OutputTokens,
						TotalTokens:      task.Usage.InputTokens + task.Usage.OutputTokens,
					},
				}, nil
			case "failed":
				errMsg := "research failed"
				if task.Error != nil {
					errMsg = task.Error.Message
				}
				return nil, errors.New(errMsg)
			}
		}
	}
}

// StreamChat 流式聊天
func (c *GeminiAgentClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("use StreamResearch for deep research streaming")
}

// GetModels 获取可用模型列表
func (c *GeminiAgentClient) GetModels(ctx context.Context) ([]string, error) {
	return []string{"deep-research-pro-preview-12-2025"}, nil
}

// GetProvider 获取提供商名称
func (c *GeminiAgentClient) GetProvider() string {
	return "gemini-agent"
}

func init() {
	llm.RegisterProvider("gemini-agent", NewGeminiAgentClient)
}
