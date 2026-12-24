// Package taskruntime implements durable, database-backed Agent execution.
package taskruntime

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	Pending         = "pending"
	Running         = "running"
	WaitingCallback = "waiting_callback"
	Completed       = "completed"
	Failed          = "failed"
	Cancelled       = "cancelled"
	TimedOut        = "timed_out"
	OutcomeUnknown  = "outcome_unknown"
	SUSPENDED       = "suspended"
	LeaseDuration   = 30 * time.Second
)

var (
	ErrInvalidInput = errors.New("任务参数无效")
	ErrConflict     = errors.New("任务状态已改变或操作不适用")
	ErrUnauthorized = errors.New("回调凭证无效")
	ErrExpired      = errors.New("等待期限已结束")
)

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func New(db *gorm.DB) *Service { return &Service{db: db, now: time.Now} }

type Submission struct {
	Metadata       models.JSONB
	AgentID        string
	Message        string
	OwnerID        string
	IdempotencyKey string
}

// Submit creates a fresh conversation and its initial work item in one transaction.
// Existing conversation message histories remain independent until this task finishes.
func (s *Service) Submit(input Submission) (models.TaskExecution, error) {
	var task models.TaskExecution
	if _, err := uuid.Parse(input.AgentID); err != nil || strings.TrimSpace(input.Message) == "" || len(input.Message) > 12000 || input.OwnerID == "" || len(input.IdempotencyKey) > 100 {
		return task, ErrInvalidInput
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	if key == "" {
		key = uuid.NewString()
	}
	key = "submit:" + digest([]byte(input.OwnerID+"\x00"+key))
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// The unique idempotency key protects even concurrent HTTP submissions.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; err != nil {
			return err
		}
		var previous models.ExecutionJob
		err := tx.First(&previous, "dedupe_key = ?", key).Error
		if err == nil {
			if err := tx.First(&task, "task_id = ? AND managed = true", previous.TaskID).Error; err != nil {
				return err
			}
			if previous.AgentID != input.AgentID || task.UserInput != input.Message {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var agent models.Agent
		if err := tx.Select("id", "is_system").First(&agent, "id = ?", input.AgentID).Error; err != nil {
			return err
		}
		if agent.IsSystem {
			return fmt.Errorf("%w: 异步任务需要普通 Agent", ErrInvalidInput)
		}
		now := s.now().UTC()
		metadata := models.JSONB{"managed_execution": true}
		for k, v := range input.Metadata {
			metadata[k] = v
		}
		session := models.Session{ID: uuid.NewString(), AgentID: input.AgentID, Status: "active", Metadata: metadata, CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		id := uuid.NewString()
		task = models.TaskExecution{ID: id, TaskID: id, SessionID: session.ID, UserInput: input.Message, Managed: true,
			Status: Pending, StartTime: now, RootSpanID: uuid.NewString(), Result: models.JSONB{"trace_id": uuid.NewString(), "agent_id": input.AgentID}, CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
		return tx.Create(&models.ExecutionJob{ID: uuid.NewString(), TaskID: task.TaskID, AgentID: input.AgentID,
			Kind: "execute", Status: Pending, AvailableAt: now, MaxAttempts: 3, DedupeKey: key}).Error
	})
	return task, err
}

type Work struct {
	Job     models.ExecutionJob
	Task    models.TaskExecution
	Attempt models.TaskAttempt
	Resume  *models.TaskContinuation
	Event   *models.CallbackEvent
}

// Claim uses a short transaction; no database lock remains held during Agent work.
func (s *Service) Claim(agentID, workerID string, globalLimit int64) (*Work, error) {
	var available bool
	if err := s.db.Raw("SELECT EXISTS (SELECT 1 FROM execution_jobs WHERE agent_id = ? AND status = ? AND available_at <= ?)", agentID, Pending, s.now().UTC()).Scan(&available).Error; err != nil || !available {
		return nil, err
	}
	var work *Work
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Serialize the capacity check across Agent containers. The lock is released on commit.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(76231001)").Error; err != nil {
			return err
		}
		now := s.now().UTC()
		var active int64
		if err := tx.Model(&models.ExecutionJob{}).Where("status = ? AND lease_until > ?", Running, now).Count(&active).Error; err != nil {
			return err
		}
		if active >= globalLimit {
			return nil
		}
		var local int64
		if err := tx.Model(&models.ExecutionJob{}).Where("agent_id = ? AND status = ? AND lease_until > ?", agentID, Running, now).Count(&local).Error; err != nil || local > 0 {
			return err
		}
		var job models.ExecutionJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("agent_id = ? AND status = ? AND available_at <= ?", agentID, Pending, now).Order("available_at, id").First(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", job.TaskID).Error; err != nil {
			return err
		}
		if task.Status != Pending {
			return tx.Model(&job).Updates(map[string]any{"status": Cancelled, "last_error": "任务已不在等待队列"}).Error
		}
		work = &Work{Job: job, Task: task}
		if job.Kind == "resume" {
			var wait models.CallbackWait
			var continuation models.TaskContinuation
			var event models.CallbackEvent
			if err := tx.First(&wait, "id = ? AND task_id = ? AND state = ?", job.CallbackID, task.TaskID, "consumed").Error; err != nil {
				return err
			}
			if err := tx.First(&continuation, "id = ? AND task_id = ?", wait.CheckpointID, task.TaskID).Error; err != nil {
				return err
			}
			if err := tx.First(&event, "id = ? AND callback_id = ?", wait.ConsumedEventID, wait.ID).Error; err != nil {
				return err
			}
			work.Resume, work.Event = &continuation, &event
		}
		until := now.Add(LeaseDuration)
		work.Job.LeaseEpoch++
		work.Job.AttemptCount++
		work.Job.Status, work.Job.LeaseUntil = Running, &until
		if err := tx.Model(&job).Updates(map[string]any{"status": Running, "lease_until": until, "lease_epoch": work.Job.LeaseEpoch, "attempt_count": work.Job.AttemptCount}).Error; err != nil {
			return err
		}
		work.Attempt = models.TaskAttempt{ID: uuid.NewString(), TaskID: task.TaskID, JobID: job.ID, WorkerID: workerID, LeaseEpoch: work.Job.LeaseEpoch, Status: Running, StartedAt: now}
		if err := tx.Create(&work.Attempt).Error; err != nil {
			return err
		}
		work.Task.ActiveAttemptID = work.Attempt.ID
		work.Task.Status = Running
		work.Task.StateVersion++
		return tx.Model(&task).Updates(map[string]any{"status": Running, "active_attempt_id": work.Attempt.ID, "current_callback_id": "", "wait_kind": "", "deadline_at": nil, "state_version": work.Task.StateVersion}).Error
	})
	if err != nil {
		return nil, err
	}
	return work, nil
}

