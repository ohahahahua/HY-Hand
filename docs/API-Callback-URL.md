# 回调地址 (callback_url) 修改接口文档

> 供外部服务设置/修改 Session 的 Push Notification 回调地址  
> 适用版本：v1.1.0+  
> Base URL: `http://localhost:8081`（生产环境替换为实际 API 地址）

---

## 概述

当 Session 的 `metadata` 中包含 `callback_url` 时，主 API 在调用远程 Agent（`call_agent`）时会自动注入 PushConfig。远程 Agent 在任务状态变更（working / completed / failed）时，会向该 URL 发送 HTTP POST 通知。

本接口供**外部服务**在创建 Session 或对话开始前，设置/修改 `callback_url` 及可选认证信息。

---

## 1. 更新已有 Session 的 callback_url（推荐）

适用于：Session 已存在，需为后续对话启用 Push 通知。

```
PATCH /api/monitoring/sessions/:session_id/metadata
```

### 路径参数

| 参数         | 类型   | 说明     |
|--------------|--------|----------|
| `session_id` | string | 会话 ID  |

### 请求体

```json
{
  "metadata": {
    "callback_url": "https://your-service.com/webhook/a2a-push",
    "callback_token": "your-verification-token",
    "callback_auth_scheme": "Bearer",
    "callback_auth_credentials": "your-bearer-token"
  }
}
```

| 字段                       | 类型   | 必填 | 说明 |
|----------------------------|--------|------|------|
| `metadata`                 | object | 是   | 新的 metadata 内容（整体替换，需包含希望保留的其它字段） |
| `metadata.callback_url`    | string | 否   | Push 回调 URL，需可被 Agent 容器访问 |
| `metadata.callback_token`  | string | 否   | 通知验证 token，会写入 `X-A2A-Notification-Token` header |
| `metadata.callback_auth_scheme` | string | 否   | 认证方式：`Bearer` / `Basic` 等 |
| `metadata.callback_auth_credentials` | string | 否   | 认证凭据（与 auth_scheme 配合使用） |

> **注意**：PATCH 为整体替换 `metadata`。若原 metadata 中有其它字段需保留，请在请求体中一并传入。

### 响应

**200 OK**

```json
{
  "message": "ok"
}
```

**400 Bad Request**

```json
{
  "error": "metadata is required"
}
```

**404 Not Found**

```json
{
  "error": "Session not found"
}
```

### cURL 示例

```bash
# 仅设置 callback_url
curl -X PATCH "http://localhost:8081/api/monitoring/sessions/a1b2c3d4-e5f6-7890-abcd-ef1234567890/metadata" \
  -H "Content-Type: application/json" \
  -d '{"metadata": {"callback_url": "https://your-service.com/webhook/a2a-push"}}'

# 设置 callback_url 及 token（推送到你的服务时带此 header）
curl -X PATCH "http://localhost:8081/api/monitoring/sessions/a1b2c3d4-e5f6-7890-abcd-ef1234567890/metadata" \
  -H "Content-Type: application/json" \
  -d '{
    "metadata": {
      "callback_url": "https://your-service.com/webhook/a2a-push",
      "callback_token": "my-secret-token"
    }
  }'

# 设置 Bearer 认证
curl -X PATCH "http://localhost:8081/api/monitoring/sessions/a1b2c3d4-e5f6-7890-abcd-ef1234567890/metadata" \
  -H "Content-Type: application/json" \
  -d '{
    "metadata": {
      "callback_url": "https://your-service.com/webhook/a2a-push",
      "callback_auth_scheme": "Bearer",
      "callback_auth_credentials": "your-bearer-token"
    }
  }'
```

---

## 2. 创建 Session 时直接传入 callback_url

适用于：由外部服务创建 Session 并 сразу配置回调。

```
POST /api/monitoring/sessions
```

### 请求体

```json
{
  "agent_id": "your-agent-uuid",
  "metadata": {
    "callback_url": "https://your-service.com/webhook/a2a-push",
    "callback_token": "your-verification-token"
  }
}
```

| 字段       | 类型   | 必填 | 说明 |
|------------|--------|------|------|
| `agent_id` | string | 否   | 发起对话的 Agent ID |
| `metadata` | object | 否   | 扩展信息，可含 `callback_url` 等，同 PATCH 的 metadata 结构 |

### 响应

