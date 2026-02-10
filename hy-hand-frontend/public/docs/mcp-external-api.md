# MCP 外部注册 API

> 外部 MCP Server 通过此 API 主动注册到 HY-Hand 平台，实现工具自动发现和管理。

- **协议版本**: 1.0
- **API 前缀**: `/api/external/mcp`
- **数据格式**: JSON

---

## 概述

外部 MCP Server 通过此 API 主动注册到 HY-Hand 平台。平台先签发 `external_mcp_id`，MCP 后续携带该稳定身份注册。注册后，平台会调用 MCP URL，通过标准 MCP 协议（`initialize` + `tools/list`）自动拉取服务信息和工具列表。

### 工作流程

1. **签发身份** — MCP Server 调用 `POST /issue-id` 获取 `external_mcp_id` 并持久化保存
2. **注册** — MCP Server 调用 `POST /register` 提交 `external_mcp_id + url`
3. **自动发现** — HY-Hand 连接 MCP URL，通过 MCP 协议获取服务名称、描述和工具列表
4. **心跳保活** — MCP Server 定期发送心跳，保持在线状态
5. **变更检测** — 若工具发生变更，MCP Server 更新 `version_token`，平台自动重新拉取配置
6. **优雅下线** — MCP Server 停止前调用注销接口

---

## 认证方式

本 API 使用两种认证方式：

### 注册阶段 — API Key

| 项目 | 说明 |
|------|------|
| **类型** | API Key |
| **Header** | `X-API-Key` |
| **说明** | `issue-id` 和 `register` 阶段都需在请求头中携带平台分配的全局 API Key |

```bash
# 示例
curl -H "X-API-Key: your-api-key-here" ...
```

### 运行阶段 — Bearer Token

| 项目 | 说明 |
|------|------|
| **类型** | Bearer Token |
| **Header** | `Authorization` |
| **格式** | `Bearer <mcp_token>` |
| **说明** | 注册成功后返回的 `mcp_token`，用于心跳、查询、注销操作 |

```bash
# 示例
curl -H "Authorization: Bearer your-mcp-token" ...
```

> **注意**: `mcp_token` 是 MCP Server 的运行身份凭证，请妥善保管。`external_mcp_id` 是 MCP 的稳定身份标识，也需要持久化保存。

---

## API 端点

### POST /api/external/mcp/issue-id

**签发 external_mcp_id**

由平台签发外部 MCP 的稳定身份 ID。MCP 端应在首次部署时获取一次，并持久化保存用于后续所有注册请求。

**认证**: `X-API-Key`

#### 请求示例

```bash
curl -X POST https://your-domain.com/api/external/mcp/issue-id \
  -H "X-API-Key: your-api-key"
```

#### 响应示例

```json
{
  "code": 0,
  "message": "issued",
  "data": {
    "external_mcp_id": "550e8400-e29b-41d4-a716-446655440000"
  }
}
```

---

### POST /api/external/mcp/register

**注册 MCP Server**

外部 MCP 提交 `external_mcp_id` 和 URL，HY-Hand 通过标准 MCP 协议从该 URL 拉取信息并注册。**同一 `external_mcp_id` 重复注册为幂等操作**（URL 变化时自动更新）。

**认证**: `X-API-Key`

#### 请求参数

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `external_mcp_id` | string | 是 | 平台签发的外部 MCP 稳定身份 ID |
| `url` | string | 是 | MCP Server 的可访问 URL（允许变更） |
| `version_token` | string | 否 | 当前版本标识，用于后续变更检测 |

#### 请求示例

```bash
curl -X POST https://your-domain.com/api/external/mcp/register \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
    "url": "https://my-mcp-server.example.com/mcp",
    "version_token": "v1-abc123def"
  }'
```

#### 响应示例

**成功 — 新注册 (200)**:

