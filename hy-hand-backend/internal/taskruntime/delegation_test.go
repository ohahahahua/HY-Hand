package taskruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/chat"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/monitoring"
)

type scenarioModel struct {
	scriptedLLM
	next func([]llm.Message, []llm.Tool) (*llm.Response, error)
}

func (m scenarioModel) ChatWithTools(_ context.Context, msg []llm.Message, tools []llm.Tool, _ *llm.Options) (*llm.Response, error) {
	return m.next(msg, tools)
}
func toolReply(name, id, arguments string) (*llm.Response, error) {
	return &llm.Response{Message: llm.Message{Role: "assistant"}, ToolCalls: []llm.ToolCall{{ID: id, Name: name, Arguments: arguments}}}, nil
}
func finalReply(text string) (*llm.Response, error) {
	return &llm.Response{Message: llm.Message{Role: "assistant", Content: text}}, nil
}

func TestParentAndChildRecoverInOrder(t *testing.T) {
	db := testDB(t)
	s := New(db)
	mon := monitoring.NewService(db)
	parent, child, orders, review := testAgent(t, db), testAgent(t, db), testAgent(t, db), testAgent(t, db)
	task := submit(t, s, parent, uuid.NewString())
	counters := map[string]int{}
	fingerprint := strings.Repeat("e", 64)
	peers := []chat.CallableAgent{{ID: child, Name: "Export"}, {ID: orders, Name: "Orders"}, {ID: review, Name: "Review"}}
	delegate := func(target string) (*llm.Response, error) {
		outputs, _ := json.Marshal(map[string]any{"agent_id": target, "message": "process export data", "timeout_seconds": 60})
		return toolReply("call_agent_async", "delegate-"+target, string(outputs))
	}
	execute := func(agent string, next func([]llm.Message, []llm.Tool) (*llm.Response, error)) *Work {
		t.Helper()
		work := claim(t, s, agent)
		trace := work.Task.Result["trace_id"].(string)
		managed := &chat.ManagedExecution{TaskID: work.Task.TaskID, TraceID: trace, RootSpanID: work.Task.RootSpanID, CanDelegate: func(context.Context, string) error { return nil }}
		if agent == parent {
			managed.ToolPolicy = map[string]bool{"call_agent_async": true}
		}
		if work.Resume != nil {
			managed.Checkpoint = json.RawMessage(work.Resume.State)
			managed.CallbackResult = json.RawMessage(work.Event.Payload)
		}
		if parentSpan, ok := work.Task.Result["parent_span_id"].(string); ok {
			managed.ParentSpanID = &parentSpan
		}
		tools := []chat.MCPToolRef{}
		for _, name := range []string{"read_orders", "start_export", "get_export", "verify_report"} {
			tools = append(tools, chat.MCPToolRef{ServerID: "test", ServerURL: "https://example.invalid", ToolName: name, InputSchema: map[string]interface{}{"type": "object"}})
		}
		result, err := chat.ExecuteChat(context.Background(), &chat.ChatConfig{LLMClient: &scenarioModel{next: next}, SessionID: task.SessionID,
			AgentID: agent, Managed: managed, MonitoringService: mon, CallableAgents: peers, MCPTools: tools, CallMCPToolFn: func(_ context.Context, _ string, tool string, _ map[string]interface{}) (string, error) {
				counters[tool]++
				return `{"valid":9980,"invalid":20}`, nil
			}}, work.Task.UserInput)
		if err != nil {
			t.Fatal(err)
		}
		outcome := Outcome{Response: result.Response}
		if wait := result.Wait; wait != nil {
			outcome.Wait = &Suspension{Kind: wait.Kind, Description: wait.Description, Timeout: wait.Timeout, Checkpoint: wait.Checkpoint, ConfigDigest: fingerprint, ChildAgentID: wait.ChildAgentID, ChildMessage: wait.ChildMessage}
		}
		if err := s.Finish(work, outcome); err != nil {
			t.Fatal(err)
		}
		return work
	}
	stepWithTool := func(tool, text string) func([]llm.Message, []llm.Tool) (*llm.Response, error) {
		return func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
			if msg[len(msg)-1].Name == tool {
				return finalReply(text)
			}
			return toolReply(tool, tool+"-1", "{}")
		}
	}
	execute(parent, func(messages []llm.Message, tools []llm.Tool) (*llm.Response, error) {
		exposed := false
		for _, tool := range tools {
			if tool.Name == "wait_for_callback" || tool.Name == "call_agent" {
				return nil, fmt.Errorf("restricted tool advertised: %s", tool.Name)
			}
			if tool.Name == "call_agent_async" {
				exposed = true
			}
		}
		if !exposed {
			return nil, errors.New("missing async tool")
		}
		last := messages[len(messages)-1]
		if last.Name != "wait_for_callback" {
			return toolReply("wait_for_callback", "unavailable-wait", `{"description":"parent must delegate","timeout_seconds":60}`)
		}
		if !strings.Contains(last.Content, "本批工具均未执行") {
			return nil, errors.New("restricted wait was not rejected")
		}
		return delegate(orders)
	})
	execute(orders, stepWithTool("read_orders", "orders ready"))
	execute(parent, func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
		if !strings.Contains(msg[len(msg)-1].Content, "orders ready") {
			return nil, errors.New("order result missing")
		}
		return delegate(child)
	})
	export := execute(child, func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
		if msg[len(msg)-1].Name == "start_export" {
			return toolReply("wait_for_callback", "export-wait", `{"description":"wait for export","timeout_seconds":60}`)
		}
		return toolReply("start_export", "start-export", "{}")
	})
	exportTask := snapshot(t, s, export.Task.TaskID)
	graph, err := mon.GetTaskGraph(task.TaskID)
	if err != nil || graph.Activity.Status != WaitingCallback || graph.Activity.Waiting != 2 || graph.Tasks[0].Status != WaitingCallback || len(graph.Tasks) != 3 {
		t.Fatalf("waiting graph: %+v, %v", graph, err)
	}
	childState := map[string]string{}
	for _, row := range graph.Tasks {
		childState[row.TaskID] = row.Status
	}
	var delegation, waitNode bool
	for _, node := range graph.CallsByTask[task.TaskID] {
		if node.AgentID == child {
			delegation = node.Status == "accepted" && childState[export.Task.TaskID] == WaitingCallback
		}
	}
	for _, node := range graph.CallsByTask[export.Task.TaskID] {
		if node.ToolType == "callback" && node.Status == WaitingCallback {
			waitNode = true
		}
	}
	if !delegation || !waitNode {
		t.Fatal("graph should retain accepted delegation and show real child wait")
	}
	writeGraphEvidence(t, "waiting", graph, mon)
	parentBefore := snapshot(t, s, task.TaskID)
	if _, _, err = s.Receive(parentBefore.Task.CurrentCallbackID, "", "admin:test", EventInput{EventID: "fake-child", Data: json.RawMessage(`{}`)}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("forged child event: %v", err)
	}
	// Reopen the database connection to simulate a new coordinator and worker processes.
	db = testDB(t)
	s = New(db)
	mon = monitoring.NewService(db)
	input := EventInput{EventID: "export-finished", Data: json.RawMessage(`{"external_job_id":"TEST-EXPORT-001"}`)}
	if _, _, err = s.Receive(exportTask.Task.CurrentCallbackID, "", "admin:test", input); err != nil {
		t.Fatal(err)
	}
	if work, err := s.Claim(parent, "probe", 100); err != nil || work != nil {
		t.Fatalf("parent resumed before child completion: %v %v", work, err)
	}
	execute(child, func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
		last := msg[len(msg)-1]
		if last.Name == "get_export" {
			return finalReply("export verified: 9980/20")
		}
		if last.ToolCallID != "export-wait" || !strings.Contains(last.Content, "TEST-EXPORT-001") {
			return nil, fmt.Errorf("missing external result")
		}
		return toolReply("get_export", "get-export", "{}")
	})
	if snapshot(t, s, task.TaskID).Task.Status != Pending {
		t.Fatal("child event did not queue parent")
	}
	queuedGraph, err := mon.GetTaskGraph(task.TaskID)
	if err != nil || queuedGraph.Activity.Status != Pending {
		t.Fatalf("parent queue graph: %+v %v", queuedGraph, err)
	}
	writeGraphEvidence(t, "queued", queuedGraph, mon)
	execute(parent, func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
		if !strings.Contains(msg[len(msg)-1].Content, "9980/20") {
			return nil, errors.New("export result missing")
		}
		return delegate(review)
	})
	execute(review, stepWithTool("verify_report", "review passed"))
	execute(parent, func(msg []llm.Message, _ []llm.Tool) (*llm.Response, error) {
		if !strings.Contains(msg[len(msg)-1].Content, "review passed") {
			return nil, errors.New("review result missing")
		}
		return finalReply("report complete: 9980/20")
	})
	graph, err = mon.GetTaskGraph(task.TaskID)
	if err != nil || graph.Activity.Status != "idle" || len(graph.Tasks) != 4 || len(graph.Attempts) != 4 {
		t.Fatalf("final graph: %+v %v", graph, err)
	}
	a2a, mcp, callbacks := 0, 0, 0
	for _, row := range graph.Tasks {
		if row.Status != Completed || row.Result["trace_id"] != task.Result["trace_id"] || row.SessionID != task.SessionID {
			t.Fatal("task graph identity or status changed")
		}
		for _, call := range graph.CallsByTask[row.TaskID] {
			if call.Status != Completed {
				t.Fatalf("non-final node %s %s", call.ToolName, call.Status)
			}
			switch call.ToolType {
			case "a2a":
				a2a++
			case "mcp":
				mcp++
			case "callback":
				callbacks++
			}
		}
	}
	if a2a != 3 || mcp != 4 || callbacks != 4 || len(counters) != 4 {
		t.Fatalf("unexpected execution counts: %d %d %d %v", a2a, mcp, callbacks, counters)
	}
	for _, count := range counters {
		if count != 1 {
			t.Fatal("business tool replayed")
		}
	}
	end := snapshot(t, s, task.TaskID)
	if end.Task.Result["response"] != "report complete: 9980/20" {
		t.Fatal("invalid report")
	}
	var session models.Session
	if err := db.First(&session, "id = ?", task.SessionID).Error; err != nil || !strings.Contains(string(session.Messages), "report complete") {
		t.Fatalf("parent conversation overwritten: %v", err)
	}
	t.Logf("session=%s task=%s trace=%s A2A=%d MCP=%d callbacks=%d", task.SessionID, task.TaskID, task.Result["trace_id"], a2a, mcp, callbacks)
	writeGraphEvidence(t, "completed", graph, mon)
}

