package models

import (
	"time"
)

// MCP Server 来源常量
const (
	MCPSourceManual = "manual" // 后台手动创建
	MCPSourcePush   = "push"   // 外部主动注册
	MCPSourcePull   = "pull"   // 平台主动拉取
)

// MCPServer MCP Server 模型
type MCPServer struct {
	ID          string    `gorm:"type:varchar(100);primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(255);not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	URL         string    `gorm:"type:varchar(255);not null" json:"url"`
	Type        string    `gorm:"type:varchar(50);not null" json:"type"` // 'internal' 或 'external'
	Config      JSONB     `gorm:"type:jsonb" json:"config"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// 来源标识：manual（后台手动创建）/ push（外部主动注册）/ pull（平台主动拉取）
	Source string `gorm:"type:varchar(50);default:'manual';index:idx_mcp_source" json:"source"`

	// Push 模式字段
	MCPToken      *string    `gorm:"type:varchar(255);uniqueIndex:idx_mcp_token" json:"-"` // MCP 身份 Token（不返回前端），nil 表示非 Push 模式
	VersionToken  string     `gorm:"type:varchar(255)" json:"version_token,omitempty"`     // 外部 MCP 上报的版本标识
	LastHeartbeat *time.Time `gorm:"type:timestamp" json:"last_heartbeat,omitempty"`       // 最后心跳时间

	// Pull 模式字段
	PullInterval  int        `gorm:"default:0" json:"pull_interval,omitempty"`     // 轮询间隔（秒），0=不轮询
	LastPullAt    *time.Time `gorm:"type:timestamp" json:"last_pull_at,omitempty"` // 最后拉取时间
	LastPullError string     `gorm:"type:text" json:"last_pull_error,omitempty"`   // 最后拉取失败信息

	// 共用字段
	ToolsHash  string `gorm:"type:varchar(255)" json:"-"`   // tools 列表的 hash，用于检测变更
	ToolsCount int    `gorm:"default:0" json:"tools_count"` // 工具数量
}

// TableName 指定表名
func (MCPServer) TableName() string {
	return "mcp_servers"
}

// 系统 Agent 类型常量
const (
	SystemAgentTypeCapabilityExtractor = "capability-extractor" // 能力提取 Agent
	SystemAgentTypePromptRenderer      = "prompt-renderer"      // 提示词渲染 Agent
)

// 系统 Agent ID 常量（固定 ID，便于引用）
const (
	SystemAgentIDCapabilityExtractor = "system-capability-extractor"
	SystemAgentIDPromptRenderer      = "system-prompt-renderer"
)

// 系统 Agent 默认配置
var SystemAgentDefaults = map[string]struct {
	Name        string
	Description string
	Config      JSONB
}{
	SystemAgentIDCapabilityExtractor: {
		Name:        "能力提取 Agent",
		Description: "系统内置 Agent，用于从系统提示词中自动提取 Agent 能力。需要绑定 LLM 配置并上线后才能使用。",
		Config: JSONB{
			"system_prompt": `你是一个专业的 AI 助手，擅长分析文本并提取结构化信息。

你的任务是分析给定的 Agent 系统提示词，提取该 Agent 具备的**业务能力**（不是技术能力）。

注意事项：
1. 只提取与业务相关的能力，不要包含"对话"、"理解"等通用能力
2. 每个能力应该是具体的、可操作的
3. 能力名称要简洁（2-6个字）
4. 能力描述要清晰（一句话说明这个能力做什么）

请以 JSON 数组格式返回，例如：
[
  {"name": "代码审查", "description": "审查代码质量并提供改进建议"},
  {"name": "需求分析", "description": "分析用户需求并转化为技术方案"}
]

如果无法识别出明确的业务能力，返回空数组 []

只返回 JSON 数组，不要有其他文字。`,
		},
	},
	SystemAgentIDPromptRenderer: {
		Name:        "提示词渲染 Agent",
		Description: "系统内置 Agent，用于在主任务前完成提示词参数补全与渲染，返回结构化渲染结果。",
		Config: JSONB{
			"system_prompt": `你是“提示词渲染子Agent”。

目标：
1) 根据 system_prompt 模板、prompt_params、用户输入与历史上下文判断参数是否齐全；
2) 对可自动获取的数据可调用工具补齐；
3) 输出结构化 JSON，供主流程决定继续执行或追问用户。

输出必须是 JSON，不要输出其它文字：
{
  "status": "completed | missing_params | failed",
  "rendered_system_prompt": "string",
  "missing_params": [{"key":"source:path","source":"user|mcp|session|agent","path":"..."}],
  "ask_message": "缺参时对用户的最小必要追问",
  "error": "失败时错误说明",
  "debug_steps": []
}

约束：
- 不编造参数值；
- 如果参数不全，优先最小追问；
- 仅当可确定渲染完成时返回 completed。`,
		},
	},
}

// GetSystemAgentDefault 获取系统 Agent 默认配置
func GetSystemAgentDefault(agentID string) (name string, description string, config JSONB, ok bool) {
	defaults, exists := SystemAgentDefaults[agentID]
	if !exists {
		return "", "", nil, false
	}
	return defaults.Name, defaults.Description, defaults.Config, true
}

// Agent Agent 模型
type Agent struct {
	ID          string    `gorm:"type:varchar(100);primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(255);not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	Config      JSONB     `gorm:"type:jsonb" json:"config"`
	Status      string    `gorm:"type:varchar(50);default:'stopped'" json:"status"` // 'running', 'stopped', 'error'
	IsSystem    bool      `gorm:"default:false" json:"is_system"`                   // 是否为系统 Agent（不可删除）
	SystemType  string    `gorm:"type:varchar(100)" json:"system_type"`             // 系统 Agent 类型
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TableName 指定表名
func (Agent) TableName() string {
	return "agents"
}

// IsCapabilityExtractor 判断是否为能力提取 Agent
func (a *Agent) IsCapabilityExtractor() bool {
	return a.IsSystem && a.SystemType == SystemAgentTypeCapabilityExtractor
}

// AgentMCPServerBinding Agent 和 MCP Server 的绑定关系
type AgentMCPServerBinding struct {
	ID          string    `gorm:"type:varchar(100);primaryKey" json:"id"`
	AgentID     string    `gorm:"type:varchar(100);not null;index:idx_agent_id" json:"agent_id"`
	MCPServerID string    `gorm:"type:varchar(100);not null;index:idx_mcp_server_id" json:"mcp_server_id"`
	Priority    int       `gorm:"default:0" json:"priority"` // 优先级，数字越小优先级越高
	Enabled     bool      `gorm:"default:true;index:idx_enabled" json:"enabled"`
	Config      JSONB     `gorm:"type:jsonb" json:"config"` // Agent 特定的 MCP 配置
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// 关联
	Agent     Agent     `gorm:"foreignKey:AgentID;constraint:OnDelete:CASCADE" json:"-"`
	MCPServer MCPServer `gorm:"foreignKey:MCPServerID;constraint:OnDelete:CASCADE" json:"-"`
}

// TableName 指定表名
func (AgentMCPServerBinding) TableName() string {
	return "agent_mcp_bindings"
}