func (s *Service) Renew(work *Work) error {
	now := s.now().UTC()
	updated := s.db.Model(&models.ExecutionJob{}).Where("id = ? AND status = ? AND lease_epoch = ? AND lease_until > ?", work.Job.ID, Running, work.Job.LeaseEpoch, now).Update("lease_until", now.Add(LeaseDuration))
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}

type Suspension struct {
	Kind         string
	Description  string
	Timeout      time.Duration
	CallbackID   string
	Action       json.RawMessage
	ChildAgentID string
	ChildMessage string
	Checkpoint   json.RawMessage
	ConfigDigest string
}

type Outcome struct {
	Response string
	Wait     *Suspension
	Status   string
	Error    string
}

func (s *Service) Finish(work *Work, outcome Outcome) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		now := s.now().UTC()
		var job models.ExecutionJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "id = ?", work.Job.ID).Error; err != nil {
			return err
		}
		if job.Status != Running || job.LeaseEpoch != work.Job.LeaseEpoch || job.LeaseUntil == nil || !job.LeaseUntil.After(now) {
			return ErrConflict
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", job.TaskID).Error; err != nil {
			return err
		}
		if task.Status != Running || task.ActiveAttemptID != work.Attempt.ID {
			return ErrConflict
		}
		if outcome.Wait != nil {
			return s.suspend(tx, task, job, work.Attempt, *outcome.Wait, now)
		}
		status := outcome.Status
		if status == "" {
			status = Completed
		}
		if status != Completed && status != Failed && status != OutcomeUnknown {
			return errors.New("无效的执行终态")
		}
		if task.CurrentCallbackID != "" {
			if err := closeRegistration(tx, task.CurrentCallbackID, now); err != nil {
				return err
			}
		}
		if err := finishAttempt(tx, work.Attempt.ID, status, outcome.Error, now); err != nil {
			return err
		}
		if err := tx.Model(&job).Updates(map[string]any{"status": status, "lease_until": nil, "last_error": outcome.Error}).Error; err != nil {
			return err
		}
		task.Result["response"] = outcome.Response
		if err := tx.Model(&task).Updates(map[string]any{"status": status, "result": task.Result, "error": outcome.Error, "end_time": now,
			"duration": now.Sub(task.StartTime).Milliseconds(), "active_attempt_id": "", "current_callback_id": "", "wait_kind": "", "deadline_at": nil, "state_version": task.StateVersion + 1}).Error; err != nil {
			return err
		}
		if task.ParentCallbackID != "" {
			return notifyParent(tx, task, status, outcome.Response, outcome.Error, now)
		}
		// A fresh managed session contains one logical round, irrespective of resume attempts.
		messages, err := json.Marshal([]map[string]string{{"role": "user", "content": task.UserInput}, {"role": "assistant", "content": outcome.Response}})
		if err != nil {
			return err
		}
		return tx.Model(&models.Session{}).Where("id = ?", task.SessionID).Update("messages", models.JSONRaw(messages)).Error
	})
}

