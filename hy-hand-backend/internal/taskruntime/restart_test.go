package taskruntime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestResumeAcrossWorkerProcesses(t *testing.T) {
	db := testDB(t)
	s := New(db)
	agent := testAgent(t, db)
	task := submit(t, s, agent, uuid.NewString())
	run := func(phase string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRuntimeProcessHelper$")
		cmd.Env = append(os.Environ(), "HY_RUNTIME_PROCESS_PHASE="+phase, "HY_RUNTIME_PROCESS_AGENT="+agent)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s worker: %v\n%s", phase, err, output)
		}
	}
	run("suspend")
	wait := snapshot(t, s, task.TaskID)
	if wait.Task.Status != WaitingCallback || len(wait.Attempts) != 1 || wait.Attempts[0].Status != SUSPENDED {
		t.Fatal("first process did not commit suspension")
	}
	if _, _, err := s.Receive(wait.Task.CurrentCallbackID, "", "admin:process", EventInput{EventID: "process-event", Data: json.RawMessage(`{"received":true}`)}); err != nil {
		t.Fatal(err)
	}
	run("resume")
	end := snapshot(t, s, task.TaskID)
	if end.Task.Status != Completed || len(end.Attempts) != 2 || end.Attempts[0].WorkerID == end.Attempts[1].WorkerID || end.Task.Result["trace_id"] != task.Result["trace_id"] {
		t.Fatalf("invalid process resume: %+v", end)
	}
}

func TestRuntimeProcessHelper(t *testing.T) {
	phase, agent := os.Getenv("HY_RUNTIME_PROCESS_PHASE"), os.Getenv("HY_RUNTIME_PROCESS_AGENT")
	if phase == "" || agent == "" {
		t.Skip("used by process restart test")
	}
	s := New(testDB(t))
	work := claim(t, s, agent)
	s.runAttempt(t.Context(), work, func(_ context.Context, w *Work) Outcome {
		if phase == "suspend" {
			return Outcome{Wait: &Suspension{Kind: "external_job", Description: "process boundary", Timeout: time.Minute, Checkpoint: json.RawMessage(`{"checkpoint":true}`), ConfigDigest: strings.Repeat("a", 64)}}
		}
		if w.Resume == nil || w.Event == nil || w.Event.EventID != "process-event" {
			return Outcome{Status: Failed, Error: "resume data missing"}
		}
		return Outcome{Response: "resumed in second process"}
	})
}
