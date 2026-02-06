# HY-Hand Backend

基于多 Agent 协作的 Dify 工作流自动生成系统 - 后端服务

## 技术栈

- **语言**: Go 1.21+
- **Web 框架**: Gin
- **数据库**: PostgreSQL + GORM
- **LLM 集成**: 插件化架构，支持多种提供商
- **监控**: 调用链追踪、性能分析

## 项目结构

```
hy-hand-backend/
├── cmd/                      # 主程序入口
│   ├── api/                 # API Server
│   ├── agent/               # Agent Server
│   └── registry/            # Registry Server
├── internal/                # 内部包
│   ├── agent/              # Agent 核心逻辑
│   ├── a2a/                # A2A Protocol
│   ├── api/                # API 服务
│   ├── mcp/                # MCP 管理
│   ├── llm/                # LLM 客户端
│   ├── monitoring/         # 监控系统
│   ├── database/           # 数据库
│   └── config/             # 配置管理
└── pkg/                    # 公共包
    └── logger/             # 日志
```

## 快速开始

### 1. 安装依赖

```bash
go mod download
```

### 2. 配置环境变量

复制 `.env.example` 为 `.env` 并修改配置：

```bash
cp .env.example .env
```

### 3. 启动 PostgreSQL

```bash
docker run --name hy-hand-postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=hy_hand \
  -p 5432:5432 \
  -d postgres:15
```

### 4. 运行 API Server

```bash
go run cmd/api/main.go
```

服务器将在 `http://localhost:8080` 启动

## API 文档

### LLM 配置管理

- `GET /api/llm/configs` - 获取所有 LLM 配置
- `POST /api/llm/configs` - 创建 LLM 配置
- `GET /api/llm/configs/:id` - 获取指定 LLM 配置
- `PUT /api/llm/configs/:id` - 更新 LLM 配置
- `DELETE /api/llm/configs/:id` - 删除 LLM 配置
- `GET /api/llm/providers` - 获取支持的提供商列表

### MCP Server 管理

- `GET /api/mcp/servers` - 获取所有 MCP Server
- `POST /api/mcp/servers` - 创建 MCP Server
- `GET /api/mcp/servers/:id` - 获取指定 MCP Server
- `PUT /api/mcp/servers/:id` - 更新 MCP Server
- `DELETE /api/mcp/servers/:id` - 删除 MCP Server
- `POST /api/mcp/bindings` - 绑定 Agent 到 MCP Server
- `DELETE /api/mcp/bindings` - 解绑 Agent 和 MCP Server
- `GET /api/mcp/agents/:agent_id/servers` - 获取 Agent 绑定的 MCP Server

### 任务监控

- `GET /api/monitoring/tasks` - 获取所有任务
- `GET /api/monitoring/tasks/:task_id` - 获取任务详情
- `GET /api/monitoring/tasks/:task_id/agent-calls` - 获取任务的 Agent 调用
- `GET /api/monitoring/tasks/:task_id/llm-calls` - 获取任务的 LLM 调用

## 核心功能

### 1. LLM 配置管理（插件化架构）

支持多种 LLM 提供商：
- OpenAI (gpt-4, gpt-3.5-turbo)
- Anthropic (claude-3)
- Google Gemini (gemini-pro)
- Alibaba Qwen (qwen-max)
- 自定义兼容 OpenAI API 的提供商

### 2. MCP 管理

- MCP Server CRUD
- Agent ↔ MCP Server 多对多绑定
- 优先级管理
- 动态配置

### 3. 任务监控

- 任务执行记录
- Agent 调用链追踪
- LLM 输入输出记录
- 思考过程记录（如果支持）
- Token 使用统计
- 成本分析

## 开发

### 添加新的 LLM 提供商

1. 在 `internal/llm/providers/` 创建新文件，例如 `custom.go`
2. 实现 `llm.Client` 接口
3. 在 `init()` 函数中注册提供商：

```go
func init() {
    llm.RegisterProvider("custom", NewCustomClient)
}
```

### 数据库迁移

数据库会在应用启动时自动迁移。如需手动迁移：

```go
database.AutoMigrate()
```

## License

MIT
