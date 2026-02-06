# 决策 009：任务监控和可观测性

## 决策时间

2026年2月4日

## 决策背景

需要实现任务监控功能，帮助用户和开发者理解 Agent 的执行过程，调试和优化系统。

## 问题

**监控需求**：
- 如何追踪 Agent 的执行过程？
- 如何记录 Agent 的输入输出？
- 如何记录模型的思考过程？
- 如何可视化调用链路？
- 如何存储和查询监控数据？

## 决策

**选择：完整的任务监控和可观测性方案**

1. **Agent 输入输出记录**：记录所有 Agent 调用的输入参数和输出结果
2. **LLM 输入输出记录**：记录所有 LLM 调用的输入 prompt 和输出 response
3. **思考过程记录**：记录模型的思考过程（Chain of Thought，如果 LLM 支持）
4. **调用链追踪**：记录 Agent 间的调用关系和顺序（Trace）
5. **性能指标**：记录响应时间、Token 使用量、成本等
6. **可视化展示**：提供前端界面可视化展示所有监控数据

## 决策理由

### 监控的价值

1. **调试**：
   - ✅ 帮助定位问题所在
   - ✅ 理解 Agent 的决策逻辑
   - ✅ 发现性能瓶颈

2. **优化**：
   - ✅ 分析 Token 使用情况，优化成本
   - ✅ 分析响应时间，优化性能
   - ✅ 分析 Agent 协作模式，优化架构

3. **可视化**：
   - ✅ 直观展示调用链
   - ✅ 理解 Agent 协作流程
   - ✅ 展示模型思考过程

## 架构设计

```
┌─────────────────────────────────────────┐
│  前端（监控界面）                        │
│  - 任务列表                              │
│  - 调用链可视化                          │
│  - Agent 输入输出查看                    │
│  - LLM 输入输出查看                      │
│  - 思考过程展示                          │
│  - 性能指标 Dashboard                    │
└─────────────────────────────────────────┘
           │
           ▼ HTTP API
┌─────────────────────────────────────────┐
│  Go 后端（监控服务）                      │
│  - 监控数据收集                          │
│  - 监控数据存储                          │
│  - 监控数据查询                          │
│  - 调用链构建                            │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  数据存储                                 │
│  - 任务记录（Task Executions）            │
│  - Agent 调用记录（Agent Calls）          │
│  - LLM 调用记录（LLM Calls）              │
│  - 调用链（Traces）                       │
└─────────────────────────────────────────┘
```

## 数据模型

### 1. 任务执行记录

```go
type TaskExecution struct {
    ID          string
    TaskID      string
    UserInput   string
    Status      string  // "running", "completed", "failed"
    StartTime   time.Time
    EndTime     *time.Time
    Duration    int64   // 毫秒
    RootSpanID  string  // 调用链根节点
    Error       string
    Result      interface{}
    CreatedAt   time.Time
}
```

### 2. Agent 调用记录

```go
type AgentCall struct {
    ID          string
    TaskID      string
    SpanID      string      // 调用链节点 ID
    ParentSpanID *string    // 父节点 ID
    AgentID     string
    AgentName   string
    Input       interface{}
    Output      interface{}
    Status      string      // "running", "completed", "failed"
    StartTime   time.Time
    EndTime     *time.Time
    Duration    int64
    Error       string
    HandoffTo   *string     // Handoff 到哪个 Agent
    CreatedAt   time.Time
}
```

### 3. LLM 调用记录

```go
type LLMCall struct {
    ID              string
    TaskID          string
    SpanID          string      // 所属的 Agent 调用
    AgentID         string
    Provider        string      // "openai", "gemini", "qwen", etc.
    Model           string
    InputMessages   []Message   // 输入 prompt
    OutputMessage   *Message    // 输出 response
    ThinkingProcess string      // 思考过程（如果支持）
    TokenUsage      TokenUsage
    StartTime       time.Time
    EndTime         *time.Time
    Duration        int64
    Cost            float64     // 成本（美元）
    Error           string
    CreatedAt       time.Time
}

type Message struct {
    Role    string  // "system", "user", "assistant"
    Content string
}

type TokenUsage struct {
    PromptTokens     int
    CompletionTokens int
    TotalTokens      int
}
```

