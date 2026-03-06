package llm

import (
	"context"
	"encoding/json"
)

// ContentPart 多模态消息内容单元（文本、图片或视频）
// [做什么] 支持 vision 模型的消息格式，Content 与 ContentParts 二选一
// [关键逻辑] ContentParts 非空时 provider 按 OpenAI/Gemini 规范构建 content 数组；Qwen 要求视频用 video_url 且携带 fps
// [陷阱提示] ImageURL/VideoURL 为 data:xxx;base64,xxx 或 https:// 格式；视频 FPS>0 时传给 DashScope，否则默认 2
type ContentPart struct {
	Type     string `json:"type"`               // "text", "image_url", "video_url"
	Text     string `json:"text,omitempty"`    // type=text 时使用
	ImageURL string `json:"image_url,omitempty"` // type=image_url 时使用
	VideoURL string `json:"video_url,omitempty"` // type=video_url 时使用（Qwen/Gemini 视频理解）
	FPS      int    `json:"fps,omitempty"`      // video_url 时抽帧频率：每隔 1/FPS 秒取一帧，0 时 provider 用默认值 2
}

// Message LLM 消息
type Message struct {
	Role        string        `json:"role"`                   // "system", "user", "assistant", "tool"
	Content     string        `json:"content"`                 // 纯文本内容
	ContentParts []ContentPart `json:"content_parts,omitempty"` // 多模态：非空时优先使用，否则用 Content
	ToolCalls   []ToolCall    `json:"tool_calls,omitempty"`    // assistant 消息中的工具调用
	ToolCallID  string        `json:"tool_call_id,omitempty"`  // tool 消息中的工具调用 ID
	Name        string        `json:"name,omitempty"`          // tool 消息中的工具名称
}

// Tool 工具定义
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"` // JSON Schema
}

// ToolCall 工具调用
type ToolCall struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Arguments       string `json:"arguments"`        // JSON string
	ThoughtSignature []byte `json:"-"`              // Gemini 3 思考模型：回传时 FunctionCall Part 必需，不序列化到 JSON
}

// ParseArguments 解析工具调用参数
func (tc *ToolCall) ParseArguments(v interface{}) error {
	return json.Unmarshal([]byte(tc.Arguments), v)
}

// Response LLM 响应
type Response struct {
	Message         Message
	ToolCalls       []ToolCall  // 工具调用（如果有）
	ThinkingProcess string      // 思考过程（如果支持）
	TokenUsage      TokenUsage
	Cost            float64
}

// TokenUsage Token 使用量
type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Client LLM 客户端接口
type Client interface {
	// Chat 发送聊天消息
	Chat(ctx context.Context, messages []Message, options *Options) (*Response, error)
	
	// StreamChat 流式聊天（可选实现）
	StreamChat(ctx context.Context, messages []Message, options *Options) (<-chan *Response, error)
	
	// GetModels 获取可用模型列表
	GetModels(ctx context.Context) ([]string, error)
	
	// GetProvider 获取提供商名称
	GetProvider() string
}

// ToolCapableClient 支持工具调用的 LLM 客户端接口
type ToolCapableClient interface {
	Client
	
	// ChatWithTools 带工具的聊天
	ChatWithTools(ctx context.Context, messages []Message, tools []Tool, options *Options) (*Response, error)
	
	// SupportsTools 是否支持工具调用
	SupportsTools() bool
}

// StreamCallbacks 流式回调集合
// [做什么] 思考、对话、工具调用的开始/结束信号均由 LLM API 流提供
// [关键逻辑] OnThinking/OnThinkingDone：思考开始/结束
// [关键逻辑] OnToken：内容 token，首个 OnToken 即对话开始
// [关键逻辑] OnToolCallStart：LLM 开始输出某个 tool_call 的首个 delta 时触发（用于立即结束思考并显示「正在调用」）
// [关键逻辑] OnToolCallArguments：tool_call 的 arguments 每收到增量时触发，用于流式向前端推送参数内容
// [陷阱提示] 回调可能为 nil，调用前需检查
type StreamCallbacks struct {
	OnToken             func(token string)   // 内容 token 回调（逐 token 推送正文）
	OnThinking          func(token string)   // 思考 token 回调（逐 token 推送推理过程）
	OnThinkingDone      func()              // 思考结束（thinking→content/tool_calls 时由 LLM 层触发，仅当有思考内容时）
	OnToolCallStart     func(tc ToolCall)    // 工具调用开始输出（收到该 tool 的首个 delta 时，可能为部分信息）
	OnToolCallArguments func(toolID string, arguments string) // tool_call 参数增量，每收到新 chunk 时推送累积的完整 arguments
}

// StreamToolCapableClient 支持流式 + 工具调用的 LLM 客户端
// 实现此接口后，ExecuteChat 会自动使用流式调用，逐 token 推送给前端
type StreamToolCapableClient interface {
	ToolCapableClient

	// ChatWithToolsStream 流式带工具聊天
	// 通过 callbacks 分别推送内容 token 和思考 token
	// 返回完整的 Response（含累积的 tool_calls）供后续循环使用
	ChatWithToolsStream(ctx context.Context, messages []Message, tools []Tool, options *Options, callbacks *StreamCallbacks) (*Response, error)
}

// Options 调用选项
type Options struct {
	Model       string
	Temperature float64
	MaxTokens   int
	TopP        float64
	Stream      bool

	// EnableThinking 是否开启深度思考
	// - nil: 由模型默认行为决定（始终思考模型自动开启，混合模式走默认值）
	// - true: 显式开启思考
	// - false: 显式关闭思考（仅对混合模式模型有效，始终思考模型忽略此值）
	EnableThinking *bool
}

// ClientFactory LLM 客户端工厂接口
type ClientFactory interface {
	// CreateClient 创建客户端实例
	CreateClient(config ClientConfig) (Client, error)
	
	// SupportedProviders 获取支持的提供商列表
	SupportedProviders() []string
}

// ClientConfig 客户端配置
type ClientConfig struct {
	Provider string                 `json:"provider"`
	APIKey   string                 `json:"api_key"`
	BaseURL  string                 `json:"base_url"`
	ProxyURL string                 `json:"proxy_url"` // HTTP/SOCKS5 代理地址，如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080
	Model    string                 `json:"model"`
	Options  map[string]interface{} `json:"options"`
}
