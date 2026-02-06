# 决策 008：MCP 管理工具和多对多绑定

## 决策时间

2026年2月4日

## 决策背景

需要管理 MCP Server 和 Agent 之间的关系，支持灵活的绑定配置。

## 问题

**MCP 和 Agent 的关系**：
- MCP Server 和 Agent 应该是什么关系？
- 一个 Agent 可以使用多个 MCP Server 吗？
- 一个 MCP Server 可以被多个 Agent 使用吗？
- 如何管理和配置这些关系？

## 决策

**选择：多对多绑定关系**

1. **多对多关系**：一个 MCP Server 可以被多个 Agent 使用，一个 Agent 可以使用多个 MCP Server
2. **MCP 管理工具**：提供前端界面管理 MCP Server 和绑定关系
3. **动态绑定**：支持运行时动态绑定和解绑

## 决策理由

### 多对多关系的优势

1. **灵活性**：
   - ✅ Agent 可以根据需要选择不同的 MCP Server
   - ✅ MCP Server 可以被多个 Agent 共享
   - ✅ 支持复杂的工具组合场景

2. **资源复用**：
   - ✅ 相同的 MCP Server 可以被多个 Agent 使用
   - ✅ 避免重复创建 MCP Server
   - ✅ 提高资源利用率

3. **解耦**：
   - ✅ Agent 和 MCP Server 解耦
   - ✅ 可以独立管理 Agent 和 MCP Server
   - ✅ 支持动态配置

## 架构设计

### 数据模型

**MCP Server**：
```go
type MCPServer struct {
    ID          string
    Name        string
    Description string
    URL         string
    Type        string  // "internal" (后端提供) 或 "external" (外部服务)
    Config      map[string]interface{}
    Enabled     bool
    CreatedAt   time.Time
    UpdatedAt   time.Time
}
```

**Agent**：
```go
type Agent struct {
    ID          string
    Name        string
    Description string
    AgentCard   AgentCard
    Enabled     bool
    CreatedAt   time.Time
    UpdatedAt   time.Time
}
```

**绑定关系（多对多）**：
```go
type AgentMCPServerBinding struct {
    ID          string
    AgentID     string
    MCPServerID string
    Priority    int     // 优先级（当有多个 MCP Server 时）
    Enabled     bool
    Config      map[string]interface{}  // Agent 特定的配置
    CreatedAt   time.Time
}
```

### 数据库设计

```sql
-- MCP Server 表
CREATE TABLE mcp_servers (
    id VARCHAR PRIMARY KEY,
    name VARCHAR NOT NULL,
    description TEXT,
    url VARCHAR NOT NULL,
    type VARCHAR NOT NULL,  -- 'internal' 或 'external'
    config JSONB,
    enabled BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    
    INDEX idx_type (type),
    INDEX idx_enabled (enabled)
);

-- Agent 表（已存在，这里展示关系）
CREATE TABLE agents (
    id VARCHAR PRIMARY KEY,
    name VARCHAR NOT NULL,
    description TEXT,
    agent_card JSONB,
    enabled BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Agent 和 MCP Server 的多对多绑定表
CREATE TABLE agent_mcp_bindings (
    id VARCHAR PRIMARY KEY,
    agent_id VARCHAR NOT NULL,
    mcp_server_id VARCHAR NOT NULL,
    priority INT DEFAULT 0,  -- 优先级，数字越小优先级越高
    enabled BOOLEAN DEFAULT true,
    config JSONB,  -- Agent 特定的 MCP 配置
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE,
    FOREIGN KEY (mcp_server_id) REFERENCES mcp_servers(id) ON DELETE CASCADE,
    UNIQUE(agent_id, mcp_server_id),  -- 防止重复绑定
    INDEX idx_agent_id (agent_id),
    INDEX idx_mcp_server_id (mcp_server_id),
    INDEX idx_enabled (enabled)
);
```

## 功能设计

### 1. MCP Server 管理

**功能**：
- 创建 MCP Server（内部或外部）
- 编辑和删除 MCP Server
- 启用/禁用 MCP Server
- 查看 MCP Server 的 Tools 和 Resources
- 测试 MCP Server 连接

**API 接口**：
- `GET /api/mcp-servers` - 获取所有 MCP Server
- `GET /api/mcp-servers/:id` - 获取单个 MCP Server
- `POST /api/mcp-servers` - 创建 MCP Server
- `PUT /api/mcp-servers/:id` - 更新 MCP Server
- `DELETE /api/mcp-servers/:id` - 删除 MCP Server
- `POST /api/mcp-servers/:id/test` - 测试 MCP Server
- `GET /api/mcp-servers/:id/tools` - 获取 MCP Server 的 Tools
- `GET /api/mcp-servers/:id/resources` - 获取 MCP Server 的 Resources

