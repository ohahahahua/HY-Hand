# HY-Hand

基于多 Agent 协作的智能体应用平台

## 项目概述

HY-Hand 是一个创新的多 Agent 协作平台，让大语言模型能够自主调研、设计并执行复杂任务。系统采用完全自主的多 Agent 协作模式，支持 A2A 协议、MCP 工具、视觉理解、任务监控，可动态扩展并支持生产级部署。

## 核心特性

### ✨ 多 Agent 协作
- 🤝 **A2A Protocol**: 标准化的 Agent 间通信协议
- 🔄 **Handoff 模式**: Agent 自主决策和任务委托
- 📋 **动态注册**: 无需修改代码即可添加新 Agent

### 🔌 MCP 协议集成
- 🛠️ **标准化 API**: 后端 API 封装为 MCP Tools
- 🔗 **多对多绑定**: Agent 和 MCP Server 灵活组合
- ⚡ **动态配置**: 运行时绑定和优先级管理

### 🧠 LLM 配置管理
- 🌐 **多提供商支持**: OpenAI、Anthropic、Gemini、Qwen、Claude
- 🔌 **插件化架构**: 轻松添加新的 LLM 提供商
- ⚙️ **前端配置**: 通过界面配置和切换 LLM

### 📊 任务监控
- 🔍 **调用链追踪**: 完整的 Agent 执行链路
- 💬 **输入输出记录**: Agent 和 LLM 的所有交互
- 🧠 **思考过程**: 记录模型的推理步骤
- 📈 **性能分析**: Token 使用、成本、响应时间

## 技术架构

### 后端 (Go)
```
hy-hand-backend/
├── cmd/                    # 程序入口
│   ├── api/               # API Server
│   ├── agent/             # Agent Server
│   └── registry/          # Registry Server
├── internal/              # 内部模块
│   ├── agent/            # Agent 核心
│   ├── a2a/              # A2A Protocol
│   ├── mcp/              # MCP 管理
│   ├── llm/              # LLM 客户端（插件化）
│   ├── monitoring/       # 监控系统
│   └── database/         # 数据库
└── pkg/                  # 公共包
```

### 前端 (React/Vue/Next.js)
```
hy-hand-frontend/
├── src/
│   ├── components/       # 组件
│   ├── pages/           # 页面
│   ├── services/        # API 服务
│   └── stores/          # 状态管理
└── public/              # 静态资源
```

## 快速开始

### 前置要求
- Go 1.25+
- Node.js 18+
- PostgreSQL 15+
- Docker (可选)

### 1. 克隆项目

```bash
git clone https://github.com/your-org/hy-hand.git
cd hy-hand
```

### 2. 启动后端

```bash
cd hy-hand-backend

# 复制环境变量
cp .env.example .env

# 启动 PostgreSQL (Docker)
make docker-db

# 安装依赖
go mod download

# 运行 API Server
go run cmd/api/main.go
```

### 3. 启动前端

```bash
cd hy-hand-frontend

# 安装依赖
npm install

# 启动开发服务器
npm run dev
```

### 4. 访问应用

- 前端: http://localhost:3000
- 后端 API: http://localhost:8080
- API 文档: http://localhost:8080/swagger

## 核心功能

### 1. Agent 管理
- 创建、编辑、删除 Agent
- 配置 Agent 的能力和工具
- 启动/停止 Agent
- Agent 关系可视化

### 2. LLM 配置
- 支持多种 LLM 提供商
- 配置 API Key 和参数
- 测试连接
- 设置默认 LLM

### 3. MCP 管理
- 管理 MCP Server
- Agent ↔ MCP Server 绑定
- 优先级配置
- 关系可视化

### 4. 任务监控
- 任务列表和详情
- 调用链可视化（树形图、时间轴）
- Agent 输入输出查看
- LLM 调用详情（含思考过程）
- Token 和成本统计

## 开发路线图

> 适用版本：v2.0+ | 最后更新：2026-03-09

### Phase 1：核心基础设施

- [ ] **用户管理** — 用户注册/登录、JWT 认证、用户信息管理
- [ ] **安全加固（RBAC + 多租户）** — 基于角色的权限控制、多租户数据隔离、API 端点鉴权
- [ ] **客户端与客户端 Gateway** — 统一接入网关、协议适配（HTTP/WS/SSE）、请求路由与鉴权
- [ ] **API 版本管理** — API 版本控制策略、向后兼容、废弃策略

