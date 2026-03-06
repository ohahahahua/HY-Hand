# HY-Hand Backend API 文档

> 适用版本：v1.1.0+  
> Base URL: `http://localhost:8081/api`

---

## 目录

- [系统](#系统)
- [Agent 管理](#agent-管理)
- [LLM 配置](#llm-配置)
- [MCP Server 管理](#mcp-server-管理)
- [MCP 外部注册](#mcp-外部注册)
- [监控 - 会话管理](#监控---会话管理)
- [监控 - 任务查询](#监控---任务查询)
- [监控 - 调用记录](#监控---调用记录)
- [Registry（服务注册）](#registry服务注册)
- [Gateway（网关转发）](#gateway网关转发)
- [Deep Research](#deep-research)
- [数据模型](#数据模型)

---

## 系统

### 健康检查

```
GET /health
```

**响应**：
```json
{
  "status": "ok",
  "version": "1.0.0",
  "service": "hy-hand-backend"
}
```

### 系统信息

```
GET /info
```

**响应**：
```json
{
  "name": "HY-Hand Backend API",
  "version": "1.1.0",
  "description": "Agent 管理平台后端服务",
  "endpoints": { "agent": 8, "registry": 8, "llm": 6, "mcp": 9, "mcp_external": 4, "monitoring": 11, "system": 3 }
}
```

---

## Agent 管理

### 列出所有 Agent

```
GET /api/agents
```

**响应**：`Agent[]`

### 创建 Agent

```
POST /api/agents
```

**请求体**：
```json
{
  "name": "My Agent",
  "description": "Agent 描述",
  "config": {
    "system_prompt": "你是一个助手",
    "llm_config_id": "uuid",
    "enable_thinking": true,
    "push_notifications": false,
    "capabilities": [],
    "callable_agents": []
  }
}
```

**响应**：`Agent`（201）

### 获取 Agent 详情

```
GET /api/agents/:id
```

**响应**：`Agent`

### 更新 Agent

```
PUT /api/agents/:id
```

**请求体**：
```json
{
  "name": "Updated Name",
  "description": "Updated description",
  "config": { ... }
}
```

**响应**：`Agent`

### 删除 Agent

```
DELETE /api/agents/:id
```

**响应**：`{"message": "Agent deleted"}`

### 上线 Agent

```
POST /api/agents/:id/start
```

**响应**：`Agent`（status 变为 `running`）

### 下线 Agent

```
POST /api/agents/:id/stop
```

**响应**：`Agent`（status 变为 `stopped`）

### 测试对话（SSE 流式）

```
POST /api/agents/:id/test
```

**请求体**：
```json
{
  "message": "你好",
  "llm_config_id": "uuid",
  "session_id": "session-uuid",
  "system_prompt": "可选，覆盖 Agent 配置",
  "history": [
    { "role": "user", "content": "之前的消息" },
    { "role": "assistant", "content": "之前的回复" }
  ],
  "callable_agents": [
    { "id": "agent-id", "name": "Agent Name", "description": "..." }
  ],
  "stream": true,
  "max_iterations": 5,
  "enable_thinking": true
}
```

**响应**：`text/event-stream`（SSE）

当 `stream=false` 时，响应为：
```json
{
  "message": "回复内容",
  "steps": []
}
```

### 执行任务

```
POST /api/agents/:id/execute
```

**请求体**：
```json
{
  "task_id": "task-uuid",
  "type": "capability_name",
  "data": {},
  "context": {}
}
```

**响应**：`TaskOutput`

### 获取 Agent 启动配置

```
GET /api/agents/:id/bootstrap
```

**响应**：
```json
{
  "data": {
    "id": "agent-id",
    "name": "Agent Name",
    "description": "...",
    "config": {},
    "llm_config": { "provider": "openai", "api_key": "...", "model": "gpt-4" },
    "mcp_servers": [
      { "id": "...", "name": "...", "url": "...", "tools": [] }
    ]
  }
}
```

### 导出所有 Agent

```
GET /api/agents/export
```

**响应**：JSON 文件下载
```json
{
  "version": "1.0",
  "type": "agents",
  "data": [{ "name": "...", "description": "...", "config": {} }]
}
```

### 导入 Agent

```
POST /api/agents/import
```

**请求体**：与导出格式相同

**响应**：
```json
{
  "imported": 3,
  "skipped": 1,
  "errors": []
}
```

### 从提示词提取能力（使用系统 Agent）

```
POST /api/agents/extract-capabilities
```

**请求体**：
```json
{
  "system_prompt": "你是一个翻译助手..."
}
```

**响应**：
```json
{
  "capabilities": [
    { "name": "translate", "description": "翻译文本" }
  ]
}
```

### 获取模型预定义能力

```
GET /api/agents/model-capabilities?llm_config_id=uuid
```

**响应**：
```json
{
  "capabilities": [],
  "description": "...",
  "source": "predefined",
  "provider": "openai",
  "model": "gpt-4"
}
```

### 综合获取能力

```
POST /api/agents/capabilities-combined
```

**请求体**：
```json
{
  "llm_config_id": "uuid",
  "system_prompt": "可选",
  "include_predefined": true,
  "include_custom": true
}
```

### 获取系统 Agent 状态

```
GET /api/agents/system-agent/status?type=capability_extractor
```

### 恢复系统 Agent 默认配置

```
POST /api/agents/system-agent/reset
```

**请求体**：
```json
{
  "system_type": "capability_extractor"
}
```

---

## LLM 配置

### 列出所有配置

```
GET /api/llm/configs
```

**响应**：`LLMConfig[]`

### 创建配置

```
POST /api/llm/configs
```

**请求体**：
```json
{
  "name": "GPT-4 Config",
  "provider": "openai",
  "api_key": "sk-...",
  "base_url": "https://api.openai.com/v1",
  "proxy_url": "",
  "model": "gpt-4",
  "model_type": "chat",
  "capabilities": ["function_calling"],
  "parameters": {},
  "enabled": true,
  "is_default": false
}
```

**响应**：`LLMConfig`

### 获取配置详情

```
GET /api/llm/configs/:id
```

### 更新配置

```
PUT /api/llm/configs/:id
```

### 切换启用/禁用

```
PATCH /api/llm/configs/:id/enabled
```

**请求体**：
```json
{
  "enabled": true,
  "force": false
}
```

### 删除配置

```
DELETE /api/llm/configs/:id?force=false
```

### 获取支持的提供商

```
GET /api/llm/providers
```

### 获取远程模型列表

```
POST /api/llm/fetch-models
```

**请求体**：
```json
{
  "provider": "openai",
  "api_key": "sk-...",
  "base_url": "",
  "proxy_url": ""
}
```

**响应**：`{"models": ["gpt-4", "gpt-3.5-turbo", ...]}`

### 测试代理

```
POST /api/llm/test-proxy
```

**请求体**：
```json
{
  "proxy_urls": ["http://127.0.0.1:7890"],
  "target_url": "https://api.openai.com"
}
```

### 导出/导入配置

```
GET  /api/llm/configs/export
POST /api/llm/configs/import
```

### 获取能力定义

```
GET /api/llm/capabilities?category=...&provider=...
GET /api/llm/model-capabilities?provider=...&model=...
GET /api/llm/configs/:id/capabilities
```

---

## MCP Server 管理

### 列出所有 MCP Server

```
GET /api/mcp/servers
```

**响应**：`MCPServer[]`

### 创建 MCP Server

```
POST /api/mcp/servers
```

**请求体**：`MCPServer`

### 从 URL 解析 MCP Server

```
POST /api/mcp/servers/parse-url
```

**请求体**：
```json
{
  "url": "https://mcp-server.example.com"
}
```

### 获取/更新/删除 MCP Server

```
GET    /api/mcp/servers/:id
PUT    /api/mcp/servers/:id
DELETE /api/mcp/servers/:id
```

### 手动刷新 MCP Server

```
POST /api/mcp/servers/:id/refresh
```

### Agent 绑定 MCP Server

```
POST /api/mcp/bindings
```

**请求体**：
```json
{
  "agent_id": "agent-uuid",
  "mcp_server_id": "server-uuid",
  "enabled": true
}
```

### 解绑

```
DELETE /api/mcp/bindings?agent_id=...&mcp_server_id=...
```

### 获取 Agent 已绑定的 MCP Server

```
GET /api/mcp/agents/:agent_id/servers
```

---

## MCP 外部注册

> 外部 MCP Server 通过 Push 模式主动注册到平台

### API 文档（公开）

```
GET /api/external/mcp/docs
```

### 注册（需 API Key）

```
POST /api/external/mcp/register
Authorization: Bearer <api_key>
```

**请求体**：
```json
{
  "url": "https://my-mcp-server.com",
  "mcp_token": "optional-token",
  "version_token": "v1"
}
```

### 心跳（需 MCP Token）

```
POST /api/external/mcp/heartbeat
Authorization: Bearer <mcp_token>
```

**请求体**：
```json
{
  "version_token": "v1"
}
```

### 获取注册信息

```
GET /api/external/mcp/info
Authorization: Bearer <mcp_token>
```

### 注销

```
DELETE /api/external/mcp/unregister
Authorization: Bearer <mcp_token>
```

---

## 监控 - 会话管理

### 创建会话

```
POST /api/monitoring/sessions
```

**请求体**（所有字段可选）：
```json
{
  "agent_id": "agent-uuid",
  "metadata": {
    "callback_url": "https://example.com/webhook",
    "callback_token": "verification-token",
    "callback_auth_scheme": "Bearer",
    "callback_auth_credentials": "auth-token"
  }
}
```

**响应**（201）：
```json
{
  "id": "session-uuid",
  "agent_id": "agent-uuid",
  "status": "active",
  "metadata": { ... },
  "messages": null,
  "created_at": "2026-02-11T10:00:00Z",
  "updated_at": "2026-02-11T10:00:00Z",
  "closed_at": null
}
```

> **metadata 支持的 Push Notification 字段**：
> | 字段 | 必填 | 说明 |
> |------|------|------|
> | `callback_url` | 是 | A2A Push 回调 URL |
> | `callback_token` | 否 | 验证 token（`X-A2A-Notification-Token` header） |
> | `callback_auth_scheme` | 否 | 认证方式（`Bearer` / `Basic`） |
> | `callback_auth_credentials` | 否 | 认证凭据 |

### 获取会话详情

```
GET /api/monitoring/sessions/:session_id
```

**响应**：`Session`

### 更新会话 Metadata

```
PATCH /api/monitoring/sessions/:session_id/metadata
```

**请求体**：
```json
{
  "metadata": {
    "callback_url": "https://new-url.com/webhook"
  }
}
```

### 关闭会话

```
POST /api/monitoring/sessions/:session_id/close
```

**响应**：`{"message": "ok"}`

### 保存会话消息

```
PUT /api/monitoring/sessions/:session_id/messages
```

**请求体**：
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
        { "type": "content", "content": "你好！有什么可以帮你的？", "streaming": false }
      ],
      "time": "10:30:05"
    }
  ]
}
```

> `messages` 字段为完整的前端 `ChatMessage[]` 结构，后端透传存储，不解析具体结构。

### 获取会话消息（还原会话）

```
GET /api/monitoring/sessions/:session_id/messages
```

**响应**：直接返回原始 JSON 数组（`ChatMessage[]`）

### 列出会话摘要

```
GET /api/monitoring/sessions?limit=20&offset=0
```

**响应**：
```json
{
  "sessions": [
    {
      "session_id": "uuid",
      "task_count": 5,
      "start_time": "2026-02-11T10:00:00Z",
      "last_time": "2026-02-11T10:30:00Z",
      "last_status": "completed"
    }
  ],
  "total": 100,
  "limit": 20,
  "offset": 0
}
```

### 获取会话调用关系图

```
GET /api/monitoring/sessions/:session_id/graph
```

**响应**：
```json
{
  "session_id": "uuid",
  "tasks": [],
  "nodes": [
    { "id": "agent:xxx", "label": "Agent Name", "type": "agent" },
    { "id": "mcp:url", "label": "Tool Name", "type": "mcp" }
  ],
  "edges": [
    { "source": "agent:a", "target": "agent:b", "type": "a2a", "count": 2 },
    { "source": "agent:a", "target": "mcp:url", "type": "mcp", "count": 1 }
  ]
}
```

---

## 监控 - 任务查询

### 列出任务

```
GET /api/monitoring/tasks?limit=20&offset=0&status=completed&session_id=uuid
```

**响应**：
```json
{
  "tasks": [ TaskExecution, ... ],
  "total": 100,
  "limit": 20,
  "offset": 0
}
```

### 获取任务详情

```
GET /api/monitoring/tasks/:task_id
```

**响应**：`TaskExecution`

---

## 监控 - 调用记录

### Agent 调用记录

```
GET /api/monitoring/tasks/:task_id/agent-calls
GET /api/monitoring/agent-calls?task_id=...&agent_id=...&limit=100
```

**响应**：`AgentCall[]`

### LLM 调用记录

```
GET /api/monitoring/tasks/:task_id/llm-calls
GET /api/monitoring/llm-calls?task_id=...&agent_id=...&provider=...&limit=100
```

**响应**：`LLMCall[]`

### 工具调用记录

```
GET /api/monitoring/tasks/:task_id/tool-calls
GET /api/monitoring/tool-calls?task_id=...&tool_type=mcp|a2a&limit=100
```

**响应**：`ToolCall[]`

---

## Registry（服务注册）

### 列出已注册 Agent

```
GET /api/registry/agents
```

### 注册 Agent

```
POST /api/registry/agents
```

### 获取/更新/注销 Agent

```
GET    /api/registry/agents/:id
PUT    /api/registry/agents/:id
DELETE /api/registry/agents/:id
```

### 心跳

```
POST /api/registry/agents/:id/heartbeat
```

### 按能力查询

```
GET /api/registry/capabilities/:capability
```

### 统计信息

```
GET /api/registry/stats
```

---

## Gateway（网关转发）

### 列出路由

```
GET /api/gateway/routes
```

### 获取 Agent 信息

```
GET /api/gateway/:agent_id
```

### 转发消息

```
POST /api/gateway/:agent_id
```

### 通用转发

```
Any /api/gateway/:agent_id/*path
```

---

## Deep Research

### 启动研究任务

```
POST /api/research/start
```

**请求体**：
```json
{
  "llm_config_id": "uuid",
  "query": "研究问题",
  "file_stores": []
}
```

### 流式研究（SSE）

```
POST /api/research/stream
```

**请求体**：同上

### 列出研究任务

```
GET /api/research/tasks
```

### 获取任务状态

```
GET /api/research/tasks/:task_id
```

### 取消任务

```
POST /api/research/tasks/:task_id/cancel
```

### 删除任务

```
DELETE /api/research/tasks/:task_id
```

---

## 数据模型

### Agent

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `name` | string | Agent 名称 |
| `description` | string | 描述 |
| `config` | jsonb | 配置（含 system_prompt, llm_config_id, push_notifications 等） |
| `status` | string | `stopped` / `running` |
| `is_system` | bool | 是否系统 Agent |
| `system_type` | string | 系统 Agent 类型 |
| `created_at` | datetime | 创建时间 |
| `updated_at` | datetime | 更新时间 |

### Session

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键（后端生成） |
| `agent_id` | string | 发起对话的 Agent ID |
| `status` | string | `active` / `closed` |
| `metadata` | jsonb | 第三方接口信息（callback_url 等） |
| `messages` | jsonb | 对话消息记录（完整 ChatMessage[] 结构） |
| `created_at` | datetime | 创建时间 |
| `updated_at` | datetime | 更新时间 |
| `closed_at` | datetime | 关闭时间 |

### TaskExecution

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `task_id` | string | 任务 ID |
| `session_id` | string | 所属会话 ID |
| `user_input` | string | 用户输入 |
| `status` | string | `running` / `completed` / `failed` |
| `start_time` | datetime | 开始时间 |
| `end_time` | datetime | 结束时间 |
| `duration` | int64 | 执行时长（毫秒） |
| `root_span_id` | string | 根 Span ID |
| `error` | string | 错误信息 |
| `result` | jsonb | 执行结果 |

### AgentCall

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `task_id` | string | 所属任务 ID |
| `span_id` | string | Span ID |
| `parent_span_id` | string | 父 Span ID |
| `agent_id` | string | 被调用的 Agent ID |
| `agent_name` | string | Agent 名称 |
| `input` | jsonb | 输入参数 |
| `output` | jsonb | 输出结果 |
| `status` | string | `running` / `completed` / `failed` |
| `start_time` | datetime | 开始时间 |
| `end_time` | datetime | 结束时间 |
| `duration` | int64 | 执行时长（毫秒） |
| `handoff_to` | string | Handoff 目标 Agent |

### LLMCall

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `task_id` | string | 所属任务 ID |
| `span_id` | string | Span ID |
| `agent_id` | string | 调用方 Agent ID |
| `provider` | string | LLM 提供商 |
| `model` | string | 模型名称 |
| `input_messages` | jsonb | 输入消息列表 |
| `output_message` | jsonb | 输出消息 |
| `thinking_process` | text | 思考过程 |
| `prompt_tokens` | int | Prompt token 数 |
| `completion_tokens` | int | Completion token 数 |
| `total_tokens` | int | 总 token 数 |
| `cost` | decimal | 成本（美元） |
| `duration` | int64 | 执行时长（毫秒） |

### ToolCall

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `task_id` | string | 所属任务 ID |
| `span_id` | string | Span ID |
| `parent_span_id` | string | 父 Span ID |
| `tool_type` | string | `mcp` / `a2a` |
| `tool_name` | string | 工具名称 |
| `server_url` | string | MCP Server URL（仅 MCP） |
| `agent_id` | string | 目标 Agent ID（仅 A2A） |
| `input` | jsonb | 输入参数 |
| `output` | text | 输出结果 |
| `status` | string | `running` / `completed` / `failed` |
| `duration` | int64 | 执行时长（毫秒） |

### LLMConfig

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | UUID 主键 |
| `name` | string | 配置名称 |
| `provider` | string | 提供商（openai, qwen, custom 等） |
| `api_key` | string | API 密钥 |
| `base_url` | string | API 地址 |
| `proxy_url` | string | 代理地址 |
| `model` | string | 模型名称 |
| `enabled` | bool | 是否启用 |

---

## 错误响应

所有错误统一格式：

```json
{
  "error": "错误描述信息"
}
```

常见 HTTP 状态码：

| 状态码 | 说明 |
|--------|------|
| 200 | 成功 |
| 201 | 创建成功 |
| 400 | 请求参数错误 |
| 404 | 资源不存在 |
| 429 | 请求频率超限（200次/分钟） |
| 500 | 服务端错误 |
