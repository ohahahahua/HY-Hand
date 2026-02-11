package models

import (
	"time"
)

// ModelType 模型类型
const (
	ModelTypeStandard = "standard" // 标准模型，使用 generateContent/OpenAI 兼容接口
	ModelTypeAgent    = "agent"    // Agent 模型，使用 Interactions API（如 Deep Research）
)

// LLMConfig LLM 配置模型
type LLMConfig struct {
	ID           string    `gorm:"type:varchar(100);primaryKey" json:"id"`
	Name         string    `gorm:"type:varchar(255);not null" json:"name"`
	Provider     string    `gorm:"type:varchar(100);not null" json:"provider"` // "openai", "anthropic", "gemini", "qwen", "claude"
	APIKey       string    `gorm:"type:text" json:"-"`                         // 加密存储，不返回给前端
	BaseURL      string    `gorm:"type:varchar(255)" json:"base_url"`          // 可选，某些提供商需要自定义 Base URL
	ProxyURL     string    `gorm:"type:varchar(255)" json:"proxy_url"`         // 可选，HTTP/SOCKS5 代理地址（如 http://127.0.0.1:7890）
	Model        string    `gorm:"type:varchar(255);not null" json:"model"`
	ModelType    string    `gorm:"type:varchar(50);default:'standard'" json:"model_type"` // "standard" 或 "agent"
	Capabilities JSONB     `gorm:"type:jsonb" json:"capabilities"`                        // 模型能力: ["chat", "vision", "thinking", "deep_research"]
	Parameters   JSONB     `gorm:"type:jsonb" json:"parameters"`                          // 温度、最大 tokens 等参数
	Enabled      bool      `gorm:"default:true" json:"enabled"`
	IsDefault    bool      `gorm:"default:false" json:"is_default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// IsAgentModel 判断是否为 Agent 模型
func (c *LLMConfig) IsAgentModel() bool {
	return c.ModelType == ModelTypeAgent
}

// HasCapability 判断是否具有某个能力
func (c *LLMConfig) HasCapability(cap string) bool {
	if c.Capabilities == nil {
		return false
	}
	caps, ok := c.Capabilities["list"].([]interface{})
	if !ok {
		return false
	}
	for _, v := range caps {
		if s, ok := v.(string); ok && s == cap {
			return true
		}
	}
	return false
}

// TableName 指定表名
func (LLMConfig) TableName() string {
	return "llm_configs"
}
