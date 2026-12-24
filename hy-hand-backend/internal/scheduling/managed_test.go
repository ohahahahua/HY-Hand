package scheduling

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/taskruntime"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestManagedScheduleWaitsForTaskAndValidatesTools(t *testing.T) {
	dsn := os.Getenv("HY_RUNTIME_TEST_DSN")
	if dsn == "" {
		t.Skip("HY_RUNTIME_TEST_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err = db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != "runtime_test" {
		t.Fatal("test requires its disposable runtime_test database")
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76231002)").Error; err != nil {
			return err
		}
		return tx.AutoMigrate(&models.Agent{}, &models.Session{}, &models.TaskExecution{}, &models.ExecutionJob{}, &models.TaskAttempt{}, &models.TaskContinuation{}, &models.CallbackWait{}, &models.CallbackEvent{}, &models.ApprovalRequest{}, &models.ToolCall{}, &models.AgentCall{}, &models.AgentSchedule{}, &models.AgentScheduleRun{})
	}); err != nil {
		t.Fatal(err)
	}
	raw, _ := db.DB()
	t.Cleanup(func() { _ = raw.Close() })
	id := uuid.NewString()
	if err = db.Create(&models.Agent{ID: id, Name: "Scheduled sandbox", Status: "running", Config: models.JSONB{}}).Error; err != nil {
		t.Fatal(err)
	}
	mon := monitoring.NewService(db)
	runtime := taskruntime.New(db)
	scheduler := New(db, mon, nil)
	for _, includeTool := range []bool{true, false} {
		row, err := scheduler.Save("", Config{Name: "Run sandbox", AgentID: id, Cron: "* * * * *", Timezone: "Asia/Shanghai", Message: "Wait for test result", Async: true, RequiredTools: []string{"get_result"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = scheduler.SetEnabled(row.ID, false) })
		due := time.Now().UTC().Add(-time.Minute)
		makeDue := func() {
			t.Helper()
			if err := db.Model(&row).Updates(map[string]any{"next_run_at": due, "enabled": true}).Error; err != nil {
				t.Fatal(err)
			}
		}
		makeDue()
		var wg sync.WaitGroup
		results := make(chan models.AgentScheduleRun, 4)
		errs := make(chan error, 4)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, run, err := scheduler.claim()
				if err != nil {
					errs <- err
				}
				if run.ID != "" {
					results <- run
				}
			}()
		}
		wg.Wait()
		close(results)
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		var run models.AgentScheduleRun
		for got := range results {
			if run.ID != "" {
				t.Fatal("duplicate schedule claim")
			}
			run = got
		}
		if run.TaskID == "" || run.SessionID == "" || run.Status != taskruntime.Pending || run.ScheduleID != row.ID {
			t.Fatalf("bad scheduled run: %+v", run)
		}
		work, err := runtime.Claim(id, "schedule-worker", 1000)
		if err != nil || work == nil {
			t.Fatalf("claim: %v %v", work, err)
		}
		wait := &taskruntime.Suspension{Kind: "external_job", Description: "wait", Timeout: time.Minute, Checkpoint: json.RawMessage(`{"phase":"wait"}`), ConfigDigest: strings.Repeat("a", 64)}
		if err = runtime.Finish(work, taskruntime.Outcome{Wait: wait}); err != nil {
			t.Fatal(err)
		}
		if err = scheduler.syncManagedRuns(); err != nil {
			t.Fatal(err)
		}
		history, err := scheduler.Runs(row.ID)
		if err != nil || len(history) != 1 || history[0].Status != taskruntime.WaitingCallback || history[0].FinishedAt != nil {
			t.Fatalf("waiting history: %+v %v", history, err)
		}
		makeDue()
		if _, duplicate, err := scheduler.claim(); err != nil || duplicate.ID != "" {
			t.Fatalf("overlapping run: %+v %v", duplicate, err)
		}
		if _, err = scheduler.SetEnabled(row.ID, false); err != nil {
			t.Fatal(err)
		}
		state, err := runtime.Snapshot(run.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = runtime.Receive(state.Task.CurrentCallbackID, "", "admin:test", taskruntime.EventInput{EventID: "finished", Data: json.RawMessage(`{"total":7}`)}); err != nil {
			t.Fatal(err)
		}
		resume, err := runtime.Claim(id, "replacement-worker", 1000)
		if err != nil || resume == nil || resume.Task.TaskID != run.TaskID {
			t.Fatalf("bad resume: %v %v", resume, err)
		}
		if includeTool {
			traceCtx, trace := monitoring.NewTraceContext(t.Context())
			trace.SpanID = resume.Task.RootSpanID
			childCtx, _ := monitoring.CreateChildSpan(traceCtx)
			call, err := mon.StartToolCall(childCtx, run.TaskID, "mcp", "get_result", "https://example.invalid", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = mon.EndToolCall(call.ID, "completed", `{"total":7}`, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err = runtime.Finish(resume, taskruntime.Outcome{Response: "done"}); err != nil {
			t.Fatal(err)
		}
		if err = scheduler.syncManagedRuns(); err != nil {
			t.Fatal(err)
		}
		history, err = scheduler.Runs(row.ID)
		if err != nil || len(history) != 1 || history[0].FinishedAt == nil {
			t.Fatalf("no final history %+v %v", history, err)
		}
		if includeTool && history[0].Status != taskruntime.Completed {
			t.Fatalf("expected completed: %+v", history)
		}
		if !includeTool && (history[0].Status != taskruntime.Failed || !strings.Contains(history[0].Error, "get_result")) {
			t.Fatalf("missing-tool check did not fail: %+v", history)
		}
		t.Logf("schedule=%s task=%s session=%s status=%s", row.ID, run.TaskID, run.SessionID, history[0].Status)
	}
}
