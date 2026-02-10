# MCP 外部注册与自动发现功能

## 功能概述

支持外部 MCP Server 通过两种模式接入 HY-Hand 平台：

1. **Push 模式**：外部 MCP 主动调用注册接口，提交自身 URL，由 HY-Hand 通过标准 MCP 协议拉取信息
2. **Pull 模式**：管理员在后台添加第三方 MCP URL，HY-Hand 定时轮询拉取最新配置

**核心原则**：不论哪种模式，MCP 的元数据（名称、工具列表、能力等）始终由 HY-Hand 通过标准 MCP 协议（`initialize` + `tools/list`）从 MCP URL 主动拉取，确保数据一致性和安全性。

## 功能日期

- **设计日期**：2026年2月10日
- **预计开发周期**：5 天

---

## 一、架构设计

### 整体架构

```
┌─────────────────────────────────────────────────────────────┐
│                       HY-Hand 平台                           │
│                                                             │
│  ┌─────────────────┐      ┌─────────────────┐              │
│  │  Push 接收器     │      │  Pull 调度器     │              │
│  │  接受注册 + 心跳  │      │  定时轮询拉取    │              │
│  └────────┬────────┘      └────────┬────────┘              │
│           │                        │                        │
│           ▼                        ▼                        │
│  ┌──────────────────────────────────────────┐               │
│  │          MCP 发现引擎                     │               │
│  │  ParseServerFromURL()                    │               │
│  │  initialize + tools/list                 │               │
│  │  （统一的 MCP 协议拉取能力）               │               │
│  └────────────────────┬─────────────────────┘               │
│                       │                                     │
│                       ▼                                     │
│  ┌──────────────────────────────────────────┐               │
│  │          MCPServer 数据库                 │               │
│  │  source: manual / push / pull            │               │
│  └──────────────────────────────────────────┘               │
│                                                             │
└─────────────────────────────────────────────────────────────┘
        ▲                                    │
        │ 注册/心跳                           │ 轮询拉取
        │                                    ▼
┌───────┴────────┐                ┌──────────────────┐
│  内部/合作方     │                │  第三方 MCP 服务   │
│  MCP 服务       │                │  (Composio 等)    │
│  （主动推送）    │                │  （被动被拉取）    │
└────────────────┘                └──────────────────┘
```

### 数据流

```
Push 模式:
  外部MCP → POST /register {url, api_key}
         → HY-Hand 调用 url (initialize + tools/list)
         → 保存到数据库 (source=push)
         → 返回 {mcp_id, mcp_token}
         → 外部MCP 定期心跳 {mcp_token, version_token}
         → version_token 变化时重新拉取

Pull 模式:
  管理员 → 后台添加 URL + 设定轮询间隔
        → HY-Hand 立即拉取 (initialize + tools/list)
        → 保存到数据库 (source=pull)
        → Pull 调度器按间隔轮询
        → 对比 tools_hash，变化时更新
```

---

## 二、数据模型变更

### MCPServer 模型扩展

在现有 `MCPServer` 基础上新增以下字段：

```go
type MCPServer struct {
    // ---- 原有字段（保持不变）----
    ID          string    `gorm:"type:varchar(100);primaryKey" json:"id"`
    Name        string    `gorm:"type:varchar(255);not null" json:"name"`
    Description string    `gorm:"type:text" json:"description"`
    URL         string    `gorm:"type:varchar(255);not null" json:"url"`
    Type        string    `gorm:"type:varchar(50);not null" json:"type"`
    Config      JSONB     `gorm:"type:jsonb" json:"config"`
    Enabled     bool      `gorm:"default:true" json:"enabled"`
    CreatedAt   time.Time `json:"created_at"`
    UpdatedAt   time.Time `json:"updated_at"`

    // ---- 新增字段 ----
    // 来源标识：manual（后台手动创建）/ push（外部主动注册）/ pull（平台主动拉取）
    Source string `gorm:"type:varchar(50);default:'manual'" json:"source"`

    // Push 模式字段
    MCPToken      string     `gorm:"type:varchar(255);uniqueIndex" json:"-"`       // MCP 身份 Token（不返回前端）
    VersionToken  string     `gorm:"type:varchar(255)" json:"version_token"`       // 外部 MCP 上报的版本标识
    LastHeartbeat *time.Time `gorm:"type:timestamp" json:"last_heartbeat"`         // 最后心跳时间

    // Pull 模式字段
    PullInterval  int        `gorm:"default:0" json:"pull_interval"`               // 轮询间隔（秒），0=不轮询
    LastPullAt    *time.Time `gorm:"type:timestamp" json:"last_pull_at"`           // 最后拉取时间
    LastPullError string     `gorm:"type:text" json:"last_pull_error"`             // 最后拉取失败信息

    // 共用字段
    ToolsHash string `gorm:"type:varchar(255)" json:"-"`                           // tools 列表的 hash，用于检测变更
}
```

