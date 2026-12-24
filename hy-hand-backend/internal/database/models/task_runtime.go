package models

import "time"

type ExecutionJob struct {
	ID           string     `gorm:"primaryKey;size:100" json:"id"`
	TaskID       string     `gorm:"size:100;not null;index" json:"task_id"`
	AgentID      string     `gorm:"size:100;not null;index:idx_job_claim,priority:1" json:"agent_id"`
	Kind         string     `gorm:"size:24;not null" json:"kind"`
	Status       string     `gorm:"size:24;not null;index:idx_job_claim,priority:2;index:idx_job_lease,priority:1" json:"status"`
	AvailableAt  time.Time  `gorm:"not null;index:idx_job_claim,priority:3" json:"available_at"`
	LeaseUntil   *time.Time `gorm:"index:idx_job_lease,priority:2" json:"lease_until,omitempty"`
	LeaseEpoch   int64      `gorm:"not null;default:0" json:"lease_epoch"`
	AttemptCount int        `gorm:"not null;default:0" json:"attempt_count"`
	MaxAttempts  int        `gorm:"not null;default:1" json:"max_attempts"`
	DedupeKey    string     `gorm:"size:200;not null;uniqueIndex" json:"dedupe_key"`
	CallbackID   string     `gorm:"size:100" json:"callback_id,omitempty"`
	LastError    string     `gorm:"type:text" json:"last_error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type TaskAttempt struct {
	ID                 string     `gorm:"primaryKey;size:100" json:"id"`
	TaskID             string     `gorm:"size:100;not null;index" json:"task_id"`
	JobID              string     `gorm:"size:100;not null;index" json:"job_id"`
	WorkerID           string     `gorm:"size:100;not null" json:"worker_id"`
	LeaseEpoch         int64      `json:"lease_epoch"`
	Status             string     `gorm:"size:24;not null" json:"status"`
	StartedAt          time.Time  `json:"started_at"`
	ExecutionStartedAt *time.Time `json:"execution_started_at,omitempty"`
	EndedAt            *time.Time `json:"ended_at,omitempty"`
	Error              string     `gorm:"type:text" json:"error,omitempty"`
}

type TaskContinuation struct {
	ID                string    `gorm:"primaryKey;size:100" json:"id"`
	TaskID            string    `gorm:"size:100;not null;uniqueIndex:idx_continuation_version,priority:1" json:"task_id"`
	CheckpointVersion int64     `gorm:"not null;uniqueIndex:idx_continuation_version,priority:2" json:"checkpoint_version"`
	SchemaVersion     int       `gorm:"not null" json:"schema_version"`
	State             JSONRaw   `gorm:"type:jsonb;not null" json:"-"`
	ConfigDigest      string    `gorm:"size:64;not null" json:"-"`
	CreatedAt         time.Time `json:"created_at"`
}

type CallbackWait struct {
	ID               string     `gorm:"primaryKey;size:100" json:"id"`
	TaskID           string     `gorm:"size:100;not null;index" json:"task_id"`
	AttemptID        string     `gorm:"size:100;not null" json:"attempt_id"`
	CheckpointID     string     `gorm:"size:100;not null" json:"checkpoint_id"`
	Kind             string     `gorm:"size:50;not null" json:"kind"`
	Description      string     `gorm:"type:text;not null" json:"description"`
	State            string     `gorm:"size:24;not null;index:idx_callback_deadline,priority:1" json:"state"`
	DeadlineAt       time.Time  `gorm:"not null;index:idx_callback_deadline,priority:2" json:"deadline_at"`
	SecretHash       string     `gorm:"size:64" json:"-"`
	ConsumedEventID  string     `gorm:"size:100" json:"consumed_event_id,omitempty"`
	ToolCallID       string     `gorm:"size:100;not null" json:"tool_call_id"`
	DelegationCallID string     `gorm:"size:100" json:"delegation_call_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	ConsumedAt       *time.Time `json:"consumed_at,omitempty"`
}

type CallbackEvent struct {
	ID          string     `gorm:"primaryKey;size:100" json:"id"`
	CallbackID  string     `gorm:"size:100;not null;uniqueIndex:idx_callback_event,priority:1" json:"callback_id"`
	EventID     string     `gorm:"size:100;not null;uniqueIndex:idx_callback_event,priority:2" json:"event_id"`
	Source      string     `gorm:"size:100;not null" json:"source"`
	PayloadHash string     `gorm:"size:64;not null" json:"-"`
	Payload     JSONRaw    `gorm:"type:jsonb;not null" json:"-"`
	State       string     `gorm:"size:24;not null" json:"state"`
	ReceivedAt  time.Time  `json:"received_at"`
	AppliedAt   *time.Time `json:"applied_at,omitempty"`
}

type ApprovalRequest struct {
	ID           string     `gorm:"primaryKey;size:100" json:"id"`
	TaskID       string     `gorm:"size:100;not null;index" json:"task_id"`
	CallbackID   string     `gorm:"size:100;not null;uniqueIndex" json:"callback_id"`
	Description  string     `gorm:"type:text;not null" json:"description"`
	Action       JSONRaw    `gorm:"type:jsonb;not null" json:"action"`
	ActionDigest string     `gorm:"size:64;not null" json:"action_digest"`
	Decision     string     `gorm:"size:24;not null;index" json:"decision"`
	DecidedBy    string     `gorm:"size:100" json:"decided_by,omitempty"`
	Note         string     `gorm:"type:text" json:"note,omitempty"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
}
