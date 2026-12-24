# 决策 011：异步任务执行与持久化回调机制设计

**日期**：2026-12-24  
**状态**：设计草案，待按阶段实施及验收  
**关联**：[ADR 001 Agent 协作模式](001-agent-collaboration-mode.md)、[ADR 009 任务监控](009-task-monitoring.md)、[ADR 010 统一对话执行](010-unified-agent-chat-logic.md)  
**开发计划**：[异步任务与回调机制开发计划](../features/async-task-callback-development-plan.md)

**测试方案**：[异步任务与回调机制测试方案](../features/async-task-callback-test-plan.md)

## 1. 背景和目标

HY-Hand 已支持 Agent 自主协作、A2A 委派、MCP 工具、定时调度及按会话轮次回溯真实调用记录。企业业务存在持续数小时或数天的审批、外部作业和跨 Agent 任务，现有一次请求内等待结果的方式难以覆盖这些场景。

本次设计建立统一的异步任务生命周期，使 Agent 能在需要外部结果时保存执行位置并结束当前执行；外部事件到达后，由平台重新调度同一个业务任务，恢复其上下文并继续执行。

验收目标如下。

- 人工审批、外部任务和异步 A2A 委派共享回调注册、等待、恢复和超时机制。
- 等待期间释放 Agent 的模型请求、执行 Worker、请求连接和并发名额，任务和上下文持久保留。
- API、Agent 容器或 Worker 重启后，可继续处理尚未完成的任务与已接收的回调。
- 重复回调、并发领取和执行中断时，不重复提交已完成的业务操作；结果未知的写操作进入人工或业务系统核实流程。
- 使用现有会话、任务、A2A/MCP 调用图呈现等待与恢复过程、耗时、失败原因及人工处理入口。
- 第一阶段复用 PostgreSQL 和现有 Go 服务；将来支持 RabbitMQ 传输及独立 Worker 横向扩展。

### 1.1 当前实现与接入点

| 模块 | 现有实现 | 本设计需要补齐的能力 |
|---|---|---|
| A2A 调用 | `CallableAgent.block/poll`、`CallAgentWithOptions`、`SendMessageMultiTurn` 支持阻塞、非阻塞后轮询和仅发起 | 持久化调用受理状态、远端任务标识、结果事件与调用方恢复关联 |
| A2A Push | 会话 `metadata.callback_url` 及认证字段可向远端注入 PushConfig；SDK PushConfigStore 为内存实现 | 平台内部可靠回调入口、事件去重、持久化订阅、远端状态对账 |
| Agent 执行 | `internal/chat/executor.go` 的 `ExecuteChat` 是统一核心，通常每次进入创建任务，结束时记录 completed/failed | 执行器支持结构化挂起结果、检查点和恢复入口，不把挂起当成任务结束 |
| API、A2A、SSE | `cmd/agent/main.go`、`internal/a2a/adapter.go`、`internal/api/handlers/agent_handler.go` 对同一核心做协议适配 | 展示受理、等待及结果状态，支持请求断开后的任务管理 |
| 定时调度 | `internal/scheduling/service.go` 使用 PostgreSQL 事务及 `SKIP LOCKED` 领取定时任务，调用 Agent 后检查必需工具 | 定时触发统一进入异步队列；定时运行记录跟踪关联任务的终态 |
| 数据模型 | `sessions`、`task_executions`、`tool_calls`、`llm_calls`、`agent_schedule_runs` | 持久化任务的等待、执行尝试、回调和调度状态 |
| 回溯图 | `SessionGraph.vue` 的会话轮次、本轮统计、左侧调用图、右侧节点详情；`RunCallTree.vue` 展示入口、A2A 和 MCP | 增加等待回调节点、子任务实际状态、恢复历史和运行状态更新 |

现有 [callback_url 接口](../API-Callback-URL.md) 负责向外部系统推送 A2A 状态，`block=false, poll=true` 会在当前调用内继续轮询，`block=false, poll=false` 可以返回已发起的文本。当前 `CallAgentWithOptions` 最终返回 `result.Text`，尚不能以结构化远端任务标识保存调用方的恢复位置。此前的 [Push 异步差距调研](../research/push-notification-async-gap.md) 提出的后台执行和 Push 思路可作为历史参考，本设计以数据库持久化的任务和回调为基础。

