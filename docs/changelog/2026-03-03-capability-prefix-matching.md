# 变更概述

LLM 能力定义支持**前缀匹配**，并扩展 vision/audio/video/thinking 等能力的模型覆盖范围，解决带版本号模型（如 `gpt-4o-2024-11-20`）无法匹配的问题。

## 影响范围

- 修改：`hy-hand-backend/internal/llm/capabilities/definitions.go`
  - 新增 `modelMatches` 及前缀匹配逻辑
  - 扩展 vision、audio、video、web_search、code_execution、long_context、thinking 的 Models 列表

## 详细说明

### 1. 前缀匹配

- **规则**：`model == pattern` 或 `model` 以 `pattern + "-"` 开头
- **目的**：覆盖带版本号的模型 ID，如 `gpt-4o-2024-11-20` 能匹配 `gpt-4o`
- **防误匹配**：按 pattern 长度从长到短匹配，避免 `gpt-4o` 错误匹配 `gpt-4o-mini`（`gpt-4o-mini` 会优先匹配更长的 pattern）

### 2. 扩展的模型列表

| 能力 | 新增/补充模型 |
|------|---------------|
| vision | gemini-2.0-flash, gemini-2.5-pro, gemini-2.5-flash, gemini-3-pro-preview, gemini-3-flash-preview, qwen-vl-plus, qwen3-vl-plus, qwen3-vl-flash |
| audio / video | gemini-2.0-flash, gemini-2.5-*, gemini-3-* |
| web_search / code_execution | gemini-2.5-*, gemini-3-* |
| long_context | gemini-2.0-flash, gemini-2.5-*, gemini-3-* |
| thinking | qwen3-max-thinking, qvq-max, qvq-plus |

### 3. 验证步骤

1. 使用 `gpt-4o-2024-11-20` 作为 LLM 模型，在 Agent 配置中应显示 vision 能力
2. 使用 `qwen3-vl-plus`，应显示 vision 能力
3. 使用 `gemini-2.5-flash`，应显示 vision、audio、video、web_search、code_execution、long_context

## 适用版本

v2.x+
