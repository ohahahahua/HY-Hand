# 决策 003：Agent 注册和发现策略

## 决策时间

2026年2月4日

## 决策背景

需要确定如何管理 Agent 的注册和发现，避免每次添加新 Agent 都需要修改代码。

## 问题

**Agent 注册方式**：
- 每次添加新的 Agent 都要修改代码吗？
- 如何实现动态 Agent 发现？
- 如何平衡灵活性和复杂度？

## 决策

**选择：完全动态架构（方案 4）**

所有 Agent 都是独立的 A2A Server，启动时自动注册到 Registry，其他 Agent 通过 Registry 动态发现和调用。

## 决策理由

1. **完全动态**：新 Agent 启动后自动被发现，无需修改任何代码
2. **独立部署**：每个 Agent 可独立部署和升级，不影响其他 Agent
3. **技术异构**：不同 Agent 可用不同技术栈实现
4. **水平扩展**：相同 Agent 可部署多个实例，支持负载均衡
5. **完全解耦**：Agent 之间完全解耦，通过 Registry 发现

## 架构设计

```
┌─────────────────────────────────────────┐
│         A2A Registry                     │
│  (Agent 注册中心)                        │
│  - Agent 注册                            │
│  - 能力发现                              │
│  - 健康检查                              │
└─────────────────────────────────────────┘
           ▲                    ▲
           │                    │
   注册/发现             注册/发现
           │                    │
┌──────────┴──────┐   ┌────────┴──────────┐
│ Requirement     │   │ Workflow Designer  │
│ Analyzer Agent  │   │ Agent              │
│ (A2A Server)    │   │ (A2A Server)       │
│ Port: 8001      │   │ Port: 8002         │
└─────────────────┘   └────────────────────┘
           │                    │
           └────────┬───────────┘
                    │ A2A Protocol
                    ▼
         ┌──────────────────┐
         │ 其他 Agent...     │
         └──────────────────┘
```

## 实现要点

### 1. Agent 启动时自动注册

```python
class BaseAgent(A2AServer):
    async def startup(self):
        # 1. 启动 A2A Server
        await self.start_a2a_server()
        
        # 2. 生成 Agent Card
        agent_card = self.generate_agent_card()
        
        # 3. 注册到 Registry
        await self.register_to_registry(
            registry_url=os.getenv("A2A_REGISTRY_URL"),
            agent_card=agent_card
        )
        
        # 4. 定期发送心跳
        self._start_heartbeat_task()
```

### 2. Agent 动态发现

```python
class AgentClient:
    async def find_agent(self, skill: str):
        """根据能力查找 Agent"""
        # 从 Registry 查询
        agents = await self.registry.list_agents(
            filters={"skills": [skill]}
        )
        return agents[0] if agents else None
```

### 3. Agent 自主调用

```python
class RequirementAnalyzerAgent(BaseAgent):
    async def execute(self, context, event_queue):
        # 动态查找并调用其他 Agent
        workflow_agent = await self.find_agent("workflow-design")
        result = await self.call_agent(workflow_agent, context)
        return result
```

## 需要解决的问题

### 1. 性能优化

**问题**：本地 Agent 也通过网络调用，可能有性能开销

**解决方案**：
- 本地 Agent 使用 localhost（延迟 < 1ms）
- 或使用 Unix Domain Socket（更快的本地通信）
- 或使用共享内存（最快，但复杂度高）

### 2. Registry 选择

**选项**：
- 自己实现简单的 Registry
- 使用 A2A Registry（a2a-registry.dev）
- 使用 Nacos（支持 A2A Registry）

**推荐**：先自己实现简单版本，后续迁移到标准 Registry

### 3. 服务发现和健康检查

**方案**：
- Registry 提供健康检查机制
- Agent 定期发送心跳
- 调用失败时自动重试或降级

### 4. 部署复杂度

**方案**：
- 使用 Docker Compose 统一管理（开发环境）
- 使用 Kubernetes（生产环境）
- 提供统一的 Agent 模板

## 影响

- ✅ 完全动态，添加新 Agent 无需修改代码
- ✅ 每个 Agent 可独立部署和升级
- ✅ 支持技术异构和水平扩展
- ⚠️ 需要部署 Registry 服务
- ⚠️ 需要实现健康检查和心跳机制
- ⚠️ 部署复杂度增加

## 后续行动

1. 选择或实现 Registry（先简单版本，后续迁移）
2. 实现 Agent 自注册机制
3. 实现动态发现机制
4. 实现健康检查和心跳
5. 设计部署方案（Docker Compose / Kubernetes）

## 待确认问题

1. Registry 选择：自己实现还是使用现有的？
2. 部署方式：Docker Compose 还是 Kubernetes？
3. 本地优化：是否需要优化本地 Agent 间的通信？
4. 开发体验：开发时是否支持单进程运行多个 Agent？
