# 外部平台调用已上线 Agent 接口文档

> 适用版本：v1.1.0+  
> 文档范围：`hy-hand-backend` 已上线 Agent 的外部调用

## 1. 概述

当 Agent 已在平台中上线（`status=running` 且已注册到 Registry）后，外部系统可通过以下两种方式调用：

1. **直连 Agent 路由（推荐）**：`/agents/{agent_id}/api/chat` 或 `/agents/{agent_id}/a2a`
2. **通过平台 Gateway 转发**：`/api/gateway/{agent_id}/*path`

推荐优先使用直连 Agent 路由，路径更稳定，语义更清晰。

> 对话场景建议：后续轮次应传 `session_id` 复用会话；首轮可不传，后端会自动创建并回传。

---

## 2. 调用前置条件

调用前请确保：

1. Agent 已上线：
   - `POST /api/agents/{id}/start`
2. Agent 已注册到 Registry：
   - `GET /api/registry/agents/{id}` 返回 200
3. 路由已生成（可选检查）：
   - `GET /api/gateway/routes` 可见该 `agent_id` 对应路由
4. （可选）预创建会话：
   - `POST /api/monitoring/sessions` 主动获取 `session_id`

会话创建示例：

```bash
curl -X POST "http://localhost:8081/api/monitoring/sessions" \
  -H "Content-Type: application/json" \
  -d '{
    "agent_id": "your-agent-id"
  }'
```

---

## 3. 接口一：直连已上线 Agent（推荐）

### 3.1 非流式对话

**Endpoint**

```http
POST /agents/{agent_id}/api/chat
Content-Type: application/json
```

**请求体**

```json
{
  "message": "请总结这段文本",
  "session_id": "your-session-id",
  "stream": false,
  "history": [
    { "role": "user", "content": "上一轮问题" },
    { "role": "assistant", "content": "上一轮回答" }
  ]
}
```

字段说明：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `message` | string | 是 | 当前用户输入 |
| `session_id` | string | 否 | 会话 ID；首轮可不传，后端自动创建，后续复用同一个 ID |
| `stream` | boolean | 否 | 是否流式返回，默认 `true` |
| `history` | array | 否 | 历史对话，元素为 `{role, content}`；为空时后端自动按 `session_id` 恢复历史 |

**响应（200）**

```json
{
  "session_id": "generated-or-input-session-id",
  "response": "这是总结结果",
  "steps": []
}
```

---

### 3.2 SSE 流式对话

**Endpoint**

```http
POST /agents/{agent_id}/api/chat
Content-Type: application/json
Accept: text/event-stream
```

**请求体**

```json
{
  "message": "请按步骤分析这个需求",
  "session_id": "your-session-id",
  "stream": true,
  "history": []
}
```

**SSE 事件类型（常见）**

- `thinking`：模型思考过程 token
- `token`：正文 token
- `tool_call`：工具/子 Agent 调用开始
- `tool_result`：工具/子 Agent 调用结果
- `tool_error`：工具/子 Agent 调用失败
- `conclusion`：本轮结论片段
- `session`：会话信息（`{ "session_id": "..." }`）
- `final`：最终消息（结构通常为 `{ "message": "...", "session_id": "..." }`）
- `done`：流结束
- `error`：执行错误

---

### 3.3 cURL 示例

非流式：

```bash
curl -X POST "http://localhost:8081/agents/your-agent-id/api/chat" \
  -H "Content-Type: application/json" \
  -d '{
    "message": "你好",
    "session_id": "your-session-id",
    "stream": false
  }'
```

流式（SSE）：

```bash
curl -N -X POST "http://localhost:8081/agents/your-agent-id/api/chat" \
  -H "Content-Type: application/json" \
  -H "Accept: text/event-stream" \
  -d '{
    "message": "请给我一个分步方案",
    "session_id": "your-session-id",
    "stream": true
  }'
```

---

### 3.4 `session_id` 与 `history` 使用规则（重点）

后端当前的上下文装配优先级如下：

1. 如果请求里传了 `history` 且非空：**优先使用该 `history`**
2. 如果 `history` 为空且有 `session_id`：从该会话已保存消息自动恢复历史
3. 如果 `history` 为空且没传 `session_id`：视为首轮对话，无历史上下文

你可以按下面规则对接：

| 场景 | 是否传 `session_id` | 是否传 `history` | 推荐做法 |
|------|----------------------|------------------|----------|
| 首轮发起对话 | 否（可选） | 否 | 不传 `session_id`，后端自动创建并返回 |
| 正常续聊（推荐） | 是 | 否 | 只传 `session_id`，由后端自动恢复历史 |
| 客户端自带完整历史重放 | 是（建议） | 是 | 传完整 `history`，后端按传入历史执行 |
| 强制新开会话 | 否 / 新 ID | 否 | 不传或更换 `session_id` |

