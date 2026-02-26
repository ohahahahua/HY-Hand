/**
 * [做什么] 前端思考模型检测工具
 * [关键逻辑] 根据 provider + model 名称匹配规则，判断模型是否支持深度思考、思考模式类型
 * [陷阱提示] 规则需与后端 llm/thinking.go 保持同步；custom provider 会 fallback 匹配所有已知规则
 */

/** 思考模式类型 */
export enum ThinkingMode {
  /** 不支持思考 */
  NotSupported = 0,
  /** 始终思考，不可关闭（如 o1/o3、DeepSeek-Reasoner、QwQ） */
  Always = 1,
  /** 混合模式，可通过参数开启/关闭（如 Qwen3、DeepSeek-Chat、Claude 4） */
  Hybrid = 2,
}

/** 思考能力描述 */
export interface ThinkingCapability {
  mode: ThinkingMode
  /** 人类可读的模式描述 */
  label: string
}

// ────────────────────────────────────────────────
// 匹配器工厂
// ────────────────────────────────────────────────

type Matcher = (model: string) => boolean

const prefix = (p: string): Matcher => {
  const lp = p.toLowerCase()
  return (m) => m.startsWith(lp)
}

const exact = (e: string): Matcher => {
  const le = e.toLowerCase()
  return (m) => m === le
}

const contains = (s: string): Matcher => {
  const ls = s.toLowerCase()
  return (m) => m.includes(ls)
}

// ────────────────────────────────────────────────
// 规则定义（与后端 thinking.go 保持同步）
// ────────────────────────────────────────────────

interface ThinkingRule {
  matcher: Matcher
  mode: ThinkingMode
}

