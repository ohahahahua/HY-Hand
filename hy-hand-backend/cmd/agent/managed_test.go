package main

import (
	"context"
	"testing"

	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/taskruntime"
)

func TestManagedRunnerRejectsIncompatibleCheckpoint(t *testing.T) {
	runner := (&AgentMessageHandler{}).managedRunner(nil, "current-config")
	for _, test := range []struct {
		name    string
		version int
		digest  string
	}{
		{"schema changed", 2, "current-config"},
		{"configuration changed", 1, "previous-config"},
	} {
		t.Run(test.name, func(t *testing.T) {
			outcome := runner(context.Background(), &taskruntime.Work{
				Task:   models.TaskExecution{RootSpanID: "root", Result: models.JSONB{"trace_id": "trace"}},
				Resume: &models.TaskContinuation{SchemaVersion: test.version, ConfigDigest: test.digest},
				Event:  &models.CallbackEvent{},
			})
			if outcome.Status != taskruntime.Failed || outcome.Error != "Agent 配置或检查点已变更，无法安全恢复" {
				t.Fatalf("unexpected outcome: %+v", outcome)
			}
		})
	}
}
