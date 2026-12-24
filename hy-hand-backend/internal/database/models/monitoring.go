package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Session 会话记录
// [做什么] 管理对话会话的生命周期，将多轮交互聚合为一个可追踪的会话实体
// [关键逻辑] 由后端统一创建和管理，前端通过 API 获取 SessionID；Metadata 存储第三方接口信息等扩展数据
// [陷阱提示] Metadata 为 JSONB 类型，写入前需确保是合法的 JSON 对象
type Session struct {
	ID        string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	AgentID   string     `gorm:"type:varchar(100);index:idx_session_agent_id" json:"agent_id"` // 发起对话的 Agent ID
	Status    string     `gorm:"type:varchar(50);not null;default:'active'" json:"status"`     // "active", "closed"
	Metadata  JSONB      `gorm:"type:jsonb" json:"metadata"`                                   // 第三方接口信息等扩展字段
	Messages  JSONRaw    `gorm:"type:jsonb" json:"messages"`                                   // 对话消息记录（完整 ChatMessage[] 结构，用于还原会话）
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	ClosedAt  *time.Time `json:"closed_at"`
}

// JSONRaw 原始 JSON 类型（区别于 JSONB map，此类型保留完整 JSON 数组/对象结构）
// [做什么] 存储任意 JSON 结构（如消息数组 []ChatMessage），不强制解析为 map
// [关键逻辑] 实现 driver.Valuer 和 sql.Scanner 接口，直接存取 []byte
// [陷阱提示] 写入前需确保是合法 JSON；读取时得到 json.RawMessage，前端可直接使用
type JSONRaw json.RawMessage

// Value 实现 driver.Valuer 接口
func (j JSONRaw) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

// Scan 实现 sql.Scanner 接口
func (j *JSONRaw) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*j = append(JSONRaw{}, v...)
	case string:
		*j = JSONRaw(v)
	default:
		return fmt.Errorf("unsupported type for JSONRaw: %T", value)
	}
	return nil
}

// MarshalJSON 实现 json.Marshaler（透传原始 JSON）
func (j JSONRaw) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return []byte(j), nil
}

// UnmarshalJSON 实现 json.Unmarshaler
func (j *JSONRaw) UnmarshalJSON(data []byte) error {
	if data == nil || string(data) == "null" {
		*j = nil
		return nil
	}
	*j = append(JSONRaw{}, data...)
	return nil
}

// TableName 指定表名
func (Session) TableName() string {
	return "sessions"
}

