# 多 Agent 协作框架调研文档

## 调研目标

调研现有的多 Agent 协作框架和 A2A 协议标准，为 Dify 工作流自动生成系统选择合适的技术方案。

## 调研时间

2026年2月4日

## 一、标准协议调研

### 1. Agent2Agent (A2A) Protocol

**发布方**：Google（2025年4月发布）  
**状态**：Release Candidate v1.0  
**GitHub**：github.com/google/a2a  
**Python SDK**：github.com/a2aproject/a2a-python (1.5k stars)  
**官方文档**：a2a-protocol.org

#### 核心特性

- ✅ **能力发现（Capability Discovery）**：Agent 可以动态发现和理解其他 Agent 的能力
- ✅ **任务协作（Task Collaboration）**：Agent 可以委托任务和交换上下文
- ✅ **多种交互模式**：同步请求/响应、流式传输、异步模式
- ✅ **企业级安全**：基于标准 Web 安全实践
- ✅ **内容灵活性**：支持文本、文件、结构化数据、音视频、UI 组件

#### 技术基础

- HTTP、JSON-RPC 2.0、Server-Sent Events
- Protocol Buffers 作为规范的数据模型
- 与 Anthropic 的 Model Context Protocol (MCP) 互补

#### 行业支持

- 50+ 技术合作伙伴（Atlassian, Box, Cohere, Langchain, MongoDB, PayPal, Salesforce 等）
- 主要咨询公司（Accenture, Deloitte, McKinsey, PwC）

#### Agent 发现机制

**1. Well-Known URI（推荐用于公开 Agent）**
- Agent 在 `https://{domain}/.well-known/agent-card.json` 发布 Agent Card
- 遵循 RFC 8615 标准
- 适合开放或域控场景

**2. Curated Registries（注册中心）**
- 中央注册中心维护 Agent Card 集合
- 支持按能力、标签、提供商查询
- 适合企业环境和公共市场

#### Agent 自主调用支持

**协议层面**：
- ✅ Agent 可以通过 `SendMessage` 操作调用其他 Agent
- ✅ Agent 可以通过 Agent Card 发现其他 Agent 的能力
- ✅ Agent 可以决定调用哪个 Agent（基于 Skills 匹配）

**实现层面**：
- ⚠️ 需要自己实现：调用逻辑、路由决策、循环检测
- ⚠️ 需要自己实现：调用链追踪、错误处理

#### Python SDK 能力

- 提供 `A2AClient` 用于调用其他 Agent
- 提供 `AgentExecutor` 接口用于实现 Agent
- 提供 `A2AStarletteApplication` 用于启动 A2A Server
- 需要自己实现 Agent 之间的调用逻辑

#### 适用场景

- ✅ 跨框架、跨厂商的 Agent 互操作
- ✅ 需要标准化的 Agent 通信协议
- ✅ 企业级应用
- ✅ 需要能力发现和动态协作的场景

### 2. Agent Protocol

**发布方**：开源社区标准  
**状态**：开放标准  
**网站**：agentprotocol.ai

#### 核心特性

- REST API 规范
- 任务管理：`POST /ap/v1/agent/tasks`
- 步骤执行：`POST /ap/v1/agent/tasks/{task_id}/steps`
- 进度监控和结果检索

#### 采用项目

- AutoGPT
- Auto-GPT-Forge
- smol developer
- babyagi

#### 适用场景

- ✅ 需要通用 API 标准的 Agent 系统
- ✅ 希望在不同框架间切换

## 二、框架实现调研

### 1. AutoGen（Microsoft）

**GitHub**：github.com/microsoft/autogen  
**特点**：对话式协作框架  
**版本**：v0.4+（支持分布式）

#### 核心机制

**Handoff 模式**：
- Agent 通过特殊工具调用委托任务给其他 Agent
- Agent 可以自主决定委托给哪个 Agent
- 支持本地决策，不依赖中央编排器
- 所有 Agent 共享消息上下文

**Swarm Team**：
- 高级 API，实现 handoff 模式
- 基于 `HandoffMessage` 选择下一个发言者
- 支持完全自主的 Agent 协作