### 4. 调用链（Trace）

```go
type Trace struct {
    ID          string
    TaskID      string
    RootSpanID  string
    Spans       []Span      // 所有节点
    StartTime   time.Time
    EndTime     *time.Time
    Duration    int64
    Status      string
}

type Span struct {
    ID          string
    ParentID    *string
    Type        string      // "agent", "llm", "mcp_tool"
    Name        string
    StartTime   time.Time
    EndTime     *time.Time
    Duration    int64
    Metadata    map[string]interface{}
}
```

## 数据库设计

```sql
-- 任务执行记录表
CREATE TABLE task_executions (
    id VARCHAR PRIMARY KEY,
    task_id VARCHAR NOT NULL,
    user_input TEXT,
    status VARCHAR NOT NULL,
    start_time TIMESTAMP NOT NULL,
    end_time TIMESTAMP,
    duration BIGINT,
    root_span_id VARCHAR,
    error TEXT,
    result JSONB,
    created_at TIMESTAMP DEFAULT NOW(),
    
    INDEX idx_task_id (task_id),
    INDEX idx_status (status),
    INDEX idx_start_time (start_time)
);

-- Agent 调用记录表
CREATE TABLE agent_calls (
    id VARCHAR PRIMARY KEY,
    task_id VARCHAR NOT NULL,
    span_id VARCHAR NOT NULL,
    parent_span_id VARCHAR,
    agent_id VARCHAR NOT NULL,
    agent_name VARCHAR NOT NULL,
    input JSONB,
    output JSONB,
    status VARCHAR NOT NULL,
    start_time TIMESTAMP NOT NULL,
    end_time TIMESTAMP,
    duration BIGINT,
    error TEXT,
    handoff_to VARCHAR,
    created_at TIMESTAMP DEFAULT NOW(),
    
    INDEX idx_task_id (task_id),
    INDEX idx_agent_id (agent_id),
    INDEX idx_span_id (span_id),
    INDEX idx_parent_span_id (parent_span_id)
);

-- LLM 调用记录表
CREATE TABLE llm_calls (
    id VARCHAR PRIMARY KEY,
    task_id VARCHAR NOT NULL,
    span_id VARCHAR NOT NULL,  -- 所属的 Agent 调用
    agent_id VARCHAR NOT NULL,
    provider VARCHAR NOT NULL,
    model VARCHAR NOT NULL,
    input_messages JSONB NOT NULL,
    output_message JSONB,
    thinking_process TEXT,  -- 思考过程
    prompt_tokens INT,
    completion_tokens INT,
    total_tokens INT,
    start_time TIMESTAMP NOT NULL,
    end_time TIMESTAMP,
    duration BIGINT,
    cost DECIMAL(10, 6),  -- 成本
    error TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    
    INDEX idx_task_id (task_id),
    INDEX idx_agent_id (agent_id),
    INDEX idx_provider (provider),
    INDEX idx_model (model)
);
```

## API 接口设计

### 任务监控 API

```
# 任务执行记录
GET  /api/tasks                      # 获取所有任务
GET  /api/tasks/:taskId              # 获取任务详情
GET  /api/tasks/:taskId/trace        # 获取任务调用链

# Agent 调用记录
GET  /api/tasks/:taskId/agent-calls  # 获取任务的所有 Agent 调用
GET  /api/agent-calls/:id            # 获取 Agent 调用详情

# LLM 调用记录
GET  /api/tasks/:taskId/llm-calls    # 获取任务的所有 LLM 调用
GET  /api/llm-calls/:id              # 获取 LLM 调用详情

# 统计分析
GET  /api/stats/tokens               # Token 使用统计
GET  /api/stats/costs                # 成本统计
GET  /api/stats/performance          # 性能统计
```

## 前端界面设计

### 1. 任务列表页面

**功能**：
- 任务列表（表格）
- 筛选（状态、时间范围）
- 搜索（任务 ID、用户输入）
- 排序（时间、执行时长）
- 点击查看详情

**字段**：
- 任务 ID
- 用户输入
- 状态
- 开始时间
- 执行时长
- 涉及的 Agent 数量

