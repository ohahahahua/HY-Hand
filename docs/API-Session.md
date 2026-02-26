# Session 会话管理 API 文档

> 适用版本：v1.1.0+  
> Base URL: `http://localhost:8081`

## 概述

Session（会话）是 HY-Hand 平台中用于管理多轮对话生命周期的核心实体。每个 Session 由后端统一生成 UUID 作为标识，支持：

- **会话创建与管理**：前端在对话开始前通过 API 获取 SessionID
- **消息持久化**：完整保存/恢复前端 ChatMessage[] 结构，支持会话还原
- **Push Notification 配置**：通过 `metadata` 字段传递 A2A 推送通知的回调信息
- **会话级监控**：关联 TaskExecution 记录，提供调用关系图可视化

---

## 目录

1. [创建会话](#1-创建会话)
2. [获取会话详情](#2-获取会话详情)
3. [列出会话摘要](#3-列出会话摘要)
4. [更新会话 Metadata](#4-更新会话-metadata)
5. [保存会话消息](#5-保存会话消息)
6. [获取会话消息](#6-获取会话消息)
7. [关闭会话](#7-关闭会话)
8. [获取会话调用关系图](#8-获取会话调用关系图)
9. [数据模型](#数据模型)
10. [错误处理](#错误处理)

---

## 1. 创建会话

创建一个空会话，后端生成并返回 SessionID。

```
POST /api/monitoring/sessions
```

### 请求体

所有字段可选，支持空 body。

```json
{
  "agent_id": "agent-uuid",
  "metadata": {
    "callback_url": "https://example.com/webhook",
    "callback_token": "notification-verification-token",
    "callback_auth_scheme": "Bearer",
    "callback_auth_credentials": "auth-token",
    "custom_field": "any-value"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `agent_id` | string | 否 | 发起对话的 Agent ID |
| `metadata` | object | 否 | 扩展信息（第三方接口配置、Push 回调等） |

### 响应

**201 Created**

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "agent_id": "agent-uuid",
  "status": "active",
  "metadata": {
    "callback_url": "https://example.com/webhook",
    "callback_token": "notification-verification-token"
  },
  "messages": null,
  "created_at": "2026-02-11T10:00:00Z",
  "updated_at": "2026-02-11T10:00:00Z",
  "closed_at": null
}
```

### cURL 示例

```bash
# 创建空会话（无参数）
curl -X POST http://localhost:8081/api/monitoring/sessions

# 创建带 Agent 和 Metadata 的会话
curl -X POST http://localhost:8081/api/monitoring/sessions \
  -H "Content-Type: application/json" \
  -d '{
    "agent_id": "my-agent-id",
    "metadata": {
      "callback_url": "https://example.com/webhook"
    }
  }'
```

---

## 2. 获取会话详情

根据 SessionID 获取会话完整信息。

```
GET /api/monitoring/sessions/:session_id
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 响应

**200 OK**

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "agent_id": "agent-uuid",
  "status": "active",
  "metadata": { ... },
  "messages": [ ... ],
  "created_at": "2026-02-11T10:00:00Z",
  "updated_at": "2026-02-11T10:05:00Z",
  "closed_at": null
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
curl http://localhost:8081/api/monitoring/sessions/a1b2c3d4-e5f6-7890-abcd-ef1234567890
```

---

## 3. 列出会话摘要

分页获取会话摘要列表（基于 TaskExecution 聚合）。

```
GET /api/monitoring/sessions?limit=20&offset=0
```

### 查询参数

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `limit` | int | 20 | 每页数量 |
| `offset` | int | 0 | 偏移量 |

### 响应

**200 OK**

```json
{
  "sessions": [
    {
      "session_id": "a1b2c3d4-...",
      "task_count": 5,
      "start_time": "2026-02-11T10:00:00Z",
      "last_time": "2026-02-11T10:30:00Z",
      "last_status": "completed"
    }
  ],
  "total": 42,
  "limit": 20,
  "offset": 0
}
```

### cURL 示例

```bash
curl "http://localhost:8081/api/monitoring/sessions?limit=10&offset=0"
```

---

## 4. 更新会话 Metadata

增量更新会话的 metadata 字段（整体覆盖写入）。

```
PATCH /api/monitoring/sessions/:session_id/metadata
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 请求体

```json
{
  "metadata": {
    "callback_url": "https://new-url.com/webhook",
    "callback_token": "new-token",
    "extra_info": "any-value"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `metadata` | object | **是** | 新的 metadata 内容（整体替换） |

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

### cURL 示例

```bash
curl -X PATCH http://localhost:8081/api/monitoring/sessions/a1b2c3d4-.../metadata \
  -H "Content-Type: application/json" \
  -d '{"metadata": {"callback_url": "https://new-url.com/webhook"}}'
```

---

## 5. 保存会话消息

将前端完整的 ChatMessage[] 数组写入会话，用于后续会话还原。每次调用为整体覆盖写入。

```
PUT /api/monitoring/sessions/:session_id/messages
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 请求体

```json
{
  "messages": [
    {
      "role": "user",
      "content": "你好",
      "time": "10:30:00"
    },
    {
      "role": "assistant",
      "content": "你好！有什么可以帮你的？",
      "blocks": [
        {
          "type": "thinking",
          "content": "用户打了个招呼...",
          "duration": "1.2s",
          "streaming": false,
          "isCollapsed": true
        },
        {
          "type": "content",
          "content": "你好！有什么可以帮你的？",
          "streaming": false
        }
      ],
      "time": "10:30:05"
    }
  ]
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `messages` | JSON array | **是** | 完整的 ChatMessage[] 结构，后端透传存储，不解析内部字段 |

> **重要**：`messages` 字段为 `json.RawMessage` 类型，后端直接透传存储到 PostgreSQL `jsonb` 列，不解析其内部结构。前端可自由定义消息格式，包括 thinking blocks、tool calls、streaming 状态等丰富 UI 元素。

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
  "error": "messages is required and must be a valid JSON array"
}
```

### cURL 示例

```bash
curl -X PUT http://localhost:8081/api/monitoring/sessions/a1b2c3d4-.../messages \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Hello"},
      {"role": "assistant", "content": "Hi there!"}
    ]
  }'
```

---

## 6. 获取会话消息

获取会话的完整消息记录，用于还原对话界面。

```
GET /api/monitoring/sessions/:session_id/messages
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 响应

**200 OK** — `Content-Type: application/json`

直接返回原始 JSON 数组，无外层包裹：

```json
[
  {
    "role": "user",
    "content": "你好",
    "time": "10:30:00"
  },
  {
    "role": "assistant",
    "content": "你好！有什么可以帮你的？",
    "blocks": [ ... ],
    "time": "10:30:05"
  }
]
```

> **注意**：响应直接返回 `ChatMessage[]` 数组，不包含 `{"messages": ...}` 外层结构，以便前端直接使用。

**404 Not Found**

```json
{
  "error": "Session not found"
}
```

### cURL 示例

```bash
curl http://localhost:8081/api/monitoring/sessions/a1b2c3d4-.../messages
```

---

## 7. 关闭会话

将会话状态标记为 `closed`，记录关闭时间。

```
POST /api/monitoring/sessions/:session_id/close
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 响应

**200 OK**

```json
{
  "message": "ok"
}
```

### cURL 示例

```bash
curl -X POST http://localhost:8081/api/monitoring/sessions/a1b2c3d4-.../close
```

---

## 8. 获取会话调用关系图

获取会话中所有 Agent 和 MCP 工具之间的调用关系拓扑图数据。

```
GET /api/monitoring/sessions/:session_id/graph
```

### 路径参数

| 参数 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |

### 响应

**200 OK**

```json
{
  "session_id": "a1b2c3d4-...",
  "tasks": [
    {
      "id": "task-exec-id",
      "task_id": "task-uuid",
      "session_id": "a1b2c3d4-...",
      "user_input": "帮我查询天气",
      "status": "completed",
      "start_time": "2026-02-11T10:00:00Z",
      "end_time": "2026-02-11T10:00:05Z",
      "duration": 5000
    }
  ],
  "nodes": [
    { "id": "agent:agent-001", "label": "Weather Agent", "type": "agent" },
    { "id": "agent:agent-002", "label": "Translator Agent", "type": "agent" },
    { "id": "mcp:https://weather-api.com", "label": "get_weather", "type": "mcp" }
  ],
  "edges": [
    { "source": "agent:agent-001", "target": "agent:agent-002", "type": "a2a", "count": 1 },
    { "source": "agent:agent-001", "target": "mcp:https://weather-api.com", "type": "mcp", "count": 3 }
  ]
}
```

### 节点类型

| type | 说明 |
|------|------|
| `agent` | Agent 节点，ID 格式为 `agent:{agent_id}` |
| `mcp` | MCP 工具节点，ID 格式为 `mcp:{server_url}` |

### 连线类型

| type | 说明 |
|------|------|
| `a2a` | Agent 间 A2A 协议调用 |
| `mcp` | Agent 调用 MCP 工具 |

**404 Not Found**

```json
{
  "error": "Session not found"
}
```

### cURL 示例

```bash
curl http://localhost:8081/api/monitoring/sessions/a1b2c3d4-.../graph
```

---

## 数据模型

### Session

数据库表名：`sessions`

| 字段 | 类型 | 数据库类型 | 说明 |
|------|------|-----------|------|
| `id` | string | `varchar(100)` PK | 后端生成的 UUID |
| `agent_id` | string | `varchar(100)` | 发起对话的 Agent ID |
| `status` | string | `varchar(50)` | 会话状态：`active`（默认）/ `closed` |
| `metadata` | object | `jsonb` | 扩展信息（第三方接口配置等），详见下表 |
| `messages` | JSON array | `jsonb` | 完整的 ChatMessage[] 对话记录 |
| `created_at` | datetime | `timestamp` | 创建时间 |
| `updated_at` | datetime | `timestamp` | 最后更新时间 |
| `closed_at` | datetime? | `timestamp` | 关闭时间（未关闭为 null） |

### Metadata 预定义字段

`metadata` 为开放的 JSON 对象，以下字段用于 A2A Push Notification 集成：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `callback_url` | string | 否 | A2A Push 回调 URL。设置后，A2A 调用时会附带 PushConfig |
| `callback_token` | string | 否 | 通知验证 token，发送到 `X-A2A-Notification-Token` header |
| `callback_auth_scheme` | string | 否 | 认证方式：`Bearer` / `Basic` 等 |
| `callback_auth_credentials` | string | 否 | 认证凭据（与 auth_scheme 配合使用） |

> 除预定义字段外，`metadata` 可存储任意 JSON 键值对。

### SessionSummary（列表接口返回）

| 字段 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |
| `task_count` | int | 该会话包含的任务数 |
| `start_time` | datetime | 第一个任务的开始时间 |
| `last_time` | datetime | 最后一个任务的开始时间 |
| `last_status` | string | 最后一个任务的状态 |

### SessionGraph（调用关系图）

| 字段 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |
| `tasks` | TaskExecution[] | 该会话的所有任务记录 |
| `nodes` | SessionGraphNode[] | 图节点列表 |
| `edges` | SessionGraphEdge[] | 图连线列表 |

**SessionGraphNode**

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | 节点 ID（`agent:{id}` 或 `mcp:{url}`） |
| `label` | string | 显示名称 |
| `type` | string | `agent` / `mcp` |

**SessionGraphEdge**

| 字段 | 类型 | 说明 |
|------|------|------|
| `source` | string | 起始节点 ID |
| `target` | string | 目标节点 ID |
| `type` | string | `a2a` / `mcp` |
| `count` | int | 该连线被触发的次数 |

---

## 错误处理

所有接口错误统一返回格式：

```json
{
  "error": "错误描述信息"
}
```

| HTTP 状态码 | 场景 |
|------------|------|
| 200 | 请求成功 |
| 201 | 创建成功（仅 `POST /sessions`） |
| 400 | 请求参数缺失或格式错误（如 `metadata is required`、`messages` 非法 JSON） |
| 404 | 会话不存在（`Session not found`） |
| 500 | 服务端内部错误（数据库写入失败等） |

---

## 路由汇总

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/api/monitoring/sessions` | 创建会话 |
| `GET` | `/api/monitoring/sessions` | 列出会话摘要 |
| `GET` | `/api/monitoring/sessions/:session_id` | 获取会话详情 |
| `PATCH` | `/api/monitoring/sessions/:session_id/metadata` | 更新 Metadata |
| `PUT` | `/api/monitoring/sessions/:session_id/messages` | 保存消息 |
| `GET` | `/api/monitoring/sessions/:session_id/messages` | 获取消息 |
| `POST` | `/api/monitoring/sessions/:session_id/close` | 关闭会话 |
| `GET` | `/api/monitoring/sessions/:session_id/graph` | 调用关系图 |
