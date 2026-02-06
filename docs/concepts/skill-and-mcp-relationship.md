# Skill 和 MCP 的关系

## 概念定义

### Skill（技能）

**定义**：Skill 是 A2A Protocol 中 Agent Card 的一部分，用于描述 Agent 的能力。

**位置**：Agent Card（Agent 的元数据文档）

**作用**：
- 描述 Agent 能做什么
- 帮助其他 Agent 发现和选择合适的 Agent
- 定义 Agent 的输入输出格式

**示例**：
```json
{
  "agentCard": {
    "name": "workflow_designer",
    "skills": [
      {
        "id": "design_workflow",
        "name": "工作流设计",
        "description": "根据需求设计 Dify 工作流结构",
        "inputMimeTypes": ["application/json"],
        "outputMimeTypes": ["application/json"]
      }
    ]
  }
}
```

### MCP（Model Context Protocol）

**定义**：MCP 是标准化的协议，用于连接 AI 应用和工具、资源。

**作用**：
- 提供工具访问（Tools）
- 提供资源访问（Resources）
- 支持动态工具发现

**示例**：
```json
{
  "tools": [
    {
      "name": "create_agent",
      "description": "创建新的 Agent",
      "inputSchema": {
        "type": "object",
        "properties": {
          "name": {"type": "string"},
          "config": {"type": "object"}
        }
      }
    }
  ]
}
```

## 关系说明

### 1. 互补关系（不是竞争关系）

**A2A Protocol（Agent 间通信）**：
- 用于 Agent 之间的通信和协作
- Skill 描述 Agent 的能力
- Agent 通过 Skill 发现和选择其他 Agent

**MCP Protocol（工具和资源访问）**：
- 用于 Agent 访问工具和资源
- Tools 提供具体的功能调用
- Resources 提供数据访问

**关系**：
```
Agent A (通过 A2A Protocol) → Agent B
                              ↓
                        Agent B 内部使用 MCP
                              ↓
                        MCP Tools/Resources
```

### 2. 在我们项目中的使用

#### Skill 的使用（A2A Protocol）

**场景**：Agent 之间发现和协作

**示例**：
```go
// Agent Card 中定义 Skill
agentCard := AgentCard{
    Name: "requirement_analyzer",
    Skills: []Skill{
        {
            ID: "analyze_requirement",
            Name: "需求分析",
            Description: "分析用户需求并输出结构化需求描述",
        },
    },
}

// 其他 Agent 通过 Skill 查找 Agent
workflowAgent := registry.FindAgentBySkill("workflow-design")
```

#### MCP 的使用（工具和资源访问）

**场景**：后端 API 封装为 MCP Tools

**示例**：
```go
// 将后端 API 封装为 MCP Tool
mcpTool := MCPTool{
    Name: "create_agent",
    Description: "创建新的 Agent",
    Handler: func(params map[string]interface{}) (interface{}, error) {
        // 调用后端服务创建 Agent
        return agentService.CreateAgent(params)
    },
}

// MCP Server 暴露这些 Tools
mcpServer.RegisterTool(mcpTool)
```

## 架构层次

```
┌─────────────────────────────────────────┐
│  Agent 层（A2A Protocol）                │
│  - Agent Card（包含 Skills）              │
│  - Agent 间通信和协作                     │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  工具和资源层（MCP Protocol）             │
│  - MCP Tools（封装后端 API）             │
│  - MCP Resources（数据访问）              │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  后端服务层                               │
│  - Agent 管理服务                        │
│  - DSL 生成服务                          │
│  - Dify API 客户端                       │
└─────────────────────────────────────────┘
```

## 具体示例

### 场景：需求分析 Agent 需要调用工作流设计 Agent

**使用 A2A Protocol（Skill）**：
```go
// 1. 需求分析 Agent 通过 Skill 查找工作流设计 Agent
workflowAgent := registry.FindAgentBySkill("workflow-design")

// 2. 通过 A2A Protocol 调用
result := a2aClient.CallAgent(workflowAgent, task)
```

**工作流设计 Agent 内部使用 MCP（Tools）**：
```go
// 工作流设计 Agent 内部需要调用后端服务
// 通过 MCP Tool 调用
mcpClient.CallTool("create_workflow", workflowData)
```

## 总结

### Skill（A2A Protocol）

- **作用域**：Agent 间通信
- **用途**：描述 Agent 能力，帮助 Agent 发现和选择
- **粒度**：Agent 级别（这个 Agent 能做什么）

### MCP Tools（MCP Protocol）

- **作用域**：工具和资源访问
- **用途**：提供具体的功能调用和数据访问
- **粒度**：功能级别（这个工具能做什么）

### 关系

- **互补**：A2A 用于 Agent 协作，MCP 用于工具访问
- **层次**：Agent 层使用 A2A，工具层使用 MCP
- **结合**：Agent 通过 A2A 协作，内部通过 MCP 访问工具

## 在我们项目中的应用

### 1. Agent 定义（使用 Skill）

```go
// Agent Card 定义 Skill
agentCard := AgentCard{
    Skills: []Skill{
        {ID: "workflow-design", Name: "工作流设计"},
        {ID: "dsl-generation", Name: "DSL 生成"},
    },
}
```

### 2. 后端 API 封装（使用 MCP）

```go
// 后端 API 封装为 MCP Tools
mcpServer.RegisterTool(MCPTool{
    Name: "create_agent",
    Description: "创建 Agent",
    Handler: createAgentHandler,
})

mcpServer.RegisterTool(MCPTool{
    Name: "generate_dsl",
    Description: "生成 DSL",
    Handler: generateDSLHandler,
})
```

### 3. Agent 使用 MCP Tools

```go
// Agent 内部通过 MCP 调用后端服务
func (a *WorkflowDesignAgent) Execute(task Task) {
    // 通过 MCP 调用后端服务
    result := mcpClient.CallTool("create_workflow", task.Data)
    return result
}
```

## 关键区别

| 特性 | Skill (A2A) | MCP Tools |
|------|-------------|-----------|
| **协议** | A2A Protocol | MCP Protocol |
| **作用域** | Agent 间通信 | 工具和资源访问 |
| **粒度** | Agent 级别 | 功能级别 |
| **用途** | Agent 发现和选择 | 功能调用 |
| **描述** | "这个 Agent 能做什么" | "这个工具能做什么" |

## 最佳实践

1. **Skill 定义要清晰**：描述 Agent 的核心能力，帮助其他 Agent 选择合适的 Agent
2. **MCP Tools 要具体**：每个 Tool 应该是一个具体的功能，有明确的输入输出
3. **分层使用**：Agent 层用 A2A，工具层用 MCP
4. **互补使用**：Agent 通过 A2A 协作，内部通过 MCP 访问工具
