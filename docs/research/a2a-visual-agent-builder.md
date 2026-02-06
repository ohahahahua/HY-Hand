# A2A Protocol 可视化 Agent 构建平台调研

## 调研目标

寻找支持 A2A Protocol 的可视化 Agent 构建平台，让普通用户可以通过可视化界面创建支持 A2A Protocol 的 Agent，并与 Agent SDK Go 配合使用。

## 调研时间

2026年2月4日

## 核心需求回顾

### 我们的架构

- **A2A Protocol**：标准化通信协议
- **Handoff 模式**：Agent 自主决策和委托
- **完全动态架构**：所有 Agent 都是独立的 A2A Server
- **Agent SDK Go**：后端实现框架

### 用户需求

普通用户需要通过可视化界面：
1. **创建 Agent**（不仅仅是 Agent Card）
2. **定义 Agent 的能力**（Skills）
3. **配置 Handoff 关系**（可以委托给哪些 Agent）
4. **导出为支持 A2A Protocol 的 Agent**

## 一、A2A Protocol 相关工具

### 1. A2A Cards 平台（Agent Card 可视化创建）

**官网**：https://www.a2acards.ai/  
**功能**：可视化创建 Agent Card

#### 功能

- ✅ **可视化表单**：通过表单创建 Agent Card
- ✅ **基本信息**：Agent 名称、版本、描述、URL
- ✅ **能力定义**：定义 Skills（技能）
- ✅ **安全配置**：API Key、OAuth 等
- ✅ **JSON 导出**：导出为标准的 Agent Card JSON

#### 限制

- ⚠️ **只创建 Agent Card**（元数据），不创建 Agent 逻辑
- ⚠️ 不包含 Agent 的实际执行逻辑
- ⚠️ 不包含 Handoff 配置

### 2. Google Vertex AI Agent Builder

**官网**：https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/develop/a2a  
**状态**：Preview

#### 功能

- ✅ 支持 A2A Protocol
- ✅ 提供 Python SDK 和教程
- ✅ 需要定义 AgentCard、AgentExecutor、LlmAgent

#### 限制

- ⚠️ **代码开发**，不是可视化构建
- ⚠️ 主要面向 Python
- ⚠️ 需要 Google Cloud 平台

## 二、关键发现

### ❌ 没有现成的可视化 Agent 构建平台支持完整 A2A Protocol

**现状**：
1. **A2A Cards**：只支持创建 Agent Card（元数据），不支持 Agent 逻辑
2. **Vertex AI Agent Builder**：支持 A2A，但是代码开发，不是可视化
3. **其他平台**：Langflow、Flowise 等是工作流构建，不是 A2A Agent 构建

### ✅ 但是可以组合使用

**方案**：
- 使用 A2A Cards 创建 Agent Card（元数据）
- 使用 Agent SDK Go 实现 Agent 逻辑
- 自己实现可视化界面（如果需要）

## 三、解决方案

### 方案 1：A2A Cards + Agent SDK Go（推荐）

**架构**：
```
用户 → A2A Cards 平台 → 创建 Agent Card（元数据）
         ↓
Agent SDK Go → 实现 Agent 逻辑 → 使用 Agent Card
         ↓
A2A Registry → 注册 Agent → 其他 Agent 发现和调用
```

**实现步骤**：
1. 用户在 A2A Cards 中创建 Agent Card（定义能力、Skills）
2. 导出 Agent Card JSON
3. 使用 Agent SDK Go 实现 Agent 的实际逻辑
4. Agent 启动时加载 Agent Card
5. 注册到 A2A Registry
6. 其他 Agent 通过 Registry 发现和调用

**优势**：
- ✅ 使用标准工具（A2A Cards）
- ✅ 使用标准协议（A2A Protocol）
- ✅ 使用 Go SDK（Agent SDK Go）

**限制**：
- ⚠️ 需要两步：先创建 Card，再实现逻辑
- ⚠️ 没有完全可视化的 Agent 逻辑构建

### 方案 2：自己实现可视化 Agent 构建器

