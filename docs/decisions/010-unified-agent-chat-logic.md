# 决策 010：统一 Agent 测试与上线调用逻辑

## 决策时间

2026年2月9日

## 决策背景

当前 `TestChat`（Agent 配置页的测试对话）和已上线 Agent 的对话逻辑是两套独立实现：

- **TestChat**（`agent_handler.go`）：在主服务进程内直接创建 LLM 客户端调用，有 `steps` 记录中间过程，调用其他 Agent 时有"已上线走 HTTP / 未上线用 LLM 模拟"两条路径。
- **已上线 Agent**（`cmd/agent/main.go`）：在 Docker 容器内运行，通过 `processWithLLM` 处理请求，调用其他 Agent 走 A2A，但只返回最终文本，没有 steps。

这导致了以下问题：

1. **逻辑重复**：两套几乎相同的 LLM 调用 + Agent 调用循环逻辑分别维护
2. **行为不一致**：测试模式有 steps / 可调用离线 Agent，上线后都没有
3. **维护成本高**：改一处逻辑需要同步两个地方

## 问题

1. 测试 Agent 和已上线 Agent 的核心执行逻辑应该如何统一？
2. 调用其他 Agent 时应该走什么协议？
3. 未上线的 Agent 是否应该被调用？

## 决策

### 1. 所有 Agent 统一返回 Steps（思考链 / 任务链）

**现状**：
- TestChat：有 `steps` 数组（understanding、tool_call、tool_result 等）
- 已上线 Agent：`processWithLLM` 只返回 `string`，中间过程全部丢失

**决策**：所有 Agent 执行都必须返回 steps，用于任务链和思考链的回溯。

**理由**：
- **可观测性**：Agent A 调 Agent B 再调 Agent C 的链路必须可追踪，否则调试几乎不可能
- **一致性**：测试阶段能看到的信息，上线后也应该能看到，不应产生体验倒退
- **A2A 协议天然支持**：Task 对象的 Artifact / metadata 可以承载 steps 数据

### 2. 多入口、单核心执行函数

**现状**：
- `/a2a`（JSON-RPC）和 `/api/chat`（简易 HTTP）是两个入口
- 它们已经共用 `processWithLLM`，但该函数签名只返回 `string`

**决策**：入口可以有多个，但最终执行的核心函数必须是同一个。

**目标签名**：

```go
func (h *AgentMessageHandler) executeChat(ctx context.Context, message string) (response string, steps []Step, err error)
```

各入口只做协议适配：
- `/api/chat`：将 steps 放入 JSON 响应的 `steps` 字段
- `/a2a`：将 steps 放入 Task 的 Artifact 或 metadata

### 3. 配置来源是传参问题，与执行逻辑解耦

**现状**：
- TestChat：前端传 `llm_config_id`、`system_prompt`、`callable_agents`
- 已上线 Agent：从 bootstrap API（`/agents/:id/bootstrap`）获取相同字段

**决策**：核心执行函数接收统一的参数结构（LLM client、system prompt、callable agents），不关心参数来源。获取参数的逻辑各自封装。

### 4. 统一使用 A2A SDK 调用其他 Agent，废除测试模式特殊逻辑

**现状**：
- TestChat 的 `callAgentInTestMode` 有两条路径：已上线走 HTTP，未上线用 LLM 模拟
- 已上线 Agent 的 `callAgent` 直接走 A2A

**决策**：
- 所有场景（测试和上线）统一走 A2A SDK 调用其他 Agent
- **未上线的 Agent 不可调用**，调用前应先查询 registry 确认目标 Agent 在线
- 废除 `simulateAgentWithLLM`（LLM 模拟离线 Agent）逻辑

**理由**：测试时的 Agent 本身没有注册到 registry，没有容器，没有 endpoint，其他 Agent 不可能反向调用它。它只是一个"匿名的入口调用者"——拿着自己的配置，用和线上完全一样的逻辑执行，需要调其他 Agent 时走 A2A 调已上线的 Agent。不存在"测试 Agent 被误调用"或"状态不一致"的风险。

## 统一后的架构

```
┌─────────────────────────────────────────────────────┐
│  前端                                                │
│  - Agent 配置页（测试对话）                          │
│  - Agent 对话页（正式使用）                          │
└──────────────┬──────────────────────┬────────────────┘
               │                      │
       POST /api/test-chat    POST /a2a 或 /api/chat
       (主服务 handler)        (Agent 容器)
               │                      │
               ▼                      ▼
┌──────────────────────────────────────────────────────┐
│  统一核心执行函数                                     │
│  executeChat(ctx, message) -> (response, steps, err) │
│                                                      │
│  1. 构建增强 System Prompt                           │
│  2. 调用 LLM（支持 tools / 文本解析）                │
│  3. 如需调其他 Agent → A2A SDK（仅限已上线）         │
│  4. 循环直到最终回复                                 │
│  5. 返回 response + steps                            │
└──────────────────────────────────────────────────────┘
               │
               ▼ A2A SDK
┌──────────────────────────────────────────────────────┐
│  其他已上线 Agent（Docker 容器）                      │
│  - 通过 registry 发现                                │
│  - 通过 A2A JSON-RPC 调用                            │
│  - 返回 response + steps                             │
└──────────────────────────────────────────────────────┘
```

## 配置获取方式对比

| 场景 | LLM 配置 | System Prompt | Callable Agents |
|------|----------|---------------|-----------------|
| 测试对话 | 前端传 `llm_config_id`，主服务创建 client | 前端传 `system_prompt` | 前端传 `callable_agents` |
| 已上线 Agent | bootstrap API 获取，容器启动时创建 client | bootstrap API 中的 config | bootstrap API 中的 config |

核心函数只关心：`llmClient`、`systemPrompt`、`callableAgents` 三个参数，不关心来源。

## 需清理的代码

### `agent_handler.go` 中可废除的部分

1. `simulateAgentWithLLM` — LLM 模拟离线 Agent（已废除）
2. `testChatExecute` / `testChatStream` — 独立的测试执行逻辑（待替换为统一核心函数）
3. `callRunningAgent` 中的 HTTP `/api/chat` 调用方式 — 统一改为 A2A SDK（已完成）

### `cmd/agent/main.go` 中需增强的部分

1. `processWithLLM` — 返回值增加 `steps`
2. `/api/chat` 响应 — 增加 `steps` 字段
3. A2A `Execute` — 将 steps 放入 Artifact/metadata

## 影响

### 优势

- **代码量减少**：消除两套并行逻辑，只维护一份核心执行代码
- **行为一致**：测试和上线的表现完全一致，所见即所得
- **可观测性提升**：所有场景都有 steps，支持完整的任务链回溯
- **可靠性提升**：只调用已上线 Agent，消除 LLM 模拟带来的不确定性

### 注意事项

- 测试对话时，如果需要调用的子 Agent 未上线，会直接报错（而非模拟），前端需要给出明确提示
- 需要确保 Traefik 路由支持 `/agents/{id}/a2a` 路径

## 后续行动

1. **定义统一 Step 结构体**：type、content、metadata、timestamp 等字段
2. **重构 `processWithLLM`**：返回 `(string, []Step, error)`
3. **统一 TestChat 调用路径**：复用核心执行函数，废除独立实现
4. **增强 A2A 响应**：将 steps 放入 Artifact
5. **前端适配**：统一 steps 渲染逻辑，增加"Agent 未上线"的错误提示
