# Push Notification 调用前校验 + 容器 callback_url 支持

## 变更概述

1. **主 API**：在 `call_agent` 决定是否使用 Push 前，校验被调 Agent 是否支持 `push_notifications`；若不支持则自动降级。
2. **Agent 容器**：`/api/chat` 场景下，当 Session 有 `callback_url` 时，call_agent 也会注入 PushConfig，与实际调用场景一致（此前仅主 API Test Chat 支持）。

## 影响范围

- 修改文件：`internal/api/handlers/agent_handler.go`、`internal/a2a/protocol.go`、`cmd/agent/main.go`、`docs/API-Callback-URL.md`
- 关联需求：A2A Push 异步任务方案讨论

## 详细说明

### 1. buildCallAgentFn 增加 push_notifications 校验

- 在构建 `PushConfig` 后、调用 `CallAgentWithPush` 前，读取 `agentCard.Metadata["push_notifications"]`
- 若为 `false` 或未设置，则清空 `pushConfig` 并降级为 `CallAgent`
- 打日志 `Agent %s does not support push_notifications, falling back to sync call`

### 2. ToInternalAgentCard 写入 push_notifications 到 Metadata

- SDK 格式注册时，`capabilities.pushNotifications` 此前未写入内部 `AgentCard.Metadata`
- 转换时若 `r.Capabilities.PushNotifications == true`，则设置 `metadata["push_notifications"] = true`
- 保证 Registry 中存储的 AgentCard 具备完整 Push 能力信息，供 buildCallAgentFn 校验

### 3. Agent 容器 call_agent 支持 callback_url

- `/api/chat` 请求带有 `session_id` 时，`cfg.CallAgentFn = handler.BuildCallAgentFn(req.SessionID)`
- `BuildCallAgentFn` 根据 session metadata 获取 callback_url，有则用 `CallAgentWithPush`，被调方不支持时自动降级为 `CallAgent`
- 容器与主 API 的 call_agent 行为一致，实际使用场景（Agent 对话页、外部直连 `/api/chat`）均可使用 Push

### 4. 文档更新

- `docs/API-Callback-URL.md`：生效说明中补充「主 API 会校验被调 Agent 的该能力，若不支持则自动降级」；并注明容器 `/api/chat` 也支持

## 验证步骤

1. 创建 Session，设置 `metadata.callback_url`
2. 被调 Agent **未启用** `push_notifications`：call_agent 应成功（同步），日志有 fallback 提示
3. 被调 Agent **已启用** `push_notifications`：call_agent 使用 Push 模式，状态变更会推送到 callback_url