### 2. 任务详情页面

**功能**：
- 任务基本信息
- 调用链可视化（树形图或流程图）
- Agent 调用列表
- LLM 调用列表
- 性能指标

**调用链可视化**：
```
用户 → Agent A → Agent B → Agent C
          ↓         ↓         ↓
        LLM 1     LLM 2     LLM 3
          ↓
       MCP Tool
```

### 3. Agent 调用详情

**功能**：
- Agent 信息
- 输入数据（Input）
- 输出数据（Output）
- 执行时长
- LLM 调用列表（该 Agent 内部的）
- Handoff 信息（如果有）

**界面设计**：
```
┌─────────────────────────────────────────┐
│ Agent 调用详情                           │
├─────────────────────────────────────────┤
│ Agent: 需求分析 Agent                    │
│ 执行时长：2.5s                           │
│ 状态：已完成                             │
├─────────────────────────────────────────┤
│ 输入 (Input):                            │
│ ┌─────────────────────────────────────┐ │
│ │ {                                   │ │
│ │   "user_input": "创建客服机器人"    │ │
│ │ }                                   │ │
│ └─────────────────────────────────────┘ │
├─────────────────────────────────────────┤
│ 输出 (Output):                           │
│ ┌─────────────────────────────────────┐ │
│ │ {                                   │ │
│ │   "analysis": "需要知识库..."       │ │
│ │   "handoff": "工作流设计 Agent"     │ │
│ │ }                                   │ │
│ └─────────────────────────────────────┘ │
├─────────────────────────────────────────┤
│ LLM 调用列表:                            │
│ - LLM Call 1: gpt-4, 1.2s, $0.03       │
│ - LLM Call 2: gpt-4, 0.8s, $0.02       │
└─────────────────────────────────────────┘
```

### 4. LLM 调用详情

**功能**：
- LLM 提供商和模型
- 输入 Messages（Prompt）
- 输出 Message（Response）
- 思考过程（如果支持）
- Token 使用量
- 成本
- 执行时长

**界面设计**：
```
┌─────────────────────────────────────────┐
│ LLM 调用详情                             │
├─────────────────────────────────────────┤
│ 提供商：OpenAI                           │
│ 模型：gpt-4                              │
│ 执行时长：1.2s                           │
│ Token 使用：1500                         │
│ 成本：$0.045                             │
├─────────────────────────────────────────┤
│ 输入 Messages:                           │
│ ┌─────────────────────────────────────┐ │
│ │ System: 你是一个工作流设计专家       │ │
│ │ User: 创建一个客服机器人             │ │
│ └─────────────────────────────────────┘ │
├─────────────────────────────────────────┤
│ 思考过程 (如果支持):                     │
│ ┌─────────────────────────────────────┐ │
│ │ 1. 分析需求...                       │ │
│ │ 2. 设计工作流结构...                 │ │
│ │ 3. 选择合适的节点...                 │ │
│ └─────────────────────────────────────┘ │
├─────────────────────────────────────────┤
│ 输出 Message:                            │
│ ┌─────────────────────────────────────┐ │
│ │ Assistant: 工作流设计如下...         │ │
│ └─────────────────────────────────────┘ │
└─────────────────────────────────────────┘
```

### 5. 调用链可视化

**界面设计**：
- 时间轴展示
- 树形结构展示
- 流程图展示
- 支持点击节点查看详情

**示例（时间轴）**：
```
时间轴 ─────────────────────────────────▶
  0s     1s     2s     3s     4s     5s
  │      │      │      │      │      │
需求分析 Agent ────────┐
  │                    │
  └─ LLM 1 (0.5s)      │
                       ▼
              工作流设计 Agent ────────┐
                │                    │
                └─ LLM 2 (1.0s)      │
                                     ▼
                            节点配置 Agent
                              │
                              └─ LLM 3 (0.8s)
```

**示例（树形图）**：
```
任务执行
├── 需求分析 Agent (2.5s)
│   ├── LLM Call 1: gpt-4 (1.2s)
│   └── LLM Call 2: gpt-4 (0.8s)
├── 工作流设计 Agent (3.0s)
│   ├── LLM Call 3: gemini-pro (1.5s)
│   └── MCP Tool: DSL 生成 (0.3s)
└── 节点配置 Agent (2.0s)
    └── LLM Call 4: qwen-max (1.8s)
```

