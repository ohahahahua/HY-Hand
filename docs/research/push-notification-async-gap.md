# 对其他 Agent 下发异步任务

## 场景说明

当主 Agent（Agent A）通过 `call_agent` 调用子 Agent（Agent B）时，期望：

1. Agent A 下发任务 → Agent B **立即返回**「任务已受理，task_id=xxx」
2. Agent B 在后台执行
3. Agent B 完成时 → 向 `callback_url` 推送最终结果
4. Agent A 不阻塞等待，可继续或返回用户「已转交，等待回调」

---

## 当前实现（同步）

```
Agent A (call_agent) → HTTP POST 到 Agent B /a2a
         ↓
Agent B 收到请求，同步执行 Execute（HandleMessage）
         ↓
Agent B 执行完毕 → 返回 HTTP 200 + 结果
         ↓
Agent A 收到 tool_result，继续下一轮 LLM
```

- `CallAgentWithPush` 会阻塞到 Agent B 返回
- PushConfig 只是附加：执行中向 `callback_url` 推送 working/completed，但 HTTP 仍是同步返回

---

## 目标实现（异步下发）

```
Agent A (call_agent, 带 PushConfig) → HTTP POST 到 Agent B /a2a
         ↓
Agent B 收到请求，检测到 PushConfig
         ↓
Agent B 立即返回 202 Accepted + task_id（不执行任务）
         ↓
Agent A 收到 tool_result = "任务已异步受理 task_id=xxx，完成后将推送到 callback_url"
         ↓
Agent B 在后台 goroutine 执行 Execute
         ↓
Agent B 执行完毕 → 向 callback_url 推送最终结果（TaskStatusUpdateEvent completed）
```

---

## 改造点

### 1. Agent B（被调方 / 容器端）需支持异步模式

当请求带 `PushConfig` 时：

- **不再**在请求的 HTTP 处理流程内同步执行 `Execute`
- 将 `Execute` 放入 goroutine 异步执行
- 当前 HTTP 请求立即返回 202，body 含 `task_id`、`status: "accepted"` 等

实现位置：`cmd/agent` 的 A2A Handler，或对 `a2asrv` 的用法做包装。

要点：需要在解析请求后、调用 `Execute` 前判断是否带有 PushConfig；若有则走异步分支。

### 2. call_agent 的 tool_result 处理

当 Agent B 返回 202 时，A2A 客户端会拿到 202 的响应体（含 `task_id`）。

需要：

- 将 `task_id` 和「已受理」语义包装成 `tool_result`
- 在 call_agent 工具描述中约定：主 Agent 在收到「已受理」时应向用户说明「任务已转交，将异步处理，完成后会回调通知」，而不是再等待子 Agent 的结果

### 3. 依赖 a2a-go SDK 对 202 的支持

需确认：

- 服务端返回 202 时，SDK 是否按「任务已受理」处理并结束本次 HTTP 调用
- 客户端 `SendMessage` 在收到 202 时是否返回、返回内容结构是否符合预期

若 SDK 默认只处理 200，可能需要自定义 HTTP 层或扩展 SDK 用法。

### 4. callback_url 的推送

Agent B 在后台执行完成后，通过现有 `HTTPPushSender` 向 `callback_url` 发送 `TaskStatusUpdateEvent`（状态 `completed`，带完整结果）。  
PushConfig 与 callback_url 来源保持不变（从 session metadata 传入）。

---

## 工作量粗略预估

| 模块 | 工作 |
|------|------|
| Agent B 异步接收 | 在 A2A 处理流程中区分 PushConfig，对带 Push 的请求走「202 + 后台 Execute」路径 |
| 客户端适配 | 处理 202 响应，构造合适的 tool_result 供主 Agent 使用 |
| 协议与文档 | 明确异步 call_agent 的约定、202 结构及 Push 的 payload 格式 |

---

## 总结

实现「对其他 Agent 下发异步任务」的核心是：**被调 Agent（Agent B）在收到带 PushConfig 的请求时，改为异步执行并立即返回 202**，配合主 Agent 对 tool_result 的语义约定和 `callback_url` 的 Push 通知。
