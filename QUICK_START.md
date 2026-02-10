# HY-Hand 快速启动指南

## 📋 前置要求

### 必需软件
- **Go**: 1.25+ (你的版本: 1.25.6 ✅)
- **Node.js**: 16+ 和 npm
- **PostgreSQL**: 14+ (或使用 Docker)
- **Git**: 用于克隆代码

### 可选软件
- **Docker & Docker Compose**: 用于容器化部署
- **Make**: 用于使用 Makefile 命令

---

## 🚀 方式一：本地开发启动（推荐）

### 1. 启动数据库

#### 使用 Docker（推荐）
```bash
# 在项目根目录
cd d:\dify\HY-Hand

# 启动 PostgreSQL
docker-compose up -d postgres

# 查看数据库状态
docker-compose ps
```

#### 或者使用本地 PostgreSQL
确保 PostgreSQL 服务运行，并创建数据库：
```sql
CREATE DATABASE hy_hand;
```

### 2. 配置环境变量

#### 后端配置
```bash
cd hy-hand-backend

# 复制环境变量模板
copy .env.example .env

# 编辑 .env 文件，配置数据库连接
notepad .env
```

`.env` 文件示例：
```env
# 数据库配置
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=hy_hand
DB_SSLMODE=disable

# 服务器配置
SERVER_PORT=8080
SERVER_HOST=0.0.0.0

# 日志配置
LOG_LEVEL=info

# Registry 配置
REGISTRY_URL=http://localhost:8080
```

#### 前端配置
```bash
cd ..\hy-hand-frontend

# 复制环境变量模板
copy .env.example .env

# 编辑 .env 文件
notepad .env
```

`.env` 文件示例：
```env
VITE_API_BASE_URL=http://localhost:8080
```

### 3. 启动后端服务

```bash
cd d:\dify\HY-Hand\hy-hand-backend

# 安装依赖
go mod download

# 运行数据库迁移（首次启动）
go run cmd/api/main.go migrate

# 启动后端服务
go run cmd/api/main.go

# 或者编译后运行
go build -o bin/api.exe ./cmd/api
.\bin\api.exe
```

**预期输出**：
```
2026/02/04 10:00:00 [INFO] Starting HY-Hand Backend API Server
2026/02/04 10:00:00 [INFO] Database connected successfully
2026/02/04 10:00:00 [INFO] Server listening on :8080
```

**验证后端**：
```bash
# 健康检查
curl http://localhost:8080/health

# 系统信息
curl http://localhost:8080/info
```

### 4. 启动前端服务

**打开新的终端窗口**：

```bash
cd d:\dify\HY-Hand\hy-hand-frontend

# 安装依赖（首次运行）
npm install

# 启动开发服务器
npm run dev
```

**预期输出**：
```
  VITE v5.0.0  ready in 500 ms

  ➜  Local:   http://localhost:3000/
  ➜  Network: use --host to expose
  ➜  press h + enter to show help
```

### 5. 访问应用

🌐 **打开浏览器访问**: http://localhost:3000

你应该看到 HY-Hand 管理平台的仪表板！

---

## 🐳 方式二：Docker 开发模式（推荐）

使用 Docker Compose 启动开发环境，**支持代码热更新**。

### 1. 启动开发环境

```bash
cd d:\dify\HY-Hand

# 使用开发模式启动（支持热更新）
docker-compose -f docker-compose.dev.yml up --build

# 或后台运行
docker-compose -f docker-compose.dev.yml up -d --build

# 查看服务状态
docker-compose -f docker-compose.dev.yml ps

# 查看日志
docker-compose -f docker-compose.dev.yml logs -f
```

### 2. 访问应用

