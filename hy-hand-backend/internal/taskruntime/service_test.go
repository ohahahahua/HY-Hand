package taskruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/chat"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("HY_RUNTIME_TEST_DSN")
	if dsn == "" {
		t.Skip("HY_RUNTIME_TEST_DSN not set (use a disposable PostgreSQL test database)")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(24)
	sqlDB.SetMaxIdleConns(8)
	var name string
	if err = db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != "runtime_test" {
		t.Fatal("test requires its disposable runtime_test database")
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76231002)").Error; err != nil {
			return err
		}
		return tx.AutoMigrate(&models.Agent{}, &models.Session{}, &models.TaskExecution{}, &models.ExecutionJob{}, &models.TaskAttempt{}, &models.TaskContinuation{}, &models.CallbackWait{}, &models.CallbackEvent{}, &models.ToolCall{}, &models.AgentCall{}, &models.LLMCall{}, &models.ApprovalRequest{})
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func testAgent(t *testing.T, db *gorm.DB) string {
	t.Helper()
	id := uuid.NewString()
	if err := db.Create(&models.Agent{ID: id, Name: "Runtime test", Status: "running", Config: models.JSONB{}}).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func submit(t *testing.T, s *Service, agent, key string) models.TaskExecution {
	t.Helper()
	task, err := s.Submit(Submission{AgentID: agent, Message: "run callback test", OwnerID: "test-owner", IdempotencyKey: key})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func claim(t *testing.T, s *Service, agent string) *Work {
	t.Helper()
	work, err := s.Claim(agent, uuid.NewString(), 100)
	if err != nil || work == nil {
		t.Fatalf("claim: %v %v", work, err)
	}
	return work
}

func snapshot(t *testing.T, s *Service, id string) Snapshot {
	t.Helper()
	out, err := s.Snapshot(id)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type scriptedLLM struct{ calls, businessReads int }

func (f *scriptedLLM) GetProvider() string                         { return "runtime_test" }
func (f *scriptedLLM) GetModels(context.Context) ([]string, error) { return []string{"test"}, nil }
func (f *scriptedLLM) SupportsTools() bool                         { return true }
func (f *scriptedLLM) Chat(context.Context, []llm.Message, *llm.Options) (*llm.Response, error) {
	return nil, errors.New("unexpected plain chat")
}
func (f *scriptedLLM) StreamChat(context.Context, []llm.Message, *llm.Options) (<-chan *llm.Response, error) {
	return nil, errors.New("unexpected stream")
}
func (f *scriptedLLM) ChatWithTools(_ context.Context, messages []llm.Message, tools []llm.Tool, _ *llm.Options) (*llm.Response, error) {
	f.calls++
	switch f.calls {
	case 1:
		return &llm.Response{Message: llm.Message{Role: "assistant"}, ToolCalls: []llm.ToolCall{{ID: "read-1", Name: "read_value", Arguments: "{}"}}}, nil
	case 2:
		if len(tools) == 0 || messages[len(messages)-1].ToolCallID != "read-1" {
			return nil, fmt.Errorf("missing first tool result")
		}
		return &llm.Response{Message: llm.Message{Role: "assistant"}, ToolCalls: []llm.ToolCall{{ID: "wait-1", Name: "wait_for_callback", Arguments: `{"description":"wait for export","timeout_seconds":60}`, ThoughtSignature: []byte("signature")}}}, nil
	case 3:
		last := messages[len(messages)-1]
		prior := messages[len(messages)-2]
		var payload map[string]int
		start := strings.Index(last.Content, "{")
		if start < 0 || json.Unmarshal([]byte(last.Content[start:]), &payload) != nil || payload["total"] != 7 || last.Role != "tool" || last.ToolCallID != "wait-1" || len(prior.ToolCalls) != 1 || string(prior.ToolCalls[0].ThoughtSignature) != "signature" {
			return nil, fmt.Errorf("missing recovered callback checkpoint: %+v", last)
		}
		return &llm.Response{Message: llm.Message{Role: "assistant", Content: "total is 7"}, TokenUsage: llm.TokenUsage{TotalTokens: 10}}, nil
	default:
		return nil, errors.New("unexpected repeated model call")
	}
}

func TestDurableCallbackRoundTrip(t *testing.T) {
	db := testDB(t)
	s := New(db)
	agent := testAgent(t, db)
	key := uuid.NewString()
	task := submit(t, s, agent, key)
	if repeated := submit(t, s, agent, key); repeated.TaskID != task.TaskID {
		t.Fatal("duplicate submission created another task")
	}
	first := claim(t, s, agent)
	f := &scriptedLLM{}
	fingerprint := strings.Repeat("a", 64)
	execute := func(work *Work) (*chat.ChatResult, error) {
		cfg := &chat.ChatConfig{LLMClient: f, Logger: logger.NewLogger("error"), AgentID: agent, SessionID: work.Task.SessionID, MonitoringService: monitoring.NewService(db),
			MCPTools: []chat.MCPToolRef{{ServerID: "simulated", ServerURL: "https://example.invalid", ToolName: "read_value", Description: "read", InputSchema: map[string]interface{}{"type": "object"}}},
			CallMCPToolFn: func(context.Context, string, string, map[string]interface{}) (string, error) {
				f.businessReads++
				return `{"value":3}`, nil
			},
			Managed: &chat.ManagedExecution{TaskID: work.Task.TaskID, TraceID: work.Task.Result["trace_id"].(string), RootSpanID: work.Task.RootSpanID}}
		if work.Resume != nil {
			cfg.Managed.Checkpoint = json.RawMessage(work.Resume.State)
			cfg.Managed.CallbackResult = json.RawMessage(work.Event.Payload)
		}
		return chat.ExecuteChat(context.Background(), cfg, work.Task.UserInput)
	}
	result, err := execute(first)
	if err != nil || result.Wait == nil {
		t.Fatalf("first execution: %v", err)
	}
	if err = s.Finish(first, Outcome{Wait: &Suspension{Kind: "external_job", Description: result.Wait.Description, Timeout: result.Wait.Timeout, Checkpoint: result.Wait.Checkpoint, ConfigDigest: fingerprint}}); err != nil {
		t.Fatal(err)
	}
	state := snapshot(t, s, task.TaskID)
	if state.Task.Status != WaitingCallback || len(state.Attempts) != 1 || state.Attempts[0].Status != SUSPENDED || len(state.Callbacks) != 1 {
		t.Fatalf("unexpected suspended state: %+v", state)
	}
	if f.calls != 2 || f.businessReads != 1 {
		t.Fatal("unexpected execution before callback")
	}
	// A new service instance uses only PostgreSQL state; another task on the same Agent can run while waiting.
	s = New(db)
	other := submit(t, s, agent, uuid.NewString())
	otherWork := claim(t, s, agent)
	if otherWork.Task.TaskID != other.TaskID {
		t.Fatal("waiting task occupied agent slot")
	}
	if err = s.Finish(otherWork, Outcome{Response: "other completed"}); err != nil {
		t.Fatal(err)
	}
	callback := state.Callbacks[0].ID
	token, err := s.IssueToken(callback)
	if err != nil {
		t.Fatal(err)
	}
	input := EventInput{EventID: "event-1", Data: json.RawMessage(`{"total":7}`)}
	if _, _, err = s.Receive(callback, "wrong", "", input); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unexpected authorization result: %v", err)
	}
	var accepted, duplicates, failures atomic.Int64
	var group sync.WaitGroup
	for i := 0; i < 10; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, duplicate, err := s.Receive(callback, token, "", input)
			if err != nil {
				failures.Add(1)
			} else if duplicate {
				duplicates.Add(1)
			} else {
				accepted.Add(1)
			}
		}()
	}
	group.Wait()
	if accepted.Load() != 1 || duplicates.Load() != 9 || failures.Load() != 0 {
		t.Fatalf("event counts: %d %d %d", accepted.Load(), duplicates.Load(), failures.Load())
	}
	if _, _, err = s.Receive(callback, token, "", EventInput{EventID: "event-1", Data: json.RawMessage(`{"total":8}`)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflicting event: %v", err)
	}
	second := claim(t, s, agent)
	if second.Task.TaskID != task.TaskID || second.Attempt.ID == first.Attempt.ID || second.Resume == nil {
		t.Fatal("wrong resumed identity")
	}
	result, err = execute(second)
	if err != nil || result.Response != "total is 7" || result.Wait != nil {
		t.Fatalf("resume: %+v %v", result, err)
	}
	if err = s.Finish(second, Outcome{Response: result.Response}); err != nil {
		t.Fatal(err)
	}
	state = snapshot(t, s, task.TaskID)
	if state.Task.Status != Completed || len(state.Attempts) != 2 || len(state.Events) != 1 || state.Task.RootSpanID != task.RootSpanID || state.Task.Result["trace_id"] != task.Result["trace_id"] {
		t.Fatalf("unexpected final state: %+v", state)
	}
	if f.calls != 3 || f.businessReads != 1 {
		t.Fatal("callback repeated business tool")
	}
	var total int64
	if err = db.Model(&models.ExecutionJob{}).Where("task_id = ? AND kind = ?", task.TaskID, "resume").Count(&total).Error; err != nil || total != 1 {
		t.Fatalf("resume jobs: %d %v", total, err)
	}
	calls, err := monitoring.NewService(db).GetToolCalls(task.TaskID)
	if err != nil || len(calls) != 2 || calls[1].Status != Completed || calls[1].ToolType != "callback" {
		t.Fatalf("trace calls: %+v %v", calls, err)
	}
}

func TestTimeoutCancellationAndLeaseFencing(t *testing.T) {
	db := testDB(t)
	s := New(db)
	agent := testAgent(t, db)
	now := time.Now().UTC()
	s.now = func() time.Time { return now }
	park := func() (models.TaskExecution, string) {
		task := submit(t, s, agent, uuid.NewString())
		work := claim(t, s, agent)
		if err := s.Finish(work, Outcome{Wait: &Suspension{Kind: "external_job", Description: "await", Timeout: time.Second, Checkpoint: json.RawMessage(`{"state":1}`), ConfigDigest: strings.Repeat("a", 64)}}); err != nil {
			t.Fatal(err)
		}
		return task, snapshot(t, s, task.TaskID).Callbacks[0].ID
	}
	task, callback := park()
	now = now.Add(2 * time.Second)
	if err := s.Sweep(); err != nil {
		t.Fatal(err)
	}
	if snapshot(t, s, task.TaskID).Task.Status != TimedOut {
		t.Fatal("expired task not terminated")
	}
	if _, _, err := s.Receive(callback, "", "test-admin", EventInput{EventID: "late", Data: json.RawMessage(`{}`)}); !errors.Is(err, ErrExpired) {
		t.Fatalf("late event: %v", err)
	}
	task, callback = park()
	if err := s.Cancel(task.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Receive(callback, "", "test-admin", EventInput{EventID: "cancelled", Data: json.RawMessage(`{}`)}); !errors.Is(err, ErrExpired) {
		t.Fatalf("cancelled event: %v", err)
	}
	if snapshot(t, s, task.TaskID).Task.Status != Cancelled {
		t.Fatal("cancelled task revived")
	}
	staleTask := submit(t, s, agent, uuid.NewString())
	stale := claim(t, s, agent)
	if err := s.markStarted(stale); err != nil {
		t.Fatal(err)
	}
	now = now.Add(LeaseDuration + time.Second)
	if err := s.Sweep(); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(stale, Outcome{Response: "stale"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale finish: %v", err)
	}
	if snapshot(t, s, staleTask.TaskID).Task.Status != OutcomeUnknown {
		t.Fatal("uncertain external effect lost")
	}

	safeTask := submit(t, s, agent, uuid.NewString())
	unstarted := claim(t, s, agent)
	now = now.Add(LeaseDuration + 2*time.Second)
	if err := s.Sweep(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	recovered := claim(t, s, agent)
	if recovered.Task.TaskID != safeTask.TaskID || recovered.Job.LeaseEpoch <= unstarted.Job.LeaseEpoch {
		t.Fatal("unstarted work was not safely reclaimed")
	}
	if err := s.markStarted(unstarted); !errors.Is(err, ErrConflict) {
		t.Fatalf("old worker started after reclaim: %v", err)
	}
	if err := s.Finish(recovered, Outcome{Response: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestEarlyCallbackBeforeCheckpoint(t *testing.T) {
	db := testDB(t)
	s := New(db)
	agent := testAgent(t, db)
	task := submit(t, s, agent, uuid.NewString())
	work := claim(t, s, agent)
	wait, err := s.RegisterWait(work, "external report", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot(t, s, task.TaskID).Task.Status != Running {
		t.Fatal("registration paused execution prematurely")
	}
	token, err := s.IssueToken(wait.ID)
	if err != nil {
		t.Fatal(err)
	}
	event, _, err := s.Receive(wait.ID, token, "", EventInput{EventID: "early", Data: json.RawMessage(`{"ok":true}`)})
	if err != nil || event.State != "received" {
		t.Fatalf("early event %v %v", event, err)
	}
	if snapshot(t, s, task.TaskID).Task.Status != Running {
		t.Fatal("early event resumed running task")
	}
	s = New(db)
	if err = s.Finish(work, Outcome{Wait: &Suspension{Kind: "external_job", CallbackID: wait.ID, Checkpoint: json.RawMessage(`{"state":1}`), ConfigDigest: strings.Repeat("d", 64)}}); err != nil {
		t.Fatal(err)
	}
	state := snapshot(t, s, task.TaskID)
	if state.Task.Status != Pending || len(state.Events) != 1 || state.Events[0].State != "applied" {
		t.Fatalf("early event not applied: %+v", state)
	}
	resumed := claim(t, s, agent)
	if resumed.Task.TaskID != task.TaskID || resumed.Event.ID != event.ID {
		t.Fatal("unexpected recovery identity")
	}
	if err = s.Finish(resumed, Outcome{Response: "done"}); err != nil {
		t.Fatal(err)
	}
	if snapshot(t, s, task.TaskID).Task.Status != Completed {
		t.Fatal("early callback did not complete")
	}
}