func finishAttempt(tx *gorm.DB, id, status, message string, now time.Time) error {
	updated := tx.Model(&models.TaskAttempt{}).Where("id = ? AND status = ?", id, Running).Updates(map[string]any{"status": status, "ended_at": now, "error": message})
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}

func (s *Service) suspend(tx *gorm.DB, task models.TaskExecution, job models.ExecutionJob, attempt models.TaskAttempt, wait Suspension, now time.Time) error {
	if (wait.Kind != "external_job" && wait.Kind != "approval" && wait.Kind != "a2a_task") || !json.Valid(wait.Checkpoint) || len(wait.Checkpoint) > 4<<20 || len(wait.ConfigDigest) != 64 {
		return errors.New("无效的挂起检查点")
	}
	checkpoint := models.TaskContinuation{ID: uuid.NewString(), TaskID: task.TaskID, CheckpointVersion: task.StateVersion + 1, SchemaVersion: 1, State: models.JSONRaw(wait.Checkpoint), ConfigDigest: wait.ConfigDigest}
	if err := tx.Create(&checkpoint).Error; err != nil {
		return err
	}
	var callback models.CallbackWait
	if wait.CallbackID != "" {
		if wait.Kind != "external_job" {
			return ErrConflict
		}
		if task.CurrentCallbackID != wait.CallbackID {
			return ErrConflict
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&callback, "id = ? AND task_id = ? AND attempt_id = ? AND state = ?", wait.CallbackID, task.TaskID, attempt.ID, "registered").Error; err != nil {
			return err
		}
		if err := tx.Model(&callback).Updates(map[string]any{"state": "waiting", "checkpoint_id": checkpoint.ID}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.ToolCall{}).Where("id = ?", callback.ToolCallID).Update("status", WaitingCallback).Error; err != nil {
			return err
		}
	} else {
		if task.CurrentCallbackID != "" {
			return ErrConflict
		}
		if !validWait(wait.Description, wait.Timeout) {
			return errors.New("无效的等待条件")
		}
		callback = newCallback(task, attempt.ID, wait.Description, wait.Timeout, now)
		callback.Kind = wait.Kind
		callback.CheckpointID, callback.State = checkpoint.ID, "waiting"
		if err := createCallback(tx, task, callback, WaitingCallback); err != nil {
			return err
		}
		if wait.Kind == "approval" {
			if err := createApproval(tx, task, callback, wait.Action); err != nil {
				return err
			}
		}
		if wait.Kind == "a2a_task" {
			if err := createChild(tx, task, &callback, wait, now); err != nil {
				return err
			}
		}
	}
	if err := finishAttempt(tx, attempt.ID, SUSPENDED, "", now); err != nil {
		return err
	}
	if err := tx.Model(&job).Updates(map[string]any{"status": Completed, "lease_until": nil}).Error; err != nil {
		return err
	}
	if err := tx.Model(&task).Updates(map[string]any{"status": WaitingCallback, "current_callback_id": callback.ID, "wait_kind": wait.Kind, "deadline_at": callback.DeadlineAt,
		"active_attempt_id": "", "state_version": task.StateVersion + 1}).Error; err != nil {
		return err
	}
	task.StateVersion++
	var early models.CallbackEvent
	if err := tx.First(&early, "callback_id = ? AND state = ?", callback.ID, "received").Error; err == nil {
		return consumeEvent(tx, task, callback, &early, now)
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if !now.Before(callback.DeadlineAt) {
		return finishWait(tx, task, callback, TimedOut, "expired", "回调等待超时", now)
	}
	return nil
}

func validWait(description string, timeout time.Duration) bool {
	return timeout >= time.Second && timeout <= 7*24*time.Hour && strings.TrimSpace(description) != "" && len(description) <= 1000
}

func newCallback(task models.TaskExecution, attemptID, description string, timeout time.Duration, now time.Time) models.CallbackWait {
	return models.CallbackWait{ID: uuid.NewString(), TaskID: task.TaskID, AttemptID: attemptID, Kind: "external_job", Description: description, State: "registered", DeadlineAt: now.Add(timeout), ToolCallID: uuid.NewString(), CreatedAt: now}
}

func createCallback(tx *gorm.DB, task models.TaskExecution, callback models.CallbackWait, status string) error {
	if err := tx.Create(&callback).Error; err != nil {
		return err
	}
	root := task.RootSpanID
	return tx.Create(&models.ToolCall{ID: callback.ToolCallID, TaskID: task.TaskID, SpanID: uuid.NewString(), ParentSpanID: &root, ToolType: "callback", ToolName: "wait_for_callback",
		Input: models.JSONB{"callback_id": callback.ID, "kind": callback.Kind, "description": callback.Description, "deadline_at": callback.DeadlineAt}, Status: status, StartTime: callback.CreatedAt}).Error
}

// RegisterWait reserves an event inbox before an external operation is started.
// A result received before suspension is durable but cannot resume a running task.
func (s *Service) RegisterWait(work *Work, description string, timeout time.Duration) (models.CallbackWait, error) {
	var callback models.CallbackWait
	if !validWait(description, timeout) {
		return callback, errors.New("无效的等待条件")
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := s.now().UTC()
		var job models.ExecutionJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&job, "id = ?", work.Job.ID).Error; err != nil {
			return err
		}
		if job.Status != Running || job.LeaseEpoch != work.Job.LeaseEpoch || job.LeaseUntil == nil || !job.LeaseUntil.After(now) {
			return ErrConflict
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", work.Task.TaskID).Error; err != nil {
			return err
		}
		if task.Status != Running || task.ActiveAttemptID != work.Attempt.ID || task.CurrentCallbackID != "" {
			return ErrConflict
		}
		callback = newCallback(task, work.Attempt.ID, description, timeout, now)
		if err := createCallback(tx, task, callback, "registered"); err != nil {
			return err
		}
		return tx.Model(&task).Update("current_callback_id", callback.ID).Error
	})
	return callback, err
}

