package a2a

import (
	"encoding/json"
	"strings"
	"time"

	sdka2a "github.com/a2aproject/a2a-go/a2a"
)

// Protocol Version
const ProtocolVersion = "1.0"

// Message Types
const (
	MessageTypeAgentCard      = "agent_card"
	MessageTypeTaskRequest    = "task_request"
	MessageTypeTaskResponse   = "task_response"
	MessageTypeHandoff        = "handoff"
	MessageTypeError          = "error"
	MessageTypeHeartbeat      = "heartbeat"
	MessageTypeCapabilityQuery = "capability_query"
)

// Message A2A 协议消息
type Message struct {
	Version   string      `json:"version"`
	MessageID string      `json:"message_id"`
	Type      string      `json:"type"`
	From      string      `json:"from"`
	To        string      `json:"to,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
	Payload   interface{} `json:"payload"`
}

// AgentCard Agent 卡片（能力声明）
type AgentCard struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Type         string       `json:"type"`
	Description  string       `json:"description"`
	Version      string       `json:"version"`
	Capabilities []Capability `json:"capabilities"`
	Status       string       `json:"status"`
	Endpoint     string       `json:"endpoint"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// Capability Agent 能力
type Capability struct {
	Name         string                 `json:"name"`
	Description  string                 `json:"description"`
	InputSchema  map[string]interface{} `json:"input_schema"`
	OutputSchema map[string]interface{} `json:"output_schema"`
	Examples     []Example              `json:"examples,omitempty"`
}

// Example 能力使用示例
type Example struct {
	Description string                 `json:"description"`
	Input       map[string]interface{} `json:"input"`
	Output      map[string]interface{} `json:"output"`
}

// TaskRequest 任务请求
type TaskRequest struct {
	TaskID      string                 `json:"task_id"`
	Capability  string                 `json:"capability"`
	Input       map[string]interface{} `json:"input"`
	Context     map[string]interface{} `json:"context,omitempty"`
	Priority    int                    `json:"priority,omitempty"`
	Timeout     int                    `json:"timeout,omitempty"` // 秒
	RequesterID string                 `json:"requester_id"`
}

// TaskResponse 任务响应
type TaskResponse struct {
	TaskID   string                 `json:"task_id"`
	Success  bool                   `json:"success"`
	Output   map[string]interface{} `json:"output,omitempty"`
	Error    *ErrorInfo             `json:"error,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// HandoffRequest Handoff 请求
type HandoffRequest struct {
	TaskID       string                 `json:"task_id"`
	TargetAgent  string                 `json:"target_agent"`
	Reason       string                 `json:"reason"`
	Context      map[string]interface{} `json:"context"`
	OriginalTask *TaskRequest           `json:"original_task"`
}

// ErrorInfo 错误信息
type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// CapabilityQuery 能力查询
type CapabilityQuery struct {
	Capability string                 `json:"capability,omitempty"`
	Filters    map[string]interface{} `json:"filters,omitempty"`
}

// CapabilityQueryResponse 能力查询响应
type CapabilityQueryResponse struct {
	Agents []AgentCard `json:"agents"`
}

// NewMessage 创建新消息
func NewMessage(msgType, from, to string, payload interface{}) *Message {
	return &Message{
		Version:   ProtocolVersion,
		MessageID: generateMessageID(),
		Type:      msgType,
		From:      from,
		To:        to,
		Timestamp: time.Now(),
		Payload:   payload,
	}
}

// ToJSON 转换为 JSON
func (m *Message) ToJSON() ([]byte, error) {
	return json.Marshal(m)
}

// FromJSON 从 JSON 解析
func FromJSON(data []byte) (*Message, error) {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// GetPayload 获取特定类型的 Payload
func (m *Message) GetPayload(v interface{}) error {
	data, err := json.Marshal(m.Payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// generateMessageID 生成消息 ID
func generateMessageID() string {
	// 使用时间戳 + 随机数
	return time.Now().Format("20060102150405") + "-" + randomString(8)
}

// randomString 生成随机字符串
func randomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[time.Now().UnixNano()%int64(len(charset))]
	}
	return string(b)
}

// FromSDKAgentCard 从官方 SDK AgentCard 转换为内部 AgentCard
func FromSDKAgentCard(sdkCard *sdka2a.AgentCard) *AgentCard {
	if sdkCard == nil {
		return nil
	}

	// 从 URL 中提取 ID（假设 URL 格式为 http://agent-{id}:8080）
	agentID := extractAgentIDFromURL(sdkCard.URL)

	// 转换 skills 为 capabilities
	capabilities := make([]Capability, len(sdkCard.Skills))
	for i, skill := range sdkCard.Skills {
		capabilities[i] = Capability{
			Name:        skill.Name,
			Description: skill.Description,
		}
	}

	return &AgentCard{
		ID:           agentID,
		Name:         sdkCard.Name,
		Type:         "a2a", // 默认类型
		Description:  sdkCard.Description,
		Version:      sdkCard.Version,
		Capabilities: capabilities,
		Status:       "running",
		Endpoint:     sdkCard.URL,
		Metadata:     nil,
	}
}

// ToSDKAgentCard 转换为官方 SDK AgentCard
func ToSDKAgentCard(card *AgentCard) *sdka2a.AgentCard {
	if card == nil {
		return nil
	}

	skills := make([]sdka2a.AgentSkill, len(card.Capabilities))
	for i, cap := range card.Capabilities {
		skills[i] = sdka2a.AgentSkill{
			ID:          cap.Name,
			Name:        cap.Name,
			Description: cap.Description,
		}
	}

	// 如果没有技能，添加默认技能
	if len(skills) == 0 {
		skills = []sdka2a.AgentSkill{
			{
				ID:          "chat",
				Name:        "Chat",
				Description: "General conversation and task assistance",
				Tags:        []string{"chat", "assistant"},
			},
		}
	}

	// 从 Metadata 中读取 push_notifications 配置（Agent 上线时写入）
	pushNotifications := false
	if card.Metadata != nil {
		if v, ok := card.Metadata["push_notifications"].(bool); ok {
			pushNotifications = v
		}
	}

	return &sdka2a.AgentCard{
		Name:        card.Name,
		Description: card.Description,
		URL:         card.Endpoint,
		Version:     card.Version,
		Capabilities: sdka2a.AgentCapabilities{
			Streaming:         false,
			PushNotifications: pushNotifications,
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills:             skills,
	}
}

// extractAgentIDFromURL 从 URL 中提取 Agent ID
func extractAgentIDFromURL(url string) string {
	// 支持两种 URL 格式:
	// 1. http://agent-{id}:8080 (旧格式，容器内部)
	// 2. http://host:port/agents/{id} (新格式，Traefik 路由)
	
	// 新格式: /agents/{id}
	const agentsPath = "/agents/"
	if idx := strings.Index(url, agentsPath); idx != -1 {
		idStart := idx + len(agentsPath)
		// 提取 ID（到 URL 结尾或下一个 /）
		remaining := url[idStart:]
		if slashIdx := strings.Index(remaining, "/"); slashIdx != -1 {
			return remaining[:slashIdx]
		}
		return remaining
	}
	
	// 旧格式: http://agent-{id}:8080
	const prefix = "http://agent-"
	if strings.HasPrefix(url, prefix) {
		rest := url[len(prefix):]
		if colonIdx := strings.Index(rest, ":"); colonIdx != -1 {
			return rest[:colonIdx]
		}
	}

	return ""
}

// SDKAgentCardRequest 用于接收官方 SDK AgentCard 的 API 请求
type SDKAgentCardRequest struct {
	Name               string                   `json:"name"`
	Description        string                   `json:"description"`
	URL                string                   `json:"url"`
	Version            string                   `json:"version"`
	Skills             []SDKAgentSkillRequest   `json:"skills"`
	Capabilities       SDKAgentCapabilities     `json:"capabilities"`
	DefaultInputModes  []string                 `json:"defaultInputModes"`
	DefaultOutputModes []string                 `json:"defaultOutputModes"`
}

// SDKAgentSkillRequest SDK Agent Skill
type SDKAgentSkillRequest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// SDKAgentCapabilities SDK Agent 能力
type SDKAgentCapabilities struct {
	Streaming         bool `json:"streaming"`
	PushNotifications bool `json:"pushNotifications"`
}

// ToInternalAgentCard 转换为内部 AgentCard
// [关键逻辑] 将 SDK 的 capabilities.pushNotifications 写入 Metadata，供 buildCallAgentFn 校验
func (r *SDKAgentCardRequest) ToInternalAgentCard() *AgentCard {
	agentID := extractAgentIDFromURL(r.URL)

	capabilities := make([]Capability, len(r.Skills))
	for i, skill := range r.Skills {
		capabilities[i] = Capability{
			Name:        skill.Name,
			Description: skill.Description,
		}
	}

	metadata := make(map[string]interface{})
	if r.Capabilities.PushNotifications {
		metadata["push_notifications"] = true
	}

	return &AgentCard{
		ID:           agentID,
		Name:         r.Name,
		Type:         "a2a",
		Description:  r.Description,
		Version:      r.Version,
		Capabilities: capabilities,
		Status:       "running",
		Endpoint:     r.URL,
		Metadata:     metadata,
	}
}
