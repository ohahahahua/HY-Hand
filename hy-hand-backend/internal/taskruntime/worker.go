package taskruntime

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ExecuteFunc func(context.Context, *Work) Outcome

// RunWorker is hosted by the actual Agent container, using its existing LLM
// and MCP configuration. Only jobs for that Agent are eligible.
func (s *Service) RunWorker(ctx context.Context, agentID string, globalLimit int64, execute ExecuteFunc) {
	workerID := uuid.NewString()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			work, err := s.Claim(agentID, workerID, globalLimit)
			if err != nil {
				log.Printf("task runtime claim: %v", err)
				continue
			}
			if work == nil {
				continue
			}
			s.runAttempt(ctx, work, execute)
		}
	}
}

func (s *Service) runAttempt(ctx context.Context, work *Work, execute ExecuteFunc) {
	// Bound each attempt independently of the durable callback waiting period.
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if runCtx.Err() != nil {
		return
	}
	if err := s.markStarted(work); err != nil {
		log.Printf("task runtime start %s: %v", work.Task.TaskID, err)
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(LeaseDuration / 3)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if err := s.Renew(work); err != nil {
					log.Printf("task runtime lease: %v", err)
					cancel()
					return
				}
			}
		}
	}()
	outcome := func() (result Outcome) {
		defer func() {
			if recover() != nil {
				result = Outcome{Status: OutcomeUnknown, Error: "执行器异常，外部操作结果需要核查"}
			}
		}()
		return execute(runCtx, work)
	}()
	if runCtx.Err() != nil {
		outcome = Outcome{Status: OutcomeUnknown, Error: "执行中断，外部操作结果需要核查"}
	}
	// Stop and join the heartbeat after execution/commit; no long-lived waiter remains.
	if err := s.Finish(work, outcome); err != nil {
		log.Printf("task runtime finish %s: %v", work.Task.TaskID, err)
	}
	cancel()
	<-done
}

func (s *Service) markStarted(work *Work) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var job models.ExecutionJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "id = ?", work.Job.ID).Error; err != nil {
			return err
		}
		now := s.now().UTC()
		if job.Status != Running || job.LeaseEpoch != work.Job.LeaseEpoch || job.LeaseUntil == nil || !job.LeaseUntil.After(now) {
			return ErrConflict
		}
		write := tx.Model(&models.TaskAttempt{}).Where("id = ? AND status = ? AND execution_started_at IS NULL", work.Attempt.ID, Running).Update("execution_started_at", now)
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected != 1 {
			return ErrConflict
		}
		return nil
	})
}

// RunReaper is hosted by the control-plane API. It never replays work whose
// external effects may be unknown.
func (s *Service) RunReaper(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Sweep(); err != nil {
				log.Printf("task runtime reaper: %v", err)
			}
		}
	}
}

func (s *Service) Sweep() error {
	now := s.now().UTC()
	var leases []models.ExecutionJob
	if err := s.db.Where("status = ? AND lease_until <= ?", Running, now).Order("lease_until").Limit(100).Find(&leases).Error; err != nil {
		return err
	}
	for _, row := range leases {
		if err := s.expireLease(row.ID, now); err != nil {
			return err
		}
	}
	var callbacks []models.CallbackWait
	if err := s.db.Where("state = ? AND deadline_at <= ?", "waiting", now).Order("deadline_at").Limit(100).Find(&callbacks).Error; err != nil {
		return err
	}
	for _, row := range callbacks {
		if err := s.expireWait(row.ID, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) expireLease(id string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var job models.ExecutionJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "id = ?", id).Error; err != nil {
			return err
		}
		if job.Status != Running || job.LeaseUntil == nil || job.LeaseUntil.After(now) {
			return nil
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", job.TaskID).Error; err != nil {
			return err
		}
		message := "Worker 租约失效，外部操作结果需要核查"
		if task.Status == Running && task.ActiveAttemptID != "" {
			var attempt models.TaskAttempt
			if err := tx.First(&attempt, "id = ?", task.ActiveAttemptID).Error; err != nil {
				return err
			}
			if attempt.ExecutionStartedAt == nil {
				const interrupted = "Worker 在进入执行器前失联"
				if err := finishAttempt(tx, attempt.ID, "interrupted", interrupted, now); err != nil {
					return err
				}
				if job.AttemptCount < job.MaxAttempts {
					if err := tx.Model(&task).Updates(map[string]any{"status": Pending, "active_attempt_id": "", "state_version": task.StateVersion + 1}).Error; err != nil {
						return err
					}
					return tx.Model(&job).Updates(map[string]any{"status": Pending, "lease_until": nil, "available_at": now.Add(time.Duration(job.AttemptCount) * time.Second), "last_error": interrupted}).Error
				}
				if err := tx.Model(&task).Updates(map[string]any{"status": Failed, "error": interrupted, "end_time": now, "active_attempt_id": "", "state_version": task.StateVersion + 1}).Error; err != nil {
					return err
				}
				if task.ParentCallbackID != "" {
					if err := notifyParent(tx, task, Failed, "", interrupted, now); err != nil {
						return err
					}
				}
				return tx.Model(&job).Updates(map[string]any{"status": Failed, "lease_until": nil, "last_error": interrupted}).Error
			}
			if task.CurrentCallbackID != "" {
				if err := closeRegistration(tx, task.CurrentCallbackID, now); err != nil {
					return err
				}
			}
			if err := finishAttempt(tx, task.ActiveAttemptID, OutcomeUnknown, message, now); err != nil {
				return err
			}
			if err := tx.Model(&task).Updates(map[string]any{"status": OutcomeUnknown, "error": message, "active_attempt_id": "", "current_callback_id": "", "state_version": task.StateVersion + 1}).Error; err != nil {
				return err
			}
			if task.ParentCallbackID != "" {
				if err := notifyParent(tx, task, OutcomeUnknown, "", message, now); err != nil {
					return err
				}
			}
		}
		return tx.Model(&job).Updates(map[string]any{"status": OutcomeUnknown, "lease_until": nil, "last_error": message}).Error
	})
}

