package llm

import "strings"

// ThinkingMode 思考模式类型
type ThinkingMode int

const (
	// ThinkingNotSupported 不支持思考
	ThinkingNotSupported ThinkingMode = iota
	// ThinkingAlways 始终思考，不可关闭（如 OpenAI o1/o3/GPT-5、DeepSeek-Reasoner、QwQ）
	ThinkingAlways
	// ThinkingHybrid 混合模式，可通过参数开启/关闭（如 Qwen3、DeepSeek-Chat、Claude 4）
	ThinkingHybrid
)

// ThinkingProtocol 思考协议类型（不同厂商的输出格式）
type ThinkingProtocol int

const (
	// ProtocolNone 不支持思考
	ProtocolNone ThinkingProtocol = iota
	// ProtocolReasoningContent reasoning_content 协议（DeepSeek、Qwen3、GLM、Kimi — OpenAI 兼容扩展）
	ProtocolReasoningContent
	// ProtocolOpenAIReasoning OpenAI Responses API（GPT-5/o3/o4 — reasoning summary）
	ProtocolOpenAIReasoning
	// ProtocolClaudeThinking Claude Messages API（thinking content blocks）
	ProtocolClaudeThinking
	// ProtocolGeminiThinking Gemini API（parts with thought=true）
	ProtocolGeminiThinking
)

// ThinkingCapability 模型的思考能力描述
type ThinkingCapability struct {
	Mode     ThinkingMode     // 思考模式
	Protocol ThinkingProtocol // 思考协议（决定如何解析输出）
	// EnableParam 描述如何通过 API 开启思考
	// - "enable_thinking"     → Qwen/GLM: extra_body={"enable_thinking": true}
	// - "thinking.type"       → DeepSeek: extra_body={"thinking": {"type": "enabled"}}
	// - "reasoning.effort"    → OpenAI: reasoning={"effort": "medium"}
	// - "thinking.enabled"    → Claude: thinking={"type": "enabled", "budget_tokens": N}
	// - "thinkingConfig"      → Gemini: thinkingConfig={"thinkingBudget": N}
	EnableParam string
}

// thinkingModelRule 单条匹配规则
type thinkingModelRule struct {
	matcher func(model string) bool
	cap     ThinkingCapability
}

// ────────────────────────────────────────────────
// 各厂商思考模型规则（按 provider 分组）
// ────────────────────────────────────────────────

