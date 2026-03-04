package capabilities

import (
	"sort"
	"strings"
)

// Capability 能力定义
type Capability struct {
	ID          string            `json:"id"`           // 能力标识
	Name        string            `json:"name"`         // 显示名称
	Description string            `json:"description"`  // 能力描述（用于 Agent 能力生成）
	Category    string            `json:"category"`     // 分类: basic, multimodal, advanced, context
	Provider    []string          `json:"provider"`     // 支持的提供商
	Models      []string          `json:"models"`       // 支持的模型（空表示该提供商所有模型）
	APIType     string            `json:"api_type"`     // API 类型: standard, interactions, streaming
	Parameters  []CapabilityParam `json:"parameters"`   // 可配置参数
	Usage       string            `json:"usage"`        // 使用说明
	Example     string            `json:"example"`      // 使用示例
	CostInfo    string            `json:"cost_info"`    // 费用说明
}

// CapabilityParam 能力参数
type CapabilityParam struct {
	Name        string      `json:"name"`
	Type        string      `json:"type"`        // string, int, float, bool
	Description string      `json:"description"`
	Default     interface{} `json:"default,omitempty"`
	Required    bool        `json:"required"`
}

// 预定义能力列表
var AllCapabilities = map[string]*Capability{
	// ========== 基础能力 ==========
	"chat": {
		ID:          "chat",
		Name:        "基础对话",
		Description: "支持多轮文本对话，理解上下文并生成连贯回复",
		Category:    "basic",
		Provider:    []string{"openai", "gemini", "anthropic", "qwen"},
		APIType:     "standard",
		Usage:       "发送消息数组，模型返回回复",
		Example:     `messages: [{"role": "user", "content": "你好"}]`,
	},
	"streaming": {
		ID:          "streaming",
		Name:        "流式输出",
		Description: "支持流式返回生成内容，实现打字机效果",
		Category:    "basic",
		Provider:    []string{"openai", "gemini", "anthropic", "qwen"},
		APIType:     "standard",
		Usage:       "设置 stream=true，通过 SSE 接收增量内容",
	},
	"function_call": {
		ID:          "function_call",
		Name:        "函数调用",
		Description: "支持定义工具函数，模型自动判断何时调用并生成参数",
		Category:    "basic",
		Provider:    []string{"openai", "gemini", "anthropic", "qwen"},
		APIType:     "standard",
		Usage:       "在请求中定义 tools 数组，模型返回 tool_calls",
		Example:     `tools: [{"type": "function", "function": {"name": "get_weather", "parameters": {...}}}]`,
	},

	// ========== 多模态能力 ==========
	"vision": {
		ID:          "vision",
		Name:        "图像理解",
		Description: "支持分析和理解图片内容，可回答关于图片的问题",
		Category:    "multimodal",
		Provider:    []string{"openai", "gemini", "anthropic", "qwen"},
		Models: []string{
			// OpenAI（前缀匹配覆盖 gpt-4o-2024-11-20 等版本号）
			"gpt-4o", "gpt-4o-mini",
			// Gemini 1.5/2.x/3
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
			// Claude
			"claude-3-5-sonnet",
			// Qwen VL 系列（qwen-vl-max/plus, qwen3-vl-plus/flash 等）
			"qwen-vl-max", "qwen-vl-plus", "qwen3-vl-plus", "qwen3-vl-flash",
		},
		APIType:     "standard",
		Usage:       "在消息中包含 image_url 或 base64 编码的图片",
		Example:     `{"type": "image_url", "image_url": {"url": "https://..."}}`,
	},
	"audio": {
		ID:          "audio",
		Name:        "音频理解",
		Description: "支持分析和理解音频内容，包括语音转文字和音频问答",
		Category:    "multimodal",
		Provider:    []string{"gemini"},
		Models: []string{
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
		},
		APIType:     "standard",
		Usage:       "在消息中包含音频文件",
	},
	"video": {
		ID:          "video",
		Name:        "视频理解",
		Description: "支持分析和理解视频内容，可回答关于视频的问题",
		Category:    "multimodal",
		Provider:    []string{"gemini"},
		Models: []string{
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
		},
		APIType:     "standard",
		Usage:       "在消息中包含视频文件或 YouTube 链接",
	},
	"image_gen": {
		ID:          "image_gen",
		Name:        "图像生成",
		Description: "根据文字描述生成图片",
		Category:    "multimodal",
		Provider:    []string{"openai"},
		Models:      []string{"dall-e-3", "dall-e-2"},
		APIType:     "standard",
		Usage:       "调用图像生成 API，传入描述文本",
	},

	// ========== 高级能力 ==========
	"thinking": {
		ID:          "thinking",
		Name:        "深度思考",
		Description: "支持扩展思考模式，模型会在回复前进行深度推理分析，适合复杂逻辑推理、数学计算、代码生成等任务",
		Category:    "advanced",
		Provider:    []string{"openai", "anthropic", "gemini", "qwen", "deepseek", "custom"},
		Models: []string{
			// OpenAI 推理模型（始终思考）（前缀匹配覆盖版本号）
			"gpt-5", "gpt-5.1", "gpt-5.2", "gpt-5-mini", "gpt-5-nano",
			"o1", "o3", "o3-mini", "o3-pro", "o4-mini",
			// Claude（混合模式）
			"claude-opus-4", "claude-sonnet-4", "claude-sonnet-3-7", "claude-haiku-4-5",
			// Gemini（混合/始终）
			"gemini-3-pro-preview", "gemini-3-flash-preview",
			"gemini-2.5-pro", "gemini-2.5-flash", "gemini-2.5-deep-think",
			// DeepSeek（混合/仅思考）
			"deepseek-reasoner", "deepseek-r1", "deepseek-chat",
			// Qwen3/Qwen3.5（混合/仅思考）
			"qwen3-235b-a22b", "qwen3-32b", "qwen3-30b-a3b", "qwen3-14b", "qwen3-8b",
			"qwen3-max", "qwen3-max-thinking", "qwen-plus", "qwen-turbo", "qwen-flash",
			"qwq-plus", "qwq-32b", "qvq-max", "qvq-plus",
			// GLM（混合模式）
			"glm-4.5", "glm-4.6", "glm-4.7",
			// Kimi（仅思考）
			"kimi-k2-thinking",
		},
		APIType: "standard",
		Parameters: []CapabilityParam{
			{Name: "enable_thinking", Type: "bool", Description: "是否开启深度思考（混合模式模型可切换）", Default: true},
		},
		Usage: "通过 enable_thinking 参数控制；始终思考模型无需设置",
	},
	"deep_research": {
		ID:          "deep_research",
		Name:        "深度研究",
		Description: "自主进行多步骤网络调研，搜索、阅读、分析多个来源，生成带引用的研究报告。适合市场分析、竞品调研、技术调研、文献综述等需要大量信息收集和综合分析的任务",
		Category:    "advanced",
		Provider:    []string{"gemini"},
		Models:      []string{"deep-research-pro-preview-12-2025"},
		APIType:     "interactions",
		Parameters: []CapabilityParam{
			{Name: "query", Type: "string", Description: "研究主题和具体要求", Required: true},
			{Name: "output_format", Type: "string", Description: "输出格式要求", Default: "markdown"},
			{Name: "file_stores", Type: "[]string", Description: "可选的文件存储（用于检索私有数据）"},
		},
		Usage:    "通过 Interactions API 异步执行，需要轮询获取结果",
		Example:  `{"input": "研究2025年新能源汽车市场竞争格局", "agent": "deep-research-pro-preview-12-2025", "background": true}`,
		CostInfo: "每次研究约 $2-5，取决于搜索深度",
	},
	"web_search": {
		ID:          "web_search",
		Name:        "网页搜索",
		Description: "支持实时搜索互联网获取最新信息，并基于搜索结果回答问题",
		Category:    "advanced",
		Provider:    []string{"gemini"},
		Models: []string{
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
		},
		APIType:     "standard",
		Usage:       "在请求中启用 google_search 工具",
	},
	"code_execution": {
		ID:          "code_execution",
		Name:        "代码执行",
		Description: "支持在安全沙箱中执行代码，可用于数据分析、计算验证等任务",
		Category:    "advanced",
		Provider:    []string{"gemini"},
		Models: []string{
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
		},
		APIType:     "standard",
		Usage:       "在请求中启用 code_execution 工具",
	},

	// ========== 上下文能力 ==========
	"long_context": {
		ID:          "long_context",
		Name:        "长上下文",
		Description: "支持处理超长文本（>100K tokens），适合文档分析、长文总结等任务",
		Category:    "context",
		Provider:    []string{"gemini", "anthropic", "qwen"},
		Models: []string{
			"gemini-1.5-pro", "gemini-1.5-flash",
			"gemini-2.0-flash", "gemini-2.5-pro", "gemini-2.5-flash",
			"gemini-3-pro-preview", "gemini-3-flash-preview",
			"claude-3-5-sonnet", "qwen-long",
		},
		APIType:     "standard",
		Usage:       "直接发送长文本，模型自动处理",
	},
	"caching": {
		ID:          "caching",
		Name:        "上下文缓存",
		Description: "支持缓存系统提示词和常用上下文，减少重复传输，降低成本",
		Category:    "context",
		Provider:    []string{"gemini", "anthropic"},
		APIType:     "standard",
		Usage:       "首次请求时创建缓存，后续请求引用缓存 ID",
	},
}