| 服务 | 地址 | 说明 |
|------|------|------|
| **统一入口 (Traefik)** | http://localhost:8081 | 通过 Traefik 访问所有服务 |
| 前端 (直连) | http://localhost:3000 | Vite 开发服务器 |
| 后端 API (直连) | http://localhost:8080 | Go API 服务 |
| Traefik Dashboard | http://localhost:8090 | 路由管理界面 |
| 数据库 | localhost:5433 | PostgreSQL |

### 3. 热更新说明

- **后端**：修改 Go 代码后，Air 会自动重新编译运行
- **前端**：修改 Vue/TS 代码后，Vite HMR 会自动热更新
- **无需重启容器**

### 4. 停止服务

```bash
# 停止所有服务
docker-compose -f docker-compose.dev.yml down

# 停止并删除数据卷
docker-compose -f docker-compose.dev.yml down -v
```

---

## 🏭 方式三：Docker 生产模式

### 1. 使用生产配置启动

```bash
cd d:\dify\HY-Hand

# 构建并启动所有服务
docker-compose up -d

# 查看服务状态
docker-compose ps
```

### 2. 访问应用

- **统一入口**: http://localhost (通过 Traefik)
- **Traefik Dashboard**: http://localhost:8090
- **后端 API (直连)**: http://localhost:8081

### 3. 停止服务

```bash
docker-compose down
```

---

## 🔧 常用命令

### 后端命令

```bash
cd hy-hand-backend

# 开发模式运行
go run cmd/api/main.go

# 编译
go build -o bin/api.exe ./cmd/api

# 运行测试
go test ./...

# 格式化代码
go fmt ./...

# 检查依赖
go mod tidy

# 查看 API 文档
curl http://localhost:8080/info
```

### 前端命令

```bash
cd hy-hand-frontend

# 安装依赖
npm install

# 开发模式
npm run dev

# 构建生产版本
npm run build

# 预览生产版本
npm run preview

# 代码检查
npm run lint

# 类型检查
npm run type-check
```

### Docker 命令

```bash
# 启动所有服务
docker-compose up -d

# 只启动数据库
docker-compose up -d postgres

# 查看日志
docker-compose logs -f backend
docker-compose logs -f frontend

# 重启服务
docker-compose restart backend

# 停止服务
docker-compose stop

# 删除服务和数据
docker-compose down -v
```

---

## 📝 首次使用配置

### 1. 配置 LLM 提供商

访问 http://localhost:3000/llm 配置 LLM：

**OpenAI 示例**：
```json
{
  "name": "My OpenAI",
  "provider": "openai",
  "model": "gpt-4",
  "api_key": "sk-your-api-key",
  "base_url": "https://api.openai.com/v1",
  "is_default": true
}
```

**Gemini 示例**：
```json
{
  "name": "My Gemini",
  "provider": "gemini",
  "model": "gemini-1.5-pro",
  "api_key": "your-gemini-api-key",
  "is_default": false
}
```

### 2. 创建第一个 Agent

访问 http://localhost:3000/agents 创建 Agent：

```json
{
  "name": "Test Agent",
  "type": "assistant",
  "description": "我的第一个 Agent",
  "capabilities": ["chat", "analysis"],
  "llm_config_id": 1
}
```

### 3. 启动 Agent

在 Agent 列表中点击"启动"按钮，Agent 会自动：
- 初始化 LLM 客户端
- 启动 A2A 服务器
- 注册到 Registry

### 4. 执行任务

点击"执行任务"按钮，输入任务内容：

```json
{
  "input": "你好，请介绍一下你自己",
  "context": {}
}
```

---

## 🔍 故障排查

### 问题 1: 后端启动失败 - 数据库连接错误

**错误信息**：
```
Error: failed to connect to database
```

**解决方案**：
1. 检查 PostgreSQL 是否运行：
   ```bash
   docker-compose ps postgres
   ```
2. 检查 `.env` 中的数据库配置
3. 确保数据库已创建：
   ```sql
   CREATE DATABASE hy_hand;
   ```

### 问题 2: 前端启动失败 - 端口被占用

