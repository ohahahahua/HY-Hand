package taskruntime

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// createChild dispatches a managed internal Agent durably in the parent's suspension transaction.
func createChild(tx *gorm.DB, parent models.TaskExecution, wait *models.CallbackWait, request Suspension, now time.Time) error {
	if parent.Depth >= 8 || strings.TrimSpace(request.ChildMessage) == "" || len(request.ChildMessage) > 12000 {
		return errors.New("无效的异步委派范围或深度")
	}
	var target models.Agent
	if err := tx.Select("id", "name", "status", "is_system").First(&target, "id = ?", request.ChildAgentID).Error; err != nil {
		return err
	}
	if target.IsSystem || target.Status != "running" || target.ID == parent.Result["agent_id"] {
		return errors.New("异步委派需要已上线的其他普通 Agent")
	}
	// Avoid a cycle in nested managed delegation, even if multiple Agents call one another.
	ancestor := parent
	for ancestor.ParentTaskID != "" {
		var next models.TaskExecution
		if err := tx.First(&next, "task_id = ?", ancestor.ParentTaskID).Error; err != nil {
			return err
		}
		ancestor = next
		if target.ID == ancestor.Result["agent_id"] {
			return errors.New("不允许循环异步委派")
		}
	}
	callID, spanID, childID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	root := parent.RootSpanID
	call := models.ToolCall{ID: callID, SpanID: spanID, ParentSpanID: &root, TaskID: parent.TaskID, ToolType: "a2a", ToolName: target.Name, AgentID: target.ID,
		Input: models.JSONB{"agent_id": target.ID, "message": request.ChildMessage, "mode": "managed_async", "callback_id": wait.ID, "child_task_id": childID}, Status: "accepted", StartTime: now}
	if err := tx.Create(&call).Error; err != nil {
		return err
	}
	if err := tx.Model(wait).Update("delegation_call_id", callID).Error; err != nil {
		return err
	}
	wait.DelegationCallID = callID
	child := models.TaskExecution{ID: childID, TaskID: childID, SessionID: parent.SessionID, ParentTaskID: parent.TaskID, ParentCallbackID: wait.ID, Depth: parent.Depth + 1, Managed: true,
		UserInput: request.ChildMessage, Status: Pending, StartTime: now, RootSpanID: uuid.NewString(), Result: models.JSONB{"trace_id": parent.Result["trace_id"], "agent_id": target.ID, "parent_span_id": spanID}, CreatedAt: now, UpdatedAt: now}
	if err := tx.Create(&child).Error; err != nil {
		return err
	}
	return tx.Create(&models.ExecutionJob{ID: uuid.NewString(), TaskID: childID, AgentID: target.ID, Kind: "execute", Status: Pending, AvailableAt: now, MaxAttempts: 3, DedupeKey: "child:" + wait.ID}).Error
}

// notifyParent records the genuine child outcome and schedules the waiting parent.
// It is called in the same transaction as the child's terminal transition.
func notifyParent(tx *gorm.DB, child models.TaskExecution, status, response, message string, now time.Time) error {
	var parent models.TaskExecution
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&parent, "task_id = ? AND managed = true", child.ParentTaskID).Error; err != nil {
		return err
	}
	var wait models.CallbackWait
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ? AND task_id = ? AND kind = ?", child.ParentCallbackID, parent.TaskID, "a2a_task").Error; err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"status": status, "response": response, "error": message, "child_task_id": child.TaskID})
	if err != nil {
		return err
	}
	if err = tx.Model(&models.ToolCall{}).Where("id = ?", wait.DelegationCallID).Updates(map[string]any{"status": status, "output": string(payload), "end_time": now, "duration": now.Sub(wait.CreatedAt).Milliseconds()}).Error; err != nil {
		return err
	}
	event := models.CallbackEvent{ID: uuid.NewString(), CallbackID: wait.ID, EventID: "child:" + child.TaskID, Source: "managed_agent", PayloadHash: digest(payload), Payload: models.JSONRaw(payload), State: "applied", ReceivedAt: now, AppliedAt: &now}
	if wait.State != "waiting" || parent.Status != WaitingCallback || parent.CurrentCallbackID != wait.ID || !now.Before(wait.DeadlineAt) {
		event.State, event.AppliedAt = "late", nil
		return tx.Create(&event).Error
	}
	if err = tx.Create(&event).Error; err != nil {
		return err
	}
	return consumeEvent(tx, parent, wait, &event, now)
}
