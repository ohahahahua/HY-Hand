package scheduling

import (
	"time"

	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/taskruntime"
)

func (s *Service) syncManagedRuns() error {
	var runs []models.AgentScheduleRun
	// Select changed runs so that long-lived waits do not starve later runs.
	if err := s.db.Table("agent_schedule_runs AS ar").Select("ar.*").
		Joins("JOIN task_executions AS t ON t.task_id = ar.task_id AND t.managed = true").
		Where("ar.finished_at IS NULL AND (ar.status <> t.status OR t.status IN ?)",
			[]string{taskruntime.Completed, taskruntime.Failed, taskruntime.Cancelled, taskruntime.TimedOut, taskruntime.OutcomeUnknown}).
		Order("ar.started_at, ar.id").Limit(100).Find(&runs).Error; err != nil {
		return err
	}
	for _, run := range runs {
		if err := s.syncManagedRun(run); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) syncManagedRun(run models.AgentScheduleRun) error {
	task, err := s.monitor.GetTaskExecution(run.TaskID)
	if err != nil {
		return err
	}
	updates := map[string]any{"status": task.Status}
	switch task.Status {
	case taskruntime.Completed, taskruntime.Failed, taskruntime.Cancelled, taskruntime.TimedOut, taskruntime.OutcomeUnknown:
		finished := time.Now().UTC()
		if task.EndTime != nil {
			finished = *task.EndTime
		}
		updates["finished_at"] = finished
		updates["error"] = task.Error
		if task.Status == taskruntime.Completed && len(run.RequiredTools) > 0 {
			if err := s.checkTaskTools(task.TaskID, run.RequiredTools); err != nil {
				updates["status"], updates["error"] = taskruntime.Failed, err.Error()
			}
		}
	}
	// A concurrent poll must not overwrite a newer projection or a final result.
	return s.db.Model(&models.AgentScheduleRun{}).Where("id = ? AND finished_at IS NULL AND EXISTS (SELECT 1 FROM task_executions WHERE task_id = ? AND state_version = ?)", run.ID, task.TaskID, task.StateVersion).Updates(updates).Error
}
