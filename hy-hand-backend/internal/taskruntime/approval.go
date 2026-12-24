package taskruntime

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func createApproval(tx *gorm.DB, task models.TaskExecution, wait models.CallbackWait, raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > 64<<10 {
		return errors.New("无效的审批内容")
	}
	var action map[string]any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(&action); err != nil || len(action) == 0 {
		return errors.New("审批内容必须为非空 JSON 对象")
	}
	canonical, err := json.Marshal(action)
	if err != nil {
		return err
	}
	approval := models.ApprovalRequest{ID: uuid.NewString(), TaskID: task.TaskID, CallbackID: wait.ID, Description: wait.Description, Action: models.JSONRaw(canonical), ActionDigest: digest(canonical), Decision: "pending", ExpiresAt: wait.DeadlineAt}
	if err = tx.Create(&approval).Error; err != nil {
		return err
	}
	return tx.Model(&models.ToolCall{}).Where("id = ?", wait.ToolCallID).Updates(map[string]any{"tool_name": "request_approval", "input": models.JSONB{"callback_id": wait.ID, "approval_id": approval.ID, "description": wait.Description, "deadline_at": wait.DeadlineAt, "action_digest": approval.ActionDigest, "action": action}}).Error
}

func (s *Service) ListApprovals() ([]models.ApprovalRequest, error) {
	var approvals []models.ApprovalRequest
	err := s.db.Order("created_at DESC, id").Limit(100).Find(&approvals).Error
	return approvals, err
}

type ApprovalDecision struct {
	Decision     string `json:"decision"`
	ActionDigest string `json:"action_digest"`
	Note         string `json:"note"`
}

func (s *Service) DecideApproval(id, userID string, input ApprovalDecision) (models.ApprovalRequest, error) {
	var approval models.ApprovalRequest
	if userID == "" || len(input.Note) > 2000 || (input.Decision != "approved" && input.Decision != "rejected") {
		return approval, ErrInvalidInput
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&approval, "id = ?", id).Error; err != nil {
			return err
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", approval.TaskID).Error; err != nil {
			return err
		}
		var wait models.CallbackWait
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ? AND kind = ?", approval.CallbackID, "approval").Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&approval, "id = ?", id).Error; err != nil {
			return err
		}
		if approval.ActionDigest != input.ActionDigest {
			return ErrConflict
		}
		if approval.Decision != "pending" {
			if approval.Decision == input.Decision && approval.DecidedBy == userID && approval.Note == input.Note {
				return nil
			}
			return ErrConflict
		}
		now := s.now().UTC()
		if wait.State != "waiting" || task.Status != WaitingCallback || task.CurrentCallbackID != wait.ID || !now.Before(wait.DeadlineAt) {
			return ErrExpired
		}
		payload, err := json.Marshal(map[string]any{"decision": input.Decision, "approval_id": approval.ID, "action_digest": approval.ActionDigest, "action": json.RawMessage(approval.Action), "note": input.Note})
		if err != nil {
			return err
		}
		approval.Decision, approval.DecidedBy, approval.Note, approval.DecidedAt = input.Decision, userID, input.Note, &now
		if err = tx.Model(&approval).Updates(map[string]any{"decision": approval.Decision, "decided_by": userID, "note": input.Note, "decided_at": now}).Error; err != nil {
			return err
		}
		event := models.CallbackEvent{ID: uuid.NewString(), CallbackID: wait.ID, EventID: "approval:" + approval.ID, Source: "approval:" + userID, PayloadHash: digest(payload), Payload: models.JSONRaw(payload), State: "applied", ReceivedAt: now, AppliedAt: &now}
		if err = tx.Create(&event).Error; err != nil {
			return err
		}
		return consumeEvent(tx, task, wait, &event, now)
	})
	return approval, err
}
