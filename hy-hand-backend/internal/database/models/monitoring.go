package models

import (
	"time"
)

// TaskExecution 任务执行记录
type TaskExecution struct {
	ID         string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID     string     `gorm:"type:varchar(100);not null;index:idx_task_id" json:"task_id"`
	UserInput  string     `gorm:"type:text" json:"user_input"`
	Status     string     `gorm:"type:varchar(50);not null;index:idx_status" json:"status"` // "running", "completed", "failed"
	StartTime  time.Time  `gorm:"not null;index:idx_start_time" json:"start_time"`
	EndTime    *time.Time `json:"end_time"`
	Duration   int64      `json:"duration"` // 毫秒
	RootSpanID string     `gorm:"type:varchar(100)" json:"root_span_id"`
	Error      string     `gorm:"type:text" json:"error"`
	Result     JSONB      `gorm:"type:jsonb" json:"result"`
	CreatedAt  time.Time  `json:"created_at"`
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
	Role    string `json:"role"`    // "system", "user", "assistant"
	Content string `json:"content"`
}

// TokenUsage Token 使用量
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// LLMCall LLM 调用记录
type LLMCall struct {
	ID              string                 `gorm:"type:varchar(100);primaryKey" json:"id"`
	TaskID          string                 `gorm:"type:varchar(100);not null;index:idx_task_id" json:"task_id"`
	SpanID          string                 `gorm:"type:varchar(100);not null" json:"span_id"` // 所属的 Agent 调用
	AgentID         string                 `gorm:"type:varchar(100);not null;index:idx_agent_id" json:"agent_id"`
	Provider        string                 `gorm:"type:varchar(100);not null;index:idx_provider" json:"provider"`
	Model           string                 `gorm:"type:varchar(255);not null;index:idx_model" json:"model"`
	InputMessages   []Message              `gorm:"type:jsonb;not null" json:"input_messages"`
	OutputMessage   *Message               `gorm:"type:jsonb" json:"output_message"`
	ThinkingProcess string                 `gorm:"type:text" json:"thinking_process"` // 思考过程
	PromptTokens    int                    `json:"prompt_tokens"`
	CompletionTokens int                   `json:"completion_tokens"`
	TotalTokens     int                    `json:"total_tokens"`
	StartTime       time.Time              `gorm:"not null" json:"start_time"`
	EndTime         *time.Time             `json:"end_time"`
	Duration        int64                  `json:"duration"` // 毫秒
	Cost            float64                `gorm:"type:decimal(10,6)" json:"cost"` // 成本（美元）
	Error           string                 `gorm:"type:text" json:"error"`
	CreatedAt       time.Time              `json:"created_at"`
}

// TableName 指定表名
func (LLMCall) TableName() string {
	return "llm_calls"
}
