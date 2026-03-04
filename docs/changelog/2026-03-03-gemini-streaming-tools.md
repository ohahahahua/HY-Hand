# 变更概述

为 Gemini 提供商补全**流式输出**、**工具调用**和**思考过程**支持，解决使用 Gemini 时三者均不展示的问题。

## 影响范围

- 修改：`hy-hand-backend/internal/llm/providers/gemini.go`

## 详细说明

### 1. 根因

- 原 Gemini 客户端仅实现基础 `Client`，未实现 `ToolCapableClient` / `StreamToolCapableClient`
- Executor 仅在 `StreamToolCapableClient` 时使用流式，否则退化为非流式 `Chat`
- 流式路径才会通过 OnStep 推送 token、thinking、tool_call 等事件

### 2. 修改内容

| 能力 | 修改 |
|------|------|
| **工具调用** | 实现 `SupportsTools()`、`ChatWithTools()`，将 llm.Message 转为 Gemini 的 contents，支持 functionCall / functionResponse |
| **流式输出** | 实现 `ChatWithToolsStream()`，使用 `streamGenerateContent`，按行解析 JSON，通过 OnToken 回调推送内容 token |
| **思考过程** | 在 generationConfig 中增加 `includeThoughts: true`（当 EnableThinking 时），解析 `thought` part 并通过 OnThinking 回调推送 |

### 3. 消息格式转换

- system → systemInstruction
- user → user content（text / inlineData）
- assistant + tool_calls → model content（functionCall parts）
- tool → user content（functionResponse parts）

### 4. 验证步骤

1. 选择 Gemini 模型（如 gemini-1.5-flash）进行测试对话
2. 确认内容为流式输出（打字机效果）
3. 若绑定 MCP 工具，确认工具调用正常展示
4. 若使用 Gemini 2.5 并开启 thinking，确认思考过程展示

## 5. Gemini 3 / 2.5 思考参数修正（2026-03-04）

- **问题**：`includeThoughts` 直接放在 `generationConfig` 导致 400（Unknown name）
- **正确结构**：`generationConfig.thinkingConfig.includeThoughts`，且 `thinkingConfig` 必须嵌套在 `generationConfig` 内
- **Gemini 3**：`thinkingLevel` "HIGH"|"LOW"（思考不可关闭）
- **Gemini 2.5**：`thinkingBudget` 0~24576，0 可关闭思考
- 仅当模型名包含 `gemini-3` 或 `gemini-2.5` 时注入 `thinkingConfig`

## 适用版本

v2.x+