func writeGraphEvidence(t *testing.T, phase string, graph *monitoring.SessionGraph, mon *monitoring.Service) {
	t.Helper()
	directory := os.Getenv("HY_RUNTIME_EVIDENCE_DIR")
	if directory == "" {
		return
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	calls := map[string][]models.LLMCall{}
	for _, task := range graph.Tasks {
		rows, err := mon.GetLLMCalls(task.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		calls[task.TaskID] = rows
	}
	raw, err := json.Marshal(map[string]any{"graph": graph, "llm_calls": calls})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, phase+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalDecisionCannotBeForged(t *testing.T) {
	db := testDB(t)
	s := New(db)
	agent := testAgent(t, db)
	task := submit(t, s, agent, uuid.NewString())
	work := claim(t, s, agent)
	wait := &Suspension{Kind: "approval", Description: "Draft purchase", Timeout: time.Minute, Checkpoint: json.RawMessage(`{"state":1}`), ConfigDigest: strings.Repeat("f", 64), Action: json.RawMessage(`{"quantity":250,"amount_minor":500000}`)}
	if err := s.Finish(work, Outcome{Wait: wait}); err != nil {
		t.Fatal(err)
	}
	state := snapshot(t, s, task.TaskID)
	approval := state.Approvals[0]
	if _, err := s.IssueToken(approval.CallbackID); !errors.Is(err, ErrConflict) {
		t.Fatal("approval issued generic callback token")
	}
	if _, _, err := s.Receive(approval.CallbackID, "", "admin:test", EventInput{EventID: "fake", Data: json.RawMessage(`{"decision":"approved"}`)}); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("approval accepted generic event")
	}
	if _, err := s.DecideApproval(approval.ID, "approver", ApprovalDecision{Decision: "approved", ActionDigest: "tampered"}); !errors.Is(err, ErrConflict) {
		t.Fatal("approval accepted different action")
	}
	decision := ApprovalDecision{Decision: "rejected", ActionDigest: approval.ActionDigest, Note: "revise"}
	for i := 0; i < 2; i++ {
		if _, err := s.DecideApproval(approval.ID, "approver", decision); err != nil {
			t.Fatal(err)
		}
	}
	resume := claim(t, s, agent)
	if !strings.Contains(string(resume.Event.Payload), "rejected") || len(snapshot(t, s, task.TaskID).Events) != 1 {
		t.Fatal("approval did not resume exactly once")
	}
	if err := s.Finish(resume, Outcome{Response: "rejected"}); err != nil {
		t.Fatal(err)
	}
}
