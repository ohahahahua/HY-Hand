package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hy-hand/backend/internal/chat"
	"github.com/hy-hand/backend/internal/taskruntime"
)

// managedRunner reuses the normal Agent configuration and chat executor. The
// runtime owns lifecycle transitions and the Agent process owns model execution.
func (h *AgentMessageHandler) managedRunner(runtime *taskruntime.Service, configDigest string) taskruntime.ExecuteFunc {
	return func(ctx context.Context, work *taskruntime.Work) taskruntime.Outcome {
		traceID, ok := work.Task.Result["trace_id"].(string)
		if !ok || traceID == "" || work.Task.RootSpanID == "" {
			return taskruntime.Outcome{Status: taskruntime.Failed, Error: "任务追踪标识无效"}
		}
		managed := &chat.ManagedExecution{TaskID: work.Task.TaskID, TraceID: traceID, RootSpanID: work.Task.RootSpanID, CheckActive: func() error { return runtime.Renew(work) }}
		managed.CanDelegate = taskruntime.CheckAgent
		if configured, ok := h.config["managed_tools"].([]any); ok {
			managed.ToolPolicy = make(map[string]bool, len(configured))
			for _, value := range configured {
				if name, ok := value.(string); ok {
					managed.ToolPolicy[name] = true
				}
			}
		}
		if parent, ok := work.Task.Result["parent_span_id"].(string); ok && parent != "" {
			managed.ParentSpanID = &parent
		}
		managed.RegisterCallback = func(description string, timeout time.Duration) (string, error) {
			wait, err := runtime.RegisterWait(work, description, timeout)
			return wait.ID, err
		}
		overridePrompt := ""
		if work.Resume != nil {
			if work.Resume.SchemaVersion != 1 || work.Resume.ConfigDigest != configDigest || work.Event == nil {
				return taskruntime.Outcome{Status: taskruntime.Failed, Error: "Agent 配置或检查点已变更，无法安全恢复"}
			}
			managed.Checkpoint = json.RawMessage(work.Resume.State)
			managed.CallbackResult = json.RawMessage(work.Event.Payload)
		} else {
			rendered, err := h.preRenderSystemPrompt(ctx, work.Task.UserInput, nil)
			if err != nil {
				return taskruntime.Outcome{Status: taskruntime.Failed, Error: "参数渲染失败"}
			}
			if rendered != nil {
				if rendered.Status == "missing_params" || rendered.Status == "failed" {
					return taskruntime.Outcome{Status: taskruntime.Failed, Error: "任务缺少必要参数", Response: rendered.AskMessage}
				}
				overridePrompt = rendered.RenderedSystemPrompt
			}
		}
		cfg := h.BuildChatConfigWithSystemPrompt(nil, overridePrompt)
		cfg.SessionID = work.Task.SessionID
		cfg.CallAgentFn = h.BuildCallAgentFn(work.Task.SessionID)
		cfg.Managed = managed
		cfg.DisableStreaming = true
		result, err := chat.ExecuteChat(ctx, cfg, work.Task.UserInput)
		if err != nil {
			return taskruntime.Outcome{Status: taskruntime.OutcomeUnknown, Error: err.Error()}
		}
		if result.Wait != nil {
			return taskruntime.Outcome{Wait: &taskruntime.Suspension{Kind: result.Wait.Kind, Description: result.Wait.Description, Timeout: result.Wait.Timeout, Checkpoint: result.Wait.Checkpoint, ConfigDigest: configDigest, CallbackID: result.Wait.CallbackID, Action: result.Wait.Action, ChildAgentID: result.Wait.ChildAgentID, ChildMessage: result.Wait.ChildMessage}}
		}
		return taskruntime.Outcome{Status: taskruntime.Completed, Response: result.Response}
	}
}
