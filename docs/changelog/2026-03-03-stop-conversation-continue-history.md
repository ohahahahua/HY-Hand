# 终止对话后保留历史并支持继续

## 变更概述

修复「终止对话后下一次对话无输出」的问题，按主流对话产品（如 ChatGPT）逻辑：**终止时保留已生成内容，下次发送新消息时基于完整历史继续**。

## 影响范围

- 修改文件：`hy-hand-frontend/src/views/agents/AgentConfig.vue`
- 影响模块：Agent 测试对话区

## 详细说明

### 根因

1. `buildHistoryForApi` 仅包含 `streaming=false` 的消息
2. 终止时 `onDone` 由 abort 的 `catch` 异步调用，存在竞态
3. 用户快速发新消息时，中止的 assistant 仍为 `streaming=true`，被过滤出 history
4. 后端收到的历史缺少上一轮 assistant 回复，上下文断裂

### 主流做法（调研结论）

- **ChatGPT**：点击 Stop 后保留已生成内容，下次发送时 history 包含该条 assistant
- **Vercel AI SDK**：`onAbort` 中持久化 partial results、保存到数据库
- **OpenAI 规范**：assistant 含 tool_calls 时必须有对应 tool 消息，未完成的需补 `(已停止)` 等占位

### 实现

1. 新增 `currentStreamingAssistantMsg` 追踪当前流式 assistant
2. 抽取 `finishStreamingAssistant(msg)`：结束 blocks、未完成 tool 标 `(已停止)`
3. **stopConversation**：同步调用 `finishStreamingAssistant`，再 abort，保证 `streaming=false` 立即可用
4. **sendMessage 内「先终止旧流」块**：同样同步收尾再 abort
5. **onDone**：复用 `finishStreamingAssistant`，并仅在 ctrl 匹配时清理 controller

## 验证步骤

1. 打开 Agent 配置 -> 对话测试
2. 发送消息，在流式输出过程中点击「停止」
3. 确认已生成内容保留、未完成 tool 显示「(已停止)」
4. 立即发送新消息，确认有新输出且上下文连续
