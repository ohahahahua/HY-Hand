package agent

import (
	"context"
	"fmt"

	"github.com/hy-hand/backend/internal/a2a"
)

// HandleMessage 实现 A2A MessageHandler 接口
func (a *BaseAgent) HandleMessage(ctx context.Context, msg *a2a.Message) (*a2a.Message, error) {
	a.logger.Info("Handling A2A message type: %s from: %s", msg.Type, msg.From)
	
	switch msg.Type {
	case a2a.MessageTypeAgentCard:
		return a.handleAgentCardRequest(msg)
		
	case a2a.MessageTypeTaskRequest:
		return a.handleTaskRequest(ctx, msg)
		
	case a2a.MessageTypeHandoff:
		return a.handleHandoffRequest(ctx, msg)
		
	case a2a.MessageTypeCapabilityQuery:
		return a.handleCapabilityQuery(msg)
		
	case a2a.MessageTypeHeartbeat:
		return a.handleHeartbeat(msg)
		
	default:
		return nil, fmt.Errorf("unsupported message type: %s", msg.Type)
	}
}

// handleAgentCardRequest 处理 Agent Card 请求
func (a *BaseAgent) handleAgentCardRequest(msg *a2a.Message) (*a2a.Message, error) {
	card := &a2a.AgentCard{
		ID:           a.config.ID,
		Name:         a.config.Name,
		Type:         a.config.Type,
		Description:  a.config.Description,
		Version:      "1.0.0",
		Capabilities: a.convertCapabilities(),
		Status:       string(a.GetStatus()),
		Endpoint:     fmt.Sprintf("http://localhost:%d", a.port),
	}
	
	return a2a.NewMessage(a2a.MessageTypeAgentCard, a.config.ID, msg.From, card), nil
}

// handleTaskRequest 处理任务请求
func (a *BaseAgent) handleTaskRequest(ctx context.Context, msg *a2a.Message) (*a2a.Message, error) {
	var taskReq a2a.TaskRequest
	if err := msg.GetPayload(&taskReq); err != nil {
		return nil, fmt.Errorf("failed to parse task request: %w", err)
	}
	
	// 检查是否支持该能力
	if !a.CanHandle(taskReq.Capability) {
		return a2a.NewMessage(
			a2a.MessageTypeTaskResponse,
			a.config.ID,
			msg.From,
			&a2a.TaskResponse{
				TaskID:  taskReq.TaskID,
				Success: false,
				Error: &a2a.ErrorInfo{
					Code:    "CAPABILITY_NOT_SUPPORTED",
					Message: fmt.Sprintf("Agent does not support capability: %s", taskReq.Capability),
				},
			},
		), nil
	}
	
	// 执行任务
	input := &TaskInput{
		TaskID:  taskReq.TaskID,
		Type:    taskReq.Capability,
		Data:    taskReq.Input,
		Context: taskReq.Context,
	}
	
	// 将任务 ID 放入 context
	ctx = context.WithValue(ctx, "task_id", taskReq.TaskID)
	
	output, err := a.Execute(ctx, input)
	if err != nil {
		return a2a.NewMessage(
			a2a.MessageTypeTaskResponse,
			a.config.ID,
			msg.From,
			&a2a.TaskResponse{
				TaskID:  taskReq.TaskID,
				Success: false,
				Error: &a2a.ErrorInfo{
					Code:    "EXECUTION_ERROR",
					Message: err.Error(),
				},
			},
		), nil
	}
	
	// 检查是否需要 Handoff
	if output.Handoff != nil {
		return a2a.NewMessage(
			a2a.MessageTypeHandoff,
			a.config.ID,
			msg.From,
			&a2a.HandoffRequest{
				TaskID:      taskReq.TaskID,
				TargetAgent: output.Handoff.TargetAgent,
				Reason:      output.Handoff.Reason,
				Context:     output.Handoff.Context,
				OriginalTask: &taskReq,
			},
		), nil
	}
	
	// 返回任务响应
	return a2a.NewMessage(
		a2a.MessageTypeTaskResponse,
		a.config.ID,
		msg.From,
		&a2a.TaskResponse{
			TaskID:  taskReq.TaskID,
			Success: output.Success,
			Output:  output.Data,
		},
	), nil
}

// handleHandoffRequest 处理 Handoff 请求
func (a *BaseAgent) handleHandoffRequest(ctx context.Context, msg *a2a.Message) (*a2a.Message, error) {
	var handoffReq a2a.HandoffRequest
	if err := msg.GetPayload(&handoffReq); err != nil {
		return nil, fmt.Errorf("failed to parse handoff request: %w", err)
	}
	
	a.logger.Info("Received handoff from %s, reason: %s", msg.From, handoffReq.Reason)
	
	// 如果目标是自己，执行任务
	if handoffReq.TargetAgent == a.config.ID {
		// 合并上下文
		if handoffReq.OriginalTask != nil {
			for k, v := range handoffReq.Context {
				handoffReq.OriginalTask.Context[k] = v
			}
			
			// 重新执行任务
			taskMsg := a2a.NewMessage(
				a2a.MessageTypeTaskRequest,
				msg.From,
				a.config.ID,
				handoffReq.OriginalTask,
			)
			return a.handleTaskRequest(ctx, taskMsg)
		}
	}
	
	// 否则转发给目标 Agent
	if a.a2aServer != nil {
		return a.a2aServer.SendMessage(ctx, handoffReq.TargetAgent, msg)
	}
	
	return nil, fmt.Errorf("unable to handle handoff")
}

// handleCapabilityQuery 处理能力查询
func (a *BaseAgent) handleCapabilityQuery(msg *a2a.Message) (*a2a.Message, error) {
	return a2a.NewMessage(
		a2a.MessageTypeCapabilityQuery,
		a.config.ID,
		msg.From,
		&a2a.CapabilityQueryResponse{
			Agents: []a2a.AgentCard{
				{
					ID:           a.config.ID,
					Name:         a.config.Name,
					Type:         a.config.Type,
					Description:  a.config.Description,
					Capabilities: a.convertCapabilities(),
					Status:       string(a.GetStatus()),
				},
			},
		},
	), nil
}

// handleHeartbeat 处理心跳
func (a *BaseAgent) handleHeartbeat(msg *a2a.Message) (*a2a.Message, error) {
	return a2a.NewMessage(
		a2a.MessageTypeHeartbeat,
		a.config.ID,
		msg.From,
		map[string]interface{}{
			"status": string(a.GetStatus()),
			"alive":  true,
		},
	), nil
}

// convertCapabilities 转换能力格式
func (a *BaseAgent) convertCapabilities() []a2a.Capability {
	capabilities := make([]a2a.Capability, len(a.capabilities))
	for i, cap := range a.capabilities {
		capabilities[i] = a2a.Capability{
			Name:         cap.Name,
			Description:  cap.Description,
			InputSchema:  cap.InputSchema,
			OutputSchema: cap.OutputSchema,
		}
	}
	return capabilities
}