```json
{
  "code": 0,
  "message": "registered",
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
    "external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
    "mcp_token": "a1b2c3d4e5f6...（64位十六进制字符串）",
    "name": "My MCP Server",
    "description": "A powerful tool server",
    "tools_count": 5,
    "created": true
  }
}
```

**成功 — 已存在 (200)**:

```json
{
  "code": 0,
  "message": "already registered",
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
    "external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
    "mcp_token": "a1b2c3d4e5f6...（之前的 Token）",
    "name": "My MCP Server",
    "tools_count": 5,
    "created": false
  }
}
```

**失败 — API Key 无效 (401)**:

```json
{
  "code": 1001,
  "message": "API Key 无效"
}
```

**失败 — 无法连接 MCP URL (502)**:

```json
{
  "code": 1003,
  "message": "无法从 MCP URL 获取信息: connection refused"
}
```

---

### POST /api/external/mcp/heartbeat

**发送心跳**

定期发送心跳保持在线状态。携带 `version_token`，若与平台存储的版本不同，则自动触发重新拉取 MCP 信息。

**认证**: `Bearer <mcp_token>`

#### 请求参数

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `version_token` | string | 是 | 当前版本标识（内容变化时此值应变化） |

#### 请求示例

```bash
curl -X POST https://your-domain.com/api/external/mcp/heartbeat \
  -H "Authorization: Bearer your-mcp-token" \
  -H "Content-Type: application/json" \
  -d '{
    "version_token": "v1-abc123def"
  }'
```

#### 响应示例

**无变更 (200)**:

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "refreshed": false
  }
}
```

**检测到变更，已重新拉取 (200)**:

```json
{
  "code": 0,
  "message": "refreshed",
  "data": {
    "refreshed": true,
    "tools_count": 7,
    "previous_version": "v1-abc123def",
    "current_version": "v2-xyz789ghi"
  }
}
```

> **建议**: 心跳间隔推荐 **60 秒**。超过 180 秒未收到心跳，平台将自动标记该 MCP 为离线。

---

### GET /api/external/mcp/info

**查看注册信息**

查看当前 MCP Server 在平台中的注册状态和详细信息。

**认证**: `Bearer <mcp_token>`

#### 请求示例

```bash
curl https://your-domain.com/api/external/mcp/info \
  -H "Authorization: Bearer your-mcp-token"
```

#### 响应示例

```json
{
  "code": 0,
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
    "external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "My MCP Server",
    "description": "A powerful tool server",
    "url": "https://my-mcp-server.example.com/mcp",
    "enabled": true,
    "version_token": "v1-abc123def",
    "tools_count": 5,
    "last_heartbeat": "2026-02-10T12:00:00Z",
    "registered_at": "2026-02-10T10:00:00Z"
  }
}
```

---

### DELETE /api/external/mcp/unregister

**注销 MCP Server**

MCP Server 优雅下线时调用。会删除注册记录和所有 Agent 绑定关系。

**认证**: `Bearer <mcp_token>`

#### 请求示例

```bash
curl -X DELETE https://your-domain.com/api/external/mcp/unregister \
  -H "Authorization: Bearer your-mcp-token"
```

#### 响应示例

```json
{
  "code": 0,
  "message": "unregistered"
}
```

---

### GET /api/external/mcp/docs

**查看本文档（JSON 格式）**

返回外部 MCP 注册 API 的结构化 JSON 文档，适合程序解析。

**认证**: 无需认证

```bash
curl https://your-domain.com/api/external/mcp/docs
```

---

## Version Token 规范

`version_token` 是 MCP Server 自行生成的版本标识字符串，用于高效检测配置变更。

| 项目 | 说明 |
|------|------|
| **生成方** | MCP Server 自行生成 |
| **比对方式** | HY-Hand 进行字符串比对 |
| **最大长度** | 255 字符 |
| **核心原则** | 内容不变则 token 不变；内容变了 token 必须变 |

### 推荐生成方式

对工具配置内容取 SHA256 hash：

```bash
# 示例：对工具列表 JSON 取 hash
echo -n '{"tools":[...]}' | sha256sum | awk '{print "v1-"$1}'
# 输出: v1-a1b2c3d4e5f67890abcdef...
```

```javascript
// Node.js 示例
const crypto = require('crypto');
const hash = crypto.createHash('sha256')
  .update(JSON.stringify(toolsConfig))
  .digest('hex');
