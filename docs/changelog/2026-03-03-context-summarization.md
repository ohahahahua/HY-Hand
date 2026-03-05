# 2026-03-03 Agent 上下文自动总结

## 变更概述

Agent 在上下文过长时自动总结压缩历史消息，去除冗余，保留用户诉求、关键决策、工具结论和待办。采用锚定式总结：将较早消息压缩为单一摘要，近期消息保留原文。

## 影响范围

- 修改文件：`hy-hand-backend/internal/chat/executor.go`、`hy-hand-backend/cmd/agent/main.go`
- 新增配置：`max_context_tokens`、`keep_recent_messages`（Agent 配置）

## 详细说明

### 1. 触发条件

- 每次 LLM 调用前估算 messages 的 token 数
- 超过 `MaxContextTokens`（默认 32000）时触发总结

### 2. 总结逻辑

- **保留**：系统提示词、最近 `KeepRecentMessages` 条（默认 14，约 7 轮）
- **压缩**：介于二者之间的消息，调用 LLM 生成摘要
- **结果**：`[system...] + [system: 此前对话摘要] + [最近 N 条]`

### 3. Token 估算

- 启发式：中英混合约 2 字/token（`(runeCount+1)/2`）
- 包含 Content、ContentParts、ToolCalls

### 4. 配置

| 配置项 | 类型 | 默认 | 说明 |
|--------|------|------|------|
| `max_context_tokens` | int | 32000 | -1=禁用, 0=默认值, >0=自定义阈值 |
| `keep_recent_messages` | int | 14 | 保留最近 N 条不压缩 |

Agent 配置中设置：

```json
{
  "max_context_tokens": 32000,
  "keep_recent_messages": 14
}
```

### 5. 异常处理

- 总结失败时记录日志，继续用完整上下文调用，不阻断对话

## 验证步骤

1. 发起长对话（多轮 + 多次工具调用），使上下文超过 32k tokens
2. 观察日志：`Context summarized: N messages → 1 summary + M recent`
3. 确认 Agent 仍能正确回答问题，关键信息未丢失
