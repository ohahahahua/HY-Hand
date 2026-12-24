package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/taskruntime"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestExternalCallbackHTTPAndGraph(t *testing.T) {
	dsn := os.Getenv("HY_RUNTIME_TEST_DSN")
	if dsn == "" {
		t.Skip("HY_RUNTIME_TEST_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	t.Cleanup(func() { _ = pool.Close() })
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != "runtime_test" {
		t.Fatal("test requires its disposable runtime_test database")
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76231002)").Error; err != nil {
			return err
		}
		return tx.AutoMigrate(&models.Agent{}, &models.Session{}, &models.TaskExecution{}, &models.ExecutionJob{}, &models.TaskAttempt{}, &models.TaskContinuation{}, &models.CallbackWait{}, &models.CallbackEvent{}, &models.ToolCall{}, &models.AgentCall{})
	}); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if err = db.Create(&models.Agent{ID: id, Name: "HTTP callback sandbox", Status: "running", Config: models.JSONB{}}).Error; err != nil {
		t.Fatal(err)
	}
	runtime := taskruntime.New(db)
	task, err := runtime.Submit(taskruntime.Submission{AgentID: id, Message: "Await HTTP response", OwnerID: "test"})
	if err != nil {
		t.Fatal(err)
	}
	work, err := runtime.Claim(id, "http-test", 100)
	if err != nil || work == nil {
		t.Fatalf("claim: %v %v", work, err)
	}
	if err = runtime.Finish(work, taskruntime.Outcome{Wait: &taskruntime.Suspension{Kind: "external_job", Description: "wait", Timeout: time.Minute, Checkpoint: json.RawMessage(`{"checkpoint":true}`), ConfigDigest: strings.Repeat("a", 64)}}); err != nil {
		t.Fatal(err)
	}
	state, err := monitoring.NewService(db).GetTaskExecution(task.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	token, err := runtime.IssueToken(state.CurrentCallbackID)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler := NewTaskRuntimeHandler(runtime, nil)
	router.POST("/api/callbacks/:callback_id/events", handler.ExternalEvent)
	router.GET("/api/monitoring/tasks/:task_id/graph", NewMonitoringHandler(monitoring.NewService(db)).GetTaskGraph)
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("X-Callback-Token", token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	path := "/api/callbacks/" + state.CurrentCallbackID + "/events"
	for _, sample := range []struct {
		token, body string
		status      int
		duplicate   bool
	}{
		{"", `{"event_id":"e1","data":{"total":7}}`, http.StatusUnauthorized, false},
		{"invalid", `{"event_id":"e1","data":{"total":7}}`, http.StatusUnauthorized, false},
		{token, `{"event_id":"e1","data":{"total":7}}`, http.StatusAccepted, false},
		{token, `{"event_id":"e1","data":{"total":7}}`, http.StatusAccepted, true},
		{token, `{"event_id":"e1","data":{"total":8}}`, http.StatusConflict, false},
	} {
		res := request(http.MethodPost, path, sample.token, sample.body)
		if res.Code != sample.status {
			t.Fatalf("status %d, want %d: %s", res.Code, sample.status, res.Body)
		}
		if sample.status == http.StatusAccepted && strings.Contains(res.Body.String(), `"duplicate":true`) != sample.duplicate {
			t.Fatal("duplicate response mismatch")
		}
		if strings.Contains(res.Body.String(), token) {
			t.Fatal("callback token was disclosed")
		}
	}
	graph := request(http.MethodGet, "/api/monitoring/tasks/"+task.TaskID+"/graph", "", "")
	var dto monitoring.SessionGraph
	if graph.Code != http.StatusOK || json.Unmarshal(graph.Body.Bytes(), &dto) != nil || dto.Activity.Status != taskruntime.Pending || len(dto.Tasks) != 1 || len(dto.CallsByTask[task.TaskID]) != 1 || dto.CallsByTask[task.TaskID][0].Status != taskruntime.Completed {
		t.Fatalf("HTTP graph lost resume state: %d %s", graph.Code, graph.Body)
	}
}