**201 Created**

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "agent_id": "your-agent-uuid",
  "status": "active",
  "metadata": {
    "callback_url": "https://your-service.com/webhook/a2a-push",
    "callback_token": "your-verification-token"
  },
  "messages": null,
  "created_at": "2026-03-05T10:00:00Z",
  "updated_at": "2026-03-05T10:00:00Z",
  "closed_at": null
}
```

### cURL 示例

```bash
curl -X POST "http://localhost:8081/api/monitoring/sessions" \
  -H "Content-Type: application/json" \
  -d '{
    "agent_id": "my-agent-id",
    "metadata": {
      "callback_url": "https://your-service.com/webhook/a2a-push"
    }
  }'
```

---

## 3. 获取当前 metadata（含 callback_url）

检查 Session 的 metadata 是否已正确设置：

```
GET /api/monitoring/sessions/:session_id
```

### 响应示例

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "agent_id": "my-agent-id",
  "status": "active",
  "metadata": {
    "callback_url": "https://your-service.com/webhook/a2a-push"
  },
  "messages": [...],
  "created_at": "2026-03-05T10:00:00Z",
  "updated_at": "2026-03-05T10:05:00Z",
  "closed_at": null
}
```

---

## 生效说明

1. **何时生效**：`callback_url` 在 **下一次** 对话触发 `call_agent` 时生效。已在进行中的请求不会追溯使用。
2. **前置条件**：被调用的远程 Agent 需在配置中启用 `push_notifications: true`。主 API 会校验被调 Agent 的该能力，若不支持则自动降级为普通同步调用，不会报错。
3. **推送方式**：Agent 在任务状态变更时，向 `callback_url` 发送 HTTP POST，body 为 A2A 协议格式的状态更新。
4. **整体替换**：PATCH `/metadata` 会整体替换 metadata。若需保留其它字段，需在请求中一并传入。

---

## 如何排查 callback_url 是否生效

### 调用方（主 API / Test Chat）

查看主 API 日志，搜索 `[CallAgent]`：

| 日志内容 | 含义 |
|----------|------|
| `调用方使用 callback_url: session=xxx url=xxx` | Session 有 callback_url，将尝试 Push |
| `Agent xxx via A2A with push (callback_url 已注入)` | **使用 Push**，请求已附带 PushConfig |
| `Agent xxx via A2A (无 Push，原因: ...)` | **未使用 Push**，原因见下表 |
| `被调方不支持 Push: agent=xxx` | 被调 Agent 未启用 push_notifications，已降级 |

**未使用 callback_url 的常见原因**：
- `session_id 为空`：请求未传 session_id
- `session metadata 中无 callback_url`：Session 未设置 callback_url
- `被调 Agent xxx 未启用 push_notifications`：被调 Agent 配置中需开启 `push_notifications: true`

> **v1.2.0+**：Agent 容器在 `/api/chat` 场景下，若 Session 有 callback_url，call_agent 也会注入 PushConfig，与实际调用场景一致（不再仅 Test Chat 支持）。

### 被调方（Agent 容器）

查看 Agent 容器日志：

**启动时**：

| 日志内容 | 含义 |
|----------|------|
| `被调方 Push 已启用 agent=xxx，收到带 PushConfig 的请求时会向 callback_url 推送状态` | 该 Agent **支持** Push |
| `被调方 Push 未启用 agent=xxx，收到带 PushConfig 的请求将返回 ErrPushNotificationNotSupported` | 该 Agent **不支持** Push |

**收到请求时**：

| 日志内容 | 含义 |
|----------|------|
| `被调方收到带 callback_url 的请求: agent=xxx url=xxx` | 本请求**带有** callback_url，将向该 URL 推送状态 |
| `被调方收到请求（无 callback_url）: agent=xxx` | 本请求**未带** callback_url |

### 决策流程概览

```
调用方：session 有 callback_url？ ─┬─ 否 → 普通 A2A，不打 Push
                                   │
                                   └─ 是 → 被调方支持 push_notifications？
                                            ├─ 否 → 降级为普通 A2A
                                            └─ 是 → CallAgentWithPush，被调方会推送
```

---

## 错误码

| HTTP 状态码 | 场景 |
|-------------|------|
| 200 / 201   | 成功 |
| 400         | 请求体缺失或格式错误 |
| 404         | Session 不存在 |
| 429         | 请求过于频繁（限流） |
| 500         | 服务端内部错误 |