### 1.2 实施范围

第一阶段支持调用方挂起、独立事件到达、恢复原任务和完整可观测性，随后接入人工审批、异步 A2A 和定时任务。既有自主 Agent 协作仍由 `ExecuteChat` 驱动；确定性业务工作流、可视化 DSL 和跨系统补偿编排可在这一运行底座上另行设计。

## 2. 总体架构

```mermaid
flowchart TD
    U[用户 / API / 定时触发] --> A[任务 API 与调度中心]
    A --> DB[(PostgreSQL 任务与执行队列)]
    W[执行 Worker] -->|领取与续租| DB
    W --> E[Agent 容器 / ExecuteChat]
    E -->|挂起检查点或结果| DB
    A --> R[回调中心]
    H[人工审批] --> R
    X[外部系统 Webhook] --> R
    C[异步子 Agent 完成事件] --> R
    R -->|持久化事件并生成恢复作业| DB
    P[定时器与远端状态查询器] --> R
    DB --> M[监控 API / 回溯图 / 审批中心]
```

组件职责如下。

| 组件 | 职责 |
|---|---|
| 任务协调服务 | 维护业务任务生命周期，提交执行、挂起、恢复、取消及状态转换 |
| 执行队列与 Worker | 领取可执行作业，控制并发，续租，调用 Agent，持久化执行结果 |
| Agent 执行器 | 运行模型、工具和委派，生成结构化结果、挂起检查点或终态 |
| 回调中心 | 验证事件来源、匹配等待记录、防重、接收结果及原子提交恢复作业 |
| 定时器及对账 Worker | 执行回调超时、退避重试、远端任务状态查询和失联恢复 |
| 监控服务 | 保留原会话、任务、调用跨度和执行尝试，提供状态聚合及真实回溯记录 |

PostgreSQL 持有业务任务、回调、执行作业及其状态的权威记录。API 和协调服务可以运行多个实例，实际模型及工具执行仍通过现有 Agent 容器和统一执行器完成。

## 3. 标识及状态模型

### 3.1 标识关系

| 标识 | 生命周期和用途 |
|---|---|
| `session_id` | 用户的多轮会话；一次挂起与恢复始终保留原会话 |
| `task_id` | 当前逻辑 Agent 任务，从发起到完成、失败或取消保持不变；恢复时复用 |
| `trace_id` | 一次入口任务及其下游调用链的追踪标识；恢复阶段继续使用原 trace；用户发起新一轮才创建新的 trace |
| `root_span_id` | 当前逻辑 Agent 任务的根跨度，作为调用图稳定锚点 |
| `attempt_id` | 一次具体执行或恢复尝试；每次领取生成新 ID，用于隔离旧 Worker、统计实际执行时间 |
| `span_id` | 某次 LLM/A2A/MCP/回调操作的唯一追踪标识；新的调用生成新 span |
| `callback_id` | 一项等待实例的唯一标识，一次等待对应一个 callback，失败重试不自动生成新等待 |
| `event_id` | 回调来源生成的唯一事件标识，用于接收端幂等 |
| `remote_task_id` / `remote_context_id` | A2A 或外部系统的任务、上下文标识，用于结果查询和关联，独立于 HY-Hand 的 task_id |

### 3.2 逻辑任务状态

延用现有小写状态字段并扩展。

| 状态 | 业务含义 | 占用 Agent Worker |
|---|---|---|
| `pending` | 已持久接受，等待首次或恢复执行 | 否 |
| `running` | 当前有有效执行尝试 | 是 |
| `waiting_callback` | 已持久化检查点，等待回调、审批、子任务或定时条件 | 否 |
| `retrying` | 可安全重试，等待下一次作业可用时间 | 否 |
| `completed` | 逻辑任务已产生最终结果 | 否 |
| `failed` | 已确定无法完成或已按策略终止 | 否 |
| `cancelled` | 已取消，后续回调不会恢复任务 | 否 |
| `timed_out` | 任务或等待期限已过 | 否 |
| `outcome_unknown` | 外部动作是否成功无法确认，需要对账或人工处理 | 否 |