// TaskExecution 任务执行记录
type TaskExecution struct {
	ID                string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID            string     `gorm:"type:varchar(100);not null;index:idx_task_id" json:"task_id"`
	SessionID         string     `gorm:"type:varchar(100);index:idx_session_id" json:"session_id"`
	UserInput         string     `gorm:"type:text" json:"user_input"`
	Status            string     `gorm:"type:varchar(50);not null;index:idx_status" json:"status"` // "running", "completed", "failed"
	StartTime         time.Time  `gorm:"not null;index:idx_start_time" json:"start_time"`
	EndTime           *time.Time `json:"end_time"`
	Duration          int64      `json:"duration"` // 毫秒
	RootSpanID        string     `gorm:"type:varchar(100)" json:"root_span_id"`
	Error             string     `gorm:"type:text" json:"error"`
	Result            JSONB      `gorm:"type:jsonb" json:"result"`
	CreatedAt         time.Time  `json:"created_at"`
	Managed           bool       `gorm:"not null;default:false;index" json:"managed"`
	ParentTaskID      string     `gorm:"type:varchar(100);index" json:"parent_task_id,omitempty"`
	ParentCallbackID  string     `gorm:"type:varchar(100)" json:"parent_callback_id,omitempty"`
	Depth             int        `gorm:"not null;default:0" json:"depth,omitempty"`
	ActiveAttemptID   string     `gorm:"type:varchar(100)" json:"active_attempt_id,omitempty"`
	CurrentCallbackID string     `gorm:"type:varchar(100)" json:"current_callback_id,omitempty"`
	WaitKind          string     `gorm:"type:varchar(50)" json:"wait_kind,omitempty"`
	StateVersion      int64      `gorm:"not null;default:0" json:"state_version"`
	DeadlineAt        *time.Time `json:"deadline_at,omitempty"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// TableName 指定表名
func (TaskExecution) TableName() string {
	return "task_executions"
}

// AgentCall Agent 调用记录
type AgentCall struct {
	ID           string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID       string     `gorm:"type:varchar(100);not null;index:idx_task_id" json:"task_id"`
	SpanID       string     `gorm:"type:varchar(100);not null;index:idx_span_id" json:"span_id"`
	ParentSpanID *string    `gorm:"type:varchar(100);index:idx_parent_span_id" json:"parent_span_id"`
	AgentID      string     `gorm:"type:varchar(100);not null;index:idx_agent_id" json:"agent_id"`
	AgentName    string     `gorm:"type:varchar(255);not null" json:"agent_name"`
	Input        JSONB      `gorm:"type:jsonb" json:"input"`
	Output       JSONB      `gorm:"type:jsonb" json:"output"`
	Status       string     `gorm:"type:varchar(50);not null" json:"status"` // "running", "completed", "failed"
	StartTime    time.Time  `gorm:"not null" json:"start_time"`
	EndTime      *time.Time `json:"end_time"`
	Duration     int64      `json:"duration"` // 毫秒
	Error        string     `gorm:"type:text" json:"error"`
	HandoffTo    *string    `gorm:"type:varchar(100)" json:"handoff_to"` // Handoff 到哪个 Agent
	CreatedAt    time.Time  `json:"created_at"`
}

// TableName 指定表名
func (AgentCall) TableName() string {
	return "agent_calls"
}

// Message 消息结构
type Message struct {
	Role           string             `json:"role"` // "system", "user", "assistant"
	Content        string             `json:"content"`
	RequestedTools []ModelToolRequest `json:"requested_tools,omitempty"`
}

// ModelToolRequest describes what the model requested, before execution.
type ModelToolRequest struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// TokenUsage Token 使用量
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// LLMCall LLM 调用记录
type LLMCall struct {
	ID               string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID           string     `gorm:"type:varchar(100);not null;index:idx_task_id" json:"task_id"`
	SpanID           string     `gorm:"type:varchar(100);not null" json:"span_id"` // 所属的 Agent 调用
	AgentID          string     `gorm:"type:varchar(100);not null;index:idx_agent_id" json:"agent_id"`
	Provider         string     `gorm:"type:varchar(100);not null;index:idx_provider" json:"provider"`
	Model            string     `gorm:"type:varchar(255);not null;index:idx_model" json:"model"`
	InputMessages    []Message  `gorm:"type:jsonb;serializer:json;not null" json:"input_messages"`
	OutputMessage    *Message   `gorm:"type:jsonb;serializer:json" json:"output_message"`
	ThinkingProcess  string     `gorm:"type:text" json:"thinking_process"` // 思考过程
	PromptTokens     int        `json:"prompt_tokens"`
	CompletionTokens int        `json:"completion_tokens"`
	TotalTokens      int        `json:"total_tokens"`
	StartTime        time.Time  `gorm:"not null" json:"start_time"`
	EndTime          *time.Time `json:"end_time"`
	Duration         int64      `json:"duration"`                       // 毫秒
	Cost             float64    `gorm:"type:decimal(10,6)" json:"cost"` // 成本（美元）
	Error            string     `gorm:"type:text" json:"error"`
	CreatedAt        time.Time  `json:"created_at"`
}

// TableName 指定表名
func (LLMCall) TableName() string {
	return "llm_calls"
}

// ToolCall 工具调用记录（MCP / A2A）
type ToolCall struct {
	ID           string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID       string     `gorm:"type:varchar(100);not null;index:idx_tool_call_task_id" json:"task_id"`
	SpanID       string     `gorm:"type:varchar(100);not null;index:idx_tool_call_span_id" json:"span_id"`
	ParentSpanID *string    `gorm:"type:varchar(100);index:idx_tool_call_parent_span_id" json:"parent_span_id"`
	ToolType     string     `gorm:"type:varchar(50);not null;index:idx_tool_call_type" json:"tool_type"` // "mcp" | "a2a"
	ToolName     string     `gorm:"type:varchar(255);not null" json:"tool_name"`
	ServerURL    string     `gorm:"type:text" json:"server_url"`                                    // MCP server URL（仅 MCP 类型）
	AgentID      string     `gorm:"type:varchar(100);index:idx_tool_call_agent_id" json:"agent_id"` // 目标 Agent ID（仅 A2A 类型）
	Input        JSONB      `gorm:"type:jsonb" json:"input"`
	Output       string     `gorm:"type:text" json:"output"`
	Status       string     `gorm:"type:varchar(50);not null" json:"status"` // "running", "completed", "failed"
	StartTime    time.Time  `gorm:"not null" json:"start_time"`
	EndTime      *time.Time `json:"end_time"`
	Duration     int64      `json:"duration"` // 毫秒
	Error        string     `gorm:"type:text" json:"error"`
	CreatedAt    time.Time  `json:"created_at"`
}

// TableName 指定表名
func (ToolCall) TableName() string {
	return "tool_calls"
}