func closeRegistration(tx *gorm.DB, id string, now time.Time) error {
	var wait models.CallbackWait
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ? AND state = ?", id, "registered").Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if err := tx.Model(&wait).Update("state", "cancelled").Error; err != nil {
		return err
	}
	if err := tx.Model(&models.CallbackEvent{}).Where("callback_id = ? AND state = ?", id, "received").Update("state", "late").Error; err != nil {
		return err
	}
	return tx.Model(&models.ToolCall{}).Where("id = ?", wait.ToolCallID).Updates(map[string]any{"status": Cancelled, "end_time": now}).Error
}

type Snapshot struct {
	Task      models.TaskExecution     `json:"task"`
	Attempts  []models.TaskAttempt     `json:"attempts"`
	Callbacks []models.CallbackWait    `json:"callbacks"`
	Events    []models.CallbackEvent   `json:"events"`
	Approvals []models.ApprovalRequest `json:"approvals"`
}

func (s *Service) Snapshot(taskID string) (Snapshot, error) {
	var out Snapshot
	if err := s.db.First(&out.Task, "task_id = ? AND managed = true", taskID).Error; err != nil {
		return out, err
	}
	if err := s.db.Where("task_id = ?", taskID).Order("started_at, id").Find(&out.Attempts).Error; err != nil {
		return out, err
	}
	if err := s.db.Where("task_id = ?", taskID).Order("created_at, id").Find(&out.Callbacks).Error; err != nil {
		return out, err
	}
	if err := s.db.Where("task_id = ?", taskID).Order("created_at, id").Find(&out.Approvals).Error; err != nil {
		return out, err
	}
	err := s.db.Where("callback_id IN (SELECT id FROM callback_waits WHERE task_id = ?)", taskID).Order("received_at, id").Find(&out.Events).Error
	return out, err
}

// SessionBusy protects the managed task's conversation from another direct turn.
func (s *Service) SessionBusy(sessionID string) (bool, error) {
	var count int64
	err := s.db.Model(&models.TaskExecution{}).Where("session_id = ? AND managed = true AND status IN ?", sessionID, []string{Pending, Running, WaitingCallback, OutcomeUnknown}).Count(&count).Error
	return count > 0, err
}

func digest(data []byte) string { d := sha256.Sum256(data); return hex.EncodeToString(d[:]) }