`waiting_callback` 的 `wait_kind` 区分 `approval`、`external_job`、`a2a_task` 和 `timer`，页面根据类型显示等待审批、等待外部结果等细粒度文案。回调等待本身保存 `registered`、`waiting`、`consumed`、`expired`、`cancelled` 状态。

```mermaid
stateDiagram-v2
    [*] --> pending
    pending --> running: Worker 领取
    running --> waiting_callback: 保存检查点并提交
    waiting_callback --> pending: 回调接收或定时条件满足
    running --> completed: 最终结果
    running --> retrying: 已确认可重试
    retrying --> pending: 退避到期
    running --> failed: 业务或系统失败
    running --> outcome_unknown: 外部操作结果不明
    waiting_callback --> timed_out: 截止时间到达
    pending --> cancelled
    waiting_callback --> cancelled
    running --> cancelled: 确认停止且无待确认外部动作
    outcome_unknown --> pending: 核实后授权恢复
    outcome_unknown --> completed: 核实成功
    outcome_unknown --> failed: 核实失败并终止
```

### 3.3 会话与调用节点状态

- `Session.status` 继续表示会话生命周期 `active/closed`；新增独立 `execution_status` 用作运行摘要。它由该会话的所有受管任务计算，并附上运行、等待回调、排队、重试和待核实数量。没有活动任务时显示空闲；存在多个历史轮次时，最近一轮完成不代表此前后台任务均已完成。
- `TaskExecution.status` 表示逻辑任务状态，而一次执行尝试有独立的 `attempt.status`。一个尝试可以结束为 `suspended`，其逻辑任务仍等待回调。
- A2A 工具节点同时提供 `invocation_status`（发送/受理/失败等）和 `child_task_status`（远端实际工作状态）。受理成功后若子任务仍运行或等待，页面显示两个状态。异步委派的结果确认只有在远端终态和结果落库后才成立。
- MCP 节点按真实调用记录显示状态。外部作业返回 accepted 时保留受理结果，并追加等待回调节点；结果到达后再记录实际作业完成。模型调用记录始终按实际模型请求统计。
- 如果父任务采用仅下发模式，父任务可以完成，后台子任务仍运行；会话及本轮调用链的活动摘要继续反映未完成的子任务。等待子任务的模式下，父任务在依赖终态前保持等待。

## 4. 数据模型

第一阶段在现有表上增量迁移，保留已有历史监控数据和 API 字段。新增字段均为兼容旧记录的可选项，受管异步任务使用完整关联字段。以下为建议逻辑结构，建表字段类型及长度遵循现有 GORM/PostgreSQL 约定。

| 表 | 关键字段 | 用途 |
|---|---|---|
| `task_executions`（扩展） | `managed`、`parent_task_id`、`wait_kind`、`current_callback_id`、`active_attempt_id`、`state_version`、`deadline_at`、`updated_at` | 逻辑任务、状态机、稳定调用图关联 |
| `task_attempts` | `id`、`task_id`、`job_id`、`lease_epoch`、`status`、`worker_id`、`started_at`、`ended_at`、`error` | 执行/恢复尝试、执行资源占用及历史 |
| `execution_jobs` | `id`、`task_id`、`kind`、`status`、`available_at`、`lease_until`、`lease_epoch`、`attempt_count`、`max_attempts`、`dedupe_key`、`last_error` | 持久化作业队列，支持执行、恢复、委派发送、远端查询、通知 |
| `task_continuations` | `id`、`task_id`、`checkpoint_version`、`schema_version`、`state_blob`、`config_ref`、`created_at` | 存放独立于进程的可恢复执行检查点；控制敏感字段及清理周期 |
| `callback_waits` | `id`、`task_id`、`attempt_id`、`checkpoint_id`、`kind`、`state`、`expected_source`、`external_ref`、`deadline_at`、`consumed_event_id`、`created_at` | 注册等待条件、鉴权绑定、事件消费与超时 |
| `callback_events` | `id`、`callback_id`、`source`、`event_id`、`payload_hash`、`payload`、`received_at`、`state`、`applied_at` | 持久化收件箱及去重；保留迟到、重复冲突及应用结果 |
| `approval_requests` | `id`、`callback_id`、`task_id`、`action_digest`、`action_preview`、`decision`、`decided_by`、`decided_at`、`expires_at` | 审批业务、授权记录、审批内容版本 |
| `tool_calls`（扩展） | `child_task_id`、`origin_attempt_id`、`invocation_status`、`callback_id`、`remote_task_id` 等 | 显示真实异步委派/外部调用及其关联，旧工具记录仍可读取 |