**Group Chat**：
- 多 Agent 对话，共享消息上下文
- 支持多种选择策略（RoundRobin、Selector、Swarm）

#### Agent 自主性

- ✅ Agent 可以自主决定委托给哪个 Agent
- ✅ 支持本地决策，不依赖中央编排器
- ✅ 所有 Agent 共享消息上下文
- ✅ 支持多轮委托和回退

#### 代码示例

```python
# Agent 配置
assistant_agent = AssistantAgent(
    name="triage_agent",
    handoffs=[
        Handoff(target=sales_agent),
        Handoff(target=refund_agent)
    ]
)

# Agent 运行时，LLM 决定是否调用 handoff 工具
# 如果调用，任务就转移到目标 Agent
```

#### 适用场景

- ✅ 对话式任务（客服、头脑风暴）
- ✅ 需要 Agent 自主决策的场景
- ✅ 任务传递和委托
- ✅ 需要像人一样协作的场景

#### 限制

- 主要面向对话场景
- 工作流管理相对简单
- 需要自己实现循环检测

### 2. LangGraph

**GitHub**：github.com/langchain-ai/langgraph  
**特点**：基于图的状态化工作流

#### 核心机制

- **图结构**：将步骤编译为状态化图
- **检查点**：支持回放和回滚
- **多 Agent 网络**：支持多对多连接
- **动态工具调用**：控制不同执行点的可用工具

#### Agent 自主性

- ✅ 支持 Swarm 模式（比 Supervisor 模式更灵活）
- ✅ Agent 可以决定调用哪个 Agent
- ✅ 支持动态工作流控制

#### 适用场景

- ✅ 复杂工作流（需要详细状态管理）
- ✅ 迭代式步骤
- ✅ 需要检查点和回滚的场景

#### 限制

- 图结构可能限制完全动态的协作
- 需要预定义图结构

### 3. CrewAI

**GitHub**：github.com/joaomdmoura/crewAI  
**特点**：基于角色的结构化执行

#### 核心机制

- **角色分配**：每个 Agent 有特定角色
- **Crew 结构**：模仿人类团队结构
- **共享上下文**：Agent 之间共享上下文

#### Agent 自主性

- ⚠️ 相对受限，主要是顺序执行
- ⚠️ 需要预定义角色和流程

#### 适用场景

- ✅ 顺序流程
- ✅ 角色明确的场景
- ✅ 结构化任务执行

#### 限制

- 自主性相对较低
- 不适合需要动态调整的场景

## 三、框架对比

| 特性 | A2A Protocol | AutoGen | LangGraph | CrewAI |
|------|--------------|---------|-----------|--------|
| Agent 自主性 | ✅ 高 | ✅ 高 | ✅ 中高 | ⚠️ 低 |
| 动态协作 | ✅ 是 | ✅ 是 | ⚠️ 部分 | ❌ 否 |
| 标准化 | ✅ 是 | ❌ 否 | ❌ 否 | ❌ 否 |
| 工作流管理 | ✅ 是 | ⚠️ 简单 | ✅ 强大 | ✅ 结构化 |
| 状态管理 | ✅ 是 | ⚠️ 基础 | ✅ 强大 | ⚠️ 基础 |
| 企业级支持 | ✅ 是 | ⚠️ 中等 | ⚠️ 中等 | ⚠️ 中等 |
| 学习曲线 | 中等 | 中等 | 较高 | 较低 |
| 动态发现 | ✅ 是 | ❌ 否 | ❌ 否 | ❌ 否 |

## 四、A2A Protocol + AutoGen 结合方案

### 发现

**AG2 (AutoGen v2) 已内置 A2A 支持**：
- 提供 `A2aRemoteAgent`，可以直接使用 A2A Protocol
- 可以将远程 A2A Agent 包装成本地 Agent
- 可以和其他本地 Agent 一起使用 Handoff 模式

### 结合架构

