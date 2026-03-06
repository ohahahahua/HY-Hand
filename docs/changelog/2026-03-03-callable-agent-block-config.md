# 变更概述

为可调用 Agent（call_agent）新增 `block`、`poll` 配置。支持三种调用模式：同步阻塞、非阻塞轮询、仅发起不轮询。

## 影响范围

- **修改文件**：
  - `hy-hand-backend/internal/chat/executor.go`：CallableAgent 增加 Block、Poll 字段，解析与辅助函数
  - `hy-hand-backend/internal/a2a/adapter.go`：SendMessageOptions 增加 Blocking、Poll，SendMessageMultiTurn 支持三种模式
  - `hy-hand-backend/internal/a2a/call_agent.go`：CallAgentWithOptions 统一入口
  - `hy-hand-backend/internal/api/handlers/agent_handler.go`：buildCallAgentFn 按 block/poll 传入
  - `hy-hand-backend/cmd/agent/main.go`：callAgentWithOptionalPush 按 block/poll 使用
  - `hy-hand-frontend/src/views/agents/AgentConfig.vue`：可调用 Agent 配置增加调用模式下拉
  - `hy-hand-frontend/src/api/agent.ts`：callable_agents 类型增加 block、poll 字段

## 详细说明

### 三种调用模式

| 模式 | block | poll | 行为 |
|------|-------|------|------|
| 同步阻塞 | true | - | 等待被调 Agent 完成后返回，与原有一致 |
| 非阻塞轮询 | false | true | A2A Blocking=false 发起，轮询 GetTask 直到完成 |
| 仅发起不轮询 | false | false | 发起后立即返回「调用已成功发起」，不等待结果 |

### 轮询配置（非阻塞轮询模式）

- 轮询间隔：1.5 秒
- 轮询超时：5 分钟

### 前端

- 在「配置可调用的 Agent」弹窗中，每个已选 Agent 显示下拉选择：同步阻塞 / 非阻塞轮询 / 仅发起不轮询。

## 验证步骤

1. 创建两个 Agent A、B，A 配置可调用 B，并将 B 的 block 设为「非阻塞轮询」。
2. 使用 A 进行对话，触发 call_agent 调用 B。
3. 查看日志，应出现 `block=false，使用非阻塞+轮询` 及 `A2A Client: non-blocking mode, polling GetTask until terminal`。