关键数据库约束和索引：

- `execution_jobs.dedupe_key` 唯一，避免同一逻辑执行动作产生多个队列作业。可领取索引按 `status/available_at/id`；失联检测索引按 `status/lease_until`。
- `callback_events` 对 `(source, event_id)` 建唯一约束；`payload_hash` 校验相同事件标识是否重发了不同数据。相同事件内容重复提交返回原受理结果。
- `task_continuations` 对 `(task_id, checkpoint_version)` 唯一；首次只允许一个活动挂起检查点和一个活动等待记录，未来并行等待再增加明确的聚合策略。
- 任务状态更新条件包含原状态及 `state_version`，执行结果更新还必须匹配 `active_attempt_id` 和当前租约代数，阻止失效 Worker 覆盖新状态。
- `task_id` 的唯一性迁移先检查现有历史数据，再为受管任务建立唯一约束；保留现有 `session_id`、trace、span 查询兼容性。

`state_blob` 至少保存当前执行阶段、对话消息的结构化快照（含工具调用关联信息）、待处理的工具结果、迭代计数、Agent 配置引用及旧尝试结果。密钥只存受控引用；执行器恢复时重新获取授权配置，禁止把 Token、环境变量或完整认证头写入检查点、回溯图或普通日志。

## 5. 执行与回调流程

### 5.1 提交和领取任务

1. 用户、定时器或异步委派提交任务时，在一个数据库事务内创建逻辑任务和初始 `execute` 作业，提交成功后返回受理标识。
2. Worker 用短事务选择一条到期作业，`SELECT ... FOR UPDATE SKIP LOCKED` 领取，写入租约、递增 `lease_epoch` 并创建 `attempt_id`；随后提交事务。
3. Worker 在事务外调用 Agent 执行，独立续租，模型调用和外部网络请求期间不持有数据库行锁。多个 Worker 依据配置获得 Agent、模型和全局并发名额。
4. Agent 给出 `completed`、`failed` 或结构化 `suspended` 结果；Worker 根据当前租约和状态版本原子更新逻辑状态、尝试及作业状态。

### 5.2 注册、挂起和恢复

```mermaid
sequenceDiagram
    participant A as 调用方 Agent
    participant T as 任务协调服务
    participant D as PostgreSQL
    participant X as 外部系统/审批/子 Agent
    participant C as 回调中心
    participant W as 恢复 Worker
    A->>T: 请求等待或异步委派
    T->>D: 事务保存检查点、等待记录、派发作业
    D-->>T: 提交成功
    T-->>A: suspended + task_id + callback_id
    A->>A: 结束当前执行并释放资源
    T->>X: 持久派发作业（或等待用户审批）
    X->>C: event_id + callback_id + result
    C->>D: 验证后持久化事件、消耗等待、插入恢复作业
    D-->>C: 事务提交
    C-->>X: 202 已受理
    W->>D: 领取恢复作业，读取检查点与结果
    W->>A: 同一 task/trace，新尝试执行
    A-->>T: 最终回复或下一次挂起
```

挂起时在同一个事务内留下检查点、等待记录及必要的派发作业；提交成功后才能释放当前执行。自己的异步委派应先登记等待再派发下游，降低回调比挂起更早到达的概率。