// GetCapability 获取能力定义
func GetCapability(id string) *Capability {
	return AllCapabilities[id]
}

// GetCapabilitiesByProvider 获取提供商支持的所有能力
func GetCapabilitiesByProvider(provider string) []*Capability {
	var caps []*Capability
	for _, cap := range AllCapabilities {
		for _, p := range cap.Provider {
			if p == provider {
				caps = append(caps, cap)
				break
			}
		}
	}
	return caps
}

// modelMatches 判断模型是否匹配能力定义的模式
// 支持精确匹配和前缀匹配：model 等于 pattern，或 model 以 pattern+"-" 开头（用于版本号如 gpt-4o-2024-11-20）
// 按 pattern 长度从长到短检查，避免 "gpt-4o" 错误匹配 "gpt-4o-mini"
func modelMatches(model string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	// 按长度降序，优先匹配更具体的模式
	sorted := make([]string, len(patterns))
	copy(sorted, patterns)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for _, p := range sorted {
		if model == p || strings.HasPrefix(model, p+"-") {
			return true
		}
	}
	return false
}

// GetCapabilitiesByModel 获取模型支持的所有能力
func GetCapabilitiesByModel(provider, model string) []*Capability {
	var caps []*Capability
	for _, cap := range AllCapabilities {
		// 检查提供商
		providerMatch := false
		for _, p := range cap.Provider {
			if p == provider {
				providerMatch = true
				break
			}
		}
		if !providerMatch {
			continue
		}

		// 检查模型（空列表表示该提供商所有模型都支持）
		if len(cap.Models) == 0 {
			caps = append(caps, cap)
			continue
		}

		if modelMatches(model, cap.Models) {
			caps = append(caps, cap)
		}
	}
	return caps
}

