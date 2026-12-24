package taskruntime

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
)

func TestWaitingCapacityAndCallbackBurst(t *testing.T) {
	if os.Getenv("HY_RUNTIME_LOAD_TEST") != "1" {
		t.Skip("Set HY_RUNTIME_LOAD_TEST=1 to run the isolated load trial")
	}
	db := testDB(t)
	s := New(db)
	first, second := testAgent(t, db), testAgent(t, db)
	type data struct {
		task     models.TaskExecution
		callback string
	}
	waits := make([]data, 0, 1000)
	for i := 0; i < 1000; i++ {
		task := submit(t, s, first, uuid.NewString())
		work := claim(t, s, first)
		if err := s.Finish(work, Outcome{Wait: &Suspension{Kind: "external_job", Description: "load wait", Timeout: time.Hour, Checkpoint: json.RawMessage(`{"v":1}`), ConfigDigest: strings.Repeat("a", 64)}}); err != nil {
			t.Fatal(err)
		}
		var wait models.CallbackWait
		if err := db.First(&wait, "task_id = ?", task.TaskID).Error; err != nil {
			t.Fatal(err)
		}
		waits = append(waits, data{task, wait.ID})
	}
	var group sync.WaitGroup
	fail := make(chan error, 202)
	for _, agent := range []string{first, second} {
		group.Add(1)
		tasks := map[string]bool{}
		for i := 0; i < 50; i++ {
			tasks[submit(t, s, agent, uuid.NewString()).TaskID] = true
		}
		go func() {
			defer group.Done()
			for i := 0; i < 50; i++ {
				work, err := s.Claim(agent, "load-worker", 2)
				if err != nil || work == nil {
					fail <- fmt.Errorf("claim: %v %v", work, err)
					return
				}
				if !tasks[work.Task.TaskID] {
					fail <- fmt.Errorf("duplicate/unexpected task %s", work.Task.TaskID)
					return
				}
				delete(tasks, work.Task.TaskID)
				if err = s.Finish(work, Outcome{Response: "ok"}); err != nil {
					fail <- err
					return
				}
			}
		}()
	}
	group.Wait()
	latencies := make([]time.Duration, 200)
	for i := range latencies {
		group.Add(1)
		go func() {
			defer group.Done()
			start := time.Now()
			_, _, err := s.Receive(waits[i/2].callback, "", "admin:load", EventInput{EventID: "burst", Data: json.RawMessage(`{"received":true}`)})
			latencies[i] = time.Since(start)
			if err != nil {
				fail <- err
			}
		}()
	}
	group.Wait()
	close(fail)
	for err := range fail {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		work := claim(t, s, first)
		if work.Resume == nil || seen[work.Task.TaskID] {
			t.Fatal("resume missing or repeated")
		}
		seen[work.Task.TaskID] = true
		if err := s.Finish(work, Outcome{Response: "resumed"}); err != nil {
			t.Fatal(err)
		}
	}
	for i, wait := range waits {
		if seen[wait.task.TaskID] != (i < 100) {
			t.Fatal("wrong task resumed")
		}
	}
	var waiting int64
	if err := db.Model(&models.CallbackWait{}).Joins("JOIN execution_jobs j ON j.task_id = callback_waits.task_id AND j.kind = 'execute'").Where("j.agent_id = ? AND callback_waits.state = ?", first, "waiting").Count(&waiting).Error; err != nil || waiting != 900 {
		t.Fatalf("remaining waits %d %v", waiting, err)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	t.Logf("1000 waits; 100 ordinary tasks across two workers; 200 requests -> 100 unique resumes; callback p50=%s p95=%s p99=%s",
		latencies[99], latencies[189], latencies[197])
}