对已经运行的外部任务或快回调，注册成功后允许先接收事件并持久化到收件箱；若检查点尚未就绪，事件暂存为 `received`。挂起事务完成后由协调服务或恢复扫描应用尚未消费的事件。回调到达顺序、HTTP 重试和 Worker 重启不应导致事件丢失或两次恢复。

回调消费事务依序锁定对应等待和任务记录，检查身份、预期来源、事件类型、截止时间和任务状态，再写入回调事件、消耗等待、切换任务为 `pending`、生成唯一 `resume` 作业。重复事件不产生第二个作业；任务已取消或超时则保留迟到事件作为审计记录。截止时间以平台持久化受理时间及明确规则判定，超时处理和正常回调竞争同一状态版本。

HTTP 回调返回受理结果即可，后续恢复由 Worker 执行，避免回调连接占用 Agent 生命周期。发送通知也可以使用持久化 `notify` 作业，单独重试和记录投递结果。

### 5.3 恢复执行器

保留 `ExecuteChat` 作为唯一核心，重构初始化和执行循环为可恢复的执行上下文。新增结构化执行结果，例如：

```json
{
  "task_id": "task-uuid",
  "session_id": "session-uuid",
  "trace_id": "trace-uuid",
  "status": "waiting_callback",
  "callback_id": "callback-uuid",
  "response": "采购方案已提交审批。"
}
```

没有挂起的同步执行仍返回现有 `response` 和 `steps` 等字段。异步任务需要平台生成和校验标识，Agent 客户端不能任意指定别人的任务、会话或恢复检查点。

恢复时由授权 Worker 发起新 `attempt_id`，将原任务及检查点中的结构化上下文交给对应 Agent。针对模型 Function Calling 等协议，若挂起发生在工具调用位置，恢复时补齐与原 `tool_call_id` 对应的工具结果，再继续模型循环，不能重新提交已经发出的工具请求。迭代次数、实际模型用量和预算在逻辑任务中累计，不能通过多次恢复绕过限制。

第一版只有明确支持挂起的工具边界才可使用异步模式。对于同一批模型请求并列出现多个工具调用的情况，挂起工具须作为唯一调用；执行前校验，发现混用就返回结构化错误要求模型重新单独发起，避免半批执行后状态难以恢复。同时限制在已完成适配的执行路径启用该能力；`runPlanExecute` 等未适配路径先明确拒绝挂起，在开发阶段补齐后再开放。

当前会话消息采用整体保存方式。第一版对同一会话的入口任务维护逻辑所有权，等待回调的任务仍持有该上下文的业务所有权，但不占 Worker。新的用户输入可以提示等待、取消或另开会话，避免并发覆盖挂起上下文。子 Agent 各自保存任务检查点，复用 trace/session 仅用于业务关联，内部委派不能被会话入口限制阻塞。恢复时校验检查点版本、Agent 配置版本和当前工具权限；若配置已变更且无法安全恢复，转入可诊断的人工处理状态。

## 6. 三类回调业务适配

### 6.1 人工审批

Agent 使用受控的 `request_approval` 平台工具提交审批主题、理由和拟执行动作的结构化参数。服务端生成 `approval_id`、`callback_id` 和规范化动作摘要的哈希，保存任务检查点后暂停。审批页面由有权限的用户查看、同意或驳回，审批服务将决定作为可信事件交给回调中心。

审批通过只授权与原申请相同的动作、金额、对象和参数版本。执行实际写操作前由服务端或目标工具再次验证批准绑定、有效期和单次消费凭证，不能仅相信模型声称已批准。审批驳回、超时或取消应产生明确结果，允许 Agent 按业务规则生成修改方案、重新申请或结束。第一版用模拟采购/库存写接口验收，投入真实采购、退款、改价前需逐项适配业务工具的权限及幂等约束。

### 6.2 外部长时间任务

通过支持异步任务协议的 MCP/业务接口提交作业，保存外部任务 ID、预期事件来源及状态查询配置。外部 Webhook 到达时由回调中心处理；无 Webhook 的接口由持久化 `poll` 作业定期查询，每次查询结束即释放 Worker，下次查询由 `available_at` 决定。远端结果未知时先按原 ID 或幂等键查询，不能直接创建第二份作业。