**错误信息**：
```
Port 3000 is already in use
```

**解决方案**：
1. 更改端口：
   ```bash
   npm run dev -- --port 3001
   ```
2. 或者杀死占用端口的进程：
   ```bash
   # Windows
   netstat -ano | findstr :3000
   taskkill /PID <PID> /F
   ```

### 问题 3: API 请求失败 - CORS 错误

**错误信息**：
```
Access to XMLHttpRequest blocked by CORS policy
```

**解决方案**：
1. 确保后端 CORS 中间件已启用（已默认启用）
2. 检查前端 `.env` 中的 `VITE_API_BASE_URL`
3. 检查 `vite.config.ts` 中的代理配置

### 问题 4: LLM 调用失败

**错误信息**：
```
Error: failed to call LLM
```

**解决方案**：
1. 检查 API Key 是否正确
2. 检查网络连接
3. 检查 Base URL 是否正确
4. 查看后端日志获取详细错误

### 问题 5: Agent 无法启动

**错误信息**：
```
Error: failed to start agent
```

**解决方案**：
1. 确保 LLM 配置已创建
2. 检查 Agent 配置是否正确
3. 查看后端日志：
   ```bash
   docker-compose logs -f backend
   ```

---

## 📊 验证安装

### 1. 检查后端健康状态

```bash
# 健康检查
curl http://localhost:8080/health

# 预期输出
{
  "status": "ok",
  "version": "1.0.0",
  "service": "hy-hand-backend"
}
```

### 2. 检查 API 端点

```bash
# 系统信息
curl http://localhost:8080/info

# LLM 提供商列表
curl http://localhost:8080/api/llm/providers

# Agent 列表
curl http://localhost:8080/api/agents

# Registry 统计
curl http://localhost:8080/api/registry/stats
```

### 3. 检查前端

访问以下页面：
- ✅ 仪表板: http://localhost:3000/
- ✅ Agent 管理: http://localhost:3000/agents
- ✅ Registry 监控: http://localhost:3000/registry
- ✅ LLM 配置: http://localhost:3000/llm
- ✅ MCP 管理: http://localhost:3000/mcp
- ✅ 任务监控: http://localhost:3000/monitoring

---

## 🎯 下一步

### 开发相关
1. 📖 阅读 [API 文档](./docs/API.md)
2. 🏗️ 查看 [架构设计](./docs/ARCHITECTURE.md)
3. 📝 了解 [开发规范](./docs/DEVELOPMENT.md)

### 功能探索
1. 🤖 创建自定义 Agent
2. 🔧 配置 MCP Server
3. 📊 查看任务监控
4. 🔄 测试 A2A 通信

### 高级配置
1. 🔐 配置用户认证（待实现）
2. 📈 配置监控告警
3. 🚀 生产环境部署
4. 🧪 编写自动化测试

---

## 📞 获取帮助

### 文档
- [README](./README.md) - 项目介绍
- [实现状态](./IMPLEMENTATION_STATUS.md) - 功能完成度
- [最终检查报告](./docs/FINAL_CHECK_REPORT.md) - 质量报告

### 日志查看
```bash
# 后端日志
docker-compose logs -f backend

# 前端日志
docker-compose logs -f frontend

# 数据库日志
docker-compose logs -f postgres
```

### 常见问题
查看 [FAQ](./docs/FAQ.md)（待创建）

---

## ✅ 快速启动检查清单

- [ ] PostgreSQL 已启动
- [ ] 后端 `.env` 已配置
- [ ] 前端 `.env` 已配置
- [ ] 后端服务运行在 :8080
- [ ] 前端服务运行在 :3000
- [ ] 健康检查通过
- [ ] 可以访问前端页面
- [ ] 已配置至少一个 LLM
- [ ] 已创建测试 Agent

---

**🎉 恭喜！你已经成功启动 HY-Hand 平台！**

现在可以开始探索和使用各项功能了！🚀
