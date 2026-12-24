package chat

import (
	"context"
	"errors"
	"strings"

	"github.com/hy-hand/backend/internal/llm"
)

func (m *ManagedExecution) allows(name string) bool {
	switch name {
	case "call_agent", "call_agent_async", "request_approval", "wait_for_callback", "register_callback":
		return m.ToolPolicy == nil || m.ToolPolicy[name]
	default:
		return true
	}
}

func asyncDelegationTool() llm.Tool {
	return llm.Tool{Name: "call_agent_async", Description: "将工作委派给已授权的同平台 Agent。调用方释放执行名额，子任务结束后回调恢复。必须单独调用。",
		Parameters: map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"agent_id": map[string]interface{}{"type": "string"}, "message": map[string]interface{}{"type": "string"},
			"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 604800},
		}, "required": []string{"agent_id", "message", "timeout_seconds"}}}
}

func validateAsyncDelegation(ctx context.Context, cfg *ChatConfig, id, message string) error {
	if cfg.Managed.CanDelegate != nil && id != cfg.AgentID && strings.TrimSpace(message) != "" && len(message) <= 12000 {
		for _, peer := range cfg.CallableAgents {
			if peer.ID == id {
				return cfg.Managed.CanDelegate(ctx, id)
			}
		}
	}
	return errors.New("异步委派目标未授权或消息无效")
}