平台提供 `wait_for_callback`，供已经登记的外部作业或事件进入等待。通用同步 MCP 方法没有任务 ID 或可查询状态时不自动转换成可恢复的异步作业；可先通过专用工具适配器接入。

### 6.3 异步 A2A 委派

利用现有 `block/poll` 配置和 Agent 可调用权限，明确区分四种行为。

| 模式 | 现有配置映射 | 行为 |
|---|---|---|
| `sync` | `block=true` | 保留当前同步调用，获得终态结果后继续执行 |
| `poll` | `block=false,poll=true` | 兼容现有调用内轮询；新受管模式由持久化 poll 作业等待，释放调用方 |
| `dispatch` | `block=false,poll=false` | 仅发起，调用方可继续；子任务状态及后续结果仍在回溯图显示 |
| `callback` | 新增显式 `execution_mode=callback` | 等待子任务结果，持久化调用方检查点后退出，完成事件触发自动恢复 |

已有配置含义保持兼容，`execution_mode` 由平台校验并控制可用行为，不由模型任意绕过审批或调用关系配置。

新异步 A2A 适配使用结构化受理结果保留 `remote_task_id`、`remote_context_id`、状态和是否终态，不能只保留成功提示文本。HY-Hand 内部受管 Agent 通过持久化队列接受任务；子任务执行最终提交业务结果及回调事件，父任务只消费对应子任务的终态事件。外部 Agent 通过标准 A2A Push/Task 查询接入；现有 SDK Push 内存存储及服务重启后的行为需要在开发阶段验证和持久化适配。标准协议请求继续由 A2A SDK 处理，不假定 HTTP 202 替代 JSON-RPC Task 的协议语义；HY-Hand 自己的 REST 异步提交接口可使用 HTTP 202。

原有会话 `callback_url` 是向外部通知的出口地址，新回调中心是进入平台的事件入口。两者保留各自语义，外部通知可转换为内部受管事件，但需要显式绑定和验证。异步模式必须有可信完成事件或可持久查询的远端任务标识；能力不足时拒绝该模式并告知原因，避免静默改为长期阻塞调用。

## 7. 可靠性、并发及安全

### 7.1 PostgreSQL 任务队列

采用 PostgreSQL 短事务领取机制，现有定时调度器已在 `claim` 使用 `SKIP LOCKED`。运行新队列时把等待期限、租约、退避和业务截止时间分别管理。

- Worker 心跳续租和执行超时独立；租约超期只表明执行者失联，不能证明外部操作失败。
- 有明确结果或无副作用的作业可根据策略重试；网络超时后若可能已经完成付款、采购、上传等动作，需要先通过原远端任务 ID、操作幂等键或业务系统查询确认结果。无法核实的标为 `outcome_unknown`。
- 稳定幂等键按业务动作生成，在多次执行尝试中保持不变；目标业务系统支持幂等键或提供可查询结果时，才能安全进行重发。平台能避免重复恢复，但不能仅凭自己的数据库保证任意第三方写操作恰好发生一次。
- 超时、取消和事件消费统一由状态机原子判定。已经发出的真实外部动作不因平台取消自动撤销；应调用外部取消接口或依据业务规则补偿，另行记录结果。
- 心跳失联恢复和主动重试由独立扫描作业实现；旧 Worker 即使迟到返回也不能覆盖新尝试的状态。作业保留执行记录、退避次数和最终失败原因。
- 平台对全局、单 Agent、单用户及模型供应方限制并发。等待回调的任务不消耗执行名额；恢复作业可参与正常排队和优先级控制。

### 7.2 消息队列演进

第一阶段由 PostgreSQL 保存队列和状态，依赖事务将回调消费与作业生成一起提交，可减少跨系统双写窗口。多 Worker 仍可并发领取。后续压测证明数据库队列延迟、吞吐或跨节点分发成为瓶颈时，引入 RabbitMQ，保持 PostgreSQL 状态机作为权威数据源。