注意事项：

- `session_id` 用于会话绑定与持久化，不等于历史内容本身。
- 继续对话时建议始终复用同一个 `session_id`。
- 传了不存在的 `session_id` 会返回 `session not found`。

#### 示例 A：首轮（不传 `session_id`）

请求：

```json
{
  "message": "你好，介绍一下你自己",
  "stream": false
}
```

响应（示例）：

```json
{
  "session_id": "2a3567d1-xxxx-xxxx-xxxx-8f3f6f5e9abc",
  "response": "你好，我是...",
  "steps": []
}
```

#### 示例 B：续聊（只传 `session_id`，不传 `history`）

请求：

```json
{
  "message": "继续上一个话题，给我 3 条建议",
  "session_id": "2a3567d1-xxxx-xxxx-xxxx-8f3f6f5e9abc",
  "stream": false
}
```

此时后端会自动从该会话恢复上下文并续聊。

#### 示例 C：客户端控制历史（传 `history`）

请求：

```json
{
  "message": "基于以上内容做总结",
  "session_id": "2a3567d1-xxxx-xxxx-xxxx-8f3f6f5e9abc",
  "history": [
    { "role": "user", "content": "问题1" },
    { "role": "assistant", "content": "回答1" }
  ],
  "stream": false
}
```

此时以后端收到的 `history` 为准。

---

## 4. 接口二：通过 Gateway 转发调用

### 4.1 转发到 Agent chat

**Endpoint**

```http
POST /api/gateway/{agent_id}/api/chat
Content-Type: application/json
```

**请求体**

与 `POST /agents/{agent_id}/api/chat` 完全一致。

**cURL 示例**

```bash
curl -X POST "http://localhost:8081/api/gateway/your-agent-id/api/chat" \
  -H "Content-Type: application/json" \
  -d '{
    "message": "帮我生成一个测试计划",
    "session_id": "your-session-id",
    "stream": false
  }'
```

---

### 4.2 Gateway 查询与诊断接口

```http
GET /api/gateway/routes
GET /api/gateway/{agent_id}
```

用途：

- 查看当前可转发路由
- 检查指定 Agent 是否可达

---

## 5. A2A 协议调用（对接 A2A 客户端场景）

如果外部平台本身支持 A2A JSON-RPC，可直接调用：

```http
POST /agents/{agent_id}/a2a
Content-Type: application/json
```

以及 Agent Card：

```http
GET /agents/{agent_id}/.well-known/agent-card.json
```

> 说明：推荐仅在已有 A2A SDK/协议栈的场景使用。普通业务系统建议使用 `/api/chat`。

---

## 6. 常见错误与排查

### 6.1 404 Agent not found / route not found

可能原因：

- Agent 未上线或已下线
- Registry 中不存在该 Agent
- 路由尚未同步完成

排查顺序：

1. `GET /api/agents/{id}` 检查 `status`
2. `GET /api/registry/agents/{id}` 检查注册状态
3. `GET /api/gateway/routes` 检查路由

---

### 6.2 500 / 502 调用失败

可能原因：

- Agent 容器异常
- 下游 LLM 配置不可用
- Agent 内部工具调用失败

建议：

- 先用非流式 `stream=false` 快速验证
- 再切换流式定位具体失败阶段（看 `tool_error` / `error` 事件）

---

### 6.3 返回提示 Agent 未注册或未运行

这类错误通常表示平台内部调用链只允许“已上线 Agent”。  
需先执行上线操作并确认 Registry 可见：

```http
POST /api/agents/{id}/start
GET  /api/registry/agents/{id}
```

---

### 6.4 返回 `session not found`

说明传入的会话不存在。

修复步骤：

1. 先创建会话：`POST /api/monitoring/sessions`，或首轮不传让后端自动创建
2. 使用返回的 `session_id` 继续后续轮次

---

## 7. 最小联调流程（推荐）

1. 创建并配置 Agent（含 `llm_config_id`）
2. 上线 Agent：`POST /api/agents/{id}/start`
3. 健康检查：
   - `GET /api/registry/agents/{id}`
   - `GET /api/gateway/{id}`
4. 首轮调用（不传 `session_id`）：
   - `POST /agents/{id}/api/chat`
   - 从响应体 `session_id`（或响应头 `X-Session-ID`）拿到会话 ID
5. 后续续聊（传 `session_id`，可不传 `history`）：
   - `POST /agents/{id}/api/chat`
6. 需要代理层时切到：
   - `POST /api/gateway/{id}/api/chat`