### 数据库迁移 SQL

```sql
ALTER TABLE mcp_servers ADD COLUMN source VARCHAR(50) DEFAULT 'manual';
ALTER TABLE mcp_servers ADD COLUMN mcp_token VARCHAR(255) UNIQUE;
ALTER TABLE mcp_servers ADD COLUMN version_token VARCHAR(255);
ALTER TABLE mcp_servers ADD COLUMN last_heartbeat TIMESTAMP;
ALTER TABLE mcp_servers ADD COLUMN pull_interval INT DEFAULT 0;
ALTER TABLE mcp_servers ADD COLUMN last_pull_at TIMESTAMP;
ALTER TABLE mcp_servers ADD COLUMN last_pull_error TEXT;
ALTER TABLE mcp_servers ADD COLUMN tools_hash VARCHAR(255);

-- 索引
CREATE INDEX idx_mcp_servers_source ON mcp_servers(source);
CREATE INDEX idx_mcp_servers_mcp_token ON mcp_servers(mcp_token) WHERE mcp_token IS NOT NULL;
```

---

## 三、Push 模式协议规范

### 3.1 认证机制

采用**两级认证**：

| 阶段 | 认证方式 | 说明 |
|------|---------|------|
| 注册 | `X-API-Key: <全局API Key>` | 证明"我有权注册" |
| 后续操作 | `Authorization: Bearer <mcp_token>` | 证明"我是我" |

- **全局 API Key**：在 `.env` 中配置 `MCP_REGISTER_API_KEY`，所有外部 MCP 共用
- **MCP Token**：注册成功后系统生成的唯一 Token，每个 MCP 独立

### 3.2 协议版本

请求头携带协议版本号，便于后续演进：

```
X-Protocol-Version: 1.0
```

### 3.3 注册接口

**`POST /api/external/mcp/register`**

外部 MCP 提交自身 URL，HY-Hand 主动调用该 URL 通过 MCP 协议拉取信息。

**请求头：**
```
X-API-Key: <全局API Key>
X-Protocol-Version: 1.0
Content-Type: application/json
```