### 2. Agent 和 MCP Server 绑定管理

**功能**：
- 为 Agent 绑定 MCP Server（多选）
- 为 MCP Server 绑定 Agent（多选）
- 设置绑定优先级
- 配置 Agent 特定的 MCP 参数
- 启用/禁用绑定
- 查看绑定关系

**API 接口**：
- `GET /api/agents/:agentId/mcp-servers` - 获取 Agent 绑定的 MCP Server
- `POST /api/agents/:agentId/mcp-servers` - 为 Agent 绑定 MCP Server
- `DELETE /api/agents/:agentId/mcp-servers/:mcpServerId` - 解绑
- `PUT /api/agents/:agentId/mcp-servers/:mcpServerId` - 更新绑定配置
- `GET /api/mcp-servers/:mcpServerId/agents` - 获取使用该 MCP Server 的 Agent

### 3. 前端管理界面

**MCP Server 管理页面**：
- MCP Server 列表
- 创建/编辑 MCP Server 表单
- MCP Server 详情（Tools、Resources）
- 绑定 Agent 列表

**Agent 管理页面**：
- Agent 列表
- Agent 详情
- 绑定的 MCP Server 列表
- 绑定/解绑 MCP Server

**绑定关系可视化**：
- Agent ↔ MCP Server 关系图
- 支持拖拽绑定

## 实现要点

### 1. MCP Server 注册和管理

```go
type MCPServerManager struct {
    servers map[string]*MCPServer
    db      *gorm.DB
}

// 注册内部 MCP Server
func (m *MCPServerManager) RegisterInternalServer(server *MCPServer) error {
    server.Type = "internal"
    return m.db.Create(server).Error
}

// 注册外部 MCP Server
func (m *MCPServerManager) RegisterExternalServer(server *MCPServer) error {
    server.Type = "external"
    return m.db.Create(server).Error
}

// 获取 Agent 可用的 MCP Server
func (m *MCPServerManager) GetAgentMCPServers(agentID string) ([]*MCPServer, error) {
    var servers []*MCPServer
    err := m.db.
        Joins("JOIN agent_mcp_bindings ON mcp_servers.id = agent_mcp_bindings.mcp_server_id").
        Where("agent_mcp_bindings.agent_id = ? AND agent_mcp_bindings.enabled = ?", agentID, true).
        Order("agent_mcp_bindings.priority ASC").
        Find(&servers).Error
    return servers, err
}
```

### 2. 绑定管理

```go
type BindingManager struct {
    db *gorm.DB
}

// 绑定 Agent 和 MCP Server
func (b *BindingManager) BindAgentToMCP(agentID, mcpServerID string, priority int, config map[string]interface{}) error {
    binding := &AgentMCPServerBinding{
        AgentID:     agentID,
        MCPServerID: mcpServerID,
        Priority:    priority,
        Config:      config,
        Enabled:     true,
    }
    return b.db.Create(binding).Error
}

// 解绑
func (b *BindingManager) UnbindAgentFromMCP(agentID, mcpServerID string) error {
    return b.db.
        Where("agent_id = ? AND mcp_server_id = ?", agentID, mcpServerID).
        Delete(&AgentMCPServerBinding{}).Error
}

// 获取 Agent 的所有 MCP Server（按优先级排序）
func (b *BindingManager) GetAgentMCPServers(agentID string) ([]*MCPServer, error) {
    var servers []*MCPServer
    err := b.db.
        Joins("JOIN agent_mcp_bindings ON mcp_servers.id = agent_mcp_bindings.mcp_server_id").
        Where("agent_mcp_bindings.agent_id = ? AND agent_mcp_bindings.enabled = ?", agentID, true).
        Order("agent_mcp_bindings.priority ASC").
        Find(&servers).Error
    return servers, err
}
```

### 3. Agent 使用 MCP Server

```go
type Agent struct {
    ID          string
    mcpManager  *MCPServerManager
}

// Agent 执行时获取可用的 MCP Server
func (a *Agent) GetMCPServers() ([]*MCPServer, error) {
    return a.mcpManager.GetAgentMCPServers(a.ID)
}

// Agent 调用 MCP Tool
func (a *Agent) CallMCPTool(toolName string, params map[string]interface{}) (interface{}, error) {
    // 1. 获取 Agent 绑定的 MCP Server（按优先级）
    servers, err := a.GetMCPServers()
    if err != nil {
        return nil, err
    }
    
    // 2. 遍历 MCP Server，查找可用的 Tool
    for _, server := range servers {
        if tool, ok := server.Tools[toolName]; ok {
            return tool.Handler(params)
        }
    }
    
    return nil, fmt.Errorf("tool %s not found in any MCP Server", toolName)
}
```