```
┌─────────────────────────────────────────┐
│         AutoGen Swarm Team               │
│                                           │
│  ┌──────────┐    ┌──────────┐           │
│  │ Local    │───▶│ A2A      │           │
│  │ Agent 1  │    │ Remote   │           │
│  └──────────┘    │ Agent    │           │
│       │           └──────────┘           │
│       │                  │               │
│       ▼                  ▼               │
│  ┌──────────┐    ┌──────────┐           │
│  │ Local    │    │ A2A      │           │
│  │ Agent 2  │◀───│ Protocol │           │
│  └──────────┘    │ Server   │           │
│                  └──────────┘           │
└─────────────────────────────────────────┘
```

### 实现思路

**方案 1：A2A Protocol 作为 AutoGen 的通信层**
- AutoGen Agent 使用 A2A Protocol 通信
- 每个 Agent 既是 A2A Server（提供服务）也是 A2A Client（调用其他 Agent）
- 保持 AutoGen 的 Handoff 语义

**方案 2：AutoGen 作为 A2A Agent 的实现**
- 实现 A2A Server 接口
- 内部使用 AutoGen Agent 执行任务
- 将 AutoGen 的消息转换为 A2A Message

**方案 3：混合模式（推荐）**
- A2A Protocol 作为标准化通信层
- AutoGen Handoff 作为协作模式
- 两者互补：A2A 提供标准，AutoGen 提供灵活性

## 五、Agent 注册和发现机制调研

### 问题

每次添加新 Agent 是否都需要修改代码？

### 方案对比

**方案 1：基于配置文件**
- 优点：简单直接
- 缺点：仍然需要知道 Agent 的存在

**方案 2：基于 A2A Registry**
- 优点：完全动态，新 Agent 自动被发现
- 缺点：需要部署 Registry 服务

**方案 3：混合方案**
- 核心 Agent：配置文件管理
- 扩展 Agent：Registry 管理

**方案 4：完全动态（所有 Agent 都是远端）**
- 每个 Agent = 独立的 A2A Server
- 启动时自动注册到 Registry
- 其他 Agent 通过 Registry 发现和调用
- 完全解耦，无需配置文件

### 推荐方案

**方案 4：完全动态架构**

理由：
1. 完全动态：新 Agent 启动后自动被发现
2. 独立部署：每个 Agent 可独立部署和升级
3. 技术异构：不同 Agent 可用不同技术栈
4. 水平扩展：相同 Agent 可部署多个实例
5. 无需改代码：添加新 Agent 不需要修改任何现有代码

## 六、关键发现总结

### A2A Protocol

- ✅ 提供标准化通信层，支持能力发现和任务协作
- ✅ 支持 Agent 自主调用其他 Agent（协议层面）
- ⚠️ 需要自己实现调用逻辑、循环检测、调用链追踪
- ✅ 有成熟的 Python SDK

### AutoGen Handoff

- ✅ 完全支持 Agent 自主决策和任务委托
- ✅ 支持动态调整策略和多轮委托
- ✅ 像人一样协作，通过对话协商
- ⚠️ 需要自己实现循环检测

### 结合方案

- ✅ A2A Protocol 作为通信层，AutoGen Handoff 作为协作模式
- ✅ 两者互补：A2A 提供标准，AutoGen 提供灵活性
- ✅ AG2 已内置 A2A 支持（A2aRemoteAgent）

### 完全动态架构

- ✅ 所有 Agent 都是独立的 A2A Server
- ✅ 通过 Registry 动态发现
- ✅ 无需修改代码即可添加新 Agent
- ⚠️ 需要考虑性能优化（本地通信）

## 七、参考资源

- [A2A Protocol 规范](https://a2a-protocol.org/latest/specification/)
- [A2A Python SDK](https://github.com/a2aproject/a2a-python)
- [A2A Registry](http://a2a-registry.dev/)
- [AutoGen 文档](https://microsoft.github.io/autogen/)
- [AutoGen Handoff 模式](https://microsoft.github.io/autogen/dev/user-guide/core-user-guide/design-patterns/handoffs.html)
- [LangGraph 文档](https://langchain-ai.github.io/langgraph/)

## 八、待进一步调研的问题

1. A2A Registry 的具体实现和使用方式
2. Agent 自注册的详细流程
3. 本地 Agent 的性能优化方案（Unix Socket、共享内存）
4. 分布式追踪和监控方案
5. Agent 版本管理和升级策略