const versionToken = `v1-${hash.substring(0, 16)}`;
```

```python
# Python 示例
import hashlib, json
hash = hashlib.sha256(json.dumps(tools_config).encode()).hexdigest()
version_token = f"v1-{hash[:16]}"
```

---

## 心跳机制

| 项目 | 说明 |
|------|------|
| **推荐间隔** | 60 秒 |
| **超时阈值** | 180 秒（连续 3 次心跳未到达） |
| **超时行为** | 标记 `Enabled = false`，**不删除记录** |
| **恢复机制** | 重新发送心跳后自动恢复 `Enabled = true` |

> 即使 MCP 因心跳超时被标记为离线，其注册信息不会被删除。MCP Server 恢复后只需重新发送心跳即可自动恢复上线。

---

## 错误码

| 错误码 | 说明 |
|--------|------|
| `1001` | API Key 无效或缺失 |
| `1002` | 请求参数错误（如缺少 `external_mcp_id` 或 `url`） |
| `1003` | 无法连接到 MCP URL |
| `1004` | MCP URL 返回非标准协议响应 |
| `1005` | 请求过于频繁（限流） |
| `1099` | 内部服务错误 |
| `2001` | MCP Token 无效或缺失 |
| `2002` | MCP 记录不存在 |
| `2003` | 版本变更时重新拉取失败 |

---

## 快速开始

完整的注册和保活流程示例：

### 第一步：获取 external_mcp_id（首次部署获取一次并持久化）

```bash
curl -X POST https://your-domain.com/api/external/mcp/issue-id \
  -H "X-API-Key: your-api-key"
```

### 第二步：注册

```bash
curl -X POST https://your-domain.com/api/external/mcp/register \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "external_mcp_id": "your-issued-id",
    "url": "https://your-mcp.com/mcp",
    "version_token": "v1-init"
  }'
```

注册成功后，保存返回的 `mcp_token` 用于后续操作。

### 第三步：定期心跳（每 60 秒）

```bash
curl -X POST https://your-domain.com/api/external/mcp/heartbeat \
  -H "Authorization: Bearer <mcp_token>" \
  -H "Content-Type: application/json" \
  -d '{
    "version_token": "v1-abc123"
  }'
```

### 第四步：查看注册信息

```bash
curl https://your-domain.com/api/external/mcp/info \
  -H "Authorization: Bearer <mcp_token>"
```

### 第五步：优雅下线

```bash
curl -X DELETE https://your-domain.com/api/external/mcp/unregister \
  -H "Authorization: Bearer <mcp_token>"
```

---

## SDK / 集成建议

如果你正在开发一个 MCP Server 并希望接入 HY-Hand 平台，建议在启动逻辑中加入：

1. **启动时检查 `external_mcp_id`** — 本地没有就先调用 `issue-id` 获取并持久化
2. **启动时注册** — 服务启动后调用注册接口（携带 `external_mcp_id`）
3. **定时心跳** — 每 60 秒发送一次心跳，携带当前 `version_token`
4. **配置变更时更新 token** — 当工具列表发生变化时，生成新的 `version_token`
5. **关闭时注销** — 监听 `SIGTERM` / `SIGINT` 信号，优雅下线时调用注销接口

```javascript
// Node.js 伪代码示例
const externalMcpId = await loadOrIssueExternalMcpId(API_KEY);
const mcpToken = await register(externalMcpId, MCP_URL, API_KEY);

setInterval(() => {
  heartbeat(mcpToken, currentVersionToken);
}, 60000);

process.on('SIGTERM', async () => {
  await unregister(mcpToken);
  process.exit(0);
});
```