## 前端界面设计

### MCP Server 管理页面

**功能**：
1. **MCP Server 列表**：
   - 显示所有 MCP Server
   - 显示类型（内部/外部）
   - 显示状态（启用/禁用）
   - 显示绑定的 Agent 数量

2. **创建/编辑表单**：
   - 名称、描述
   - URL（外部 MCP Server）
   - 类型选择（内部/外部）
   - 配置参数

3. **MCP Server 详情**：
   - Tools 列表
   - Resources 列表
   - 绑定的 Agent 列表
   - 测试连接

### Agent 管理页面（增强）

**新增功能**：
1. **MCP Server 绑定**：
   - 显示已绑定的 MCP Server
   - 添加/移除 MCP Server
   - 设置优先级
   - 配置 Agent 特定的 MCP 参数

2. **绑定关系可视化**：
   - Agent ↔ MCP Server 关系图
   - 支持拖拽操作

## 架构设计

```
┌─────────────────────────────────────────┐
│  前端（MCP 管理界面）                    │
│  - MCP Server 管理                      │
│  - Agent ↔ MCP Server 绑定管理           │
└─────────────────────────────────────────┘
           │
           ▼ HTTP API
┌─────────────────────────────────────────┐
│  Go 后端（MCP 管理服务）                  │
│  - MCP Server CRUD                      │
│  - 绑定关系管理                          │
│  - 绑定查询（Agent → MCP Server）       │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  数据库（多对多关系）                     │
│  - mcp_servers                           │
│  - agents                                │
│  - agent_mcp_bindings (多对多)           │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  Agent 运行时                            │
│  - 根据绑定关系获取 MCP Server            │
│  - 按优先级调用 MCP Tools                │
└─────────────────────────────────────────┘
```

## 使用场景示例

### 场景 1：Agent 使用多个 MCP Server

```
需求分析 Agent
    ├─ 绑定 MCP Server A（提供 Dify API 工具）
    ├─ 绑定 MCP Server B（提供文件处理工具）
    └─ 绑定 MCP Server C（提供数据库查询工具）

当 Agent 需要调用工具时：
1. 按优先级查找 MCP Server
2. 在找到的第一个 MCP Server 中调用工具
```

### 场景 2：MCP Server 被多个 Agent 共享

```
MCP Server（Dify API）
    ├─ 被 需求分析 Agent 使用
    ├─ 被 工作流设计 Agent 使用
    └─ 被 DSL 组装 Agent 使用

所有 Agent 共享同一个 MCP Server，避免重复创建
```

### 场景 3：动态切换 MCP Server

```
Agent 可以根据任务类型动态选择 MCP Server：
- 任务 A：使用 MCP Server A（优先级 1）
- 任务 B：使用 MCP Server B（优先级 1）
- 任务 C：使用 MCP Server C（优先级 1）
```

## 影响

### 如果支持多对多绑定

**优势**：
- ✅ 灵活的资源组合
- ✅ 资源复用，提高效率
- ✅ 支持复杂的工具组合场景
- ✅ Agent 和 MCP Server 解耦

**挑战**：
- ⚠️ 需要管理绑定关系
- ⚠️ 需要处理优先级和冲突
- ⚠️ 需要前端界面支持

## 后续行动

1. **数据库设计**：
   - 设计 MCP Server 表
   - 设计绑定关系表
   - 实现数据库迁移

2. **后端实现**：
   - 实现 MCP Server 管理服务
   - 实现绑定关系管理服务
   - 实现绑定查询接口

3. **前端实现**：
   - 实现 MCP Server 管理界面
   - 实现绑定关系管理界面
   - 实现关系可视化

4. **Agent 集成**：
   - Agent 运行时根据绑定关系获取 MCP Server
   - 实现优先级和工具查找逻辑

## 待确认问题

1. **优先级处理**：当多个 MCP Server 有相同名称的 Tool 时，如何处理？
2. **配置继承**：Agent 特定的 MCP 配置如何与 MCP Server 默认配置合并？
3. **性能优化**：如何缓存绑定关系，避免频繁查询数据库？
4. **权限控制**：是否需要权限控制，限制某些 Agent 使用某些 MCP Server？