### Phase 2：Agent 能力增强

- [ ] **主控 Agent（平台自运维）** — 由 Agent 操作平台自身：创建 Agent、添加插件、管理用户、辅助部署本地环境
- [ ] **Agent 容器多活 + 负载均衡 + 高可用** — 多副本部署、健康检查与自动重启、任务失败转移、资源限制（CPU/内存）
- [ ] **Agent 组划分** — Agent 分组管理、组级别策略配置、组间协作编排
- [ ] **Skill 模式** — 自动将 A2A / MCP / A2A+MCP 组合为 Skill、技能声明与发现、技能组合编排、技能版本管理
- [ ] **Agent 任务完整调用链路（按会话+对话区分）** — 会话级追踪、对话轮次关联、调用链可视化（树形图/时间轴/流程图）
- [x] **上下文总结压缩** — ~~基础实现~~（`trySummarizeContext`，token 超阈值自动压缩）→ 待增强：多策略压缩、关键信息保留、压缩质量评估

### Phase 3：生态与集成

- [ ] **多厂商多 Agent 插件化** — 将第三方 Agent（各厂商）封装为插件接入，统一生命周期管理、标准化插件接口
- [ ] **各厂商各模型的完美兼容** — 统一能力矩阵（vision/tool_call/thinking/streaming）、模型降级策略、提供商故障自动切换
- [ ] **用户客户端管理（工具调用分发）** — 用户级工具权限、工具调用路由与分发、调用配额管理
- [ ] **MCP 外部注册与自动发现** — Push 模式（外部主动注册+心跳）、Pull 模式（平台定时轮询）、API Key / MCP Token 认证（[设计文档](./docs/features/mcp-external-registration.md)）
- [ ] **多 Channel 通信接入** — 钉钉、Mattermost、Telegram、Slack 等渠道适配，统一消息协议、渠道路由与消息格式转换

### Phase 4：工程质量与运维

- [ ] **结构化日志与可观测性增强** — JSON 结构化日志、Prometheus 指标采集、OpenTelemetry 链路追踪、告警规则
- [ ] **熔断降级与限流增强** — LLM 提供商熔断器、分布式限流（Redis）、请求排队与背压、优雅降级策略
- [ ] **CI/CD 流水线与测试覆盖** — 单元测试/集成测试/E2E 测试、GitHub Actions 自动化、代码质量门禁
- [ ] **WebSocket 实时通信** — 双向实时通信、Agent 状态实时推送、任务进度订阅
- [ ] **Kubernetes 部署支持** — K8s Manifests / Helm Chart、HPA 自动伸缩、Secrets 管理、滚动更新与灰度发布

## 文档

详细文档请查看 [docs/](./docs/) 目录：

- [需求文档](./docs/requirements.md)
- [架构决策记录](./docs/decisions/)
- [项目结构](./docs/project-structure.md)
- [API 文档](./docs/api/)

## 开发指南

### 添加新的 LLM 提供商

1. 在 `hy-hand-backend/internal/llm/providers/` 创建新文件
2. 实现 `llm.Client` 接口
3. 在 `init()` 中注册提供商

示例：
```go
package providers

import "github.com/hy-hand/backend/internal/llm"

func init() {
    llm.RegisterProvider("custom", NewCustomClient)
}

func NewCustomClient(config llm.ClientConfig) (llm.Client, error) {
    // 实现客户端
}
```

### 添加新的 Agent

1. 在 `hy-hand-backend/internal/agent/` 创建 Agent 实现
2. 注册到 Registry
3. 配置 Agent Card（A2A Protocol）

## 架构决策

项目遵循以下核心决策：

1. **完全自主模式**: Agent 自主决策，无中央编排器
2. **A2A Protocol**: 标准化通信协议
3. **Go 语言实现**: 高性能、易部署
4. **插件化架构**: LLM 提供商可扩展
5. **完整监控**: 调用链追踪和性能分析

详见 [架构决策记录](./docs/decisions/)

## 贡献

欢迎贡献！请查看 [CONTRIBUTING.md](./CONTRIBUTING.md)

## License

MIT License

## 联系方式

- Issue: https://github.com/your-org/hy-hand/issues
- Email: contact@hy-hand.com