### 6. 统计分析页面

**功能**：
- Token 使用趋势（图表）
- 成本分析（图表）
- Agent 性能分析（响应时间分布）
- LLM 提供商使用分布
- 最常用的 Agent
- 错误率统计

## 实现要点

### 1. 监控数据收集

**拦截器模式**：
```go
type MonitoringInterceptor struct {
    monitor *MonitoringService
}

// Agent 调用拦截
func (i *MonitoringInterceptor) InterceptAgentCall(
    ctx context.Context,
    agentID string,
    input interface{},
    next func() (interface{}, error),
) (interface{}, error) {
    // 1. 创建 Span
    span := i.monitor.StartAgentSpan(ctx, agentID)
    defer i.monitor.EndSpan(span)
    
    // 2. 记录输入
    span.SetInput(input)
    
    // 3. 执行
    output, err := next()
    
    // 4. 记录输出和错误
    span.SetOutput(output)
    if err != nil {
        span.SetError(err)
    }
    
    return output, err
}

// LLM 调用拦截
func (i *MonitoringInterceptor) InterceptLLMCall(
    ctx context.Context,
    provider string,
    model string,
    messages []Message,
    next func() (*Response, error),
) (*Response, error) {
    // 1. 创建 LLM 调用记录
    call := i.monitor.StartLLMCall(ctx, provider, model)
    defer i.monitor.EndLLMCall(call)
    
    // 2. 记录输入
    call.SetInputMessages(messages)
    
    // 3. 执行
    response, err := next()
    
    // 4. 记录输出
    if response != nil {
        call.SetOutputMessage(response.Message)
        call.SetThinkingProcess(response.ThinkingProcess)  // 如果支持
        call.SetTokenUsage(response.TokenUsage)
        call.SetCost(response.Cost)
    }
    if err != nil {
        call.SetError(err)
    }
    
    return response, err
}
```

### 2. 调用链构建

**Trace 上下文传递**：
```go
type TraceContext struct {
    TraceID      string
    SpanID       string
    ParentSpanID *string
}

// 在 context 中传递 Trace 信息
func NewTraceContext(ctx context.Context) (context.Context, *TraceContext) {
    traceCtx := &TraceContext{
        TraceID: generateTraceID(),
        SpanID:  generateSpanID(),
    }
    return context.WithValue(ctx, "trace", traceCtx), traceCtx
}

// 创建子 Span
func CreateChildSpan(ctx context.Context) (context.Context, *TraceContext) {
    parentTrace := ctx.Value("trace").(*TraceContext)
    childTrace := &TraceContext{
        TraceID:      parentTrace.TraceID,
        SpanID:       generateSpanID(),
        ParentSpanID: &parentTrace.SpanID,
    }
    return context.WithValue(ctx, "trace", childTrace), childTrace
}
```

### 3. 思考过程记录

**OpenAI o1 模型支持**：
```go
// 某些模型（如 OpenAI o1）会返回思考过程
type Response struct {
    Message         Message
    ThinkingProcess string  // 思考过程
    TokenUsage      TokenUsage
    Cost            float64
}

// 记录思考过程
func (c *LLMCall) SetThinkingProcess(thinking string) {
    c.ThinkingProcess = thinking
}
```

### 4. 性能指标计算

```go
type MonitoringService struct {
    db *gorm.DB
}

// 计算 Token 使用统计
func (m *MonitoringService) GetTokenUsageStats(startTime, endTime time.Time) (*TokenStats, error) {
    var stats TokenStats
    err := m.db.Model(&LLMCall{}).
        Where("start_time BETWEEN ? AND ?", startTime, endTime).
        Select("SUM(prompt_tokens) as total_prompt_tokens, " +
               "SUM(completion_tokens) as total_completion_tokens, " +
               "SUM(total_tokens) as total_tokens").
        Scan(&stats).Error
    return &stats, err
}

// 计算成本统计
func (m *MonitoringService) GetCostStats(startTime, endTime time.Time) (*CostStats, error) {
    var stats CostStats
    err := m.db.Model(&LLMCall{}).
        Where("start_time BETWEEN ? AND ?", startTime, endTime).
        Select("SUM(cost) as total_cost, " +
               "provider, " +
               "COUNT(*) as call_count").
        Group("provider").
        Scan(&stats).Error
    return &stats, err
}
```