// IssueToken rotates a callback's scoped secret; only the digest is persisted.
func (s *Service) IssueToken(callbackID string) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	updated := s.db.Model(&models.CallbackWait{}).Where("id = ? AND kind = ? AND state IN ? AND deadline_at > ?", callbackID, "external_job", []string{"waiting", "registered"}, s.now().UTC()).Update("secret_hash", digest([]byte(token)))
	if updated.Error != nil {
		return "", updated.Error
	}
	if updated.RowsAffected != 1 {
		return "", ErrConflict
	}
	return token, nil
}

type EventInput struct {
	EventID string          `json:"event_id"`
	Data    json.RawMessage `json:"data"`
}

func (s *Service) Receive(callbackID, token, adminSource string, input EventInput) (models.CallbackEvent, bool, error) {
	var event models.CallbackEvent
	var duplicate bool
	var rejection error
	// Normalize JSON so insignificant property order and whitespace do not break idempotency.
	if strings.TrimSpace(input.EventID) == "" || len(input.EventID) > 100 || len(input.Data) > 1<<20 || !json.Valid(input.Data) {
		return event, false, ErrInvalidInput
	}
	var value any
	decoder := json.NewDecoder(strings.NewReader(string(input.Data)))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return event, false, err
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return event, false, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var wait models.CallbackWait
		if err := tx.First(&wait, "id = ?", callbackID).Error; err != nil {
			return err
		}
		var task models.TaskExecution
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, "task_id = ? AND managed = true", wait.TaskID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wait, "id = ?", callbackID).Error; err != nil {
			return err
		}
		if wait.Kind != "external_job" {
			return ErrUnauthorized
		}
		source := adminSource
		if source == "" {
			if wait.SecretHash == "" || token == "" || subtle.ConstantTimeCompare([]byte(wait.SecretHash), []byte(digest([]byte(token)))) != 1 {
				return ErrUnauthorized
			}
			source = "external"
		}
		if err := tx.First(&event, "callback_id = ? AND event_id = ?", callbackID, input.EventID).Error; err == nil {
			if event.PayloadHash != digest(payload) {
				return ErrConflict
			}
			duplicate = true
			if event.State == "late" {
				rejection = ErrExpired
			}
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := s.now().UTC()
		event = models.CallbackEvent{ID: uuid.NewString(), CallbackID: wait.ID, EventID: input.EventID, Source: source, PayloadHash: digest(payload), Payload: models.JSONRaw(payload), State: "applied", ReceivedAt: now, AppliedAt: &now}
		if wait.State == "registered" && task.Status == Running && task.CurrentCallbackID == wait.ID && now.Before(wait.DeadlineAt) {
			var count int64
			if err := tx.Model(&models.CallbackEvent{}).Where("callback_id = ? AND state = ?", wait.ID, "received").Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrConflict
			}
			event.State, event.AppliedAt = "received", nil
			return tx.Create(&event).Error
		}
		if wait.State != "waiting" || task.Status != WaitingCallback || task.CurrentCallbackID != wait.ID || !now.Before(wait.DeadlineAt) {
			event.State, event.AppliedAt = "late", nil
			rejection = ErrExpired
			return tx.Create(&event).Error
		}
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		return consumeEvent(tx, task, wait, &event, now)
	})
	if err != nil {
		return event, false, err
	}
	return event, duplicate, rejection
}

func consumeEvent(tx *gorm.DB, task models.TaskExecution, wait models.CallbackWait, event *models.CallbackEvent, now time.Time) error {
	if event.State == "received" {
		if err := tx.Model(event).Updates(map[string]any{"state": "applied", "applied_at": now}).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&wait).Updates(map[string]any{"state": "consumed", "consumed_event_id": event.ID, "consumed_at": now}).Error; err != nil {
		return err
	}
	if err := tx.Model(&models.ToolCall{}).Where("id = ?", wait.ToolCallID).Updates(map[string]any{"status": Completed, "output": string(event.Payload), "end_time": now, "duration": now.Sub(wait.CreatedAt).Milliseconds()}).Error; err != nil {
		return err
	}
	if err := tx.Model(&task).Updates(map[string]any{"status": Pending, "wait_kind": "", "deadline_at": nil, "state_version": task.StateVersion + 1}).Error; err != nil {
		return err
	}
	agentID, ok := task.Result["agent_id"].(string)
	if !ok || agentID == "" {
		return fmt.Errorf("任务缺少 Agent 标识")
	}
	return tx.Create(&models.ExecutionJob{ID: uuid.NewString(), TaskID: task.TaskID, AgentID: agentID, Kind: "resume", Status: Pending, AvailableAt: now,
		MaxAttempts: 3, DedupeKey: "resume:" + wait.ID, CallbackID: wait.ID}).Error
}
