package models

import "time"

type AgentSchedule struct {
	ID            string     `gorm:"primaryKey;size:36" json:"id"`
	Name          string     `gorm:"size:120;not null" json:"name"`
	AgentID       string     `gorm:"size:100;not null;index" json:"agent_id"`
	Workflow      string     `gorm:"size:48" json:"workflow,omitempty"`
	Revision      string     `gorm:"size:64" json:"revision,omitempty"`
	Cron          string     `gorm:"size:120;not null" json:"cron"`
	Timezone      string     `gorm:"size:100;not null" json:"timezone"`
	Message       string     `gorm:"type:text;not null" json:"message"`
	RequiredTools []string   `gorm:"type:jsonb;serializer:json" json:"required_tools,omitempty"`
	Enabled       bool       `gorm:"index" json:"enabled"`
	Async         bool       `gorm:"not null;default:false" json:"async"`
	NextRunAt     time.Time  `gorm:"index" json:"next_run_at"`
	RunningUntil  *time.Time `json:"running_until,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type AgentScheduleRun struct {
	ID            string     `gorm:"primaryKey;size:36" json:"id"`
	ScheduleID    string     `gorm:"size:36;not null;index;uniqueIndex:idx_schedule_slot" json:"schedule_id"`
	AgentID       string     `gorm:"size:100;not null" json:"agent_id"`
	ScheduledAt   time.Time  `gorm:"not null;uniqueIndex:idx_schedule_slot" json:"scheduled_at"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	Status        string     `gorm:"size:24;not null;index" json:"status"`
	SessionID     string     `gorm:"size:100" json:"session_id,omitempty"`
	TaskID        string     `gorm:"size:100;index" json:"task_id,omitempty"`
	RequiredTools []string   `gorm:"type:jsonb;serializer:json" json:"required_tools,omitempty"`
	Error         string     `gorm:"type:text" json:"error,omitempty"`
}