**架构**：
```
用户 → 可视化界面 → 创建 Agent（Card + 逻辑）
         ↓
导出为 Go 代码 → Agent SDK Go → 部署为 A2A Server
```

**功能**：
1. **Agent Card 编辑器**：
   - 基本信息（名称、描述）
   - Skills 定义（能力、输入输出）
   - 安全配置

2. **Agent 逻辑编辑器**：
   - LLM 配置（模型、Prompt）
   - 工具配置（Function Calling）
   - Handoff 配置（可以委托给哪些 Agent）

3. **代码生成**：
   - 生成 Agent SDK Go 代码
   - 生成 Agent Card JSON
   - 生成部署配置

**优势**：
- ✅ 完全可视化
- ✅ 一站式创建
- ✅ 可以针对需求定制

**挑战**：
- ⚠️ 开发工作量大
- ⚠️ 需要维护

### 方案 3：简化版可视化界面（推荐用于 MVP）

**架构**：
```
用户 → Web 表单 → 配置 Agent
         ↓
后端生成 → Agent SDK Go 代码 + Agent Card
         ↓
自动部署 → A2A Server
```

**功能**：
- 表单配置 Agent 基本信息
- 表单配置 Skills
- 表单配置 Handoff 关系
- 后端自动生成代码和部署

**优势**：
- ✅ 开发工作量适中
- ✅ 用户体验好
- ✅ 可以快速实现

## 四、推荐方案

### 短期方案：A2A Cards + Agent SDK Go

**步骤**：
1. 使用 A2A Cards 创建 Agent Card
2. 使用 Agent SDK Go 实现 Agent 逻辑
3. Agent 加载 Agent Card 并注册到 Registry

**代码示例**：
```go
// 1. 从 A2A Cards 导出的 Agent Card JSON
agentCard := loadAgentCard("agent-card.json")

// 2. 使用 Agent SDK Go 创建 Agent
agent := agentsdk.NewAgent("my-agent").
    WithAgentCard(agentCard).
    WithHandoffs(otherAgents...)

// 3. 启动 A2A Server
server := a2a.NewServer(agent)
server.RegisterToRegistry(registryURL)
```

### 长期方案：自己实现可视化构建器

**功能**：
1. 可视化 Agent Card 编辑器
2. 可视化 Agent 逻辑配置器
3. 代码生成和自动部署

## 五、总结

### 关键发现

1. ❌ **没有现成的完整可视化 A2A Agent 构建平台**
2. ✅ **A2A Cards 可以创建 Agent Card（元数据）**
3. ✅ **Agent SDK Go 可以实现 Agent 逻辑**
4. ✅ **可以组合使用：A2A Cards + Agent SDK Go**

### 推荐路径

**MVP 阶段**：
- 使用 A2A Cards 创建 Agent Card
- 使用 Agent SDK Go 实现 Agent 逻辑
- 手动或半自动集成

**长期规划**：
- 自己实现可视化 Agent 构建器
- 集成 A2A Cards 的功能
- 支持代码生成和自动部署

## 七、通用 Agent 管理平台（不支持 Agent SDK Go）

### 1. AgentOps

**官网**：https://docs.agentops.ai/  
**功能**：Agent 监控和追踪平台

**特点**：
- ✅ 可视化 Dashboard
- ✅ 支持多种框架（OpenAI Agents SDK、AutoGen、CrewAI、LangChain 等）
- ✅ 追踪和监控 Agent 执行

**限制**：
- ❌ **不支持 Agent SDK Go**
- ❌ 主要是监控工具，不是创建工具

### 2. Portkey

**官网**：https://portkey.ai/  
**功能**：AI Gateway 平台

**特点**：
- ✅ 支持多种 Agent 框架（AutoGen、CrewAI、LangChain 等）
- ✅ 提供监控和日志
- ✅ 支持 LLM 切换和缓存

**限制**：
- ❌ **不支持 Agent SDK Go**
- ❌ 主要是网关和监控，不是创建工具

### 3. Mindset AI - Agent Management Studio

**官网**：https://docs.mindset.ai/amp/introduction  
**功能**：可视化 Agent 管理平台

