# HY-Hand 项目结构规划

## 项目概述

**项目名称**：HY-Hand  
**项目描述**：基于多 Agent 协作的 Dify 工作流自动生成系统

## 项目拆分方案

### 整体结构

```
HY-Hand/
├── hy-hand-backend/          # 后端项目（Go）
├── hy-hand-frontend/         # 前端项目（React/Vue/Next.js）
├── docs/                     # 共享文档
└── docker-compose.yml        # 开发环境编排
```

## 后端项目（hy-hand-backend）

### 项目结构

```
hy-hand-backend/
├── cmd/
│   ├── api/                  # API Server 入口
│   ├── agent/                # Agent Server 入口
│   └── registry/             # Registry Server 入口
├── internal/
│   ├── agent/                # Agent 核心逻辑
│   │   ├── base.go          # 基础 Agent 类
│   │   ├── handoff.go       # Handoff 模式实现
│   │   └── executor.go      # Agent 执行器
│   ├── a2a/                  # A2A Protocol 集成
│   │   ├── client.go        # A2A Client
│   │   ├── server.go        # A2A Server
│   │   └── registry.go      # Registry 客户端
│   ├── api/                  # API 服务
│   │   ├── handlers/        # HTTP Handlers
│   │   ├── middleware/      # 中间件
│   │   └── routes.go        # 路由定义
│   ├── mcp/                  # MCP Protocol 集成
│   │   ├── server.go        # MCP Server
│   │   ├── tools.go         # MCP Tools 定义
│   │   ├── resources.go     # MCP Resources
│   │   ├── manager.go       # MCP Server 管理
│   │   └── binding.go       # Agent ↔ MCP Server 绑定管理
│   ├── llm/                  # LLM 客户端管理（插件化架构）
│   │   ├── interface.go     # LLM 客户端统一接口
│   │   ├── factory.go       # LLM 客户端工厂（插件注册）
│   │   ├── registry.go      # LLM 客户端注册表
│   │   ├── config.go        # LLM 配置管理
│   │   ├── providers/       # 各 LLM 提供商实现
│   │   │   ├── openai.go    # OpenAI 客户端
│   │   │   ├── anthropic.go # Anthropic 客户端
│   │   │   ├── gemini.go    # Gemini 客户端
│   │   │   ├── qwen.go      # Qwen 客户端
│   │   │   └── custom.go    # 自定义/兼容 OpenAI API 的客户端
│   ├── dsl/                  # DSL 生成
│   │   ├── generator.go     # DSL 生成器
│   │   └── validator.go     # DSL 验证器
│   ├── dify/                 # Dify API 客户端
│   │   └── client.go        # Dify Client
│   ├── monitoring/           # 监控和可观测性
│   │   ├── service.go       # 监控服务
│   │   ├── interceptor.go   # 监控拦截器
│   │   ├── trace.go         # 调用链管理
│   │   ├── collector.go     # 数据收集器
│   │   └── models.go        # 监控数据模型
│   └── config/               # 配置管理
│       └── config.go
├── pkg/                       # 公共包
│   ├── logger/               # 日志
│   ├── errors/               # 错误处理
│   └── utils/                # 工具函数
├── api/                       # API 定义（OpenAPI/Swagger）
├── migrations/               # 数据库迁移
├── deployments/              # 部署配置
│   ├── docker/
│   └── k8s/
├── scripts/                  # 脚本
├── tests/                    # 测试
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

### 技术栈

- **语言**：Go 1.21+
- **Web 框架**：Gin/Echo/Fiber（待选择）
- **A2A Protocol**：`a2aproject/a2a-go`
- **MCP Protocol**：自己实现或使用 MCP Go SDK（如果有）
- **Handoff**：Agent SDK Go 或自己实现
- **数据库**：PostgreSQL/MySQL（待选择）
- **ORM**：GORM
- **配置管理**：Viper
- **日志**：Zap/Logrus
- **LLM SDK**：
  - OpenAI：`sashabaranov/go-openai`
  - Anthropic：HTTP 客户端或 Go SDK
  - Gemini：HTTP 客户端或 Go SDK
  - Qwen：HTTP 客户端或 Go SDK
  - 其他：HTTP 客户端（统一接口抽象）

### 核心模块

1. **Agent 管理**：Agent 的创建、启动、停止、删除
2. **A2A Protocol**：A2A Server 和 Client 实现
3. **MCP Protocol**：MCP Server 实现，将后端 API 封装为 MCP Tools
4. **Registry**：Agent 注册和发现
5. **Handoff**：Agent 间任务委托
6. **DSL 生成**：Dify DSL YAML 生成
7. **Dify 集成**：Dify Console API 调用
8. **LLM 配置管理**：通过前端配置参数选用大语言模型，支持多种 LLM 提供商（插件化架构）
9. **LLM 客户端**：统一的 LLM 客户端接口，插件化的提供商实现，动态创建和管理
10. **MCP Server 管理**：MCP Server 的创建、编辑、删除、测试
11. **Agent ↔ MCP Server 绑定**：多对多绑定关系管理，支持优先级和动态配置
12. **任务监控**：任务执行记录、Agent 调用记录、LLM 调用记录、调用链追踪
13. **性能分析**：Token 使用统计、成本分析、性能指标

## 前端项目（hy-hand-frontend）

### 项目结构

```
hy-hand-frontend/
├── src/
│   ├── components/           # 组件
│   │   ├── agent/           # Agent 相关组件
│   │   ├── dashboard/       # Dashboard 组件
│   │   └── common/          # 通用组件
│   ├── pages/               # 页面
│   │   ├── agents/          # Agent 管理页面
│   │   ├── dashboard/       # Dashboard 页面
│   │   └── settings/        # 设置页面
│   ├── services/            # API 服务
│   │   └── api.ts           # API 客户端
│   ├── stores/              # 状态管理
│   │   └── agentStore.ts   # Agent 状态
│   ├── types/               # TypeScript 类型
│   ├── utils/               # 工具函数
│   └── App.tsx              # 根组件
├── public/                  # 静态资源
├── tests/                   # 测试
├── package.json
├── tsconfig.json
├── vite.config.ts          # 或 next.config.js
└── README.md
```

### 技术栈（待选择）

**方案 1：React + TypeScript + Vite**
- React 18+
- TypeScript
- Vite
- Zustand/Redux（状态管理）
- React Query（数据获取）
- Ant Design/Shadcn UI（UI 组件库）

**方案 2：Vue 3 + TypeScript + Vite**
- Vue 3
- TypeScript
- Vite
- Pinia（状态管理）
- Vue Query（数据获取）
- Element Plus/Ant Design Vue（UI 组件库）

**方案 3：Next.js + TypeScript**
- Next.js 14+
- TypeScript
- Zustand/Redux（状态管理）
- React Query（数据获取）
- Tailwind CSS + Shadcn UI

### 核心功能

1. **Agent 管理界面**：
   - Agent 列表
   - Agent 创建表单
   - Agent 编辑和删除
   - Agent 启动/停止

2. **LLM 配置界面**：
   - LLM 配置列表
   - LLM 配置创建表单（支持多种提供商：OpenAI、Anthropic、Gemini、Qwen 等）
   - LLM 提供商选择（下拉选择）
   - LLM 配置编辑和删除
   - LLM 配置测试（验证 API Key 和连接）
   - LLM 配置切换（设置为默认）
   - 可用模型列表（根据提供商动态加载）

3. **MCP 管理界面**：
   - MCP Server 列表
   - MCP Server 创建/编辑表单（内部/外部）
   - MCP Server 详情（Tools、Resources）
   - MCP Server 测试连接
   - Agent ↔ MCP Server 绑定管理
   - 绑定关系可视化（关系图）
   - 优先级设置

4. **任务监控界面**：
   - 任务列表（筛选、搜索、排序）
   - 任务详情（调用链、Agent 调用、LLM 调用）
   - 调用链可视化（树形图、流程图、时间轴）
   - Agent 调用详情（输入、输出、执行时长、Handoff）
   - LLM 调用详情（输入 Messages、输出 Message、思考过程、Token 使用、成本）
   - 统计分析（Token 趋势、成本分析、性能指标）

5. **Agent 关系可视化**：
   - Handoff 关系图
   - Agent 网络拓扑
   - Agent ↔ MCP Server 关系图

6. **DSL 预览和编辑**：
   - DSL YAML 预览
   - DSL 编辑器

## 共享文档（docs）

### 文档结构

```
docs/
├── requirements.md           # 需求文档
├── decisions/               # 架构决策记录
├── api/                     # API 文档
│   ├── backend-api.md      # 后端 API 文档
│   └── frontend-api.md     # 前端 API 文档
├── deployment/              # 部署文档
├── development/             # 开发文档
└── README.md               # 文档索引
```

## 开发环境配置

### docker-compose.yml

```yaml
version: '3.8'