func (s *Service) expireWait(id string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var wait models.CallbackWait
		if err := tx.First(&wait, "id = ?", id).Error; err != nil {
			return err
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", wait.TaskID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ?", id).Error; err != nil {
			return err
		}
		if wait.State != "waiting" || wait.DeadlineAt.After(now) || task.Status != WaitingCallback || task.CurrentCallbackID != wait.ID {
			return nil
		}
		return finishWait(tx, task, wait, TimedOut, "expired", "回调等待超时", now)
	})
}

func finishWait(tx *gorm.DB, task models.TaskExecution, wait models.CallbackWait, status, waitStatus, message string, now time.Time) error {
	if err := tx.Model(&wait).Update("state", waitStatus).Error; err != nil {
		return err
	}
	if wait.Kind == "approval" {
		if err := tx.Model(&models.ApprovalRequest{}).Where("callback_id = ? AND decision = ?", wait.ID, "pending").Update("decision", waitStatus).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&models.ToolCall{}).Where("id = ?", wait.ToolCallID).Updates(map[string]any{"status": status, "error": message, "end_time": now, "duration": now.Sub(wait.CreatedAt).Milliseconds()}).Error; err != nil {
		return err
	}
	if err := tx.Model(&task).Updates(map[string]any{"status": status, "error": message, "end_time": now, "duration": now.Sub(task.StartTime).Milliseconds(), "wait_kind": "", "deadline_at": nil, "state_version": task.StateVersion + 1}).Error; err != nil {
		return err
	}
	if task.ParentCallbackID != "" {
		return notifyParent(tx, task, status, "", message, now)
	}
	return nil
}

func (s *Service) Cancel(taskID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Lock a queued job before the task, matching Claim's order.
		var job models.ExecutionJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "task_id = ? AND status = ?", taskID, Pending).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", taskID).Error; err != nil {
			return err
		}
		now := s.now().UTC()
		switch task.Status {
		case Pending:
			if job.ID == "" {
				return ErrConflict
			}
			if err := tx.Model(&job).Update("status", Cancelled).Error; err != nil {
				return err
			}
			if err := tx.Model(&task).Updates(map[string]any{"status": Cancelled, "end_time": now, "duration": now.Sub(task.StartTime).Milliseconds(), "state_version": task.StateVersion + 1}).Error; err != nil {
				return err
			}
			if task.ParentCallbackID != "" {
				return notifyParent(tx, task, Cancelled, "", "子任务已取消", now)
			}
			return nil
		case WaitingCallback:
			var wait models.CallbackWait
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ? AND state = ?", task.CurrentCallbackID, "waiting").Error; err != nil {
				return err
			}
			return finishWait(tx, task, wait, Cancelled, "cancelled", "任务已取消", now)
		case Cancelled:
			return nil
		default:
			return ErrConflict
		}
	})
}
