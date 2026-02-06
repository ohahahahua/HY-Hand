# 快速开始指南

本指南将帮助你在 5 分钟内启动 HY-Hand 项目。

## 准备工作

确保你已安装：
- ✅ Go 1.21+ (`go version`)
- ✅ Docker (`docker --version`)
- ✅ Docker Compose (`docker-compose --version`)

## 方式一：使用 Docker Compose（推荐）

### 1. 克隆项目

```bash
git clone https://github.com/your-org/hy-hand.git
cd hy-hand
```

### 2. 启动所有服务

```bash
docker-compose up -d
```

这将启动：
- PostgreSQL 数据库 (端口 5432)
- API Server (端口 8080)

### 3. 验证服务

```bash
# 检查服务状态
docker-compose ps

# 测试 API
curl http://localhost:8080/health
# 应返回: {"status":"ok"}
```

### 4. 查看日志

```bash
# 查看所有服务日志
docker-compose logs -f

# 只查看 API 日志
docker-compose logs -f api
```

### 5. 停止服务

```bash
docker-compose down
```

## 方式二：本地开发

### 1. 启动 PostgreSQL

```bash
cd hy-hand-backend

# 使用 Docker 启动数据库
make docker-db

# 或者使用已有的 PostgreSQL
# 创建数据库: CREATE DATABASE hy_hand;
```

### 2. 配置环境变量

```bash
# 复制示例配置
cp .env.example .env

# 编辑 .env 文件，配置数据库连接
nano .env
```

### 3. 安装依赖

```bash
go mod download
```

### 4. 运行 API Server

```bash
# 方式 1: 使用 Makefile
make run

# 方式 2: 直接运行
go run cmd/api/main.go
```

### 5. 测试 API

```bash
# 健康检查
curl http://localhost:8080/health

# 获取支持的 LLM 提供商
curl http://localhost:8080/api/llm/providers

# 获取所有 LLM 配置
curl http://localhost:8080/api/llm/configs
```

## 第一次使用

### 1. 创建 LLM 配置

使用 Postman、curl 或其他工具创建第一个 LLM 配置：

```bash
curl -X POST http://localhost:8080/api/llm/configs \
  -H "Content-Type: application/json" \
  -d '{
    "name": "OpenAI GPT-4",
    "provider": "openai",
    "api_key": "sk-your-api-key",
    "model": "gpt-4",
    "enabled": true,
    "is_default": true,
    "parameters": {
      "temperature": 0.7,
      "max_tokens": 2000
    }
  }'
```

### 2. 创建 MCP Server

```bash
curl -X POST http://localhost:8080/api/mcp/servers \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Dify API Server",
    "description": "Dify Console API",
    "url": "http://localhost:5001",
    "type": "internal",
    "enabled": true,
    "config": {
      "api_key": "your-dify-api-key"
    }
  }'
```

### 3. 查看任务监控

访问监控 API 查看系统运行情况：

```bash
# 获取所有任务
curl http://localhost:8080/api/monitoring/tasks

# 获取任务详情
curl http://localhost:8080/api/monitoring/tasks/{task_id}

# 获取任务的 Agent 调用
curl http://localhost:8080/api/monitoring/tasks/{task_id}/agent-calls

# 获取任务的 LLM 调用
curl http://localhost:8080/api/monitoring/tasks/{task_id}/llm-calls
```

## API 文档

### 完整 API 列表

#### LLM 配置管理
- `GET /api/llm/configs` - 获取所有 LLM 配置
- `POST /api/llm/configs` - 创建 LLM 配置
- `GET /api/llm/configs/:id` - 获取指定配置
- `PUT /api/llm/configs/:id` - 更新配置
- `DELETE /api/llm/configs/:id` - 删除配置
- `GET /api/llm/providers` - 获取支持的提供商

#### MCP Server 管理
- `GET /api/mcp/servers` - 获取所有 MCP Server
- `POST /api/mcp/servers` - 创建 MCP Server
- `GET /api/mcp/servers/:id` - 获取指定 Server
- `PUT /api/mcp/servers/:id` - 更新 Server
- `DELETE /api/mcp/servers/:id` - 删除 Server
- `POST /api/mcp/bindings` - 绑定 Agent 到 MCP Server
- `DELETE /api/mcp/bindings` - 解绑
- `GET /api/mcp/agents/:agent_id/servers` - 获取 Agent 的 Server

#### 任务监控
- `GET /api/monitoring/tasks` - 获取任务列表
- `GET /api/monitoring/tasks/:task_id` - 获取任务详情
- `GET /api/monitoring/tasks/:task_id/agent-calls` - 获取 Agent 调用
- `GET /api/monitoring/tasks/:task_id/llm-calls` - 获取 LLM 调用

## 常见问题

### Q: 数据库连接失败？

**A:** 检查以下几点：
1. PostgreSQL 是否正在运行？`docker ps`
2. 数据库配置是否正确？检查 `.env` 文件
3. 端口 5432 是否被占用？

### Q: API Server 启动失败？

**A:** 查看日志：
```bash
# Docker 方式
docker-compose logs api

# 本地方式
go run cmd/api/main.go 2>&1 | tee app.log
```

### Q: 如何添加新的 LLM 提供商？

**A:** 参考 `docs/development/add-llm-provider.md` 或查看 `internal/llm/providers/openai.go` 示例。

### Q: 数据库表没有创建？

**A:** 应用会在启动时自动创建表。如果没有，检查：
1. 数据库连接是否成功
2. 日志中是否有迁移错误

## 下一步

- 📖 阅读[完整文档](./docs/)
- 🔧 查看[架构设计](./docs/project-structure.md)
- 🚀 了解[开发指南](./docs/development/)
- 💡 查看[示例](./examples/)

## 需要帮助？

- 📝 [提交 Issue](https://github.com/your-org/hy-hand/issues)
- 💬 [加入讨论](https://github.com/your-org/hy-hand/discussions)
- 📧 Email: contact@hy-hand.com
