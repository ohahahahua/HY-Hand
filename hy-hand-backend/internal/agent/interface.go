package agent

import (
	"context"
)

// Agent 接口定义
type Agent interface {
	// GetID 获取 Agent ID
	GetID() string
	
	// GetName 获取 Agent 名称
	GetName() string
	
	// GetType 获取 Agent 类型
	GetType() string
	
	// GetCapabilities 获取 Agent 能力列表
	GetCapabilities() []Capability
	
	// Execute 执行任务
	Execute(ctx context.Context, input *TaskInput) (*TaskOutput, error)
	
	// Start 启动 Agent
	Start(ctx context.Context) error
	
	// Stop 停止 Agent
	Stop(ctx context.Context) error
	
	// GetStatus 获取 Agent 状态
	GetStatus() AgentStatus
	
	// CanHandle 判断是否能处理该任务
	CanHandle(taskType string) bool
}

// Capability Agent 能力描述
type Capability struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
	OutputSchema map[string]interface{} `json:"output_schema"`
}

// TaskInput 任务输入
type TaskInput struct {
	TaskID   string                 `json:"task_id"`
	Type     string                 `json:"type"`
	Data     map[string]interface{} `json:"data"`
	Context  map[string]interface{} `json:"context"`
}

// TaskOutput 任务输出
type TaskOutput struct {
	Success  bool                   `json:"success"`
	Data     map[string]interface{} `json:"data"`
	Error    string                 `json:"error,omitempty"`
	Handoff  *HandoffRequest        `json:"handoff,omitempty"`
}

// HandoffRequest Handoff 请求
type HandoffRequest struct {
	TargetAgent string                 `json:"target_agent"`
	Reason      string                 `json:"reason"`
	Context     map[string]interface{} `json:"context"`
}

// AgentStatus Agent 状态
type AgentStatus string

const (
	StatusStopped  AgentStatus = "stopped"
	StatusStarting AgentStatus = "starting"
	StatusRunning  AgentStatus = "running"
	StatusStopping AgentStatus = "stopping"
	StatusError    AgentStatus = "error"
)

// AgentConfig Agent 配置
type AgentConfig struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Type        string                 `json:"type"` // 用于 A2A 协议，默认为 "agent"
	Description string                 `json:"description"`
	Config      map[string]interface{} `json:"config"`
	LLMConfig   string                 `json:"llm_config"` // LLM 配置 ID
}