## 前端实现要点

### 1. 调用链可视化组件

**技术选择**：
- D3.js（树形图、流程图）
- React Flow（流程图，更现代）
- Mermaid（简单的流程图）

**示例（React Flow）**：
```tsx
import ReactFlow from 'reactflow';

function TraceVisualization({ trace }) {
  const nodes = trace.spans.map(span => ({
    id: span.id,
    data: { label: span.name, duration: span.duration },
    position: calculatePosition(span),
  }));
  
  const edges = trace.spans
    .filter(span => span.parentId)
    .map(span => ({
      id: `${span.parentId}-${span.id}`,
      source: span.parentId,
      target: span.id,
    }));
  
  return <ReactFlow nodes={nodes} edges={edges} />;
}
```

### 2. Agent/LLM 输入输出展示

**组件设计**：
```tsx
function AgentCallDetail({ agentCall }) {
  return (
    <div>
      <h3>Agent 信息</h3>
      <div>Agent ID: {agentCall.agentId}</div>
      <div>执行时长: {agentCall.duration}ms</div>
      
      <h3>输入 (Input)</h3>
      <CodeBlock language="json">
        {JSON.stringify(agentCall.input, null, 2)}
      </CodeBlock>
      
      <h3>输出 (Output)</h3>
      <CodeBlock language="json">
        {JSON.stringify(agentCall.output, null, 2)}
      </CodeBlock>
      
      {agentCall.handoffTo && (
        <>
          <h3>Handoff</h3>
          <div>转交给: {agentCall.handoffTo}</div>
        </>
      )}
    </div>
  );
}

function LLMCallDetail({ llmCall }) {
  return (
    <div>
      <h3>LLM 信息</h3>
      <div>提供商: {llmCall.provider}</div>
      <div>模型: {llmCall.model}</div>
      
      <h3>输入 Messages</h3>
      <MessageList messages={llmCall.inputMessages} />
      
      {llmCall.thinkingProcess && (
        <>
          <h3>思考过程</h3>
          <ThinkingProcessView content={llmCall.thinkingProcess} />
        </>
      )}
      
      <h3>输出 Message</h3>
      <MessageView message={llmCall.outputMessage} />
      
      <h3>性能指标</h3>
      <MetricsView 
        tokenUsage={llmCall.tokenUsage}
        cost={llmCall.cost}
        duration={llmCall.duration}
      />
    </div>
  );
}
```

## 影响

### 如果实现监控功能

**优势**：
- ✅ 提高系统透明度
- ✅ 便于调试和优化
- ✅ 帮助理解 Agent 协作过程
- ✅ 成本和性能可见

**挑战**：
- ⚠️ 需要存储大量监控数据
- ⚠️ 需要实现复杂的可视化界面
- ⚠️ 需要考虑性能开销（数据收集和存储）
- ⚠️ 需要考虑数据保留策略（避免数据库膨胀）

## 后续行动

1. **数据库设计**：
   - 实现监控数据表
   - 实现数据库迁移

2. **后端实现**：
   - 实现监控数据收集（拦截器）
   - 实现监控数据存储
   - 实现监控数据查询 API
   - 实现统计分析 API

3. **前端实现**：
   - 实现任务列表页面
   - 实现任务详情页面
   - 实现调用链可视化
   - 实现 Agent 调用详情展示
   - 实现 LLM 调用详情展示
   - 实现统计分析页面

4. **优化**：
   - 实现数据分页
   - 实现数据保留策略（定期清理旧数据）
   - 实现性能优化（缓存、索引）

## 待确认问题

1. **数据保留**：监控数据保留多久？（30 天？90 天？）
2. **数据库选择**：是否需要使用时序数据库（如 InfluxDB）？
3. **实时性**：是否需要实时监控（WebSocket）？
4. **隐私**：是否需要脱敏敏感数据？