RabbitMQ 阶段使用事务 Outbox，将业务状态与待发消息一起入库，再由投递器发布；采用持久队列、发布确认、消费确认及重投策略。消费者在持久保存受理或完成结果后确认消息，按 `dedupe_key` 进行幂等控制。Redis 可用于缓存、限流和实时通知；等待中的业务任务由 PostgreSQL 持有。参考 [PostgreSQL 行锁说明](https://www.postgresql.org/docs/current/sql-select.html)、[RabbitMQ 可靠投递](https://www.rabbitmq.com/docs/reliability)。

### 7.3 权限与数据保护

- 回调注册和内部恢复 API 只对授权任务服务、受管 Agent 或经过权限校验的业务组件开放。管理端用户根据权限访问所属任务和审批记录。
- 外部回调使用单项等待的短期签名凭证或已注册服务身份，校验事件来源、目标、签名、时间及重放。`callback_id` 本身不作为认证凭证。未授权回调不能查询或修改任务内容。
- 审批以当前已认证用户身份及审批权限为准。审批动作不可由普通 Agent、外部回调或模型文本代替用户授权。
- 回调内容、任务上下文和工具结果都是业务数据，应与指令隔离。限制请求体大小、事件类型与字段，拒绝跨任务引用；已存事件关联的权限及安全约束在恢复时继续检查。
- 出站 Webhook 地址和远端 Agent 目标须经过既有注册/授权校验；日志和监控中的认证信息、签名凭据及业务敏感数据做脱敏与访问控制。

## 8. API、平台工具及调度集成

以下是拟新增接口，最终路径和命名在第一开发阶段确定。

| 接口 | 用途 |
|---|---|
| `POST /api/tasks` | 提交受管异步任务，HTTP 202 返回 `task_id/session_id/trace_id/status`，支持请求幂等键 |
| `GET /api/tasks/:task_id` | 查询当前业务任务状态、等待原因及结果摘要，可复用现有监控读取接口 |
| `POST /api/tasks/:task_id/cancel` | 取消或请求停止，返回实际取消/待核实状态 |
| `POST /api/tasks/:task_id/retry` | 经权限和安全策略校验后重试，关联原任务及新尝试 |
| `POST /api/callbacks/:callback_id/events` | 认证接收回调事件，返回受理/重复/冲突/过期等结果 |
| `GET /api/approvals` | 查询本人有权限处理的审批任务 |
| `POST /api/approvals/:approval_id/decision` | 提交同意、驳回及意见 |
| 内部任务 API | Worker 执行与恢复、检查点提交、续租、完成确认；按服务身份和尝试代数授权 |

平台提供 `wait_for_callback`、`request_approval` 等受控工具及内部事件发送能力。业务 Agent 不能自由调用管理 API 修改其他任务的状态。管理员的人工恢复入口需要提供已核实的结果及操作理由，并由相同的回调幂等机制处理。

现有 `/api/chat`、A2A 和 SSE 客户端继续支持同步用法。新客户端显式选择异步执行，立即获取受理标识，后续使用查询或状态事件更新界面；支持挂起的同步兼容模式可先返回结构化等待状态，客户端按能力决定提示方式。SDK 和现有调用方的兼容性在正式开放挂起前完成测试。

定时调度延用 `AgentSchedule`、唯一计划触发时间和 `AgentScheduleRun`。一次触发在事务内创建受管逻辑任务并关联 `task_id`，由统一 Worker 执行；定时运行状态投影实际任务结果，等待期间不记录已完成。现有 `required_tools` 结果验收在逻辑任务终态执行，按完整 trace（含恢复阶段）验证真实成功工具。单个调度的重叠策略默认在前一次未终结时不创建第二次相同业务任务，并明确区分暂停未来触发和取消已开始任务。

## 9. 现有回溯图的改造

当前页面已经是会话轮次选择 + 本轮统计 + 左侧真实调用图 + 右侧节点详情的布局。保留这一交互结构，在现有位置增加异步状态和恢复证据。

### 9.1 运行记录与会话概览

- `SessionMonitoring.vue` 在现有最近状态旁展示会话执行摘要，例如 `1 个任务等待审批 / 1 个运行中`，可以按运行、等待回调、失败等筛选。最近一轮完成不得掩盖其他轮次的等待状态。
- `SessionGraph.vue` 的对话轮次选择项增加各轮状态，本轮任务总计区域显示逻辑任务状态、后台活动摘要、当前等待节点和等待时长。保留原始会话抽屉中的 active/closed 生命周期状态，并增加独立执行状态。
- 耗时区区分总历时、实际执行时间及等待时间。Token、模型调用次数和模型成本仅累积真实执行尝试；等待期间持续更新时间不增加模型调用或 Token。

### 9.2 真实调用图及回调节点

示例使用现有自上而下的 `RunCallTree` 结构：

```mermaid
flowchart TD
    R[月结主管 · 等待回调] --> A[数据检查 · 已完成]
    R --> B[异常处置 · 等待审批]
    B --> T[MCP 提取原始证据 · 已完成]
    B --> C[回调：财务审批 · 等待中]
    C --> D[恢复执行 · 已收到回调时生成]
    D --> E[MCP 执行批准的动作 · 实际发生时生成]
```

增加 `callback` 节点类型，挂在实际发起等待的 Agent 或工具跨度下。恢复时在同一个任务图中追加实际执行尝试、回调消费及新的工具调用，保留早先的等待时间和结果。图只渲染已经注册或实际发生的记录；没有真实记录的下一步由用户查看业务方案，避免把模型可能执行的步骤显示成已经调度的节点。

当前 `treeData` 为入口读取 `rootTask.status`，A2A/MCP 节点取 `ToolCall.status`，通过 `span_id` 寻找子任务。异步模式应合并子任务逻辑状态、调用受理状态和回调状态，使用稳定节点 ID 避免刷新时选中项丢失。状态颜色沿用 Element Plus 设计，运行蓝、完成绿、等待黄、失败红、排队灰，并同时展示中文状态文本。

### 9.3 节点详情与时间线

对回调节点增加等待类型、回调 ID（不展示签名或令牌）、事件来源、注册时间、截止时间、已等待时长、关联任务及受控数据摘要。展示状态变更及尝试时间线：提交 → 挂起 → 收到回调 → 入恢复队列 → 恢复 → 完成/失败。人工审批节点提供有权限的同意、驳回和查看审批意见操作；任务详情提供取消、核实及安全重试入口。

### 9.4 数据更新与兼容性

- `GetTaskGraph` 当前按 A2A `parent_span_id`、相同 session/trace 递归读取，稳定逻辑任务 ID 和 trace 可以延续已有追踪关系；回调事件、attempt 及显式 child_task_id 在返回协议中增量加入，异步子任务尚未创建时保留受理节点及等待状态。
- 现有页面每 15 秒刷新轮次，并只在任务为 `running` 时刷新调用图。第一阶段将已排队、运行、等待回调、重试及待核实纳入非终态更新策略，等待中可放慢刷新频率并提供手动刷新；回调触发后更新同一轮任务，保留选中节点。
- 后续可增加任务状态事件流（SSE）。事件是更新提示，断线重连先取权威快照，再按事件序号同步，不能只依靠实时推送重建状态。
- 新 API 字段为增量可选，旧任务无 callback/attempt 时仍能看到原始历史调用图，不补造不存在的节点或等待状态。

## 10. 发布与验收要求

以现有跨境月结用例为回归基准（[DEMO-CASE.md](../demo/settlement-reconciliation/DEMO-CASE.md)），增加模拟采购审批和外部作业任务。自动验收需检查业务结果、任务状态、真实工具次数、回调和恢复次数及追踪关系。

核心验收包括：审批前无采购执行、正常回调恢复同一 task/trace、等待不消耗模型请求、重复/乱序回调不重复恢复、服务重启后仍可恢复、外部结果未知不重复写入、定时任务和子 Agent 的终态与真实工具调用一致、回溯图能实时显示状态变化。具体开发步骤和阶段退出条件见[开发计划](../features/async-task-callback-development-plan.md)。
