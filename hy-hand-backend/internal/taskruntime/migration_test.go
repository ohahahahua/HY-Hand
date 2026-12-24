package taskruntime

import (
	"errors"
	"testing"
	"time"

	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/monitoring"
	"gorm.io/gorm"
)

func TestMigrationKeepsLegacyRunReadable(t *testing.T) {
	db := testDB(t)
	rollback := errors.New("discard legacy schema")
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, query := range []string{
			`CREATE SCHEMA legacy_runtime_fixture`,
			`SET LOCAL search_path TO legacy_runtime_fixture`,
			`CREATE TABLE task_executions (id varchar(100) PRIMARY KEY, task_id varchar(100) NOT NULL,
				session_id varchar(100), user_input text, status varchar(50) NOT NULL,
				start_time timestamptz NOT NULL, end_time timestamptz, duration bigint,
				root_span_id varchar(100), error text, result jsonb, created_at timestamptz)`,
			`INSERT INTO task_executions (id, task_id, session_id, status, result, start_time, end_time)
				VALUES ('legacy-row', 'legacy-task', 'legacy-session', 'completed', '{"response":"legacy result"}', now(), now())`,
		} {
			if err := tx.Exec(query).Error; err != nil {
				return err
			}
		}
		for range 2 {
			if err := tx.AutoMigrate(&models.Session{}, &models.TaskExecution{}, &models.ExecutionJob{}, &models.TaskAttempt{}, &models.TaskContinuation{}, &models.CallbackWait{}, &models.CallbackEvent{}, &models.ToolCall{}, &models.LLMCall{}, &models.AgentCall{}); err != nil {
				return err
			}
		}
		if err := tx.Create(&models.Session{ID: "legacy-session", AgentID: "legacy-agent", Status: "active", CreatedAt: time.Now()}).Error; err != nil {
			return err
		}
		legacy, err := monitoring.NewService(tx).GetTaskExecution("legacy-task")
		if err != nil {
			return err
		}
		if legacy.Managed || legacy.StateVersion != 0 || legacy.Status != Completed || legacy.Result["response"] != "legacy result" {
			t.Errorf("legacy task changed: %+v", legacy)
		}
		var count int64
		if err := tx.Model(&models.TaskExecution{}).Where("task_id = ?", "legacy-task").Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			t.Errorf("legacy task count = %d, want one", count)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("legacy migration: %v", err)
	}
}