services:
  # 后端 API Server
  backend:
    build: ./hy-hand-backend
    ports:
      - "8080:8080"
    environment:
      - DATABASE_URL=postgres://user:pass@postgres:5432/hyhand
      - A2A_REGISTRY_URL=http://registry:8080
    depends_on:
      - postgres
      - registry
  
  # 前端
  frontend:
    build: ./hy-hand-frontend
    ports:
      - "3000:3000"
    environment:
      - API_URL=http://backend:8080
    depends_on:
      - backend
  
  # A2A Registry
  registry:
    image: a2a-registry:latest
    ports:
      - "8081:8080"
  
  # 数据库
  postgres:
    image: postgres:15
    environment:
      - POSTGRES_DB=hyhand
      - POSTGRES_USER=user
      - POSTGRES_PASSWORD=pass
    volumes:
      - postgres_data:/var/lib/postgresql/data

volumes:
  postgres_data:
```

## 项目命名规范

### 后端（Go）

- **包名**：`github.com/hy-hand/backend`
- **模块名**：`hy-hand-backend`
- **二进制名**：`hy-hand-api`, `hy-hand-agent`, `hy-hand-registry`

### 前端

- **包名**：`@hy-hand/frontend`
- **项目名**：`hy-hand-frontend`

## 下一步行动

1. **创建后端项目**：
   - 初始化 Go 项目
   - 设置项目结构
   - 配置依赖

2. **创建前端项目**：
   - 选择前端框架
   - 初始化项目
   - 配置开发环境

3. **更新文档**：
   - 更新项目名称
   - 更新 API 文档
   - 更新部署文档

4. **配置开发环境**：
   - 设置 docker-compose
   - 配置 CI/CD
   - 配置开发工具