**特点**：
- ✅ 可视化、无代码管理界面
- ✅ 构建、测试、监控 Agent
- ✅ Dashboard 和协作工具

**限制**：
- ❌ **不支持 Agent SDK Go**
- ❌ 主要面向自己的 Agent 框架

### 4. Agentman - Agent OS

**官网**：https://agentman.ai/platform  
**功能**：完整的 Agent 生命周期平台

**特点**：
- ✅ AgentStudio（无代码构建器）
- ✅ AgentForge（自动化测试）
- ✅ AgentLens（可观测性）
- ✅ AgentWatch（24/7 监控）

**限制**：
- ❌ **不支持 Agent SDK Go**
- ❌ 主要面向自己的 Agent 框架

### 5. SmythOS Studio

**官网**：https://smythos.com/docs/agent-studio/overview/  
**功能**：可视化拖拽平台

**特点**：
- ✅ Canvas 工作区
- ✅ Agents Dashboard
- ✅ 可视化构建

**限制**：
- ❌ **不支持 Agent SDK Go**
- ❌ 主要面向自己的 Agent 框架

## 八、关键发现总结

### ❌ 没有成熟的可视化平台支持 Agent SDK Go

**现状**：
1. **Agent SDK Go** 本身没有内置可视化界面
2. **通用 Agent 管理平台**（AgentOps、Portkey 等）主要支持 Python 生态（LangChain、AutoGen、CrewAI），**不支持 Agent SDK Go**
3. **A2A Cards** 只能创建 Agent Card（元数据），不能创建 Agent 逻辑

### ✅ 可行的方案

**方案 1：自己实现可视化界面（推荐）**

创建一个 Web 界面，让用户：
1. 可视化配置 Agent（基本信息、Skills、Handoff）
2. 生成 Agent SDK Go 代码
3. 自动部署为 A2A Server
4. 管理已部署的 Agent

**方案 2：使用 A2A Cards + 代码生成工具**

1. 使用 A2A Cards 创建 Agent Card
2. 自己实现一个简单的代码生成工具
3. 生成 Agent SDK Go 代码模板
4. 用户填写配置，自动生成代码

## 九、推荐方案

### 方案：自己实现可视化 Agent 管理平台

**架构**：
```
┌─────────────────────────────────────────┐
│  可视化 Web 界面（React/Vue）             │
│  - Agent 配置表单                        │
│  - Skills 编辑器                         │
│  - Handoff 关系配置                      │
│  - Agent 列表和管理                      │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  后端 API（Go）                          │
│  - 接收配置                              │
│  - 生成 Agent SDK Go 代码                │
│  - 生成 Agent Card JSON                  │
│  - 部署为 A2A Server                     │
│  - 管理 Agent 生命周期                   │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  Agent SDK Go + A2A Protocol             │
│  - 运行 Agent                            │
│  - 注册到 Registry                      │
│  - 支持 Handoff                          │
└─────────────────────────────────────────┘
```

**功能**：
1. **Agent 创建**：
   - 基本信息（名称、描述）
   - LLM 配置（模型、Prompt）
   - Skills 定义
   - Handoff 配置

2. **代码生成**：
   - 生成 Agent SDK Go 代码
   - 生成 Agent Card JSON
   - 生成部署配置（Docker、K8s）

3. **Agent 管理**：
   - 列表查看
   - 启动/停止
   - 日志查看
   - 监控和追踪

4. **Registry 集成**：
   - 自动注册到 A2A Registry
   - Agent 发现和调用

## 十、后续行动

1. **评估需求**：
   - 确定可视化界面的功能范围
   - 确定优先级（MVP vs 完整功能）

2. **设计架构**：
   - 前端技术栈（React/Vue）
   - 后端 API 设计
   - 代码生成逻辑

3. **实现 MVP**：
   - 基本的 Agent 配置表单
   - Agent SDK Go 代码生成
   - 简单的部署功能

4. **集成 A2A Protocol**：
   - Agent Card 生成
   - Registry 注册
   - Handoff 配置