**请求体：**
```json
{
  "url": "https://my-mcp-server.example.com/mcp",
  "version_token": "v1-abc123def"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| url | string | 是 | MCP Server 的可访问 URL |
| version_token | string | 否 | 当前版本标识（用于后续变更检测） |

**处理流程：**
1. 验证 API Key
2. 检查 URL 是否已注册（幂等：同 URL 不重复创建，返回已有记录）
3. 调用 URL 执行 MCP 协议发现（`initialize` + `tools/list`）
4. 解析出 name、description、version、tools 等信息
5. 生成 `mcp_id` 和 `mcp_token`
6. 保存到数据库（`source=push`）
7. 返回注册结果

**成功响应（200）：**
```json
{
  "code": 0,
  "message": "registered",
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
    "mcp_token": "eyJhbGciOiJIUzI1NiIs...",
    "name": "My MCP Server",
    "description": "A powerful tool server",
    "tools_count": 5,
    "created": true
  }
}
```

**幂等响应（200，URL 已存在）：**
```json
{
  "code": 0,
  "message": "already registered",
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
    "mcp_token": "eyJhbGciOiJIUzI1NiIs...",
    "name": "My MCP Server",
    "description": "A powerful tool server",
    "tools_count": 5,
    "created": false
  }
}
```

**错误响应：**

| HTTP 状态码 | code | 说明 |
|------------|------|------|
| 401 | 1001 | API Key 无效或缺失 |
| 422 | 1002 | 请求参数错误（URL 格式无效等） |
| 502 | 1003 | 无法连接到 MCP URL |
| 502 | 1004 | MCP URL 返回非标准协议响应 |
| 429 | 1005 | 请求过于频繁 |
| 500 | 1099 | 内部错误 |

### 3.4 心跳接口

**`POST /api/external/mcp/heartbeat`**

外部 MCP 定期发送心跳，携带 `version_token`。HY-Hand 比对版本，若变化则重新从 MCP URL 拉取最新信息。

**请求头：**
```
Authorization: Bearer <mcp_token>
Content-Type: application/json
```

**请求体：**
```json
{
  "version_token": "v1-abc123def"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| version_token | string | 是 | 当前版本标识 |

**处理流程：**
1. 验证 `mcp_token`，定位到对应的 MCPServer 记录
2. 更新 `last_heartbeat` 时间戳
3. 比对 `version_token` 与数据库中存储的值
   - **相同**：无需操作，直接返回
   - **不同**：重新调用 MCP URL 拉取最新信息，更新数据库
4. 如果 MCP 之前因心跳超时被标记为 `Enabled=false`，恢复为 `Enabled=true`

**成功响应（200）：**
```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "refreshed": false
  }
}
```

**版本变更时的响应（200）：**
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

**错误响应：**

| HTTP 状态码 | code | 说明 |
|------------|------|------|
| 401 | 2001 | MCP Token 无效或缺失 |
| 404 | 2002 | MCP 记录不存在（可能已被删除） |
| 502 | 2003 | 版本变更时重新拉取失败 |

### 3.5 查询自身信息

**`GET /api/external/mcp/info`**

外部 MCP 查看自己在平台中的注册信息。

**请求头：**
```
Authorization: Bearer <mcp_token>
```

**成功响应（200）：**
```json
{
  "code": 0,
  "data": {
    "mcp_id": "mcp-xxxx-xxxx",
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

### 3.6 主动注销

**`DELETE /api/external/mcp/unregister`**

外部 MCP 优雅下线时主动注销。

**请求头：**
```
Authorization: Bearer <mcp_token>
```

**成功响应（200）：**
```json
{
  "code": 0,
  "message": "unregistered"
}
```

### 3.7 version_token 规范

`version_token` 由 MCP 方负责生成，HY-Hand 不关心其格式，只做字符串比对。

**推荐生成方式：**

```python
# Python 示例
import hashlib, json

def generate_version_token(tools_config):
    """将工具配置序列化后取 hash"""
    content = json.dumps(tools_config, sort_keys=True)
    return "v1-" + hashlib.sha256(content.encode()).hexdigest()[:16]
```

```go
// Go 示例
func GenerateVersionToken(toolsConfig interface{}) string {
    data, _ := json.Marshal(toolsConfig)
    hash := sha256.Sum256(data)
    return fmt.Sprintf("v1-%x", hash[:8])
}
```

**规则：**
- 内容没变 → token 不变
- 内容变了 → token 必须变
- 格式不限，字符串即可
- 最大长度 255 字符

### 3.8 心跳超时机制

| 参数 | 默认值 | 说明 |
|------|--------|------|
| 推荐心跳间隔 | 60 秒 | MCP 方每 60 秒发一次心跳 |
| 超时阈值 | 180 秒 | 3 次心跳未到则判定超时 |
| 超时处理 | 标记 `Enabled=false` | 不删除记录，只标记不可用 |
| 恢复机制 | 心跳恢复时自动 `Enabled=true` | 自动恢复，无需重新注册 |

---

## 四、Pull 模式规范

### 4.1 创建 Pull 类型的 MCP Server

复用现有的 `POST /api/mcp/servers` 接口，通过 `source` 和 `pull_interval` 字段区分：

```json
{
  "url": "https://third-party-mcp.example.com/mcp",
  "source": "pull",
  "pull_interval": 300
}
```

创建后，HY-Hand 会：
1. 立即调用 URL 执行 MCP 协议发现
2. 解析并填充 name、description、tools 等字段
3. 计算 `tools_hash` 存储
4. 启动定时轮询

### 4.2 Pull 调度器

后台运行的轮询调度器，负责定时拉取所有 `source=pull` 的 MCP Server。

**轮询逻辑：**
```
每 30 秒扫描一次：
  for each MCPServer where source='pull' AND enabled=true AND pull_interval > 0:
    if now - last_pull_at >= pull_interval:
      调用 URL 执行 MCP 协议发现
      计算新的 tools_hash
      if new_tools_hash != stored_tools_hash:
        更新数据库（name, description, config, tools_hash）
      更新 last_pull_at
      清空 last_pull_error
    on error:
      记录 last_pull_error
      连续失败 N 次（默认 5 次）后标记 Enabled=false
```

### 4.3 手动刷新

**`POST /api/mcp/servers/:id/refresh`**（新增接口）

管理员手动触发立即拉取最新信息，不受轮询间隔限制。

**成功响应（200）：**
```json
{
  "code": 0,
  "message": "refreshed",
  "data": {
    "changed": true,
    "tools_count": 8,
    "previous_hash": "abc123",
    "current_hash": "def456"
  }
}
```

### 4.4 轮询间隔配置

| pull_interval 值 | 含义 |
|------------------|------|
| 0 | 不轮询（仅手动刷新） |
| 60 | 每分钟 |
| 300 | 每 5 分钟（推荐） |
| 3600 | 每小时 |
| 自定义 | 任意正整数（秒） |

---

## 五、统一响应格式

所有外部接口统一返回格式：

```json
{
  "code": 0,
  "message": "描述信息",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| code | int | 0 = 成功，其他 = 错误码 |
| message | string | 人类可读的描述 |
| data | object | 响应数据（可选） |

---

## 六、配置变更

### .env 新增项

```env
# MCP 外部注册 API Key
# 外部 MCP 服务注册时需要携带此 Key
MCP_REGISTER_API_KEY=your-secure-api-key-here

# 心跳超时阈值（秒），默认 180
MCP_HEARTBEAT_TIMEOUT=180

# Pull 模式调度器扫描间隔（秒），默认 30
MCP_PULL_SCAN_INTERVAL=30

# Pull 模式连续失败次数阈值，超过后自动禁用，默认 5
MCP_PULL_MAX_FAILURES=5
```

### Config 结构扩展

```go
type MCPConfig struct {
    RegisterAPIKey     string
    HeartbeatTimeout   int  // 秒
    PullScanInterval   int  // 秒
    PullMaxFailures    int
}
```

---

## 七、安全考虑

### 7.1 API Key 安全

- API Key 通过环境变量配置，不硬编码
- API Key 只用于注册接口，不用于后续操作
- 生产环境应使用足够长度的随机字符串（建议 32+ 字符）

### 7.2 MCP Token 安全

- Token 使用 `crypto/rand` 生成，确保不可预测
- Token 只在注册响应中返回一次，后续不可查询
- Token 存储在数据库中，不返回给前端管理界面（`json:"-"`）
- 如 Token 丢失，需管理员手动删除记录后重新注册

### 7.3 URL 访问安全

- HY-Hand 调用外部 URL 时设置超时（10 秒）
- 限制 URL 协议为 http/https
- 不允许访问内网地址（可配置白名单/黑名单）
- 对返回数据大小设限（防止恶意大包）

### 7.4 速率限制

- 注册接口：每 IP 每分钟最多 10 次
- 心跳接口：每 Token 每分钟最多 5 次（正常 1 次/分钟）
- Pull 模式：最小轮询间隔 60 秒

---

## 八、前端展示变更

### MCP 管理页面增强

| 来源 | 标签 | 可编辑字段 | 特殊显示 |
|------|------|-----------|---------|
| manual | 手动创建 | 全部 | 无 |
| push | 外部注册 | 仅 Enabled | 心跳状态指示灯、最后心跳时间、version_token |
| pull | 定时拉取 | pull_interval、Enabled | 最后拉取时间、拉取错误信息、下次拉取倒计时 |

### 心跳状态指示

| 状态 | 指示灯 | 条件 |
|------|--------|------|
| 在线 | 🟢 绿色 | last_heartbeat 在超时阈值内 |
| 离线 | 🔴 红色 | last_heartbeat 超过超时阈值 |
| 未知 | ⚪ 灰色 | 从未收到心跳 |

---

## 九、接入示例

### Python 接入示例

```python
import requests
import time
import hashlib
import json
import threading

class HYHandMCPRegistration:
    """HY-Hand MCP 外部注册客户端"""
    
    def __init__(self, hy_hand_url: str, api_key: str, mcp_url: str):
        self.hy_hand_url = hy_hand_url.rstrip('/')
        self.api_key = api_key
        self.mcp_url = mcp_url
        self.mcp_id = None
        self.mcp_token = None
        self._heartbeat_thread = None
        self._running = False
    
    def register(self) -> dict:
        """注册到 HY-Hand 平台"""
        resp = requests.post(
            f"{self.hy_hand_url}/api/external/mcp/register",
            headers={
                "X-API-Key": self.api_key,
                "X-Protocol-Version": "1.0",
                "Content-Type": "application/json",
            },
            json={
                "url": self.mcp_url,
                "version_token": self._generate_version_token(),
            },
        )
        resp.raise_for_status()
        data = resp.json()["data"]
        self.mcp_id = data["mcp_id"]
        self.mcp_token = data["mcp_token"]
        return data
    
    def heartbeat(self, version_token: str = None) -> dict:
        """发送心跳"""
        if not version_token:
            version_token = self._generate_version_token()
        
        resp = requests.post(
            f"{self.hy_hand_url}/api/external/mcp/heartbeat",
            headers={
                "Authorization": f"Bearer {self.mcp_token}",
                "Content-Type": "application/json",
            },
            json={"version_token": version_token},
        )
        resp.raise_for_status()
        return resp.json()["data"]
    
    def unregister(self):
        """注销"""
        self._running = False
        requests.delete(
            f"{self.hy_hand_url}/api/external/mcp/unregister",
            headers={"Authorization": f"Bearer {self.mcp_token}"},
        )
    
    def start_heartbeat(self, interval: int = 60):
        """启动后台心跳线程"""
        self._running = True
        def _loop():
            while self._running:
                try:
                    self.heartbeat()
                except Exception as e:
                    print(f"Heartbeat failed: {e}")
                time.sleep(interval)
        self._heartbeat_thread = threading.Thread(target=_loop, daemon=True)
        self._heartbeat_thread.start()
    
    def _generate_version_token(self) -> str:
        """生成版本 token（示例：基于时间戳，实际应基于配置内容）"""
        # 实际使用时应该基于 tools 配置内容生成 hash
        content = json.dumps({"tools": "your_tools_config"}, sort_keys=True)
        h = hashlib.sha256(content.encode()).hexdigest()[:16]
        return f"v1-{h}"


# 使用示例
if __name__ == "__main__":
    client = HYHandMCPRegistration(
        hy_hand_url="https://your-hy-hand-server.com",
        api_key="your-api-key",
        mcp_url="https://your-mcp-server.com/mcp",
    )
    
    # 注册
    result = client.register()
    print(f"注册成功: {result}")
    
    # 启动心跳
    client.start_heartbeat(interval=60)
    
    # ... 服务运行中 ...
    
    # 优雅下线
    client.unregister()
```

### curl 接入示例

```bash
# 1. 注册
curl -X POST https://your-hy-hand-server.com/api/external/mcp/register \
  -H "X-API-Key: your-api-key" \
  -H "X-Protocol-Version: 1.0" \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://your-mcp-server.com/mcp",
    "version_token": "v1-abc123"
  }'

# 响应: {"code":0,"data":{"mcp_id":"mcp-xxx","mcp_token":"eyJ..."}}

# 2. 心跳
curl -X POST https://your-hy-hand-server.com/api/external/mcp/heartbeat \
  -H "Authorization: Bearer eyJ..." \
  -H "Content-Type: application/json" \
  -d '{"version_token": "v1-abc123"}'

# 3. 查看自身信息
curl https://your-hy-hand-server.com/api/external/mcp/info \
  -H "Authorization: Bearer eyJ..."

# 4. 注销
curl -X DELETE https://your-hy-hand-server.com/api/external/mcp/unregister \
  -H "Authorization: Bearer eyJ..."
```

---

## 十、影响范围

### 后端变更文件

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| `internal/database/models/mcp_server.go` | 修改 | 新增字段 |
| `internal/config/config.go` | 修改 | 新增 MCP 配置项 |
| `internal/api/middleware/apikey_auth.go` | 新建 | API Key 认证中间件 |
| `internal/api/middleware/mcp_token_auth.go` | 新建 | MCP Token 认证中间件 |
| `internal/mcp/service.go` | 修改 | 新增注册/心跳/拉取方法 |
| `internal/mcp/pull_scheduler.go` | 新建 | Pull 模式调度器 |
| `internal/api/handlers/mcp_external_handler.go` | 新建 | 外部注册 Handler |
| `internal/api/routes.go` | 修改 | 新增外部 MCP 路由组 |
| `.env.example` | 修改 | 新增配置项 |

### 前端变更文件

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| `src/views/mcp/MCPManagement.vue` | 修改 | 区分展示三种来源 |
| `src/types/index.ts` | 修改 | 新增字段类型 |
| `src/api/mcp.ts` | 修改 | 新增 refresh 接口 |

---

## 十一、与现有功能的关系

### 复用 ParseServerFromURL

现有的 MCP URL 解析能力（`internal/mcp/client.go`）是本功能的核心基础，Push 和 Pull 两种模式都通过它获取 MCP 信息。本次不修改该函数，仅在调用层面新增触发逻辑。

### 兼容现有 MCP 管理

- `source=manual` 的 MCP Server 行为完全不变
- 现有的 CRUD 接口保持不变
- 新增的 `source` 字段默认值为 `manual`，不影响已有数据

### 兼容现有 Agent 绑定

`AgentMCPServerBinding` 不变。不论 MCP 的 `source` 是什么，都可以与 Agent 建立绑定关系。
