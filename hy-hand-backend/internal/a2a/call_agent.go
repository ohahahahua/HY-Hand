package a2a

import (
	"context"
	"fmt"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/hy-hand/backend/pkg/logger"
)

// CallAgent sends a message to a remote agent via A2A.
// agentURL should point to the agent's A2A endpoint (e.g. http://host/agents/{id}/a2a).
func CallAgent(ctx context.Context, agentURL, message string, log logger.Logger) (string, error) {
	if agentURL == "" {
		return "", fmt.Errorf("agent URL is empty")
	}

	client, err := NewA2AClient(ctx, agentURL, log)
	if err != nil {
		return "", err
	}
	defer client.Close()

	return client.SendMessage(ctx, message)
}

// CallAgentWithPush 发送消息给远程 Agent，并注入 Push Notification 回调 URL
// [做什么] 与 CallAgent 相同，但额外携带 PushConfig，让远程 Agent 在任务状态变更时推送到回调 URL
// [关键逻辑] pushConfig 来自 session metadata 的第三方接口信息
// [陷阱提示] 远程 Agent 必须启用 push_notifications 能力才会处理 PushConfig
func CallAgentWithPush(ctx context.Context, agentURL, message string, pushConfig *a2a.PushConfig, log logger.Logger) (string, error) {
	if agentURL == "" {
		return "", fmt.Errorf("agent URL is empty")
	}

	client, err := NewA2AClient(ctx, agentURL, log)
	if err != nil {
		return "", err
	}
	defer client.Close()

	opts := &SendMessageOptions{PushConfig: pushConfig}
	result, err := client.SendMessageMultiTurn(ctx, message, "", "", opts)
	if err != nil {
		return "", err
	}
	return result.Text, nil
}