var thinkingRules = map[string][]thinkingModelRule{

	// ═══════════════ OpenAI ═══════════════
	"openai": {
		// GPT-5 系列（始终推理）
		{prefixMatcher("gpt-5"), ThinkingCapability{ThinkingAlways, ProtocolOpenAIReasoning, "reasoning.effort"}},
		// o 系列推理模型
		{prefixMatcher("o1"), ThinkingCapability{ThinkingAlways, ProtocolOpenAIReasoning, "reasoning.effort"}},
		{prefixMatcher("o3"), ThinkingCapability{ThinkingAlways, ProtocolOpenAIReasoning, "reasoning.effort"}},
		{prefixMatcher("o4"), ThinkingCapability{ThinkingAlways, ProtocolOpenAIReasoning, "reasoning.effort"}},
		// gpt-oss 开源推理
		{prefixMatcher("gpt-oss"), ThinkingCapability{ThinkingAlways, ProtocolOpenAIReasoning, "reasoning.effort"}},
	},

	// ═══════════════ DeepSeek ═══════════════
	"deepseek": {
		// 仅思考模式
		{exactMatcher("deepseek-reasoner"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "thinking.type"}},
		{prefixMatcher("deepseek-r1"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "thinking.type"}},
		// 混合模式
		{exactMatcher("deepseek-chat"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "thinking.type"}},
		{prefixMatcher("deepseek-v3"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "thinking.type"}},
	},

	// ═══════════════ Qwen / 通义千问 ═══════════════
	"qwen": {
		// 仅思考模式（名称含 "thinking"）
		{containsMatcher("thinking"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "enable_thinking"}},
		// QwQ 系列（仅思考）
		{prefixMatcher("qwq"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "enable_thinking"}},
		// Qwen3 开源版（混合模式，默认开启思考）
		{prefixMatcher("qwen3-"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		// Qwen3 商业版（混合模式，默认不开启思考）
		{prefixMatcher("qwen3-max"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{exactMatcher("qwen-plus"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-plus-"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{exactMatcher("qwen-turbo"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-turbo-"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{exactMatcher("qwen-flash"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-flash-"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
	},

	// ═══════════════ Anthropic (Claude) ═══════════════
	"anthropic": {
		{prefixMatcher("claude-opus-4"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
		{prefixMatcher("claude-sonnet-4"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
		{prefixMatcher("claude-sonnet-3-7"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
		{prefixMatcher("claude-sonnet-3.7"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
		{prefixMatcher("claude-haiku-4"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
		// Claude 3 (3-7-sonnet 已在上面)
		{prefixMatcher("claude-3-7-sonnet"), ThinkingCapability{ThinkingHybrid, ProtocolClaudeThinking, "thinking.enabled"}},
	},

	// ═══════════════ Google (Gemini) ═══════════════
	"gemini": {
		// Gemini 2.5 Deep Think（仅思考）
		{containsMatcher("deep-think"), ThinkingCapability{ThinkingAlways, ProtocolGeminiThinking, "thinkingConfig"}},
		// Gemini 3 Pro（不可关闭）
		{prefixMatcher("gemini-3-pro"), ThinkingCapability{ThinkingAlways, ProtocolGeminiThinking, "thinkingConfig"}},
		// Gemini 2.5 Pro（不可关闭）
		{prefixMatcher("gemini-2.5-pro"), ThinkingCapability{ThinkingAlways, ProtocolGeminiThinking, "thinkingConfig"}},
		// Gemini 3 Flash（可设为 minimal）
		{prefixMatcher("gemini-3-flash"), ThinkingCapability{ThinkingHybrid, ProtocolGeminiThinking, "thinkingConfig"}},
		// Gemini 2.5 Flash（可设 budget=0 关闭）
		{prefixMatcher("gemini-2.5-flash"), ThinkingCapability{ThinkingHybrid, ProtocolGeminiThinking, "thinkingConfig"}},
		// Gemini 2.0 Flash Thinking（已废弃但保留兼容）
		{containsMatcher("flash-thinking"), ThinkingCapability{ThinkingAlways, ProtocolGeminiThinking, "thinkingConfig"}},
	},

	// ═══════════════ 智谱 GLM ═══════════════
	"glm": {
		{prefixMatcher("glm-4.5"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("glm-4.6"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("glm-4.7"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
	},

	// ═══════════════ Moonshot Kimi ═══════════════
	"moonshot": {
		{containsMatcher("kimi-k2-thinking"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, ""}},
		{containsMatcher("k2-thinking"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, ""}},
	},

	// ═══════════════ Custom / 自定义 OpenAI 兼容 ═══════════════
	// custom provider 走 OpenAI 兼容协议，根据模型名尝试匹配
	"custom": {
		// DeepSeek 兼容
		{prefixMatcher("deepseek-reasoner"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "thinking.type"}},
		{prefixMatcher("deepseek-r1"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "thinking.type"}},
		{exactMatcher("deepseek-chat"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "thinking.type"}},
		// Qwen 兼容
		{containsMatcher("thinking"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwq"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen3"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-plus"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-turbo"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("qwen-flash"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		// GLM 兼容
		{prefixMatcher("glm-4.5"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("glm-4.6"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		{prefixMatcher("glm-4.7"), ThinkingCapability{ThinkingHybrid, ProtocolReasoningContent, "enable_thinking"}},
		// Kimi 兼容
		{containsMatcher("kimi-k2-thinking"), ThinkingCapability{ThinkingAlways, ProtocolReasoningContent, ""}},
	},
}

// ────────────────────────────────────────────────
// 公开 API
// ────────────────────────────────────────────────

// DetectThinking 根据 provider + model 检测思考能力
// 返回模型的思考能力描述；不在规则库中的模型返回 ThinkingNotSupported
func DetectThinking(provider, model string) ThinkingCapability {
	model = strings.ToLower(strings.TrimSpace(model))
	provider = strings.ToLower(strings.TrimSpace(provider))

	// 1. 先匹配精确的 provider
	if rules, ok := thinkingRules[provider]; ok {
		if cap := matchRules(rules, model); cap != nil {
			return *cap
		}
	}

	// 2. 对于未知 provider，尝试 custom 规则（OpenAI 兼容）
	if provider != "custom" {
		if rules, ok := thinkingRules["custom"]; ok {
			if cap := matchRules(rules, model); cap != nil {
				return *cap
			}
		}
	}

	return ThinkingCapability{Mode: ThinkingNotSupported, Protocol: ProtocolNone}
}

// SupportsThinking 判断模型是否支持思考
func SupportsThinking(provider, model string) bool {
	return DetectThinking(provider, model).Mode != ThinkingNotSupported
}

// IsAlwaysThinking 判断模型是否始终思考（不可关闭）
func IsAlwaysThinking(provider, model string) bool {
	return DetectThinking(provider, model).Mode == ThinkingAlways
}

// IsHybridThinking 判断模型是否为混合思考（可开关）
func IsHybridThinking(provider, model string) bool {
	return DetectThinking(provider, model).Mode == ThinkingHybrid
}

// UsesReasoningContentProtocol 判断模型是否使用 reasoning_content 协议
// （DeepSeek、Qwen、GLM、Kimi 等走 OpenAI 兼容接口的模型）
func UsesReasoningContentProtocol(provider, model string) bool {
	return DetectThinking(provider, model).Protocol == ProtocolReasoningContent
}

// ────────────────────────────────────────────────
// 内部匹配器
// ────────────────────────────────────────────────

func matchRules(rules []thinkingModelRule, model string) *ThinkingCapability {
	for _, rule := range rules {
		if rule.matcher(model) {
			return &rule.cap
		}
	}
	return nil
}

func prefixMatcher(prefix string) func(string) bool {
	prefix = strings.ToLower(prefix)
	return func(model string) bool {
		return strings.HasPrefix(model, prefix)
	}
}

func exactMatcher(exact string) func(string) bool {
	exact = strings.ToLower(exact)
	return func(model string) bool {
		return model == exact
	}
}

func containsMatcher(substr string) func(string) bool {
	substr = strings.ToLower(substr)
	return func(model string) bool {
		return strings.Contains(model, substr)
	}
}