// GetCapabilitiesByCategory 获取指定分类的能力
func GetCapabilitiesByCategory(category string) []*Capability {
	var caps []*Capability
	for _, cap := range AllCapabilities {
		if cap.Category == category {
			caps = append(caps, cap)
		}
	}
	return caps
}

// GenerateAgentCapabilityDescription 生成 Agent 能力描述
// 根据绑定的 LLM 配置，自动生成 Agent 的能力说明
func GenerateAgentCapabilityDescription(provider, model string) string {
	caps := GetCapabilitiesByModel(provider, model)
	if len(caps) == 0 {
		return "基础对话能力"
	}

	// 按分类组织
	categories := map[string][]string{
		"basic":      {},
		"multimodal": {},
		"advanced":   {},
		"context":    {},
	}

	for _, cap := range caps {
		categories[cap.Category] = append(categories[cap.Category], cap.Name)
	}

	// 生成描述
	var parts []string

	if len(categories["basic"]) > 0 {
		parts = append(parts, "基础能力: "+joinNames(categories["basic"]))
	}
	if len(categories["multimodal"]) > 0 {
		parts = append(parts, "多模态: "+joinNames(categories["multimodal"]))
	}
	if len(categories["advanced"]) > 0 {
		parts = append(parts, "高级能力: "+joinNames(categories["advanced"]))
	}
	if len(categories["context"]) > 0 {
		parts = append(parts, "上下文: "+joinNames(categories["context"]))
	}

	result := ""
	for i, part := range parts {
		if i > 0 {
			result += "; "
		}
		result += part
	}
	return result
}

func joinNames(names []string) string {
	result := ""
	for i, name := range names {
		if i > 0 {
			result += "、"
		}
		result += name
	}
	return result
}
