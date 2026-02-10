# HY-Hand 项目启动指南

## 前置条件

- Docker 容器 `keyworddb_postgres` 正在运行（PostgreSQL 映射到 `localhost:5432`）
- Go 1.25.6
- Node.js 16+

## 一、确认 Docker 容器运行

```bash
# 检查容器状态
docker ps | findstr keyworddb_postgres

# 如果容器未运行，启动它
docker start keyworddb_postgres
```

## 二、数据库初始化

### 方法 1：使用 Docker exec + psql（推荐）

```bash
# 1. 创建数据库
docker exec -it keyworddb_postgres psql -U postgres -c "CREATE DATABASE hy_hand;"

# 2. 执行初始化脚本
docker exec -i keyworddb_postgres psql -U postgres -d hy_hand < scripts/init-database.sql
```

### 方法 2：使用本地 psql 命令行

```bash
# 1. 创建数据库
psql -h localhost -p 5432 -U postgres -c "CREATE DATABASE hy_hand;"

# 2. 执行初始化脚本
psql -h localhost -p 5432 -U postgres -d hy_hand -f scripts/init-database.sql
```

### 方法 3：使用 pgAdmin 或其他 GUI 工具

1. 连接到 PostgreSQL (`localhost:5432`, 用户: `postgres`, 密码: `postgres`)
2. 创建新数据库 `hy_hand`
3. 在 `hy_hand` 数据库中执行 `scripts/init-database.sql` 脚本

## 三、配置环境变量

### 后端配置

已创建 `hy-hand-backend/.env` 文件，默认配置：

```env
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=hy_hand
API_PORT=8080
```

**如果你的 PostgreSQL 密码不是 `postgres`，请修改 `.env` 文件中的 `DB_PASSWORD`**

### 前端配置

已创建 `hy-hand-frontend/.env` 文件：

```env
VITE_API_BASE_URL=http://localhost:8080
```

## 四、启动后端

```bash
cd hy-hand-backend
go run cmd/api/main.go
```

后端将在 `http://localhost:8080` 启动

### 验证后端运行

```bash
# 检查健康状态
curl http://localhost:8080/health

# 查看系统信息
curl http://localhost:8080/info
```

## 五、启动前端

```bash
cd hy-hand-frontend

# 首次运行需要安装依赖
npm install

# 启动开发服务器
npm run dev
```

前端将在 `http://localhost:5173` 启动（Vite 默认端口）

## 六、验证系统运行

### 1. 访问前端

打开浏览器访问：`http://localhost:5173`

### 2. 测试 API

```bash
# 获取 LLM 配置列表
curl http://localhost:8080/api/v1/llm/configs

# 获取 Agent 列表
curl http://localhost:8080/api/v1/agents

# 获取 MCP 服务器列表
curl http://localhost:8080/api/v1/mcp/servers
```

## 常见问题

### 1. 数据库连接失败

**错误**：`failed to connect to database`

**解决方案**：
- 确认 Docker 容器正在运行：`docker ps | findstr keyworddb_postgres`
- 如果未运行，启动容器：`docker start keyworddb_postgres`
- 检查 `.env` 文件中的数据库密码是否正确（默认: `postgres`）
- 确认数据库 `hy_hand` 已创建

### 2. 端口被占用

**错误**：`bind: address already in use`

**解决方案**：
- 修改 `.env` 文件中的 `API_PORT`
- 或者停止占用端口的进程

### 3. 前端无法连接后端

**解决方案**：
- 确认后端已启动并运行在 `http://localhost:8080`
- 检查浏览器控制台的网络请求
- 确认 `.env` 文件中的 `VITE_API_BASE_URL` 配置正确

## 开发模式特性

### 后端

- 自动日志记录所有请求
- 详细的错误信息输出
- CORS 已启用，支持跨域请求
- 限流保护（100 请求/分钟）

### 前端

- 热重载（修改代码自动刷新）
- Vue DevTools 支持
- 详细的控制台日志

## 生产部署

生产环境部署请参考 `docs/DEPLOYMENT.md`（待创建）

## 下一步

1. 配置 LLM 提供商（OpenAI、Anthropic、Gemini、Qwen）
2. 创建和配置 Agent
3. 添加 MCP 服务器
4. 开始使用系统创建工作流

## 技术支持

如遇问题，请查看：
- `docs/API.md` - API 文档
- `docs/ARCHITECTURE.md` - 架构设计
- `docs/FINAL_CHECK_REPORT.md` - 项目完整性报告