const rules: Record<string, ThinkingRule[]> = {
  // ═══════════════ OpenAI ═══════════════
  openai: [
    { matcher: prefix('gpt-5'), mode: ThinkingMode.Always },
    { matcher: prefix('o1'), mode: ThinkingMode.Always },
    { matcher: prefix('o3'), mode: ThinkingMode.Always },
    { matcher: prefix('o4'), mode: ThinkingMode.Always },
    { matcher: prefix('gpt-oss'), mode: ThinkingMode.Always },
  ],

  // ═══════════════ DeepSeek ═══════════════
  deepseek: [
    { matcher: exact('deepseek-reasoner'), mode: ThinkingMode.Always },
    { matcher: prefix('deepseek-r1'), mode: ThinkingMode.Always },
    { matcher: exact('deepseek-chat'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('deepseek-v3'), mode: ThinkingMode.Hybrid },
  ],

  // ═══════════════ Qwen / 通义千问 ═══════════════
  qwen: [
    { matcher: contains('thinking'), mode: ThinkingMode.Always },
    { matcher: prefix('qwq'), mode: ThinkingMode.Always },
    { matcher: prefix('qwen3-'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen3-max'), mode: ThinkingMode.Hybrid },
    { matcher: exact('qwen-plus'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-plus-'), mode: ThinkingMode.Hybrid },
    { matcher: exact('qwen-turbo'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-turbo-'), mode: ThinkingMode.Hybrid },
    { matcher: exact('qwen-flash'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-flash-'), mode: ThinkingMode.Hybrid },
  ],

  // ═══════════════ Anthropic (Claude) ═══════════════
  anthropic: [
    { matcher: prefix('claude-opus-4'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('claude-sonnet-4'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('claude-sonnet-3-7'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('claude-sonnet-3.7'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('claude-haiku-4'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('claude-3-7-sonnet'), mode: ThinkingMode.Hybrid },
  ],

  // ═══════════════ Google (Gemini) ═══════════════
  gemini: [
    { matcher: contains('deep-think'), mode: ThinkingMode.Always },
    { matcher: prefix('gemini-3-pro'), mode: ThinkingMode.Always },
    { matcher: prefix('gemini-2.5-pro'), mode: ThinkingMode.Always },
    { matcher: prefix('gemini-3-flash'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('gemini-2.5-flash'), mode: ThinkingMode.Hybrid },
    { matcher: contains('flash-thinking'), mode: ThinkingMode.Always },
  ],

  // ═══════════════ 智谱 GLM ═══════════════
  glm: [
    { matcher: prefix('glm-4.5'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('glm-4.6'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('glm-4.7'), mode: ThinkingMode.Hybrid },
  ],

  // ═══════════════ Moonshot Kimi ═══════════════
  moonshot: [
    { matcher: contains('kimi-k2-thinking'), mode: ThinkingMode.Always },
    { matcher: contains('k2-thinking'), mode: ThinkingMode.Always },
  ],

  // ═══════════════ Custom / 自定义 OpenAI 兼容 ═══════════════
  custom: [
    // DeepSeek 兼容
    { matcher: prefix('deepseek-reasoner'), mode: ThinkingMode.Always },
    { matcher: prefix('deepseek-r1'), mode: ThinkingMode.Always },
    { matcher: exact('deepseek-chat'), mode: ThinkingMode.Hybrid },
    // Qwen 兼容
    { matcher: contains('thinking'), mode: ThinkingMode.Always },
    { matcher: prefix('qwq'), mode: ThinkingMode.Always },
    { matcher: prefix('qwen3'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-plus'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-turbo'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('qwen-flash'), mode: ThinkingMode.Hybrid },
    // GLM 兼容
    { matcher: prefix('glm-4.5'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('glm-4.6'), mode: ThinkingMode.Hybrid },
    { matcher: prefix('glm-4.7'), mode: ThinkingMode.Hybrid },
    // Kimi 兼容
    { matcher: contains('kimi-k2-thinking'), mode: ThinkingMode.Always },
  ],
}

// ────────────────────────────────────────────────
// 内部匹配
// ────────────────────────────────────────────────

function matchRules(ruleList: ThinkingRule[], model: string): ThinkingMode | null {
  for (const rule of ruleList) {
    if (rule.matcher(model)) {
      return rule.mode
    }
  }
  return null
}

// ────────────────────────────────────────────────
// 公开 API
// ────────────────────────────────────────────────

/**
 * 检测模型的思考能力
 * @param provider 提供商名称（如 openai, deepseek, qwen, anthropic, gemini, glm, moonshot, custom）
 * @param model 模型名称
 * @returns 思考能力描述
 */
export function detectThinking(provider: string, model: string): ThinkingCapability {
  const normalizedModel = model.toLowerCase().trim()
  const normalizedProvider = provider.toLowerCase().trim()

  // 1. 先匹配精确的 provider
  const providerRules = rules[normalizedProvider]
  if (providerRules) {
    const mode = matchRules(providerRules, normalizedModel)
    if (mode !== null) {
      return { mode, label: modeLabel(mode) }
    }
  }

  // 2. 对于未知 provider，尝试 custom 规则（OpenAI 兼容）
  if (normalizedProvider !== 'custom') {
    const customRules = rules['custom']
    if (customRules) {
      const mode = matchRules(customRules, normalizedModel)
      if (mode !== null) {
        return { mode, label: modeLabel(mode) }
      }
    }
  }

  return { mode: ThinkingMode.NotSupported, label: '不支持' }
}

/**
 * 判断模型是否支持思考
 */
export function supportsThinking(provider: string, model: string): boolean {
  return detectThinking(provider, model).mode !== ThinkingMode.NotSupported
}

/**
 * 判断模型是否为混合思考（可开关）
 */
export function isHybridThinking(provider: string, model: string): boolean {
  return detectThinking(provider, model).mode === ThinkingMode.Hybrid
}

/**
 * 判断模型是否始终思考（不可关闭）
 */
export function isAlwaysThinking(provider: string, model: string): boolean {
  return detectThinking(provider, model).mode === ThinkingMode.Always
}

// ────────────────────────────────────────────────
// 辅助
// ────────────────────────────────────────────────

function modeLabel(mode: ThinkingMode): string {
  switch (mode) {
    case ThinkingMode.Always:
      return '始终开启'
    case ThinkingMode.Hybrid:
      return '可开关'
    default:
      return '不支持'
  }
}
