# 决策 006：技术栈选择

## 决策时间

2026年2月4日

## 决策背景

需要确定项目的技术栈：Python 还是 Go。

## 问题

**技术栈选择**：
- 使用 Python 还是 Go 实现？
- 考虑因素：生态成熟度、可视化工具支持、开发效率、长期维护

## 决策

**选择：Go 方案（最终决策）**

- **底座**：使用 Go 语言实现
- **前端**：自己实现（React/Vue/Next.js 等）
- **决策时间**：2026年2月4日（最终确定）

## 决策理由

### Go 方案的优势

1. **性能优势**：
   - ✅ goroutine 轻量级并发，支持大量并发 Agent
   - ✅ 编译为二进制，启动速度快
   - ✅ 内存占用小，相比 Python 更高效
   - ✅ 单二进制部署，无需运行时依赖

2. **部署优势**：
   - ✅ 容器化友好，镜像体积小
   - ✅ 跨平台编译
   - ✅ 无运行时依赖，不需要 Python 解释器
   - ✅ 适合生产环境部署

3. **类型安全**：
   - ✅ 编译时类型检查
   - ✅ IDE 支持好，代码补全和重构更安全
   - ✅ 大规模重构更安全

4. **前端控制**：
   - ✅ 自己实现前端，功能更贴合需求
   - ✅ 不受现有工具限制
   - ✅ 可以完全定制化

5. **A2A Protocol 支持**：
   - ✅ Go SDK 成熟（`a2aproject/a2a-go`，218 stars）
   - ✅ 官方支持，文档完善

### 前端自己实现的优势

1. **完全控制**：
   - ✅ 功能完全贴合需求
   - ✅ 不受现有工具限制
   - ✅ 可以快速迭代

2. **技术栈灵活**：
   - ✅ 可以选择最适合的前端框架（React/Vue/Next.js）
   - ✅ 可以集成最佳实践

3. **长期维护**：
   - ✅ 代码完全可控
   - ✅ 可以根据需求持续优化

## 技术栈详情

### Go 底座技术栈

**核心框架**：
- **编程语言**：Go 1.21+
- **A2A Protocol**：`a2aproject/a2a-go`（官方 Go SDK）
- **MCP Protocol**：自己实现或使用 MCP Go SDK（如果有）
- **Handoff 模式**：Agent SDK Go（`github.com/pontus-devoteam/agent-sdk-go`）或自己实现
- **LLM SDK**：
  - Gemini：HTTP 客户端或 Go SDK
  - Qwen：HTTP 客户端或 Go SDK
  - OpenAI：`sashabaranov/go-openai`
- **DSL 生成**：Go 结构体 + YAML 库（`gopkg.in/yaml.v3`）
- **Web 框架**：Gin/Echo/Fiber（待选择）
- **数据库**：PostgreSQL/MySQL（待选择）

**部署**：
- 单二进制部署
- Docker 容器化
- Kubernetes 支持

### 前端技术栈（待选择）

**候选方案**：
- **React** + TypeScript + Vite
- **Vue 3** + TypeScript + Vite
- **Next.js** + TypeScript
- **其他**：根据团队熟悉度选择

**功能模块**：
- Agent 创建和管理界面
- Agent 监控和追踪界面
- Agent 关系可视化（Handoff 配置）
- DSL 预览和编辑

## 架构设计（Go 方案）

```
┌─────────────────────────────────────────┐
│  前端（自己实现）                        │
│  - Agent 创建和管理界面                  │
│  - 监控和追踪界面                        │
│  - Agent 关系可视化                      │
└─────────────────────────────────────────┘
           │
           ▼ HTTP API
┌─────────────────────────────────────────┐
│  Go 底座（API Server）                   │
│  - Agent 管理服务                        │
│  - Registry 管理                         │
│  - DSL 生成服务                          │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  Go Agent（A2A Protocol + Handoff）      │
│                                           │
│  Agent A ──Handoff──▶ Agent B           │
│    │                    │                │
│    └──A2A Protocol─────┘                │
│         │                                 │
└─────────┼─────────────────────────────────┘
          │
          ▼
┌─────────────────────────────────────────┐
│  A2A Protocol (标准化通信)               │
│  - Go SDK                               │
│  - Agent Card                            │
│  - Registry                              │
└─────────────────────────────────────────┘
```

## 实现要点

### 1. Go Agent + A2A Protocol 集成

**方案**：
- 使用 Agent SDK Go 实现 Handoff 模式
- 或自己实现 Handoff 模式的协作逻辑
- 集成 A2A Protocol Go SDK

**代码示例**：
```go
import (
    "github.com/pontus-devoteam/agent-sdk-go/pkg/agent"
    "github.com/a2aproject/a2a-go"
)

// 创建 Agent
workflowAgent := agent.NewAgent("workflow_designer").
    WithHandoffs(configAgent).
    WithSystemMessage("你是工作流设计专家")

// 包装为 A2A Server
a2aServer := a2a.NewServer(workflowAgent)

// 注册到 Registry
a2aServer.RegisterToRegistry(registryURL)
```

### 2. Agent 注册和发现

**方案**：
- 使用 A2A Registry
- Agent 启动时自动注册
- 通过 Registry 动态发现
- 实现健康检查和心跳机制

### 3. DSL 生成

**方案**：
- 使用 Go 结构体定义 DSL 结构
- 使用 YAML 库序列化
- 调用 Dify Console API 导入

### 4. 前端实现

**方案**：
- 选择前端框架（React/Vue/Next.js）
- 实现 Agent 创建表单
- 实现 Agent 列表和管理
- 实现监控和追踪界面

## 影响

### 选择 Go 方案

**优势**：
- ✅ 性能更好，适合高并发场景
- ✅ 部署简单，单二进制
- ✅ 类型安全，长期维护性好
- ✅ 前端完全可控，功能贴合需求

**挑战**：
- ⚠️ 需要自己实现 Handoff 模式（或使用 Agent SDK Go）
- ⚠️ 需要自己实现前端界面
- ⚠️ LLM SDK 选择相对较少（但可以通过 HTTP 调用）
- ⚠️ 开发初期工作量较大

## 后续行动

1. **Go 底座实施**：
   - 搭建 Go 开发环境
   - 集成 A2A Protocol Go SDK
   - 实现 Handoff 模式（Agent SDK Go 或自己实现）
   - 实现 Agent 注册和发现
   - 实现 DSL 生成
   - 实现 API Server

2. **前端实施**：
   - 选择前端技术栈（React/Vue/Next.js）
   - 设计前端架构和组件
   - 实现 Agent 创建和管理界面
   - 实现监控和追踪界面
   - 实现 Agent 关系可视化

3. **集成和测试**：
   - 前后端集成
   - 端到端测试
   - 性能优化

## 待确认问题

1. **Go 版本**：使用 Go 1.21+ 还是更高版本？
2. **Web 框架**：Gin、Echo 还是 Fiber？
3. **数据库**：PostgreSQL 还是 MySQL？
4. **前端框架**：React、Vue 还是 Next.js？
5. **Handoff 实现**：使用 Agent SDK Go 还是自己实现？
6. **部署方式**：Docker、Kubernetes 还是其他？
