package a2a

import (
	"context"
	"fmt"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/hy-hand/backend/pkg/logger"
)

// CallAgentOptions 可选调用配置
type CallAgentOptions struct {
	PushConfig *a2a.PushConfig
	Blocking   *bool
	Poll       *bool // block=false 时：true=轮询直到完成，false=仅发起不轮询
}

// CallAgent sends a message to a remote agent via A2A.
// agentURL should point to the agent's A2A endpoint (e.g. http://host/agents/{id}/a2a).
func CallAgent(ctx context.Context, agentURL, message string, log logger.Logger) (string, error) {
	return CallAgentWithOptions(ctx, agentURL, message, nil, log)
}

// CallAgentWithPush 发送消息给远程 Agent，并注入 Push Notification 回调 URL
// [做什么] 与 CallAgent 相同，但额外携带 PushConfig，让远程 Agent 在任务状态变更时推送到回调 URL
// [关键逻辑] pushConfig 来自 session metadata 的第三方接口信息
// [陷阱提示] 远程 Agent 必须启用 push_notifications 能力才会处理 PushConfig
func CallAgentWithPush(ctx context.Context, agentURL, message string, pushConfig *a2a.PushConfig, log logger.Logger) (string, error) {
	return CallAgentWithOptions(ctx, agentURL, message, &CallAgentOptions{PushConfig: pushConfig}, log)
}

// CallAgentWithOptions 按可选配置调用远程 Agent
// opts 为 nil 时等价于 CallAgent（同步阻塞）
func CallAgentWithOptions(ctx context.Context, agentURL, message string, opts *CallAgentOptions, log logger.Logger) (string, error) {
	if agentURL == "" {
		return "", fmt.Errorf("agent URL is empty")
	}

	useNonBlocking := opts != nil && opts.Blocking != nil && !*opts.Blocking
	client, err := NewA2AClient(ctx, agentURL, log, useNonBlocking)
	if err != nil {
		return "", err
	}
	defer client.Close()

	var sendOpts *SendMessageOptions
	if opts != nil {
		sendOpts = &SendMessageOptions{
			PushConfig: opts.PushConfig,
			Blocking:   opts.Blocking,
			Poll:       opts.Poll,
		}
	}
	result, err := client.SendMessageMultiTurn(ctx, message, "", "", sendOpts)
	if err != nil {
		return "", err
	}
	return result.Text, nil
}
