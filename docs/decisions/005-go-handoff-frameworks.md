# 决策 005：Go 语言 Handoff 框架选择

## 决策时间

2026年2月4日

## 决策背景

发现 Go 语言有支持 Handoff 模式的框架，需要评估和选择。

## 发现

**之前认知**：Go 语言没有原生支持 Handoff 模式的框架  
**实际情况**：✅ **有 Go 语言框架支持 Handoff 模式！**

## 可用框架对比

### 1. Agent SDK Go（明确支持 Handoff）

**仓库**：`github.com/pontus-devoteam/agent-sdk-go`  
**版本**：v0.0.9  
**许可证**：MIT

#### Handoff 支持

✅ **明确支持 Handoff 模式**

**核心 API**：
- `WithHandoffs()` - 启用单向 Handoff 到其他 Agent
- `WithBidirectionalHandoffs()` - 启用双向 Handoff
- `AsTaskDelegator()` - 配置 Agent 为任务委托者
- `AsTaskExecutor()` - 配置 Agent 为任务执行者

#### 工作原理

Handoff 作为**工具**暴露给 LLM，LLM 可以调用这些工具来委托任务：

```go
// 示例：Handoff 作为工具
refundAgent := NewAgent("refund", ...)
triageAgent := NewAgent("triage", ...).
    WithHandoffs(refundAgent)  // 可以委托给退款Agent

// LLM 会看到 transfer_to_refund_agent 工具
// 可以调用这个工具来委托任务
```

#### 特点

- ✅ **明确支持 Handoff 模式**（类似 AutoGen）
- ✅ 支持自定义工具（`AddFunctionTool()`）
- ✅ 支持多个 LLM 提供商
- ✅ 类型安全的 Go
- ✅ 单二进制部署

#### 限制

- ⚠️ 社区相对较小（需要评估成熟度）
- ⚠️ 文档和示例可能不如 AutoGen 丰富
- ⚠️ 版本较新（v0.0.9），可能需要更多测试

### 2. AgenticGoKit（事件驱动，间接支持）

**仓库**：`github.com/AgenticGoKit/AgenticGoKit`  
**状态**：Beta  
**许可证**：开源

#### Handoff 支持

⚠️ **间接支持**（通过事件驱动）

**特点**：
- ✅ 事件驱动架构，Agent 通过事件通信
- ✅ 支持多种工作流（Sequential, Parallel, DAG, Loop）
- ✅ 内置内存和 RAG 能力
- ✅ MCP 协议支持
- ✅ 实时流式传输

#### 工作原理

Agent 通过**事件**传递任务，可以实现类似 Handoff 的效果：

```go
// 通过事件实现任务传递
agentA.EmitEvent(Event{
    Type: "task_delegation",
    Target: "agent_b",
    Data: taskData,
})
```

#### 限制

- ⚠️ **没有明确的 Handoff API**
- ⚠️ 需要自己实现 Handoff 的自主决策语义
- ⚠️ 需要通过事件系统实现，不如直接 API 直观

### 3. 自己实现 Handoff 模式

**方案**：参考 AutoGen 设计，用 Go 实现

#### 优势

- ✅ 完全控制实现细节
- ✅ 可以精确实现 Handoff 语义
- ✅ 不依赖第三方框架
- ✅ 可以针对项目需求定制

#### 挑战

- ⚠️ 需要自己实现所有协作逻辑
- ⚠️ 需要自己实现上下文传递、错误处理等
- ⚠️ 开发工作量大

## 对比总结

| 特性 | Agent SDK Go | AgenticGoKit | 自己实现 |
|------|--------------|--------------|----------|
| Handoff 支持 | ✅ 明确支持 | ⚠️ 间接支持 | ✅ 完全控制 |
| API 直观性 | ✅ 高 | ⚠️ 中 | ✅ 高 |
| 成熟度 | ⚠️ 较新 | ✅ Beta | - |
| 社区支持 | ⚠️ 较小 | ⚠️ 中等 | - |
| 开发工作量 | ✅ 低 | ⚠️ 中 | ❌ 高 |
| 灵活性 | ⚠️ 中 | ✅ 高 | ✅ 最高 |

## 推荐方案

### 方案 1：Agent SDK Go（推荐用于快速开发）

**适用场景**：
- 需要快速实现 Handoff 功能
- 希望使用现成的框架
- 可以接受较小的社区支持

**技术栈**：
- A2A Protocol：`a2aproject/a2a-go`
- Handoff：`agent-sdk-go`
- LLM：HTTP 客户端或 Go SDK

**优势**：
- ✅ 直接支持 Handoff，开发速度快
- ✅ API 直观，类似 AutoGen
- ✅ 类型安全

**风险**：
- ⚠️ 需要评估框架成熟度和稳定性
- ⚠️ 可能需要贡献代码或修复 bug

### 方案 2：自己实现（推荐用于生产环境）

**适用场景**：
- 需要完全控制实现细节
- 对稳定性和可维护性要求高
- 有足够的开发资源

**技术栈**：
- A2A Protocol：`a2aproject/a2a-go`
- Handoff：自己实现（参考 AutoGen 和 Agent SDK Go）
- LLM：HTTP 客户端或 Go SDK

**优势**：
- ✅ 完全控制，可以针对需求定制
- ✅ 不依赖第三方框架
- ✅ 长期维护性更好

**挑战**：
- ⚠️ 开发工作量大
- ⚠️ 需要自己实现所有细节

### 方案 3：混合方案（推荐用于探索阶段）

**适用场景**：
- 不确定哪个方案最好
- 需要快速验证可行性

**策略**：
1. 先用 Agent SDK Go 快速实现原型
2. 验证 Handoff 模式是否满足需求
3. 如果满足，继续使用；如果不满足，自己实现

## 决策建议

### 如果选择 Agent SDK Go

**行动**：
1. 评估框架成熟度（查看 GitHub stars、issues、文档）
2. 实现一个简单的 Handoff 示例
3. 测试是否满足需求
4. 如果满足，继续使用；如果不满足，考虑自己实现

### 如果选择自己实现

**行动**：
1. 参考 AutoGen 的 Handoff 设计
2. 参考 Agent SDK Go 的 API 设计
3. 使用 A2A Protocol 作为通信层
4. 实现自主决策逻辑（LLM 决定是否委托）

## 待确认问题

1. **Agent SDK Go 的成熟度**：需要实际测试和评估
2. **与 A2A Protocol 的集成**：Agent SDK Go 是否支持 A2A Protocol？
3. **性能要求**：是否需要高并发、低延迟？
4. **开发资源**：是否有足够资源自己实现？

## 影响

### 如果选择 Agent SDK Go

- ✅ 开发速度快
- ✅ API 直观
- ⚠️ 需要评估成熟度
- ⚠️ 可能需要贡献代码

### 如果选择自己实现

- ✅ 完全控制
- ✅ 可以定制
- ⚠️ 开发工作量大
- ⚠️ 需要自己维护

## 后续行动

1. **评估 Agent SDK Go**：
   - 查看 GitHub 仓库和文档
   - 实现一个简单的 Handoff 示例
   - 测试与 A2A Protocol 的集成

2. **如果选择自己实现**：
   - 设计 Handoff 模式的实现方案
   - 参考 AutoGen 和 Agent SDK Go 的设计
   - 实现核心功能

3. **决策记录**：
   - 记录最终选择的方案
   - 记录选择理由和评估结果
