package scheduling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/internal/taskruntime"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db      *gorm.DB
	monitor *monitoring.Service
	local   *http.Client
	online  func(string) (string, error)
}

func New(db *gorm.DB, mon *monitoring.Service, online func(string) (string, error)) *Service {
	return &Service{
		db: db, monitor: mon, online: online,
		local: &http.Client{
			Timeout:       180 * time.Second,
			Transport:     &http.Transport{},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type Config struct {
	Name          string   `json:"name" binding:"required,max=120"`
	AgentID       string   `json:"agent_id" binding:"required,uuid"`
	Workflow      string   `json:"workflow" binding:"max=48"`
	Revision      string   `json:"revision" binding:"max=64"`
	Cron          string   `json:"cron" binding:"required,max=120"`
	Timezone      string   `json:"timezone" binding:"required,max=100"`
	Message       string   `json:"message" binding:"required,max=12000"`
	RequiredTools []string `json:"required_tools" binding:"max=32,dive,required,max=120"`
	Enabled       bool     `json:"enabled"`
	Async         bool     `json:"async"`
}

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func nextRun(expr, zone string, now time.Time) (time.Time, error) {
	if len(strings.Fields(expr)) != 5 || zone == "Local" {
		return time.Time{}, errors.New("需要五段 Cron 和明确的时区")
	}
	if _, err := time.LoadLocation(zone); err != nil || strings.TrimSpace(zone) != zone {
		return time.Time{}, errors.New("时区无效，请使用 Asia/Shanghai 等时区名")
	}
	parsed, err := parser.Parse("CRON_TZ=" + zone + " " + expr)
	if err != nil {
		return time.Time{}, errors.New("Cron 无效，请检查分钟、小时、日、月和星期")
	}
	next := parsed.Next(now).UTC()
	if next.IsZero() {
		return time.Time{}, errors.New("Cron 没有可执行的未来日期")
	}
	return next, nil
}

func (s *Service) Save(id string, config Config) (models.AgentSchedule, error) {
	row := models.AgentSchedule{
		ID: id, Name: strings.TrimSpace(config.Name), AgentID: config.AgentID, Workflow: config.Workflow,
		Revision: config.Revision, Cron: strings.Join(strings.Fields(config.Cron), " "), Timezone: config.Timezone,
		Message: strings.TrimSpace(config.Message), Enabled: config.Enabled, Async: config.Async,
	}
	if row.Name == "" || row.Message == "" {
		return row, errors.New("名称和输入不能为空")
	}
	for _, name := range config.RequiredTools {
		tool := strings.TrimSpace(name)
		if tool == "" {
			return row, errors.New("必需的 MCP 工具名不能为空")
		}
		row.RequiredTools = append(row.RequiredTools, tool)
	}
	var agent models.Agent
	if err := s.db.Select("id", "is_system").First(&agent, "id = ?", row.AgentID).Error; err != nil || agent.IsSystem {
		return row, errors.New("请选择存在的普通 Agent")
	}
	if row.Async && row.Enabled {
		if err := taskruntime.CheckAgent(context.Background(), row.AgentID); err != nil {
			return row, err
		}
	}
	next, err := nextRun(row.Cron, row.Timezone, time.Now())
	if err != nil {
		return row, err
	}
	row.NextRunAt = next
	if id == "" {
		row.ID = uuid.NewString()
		err := s.db.Create(&row).Error
		return row, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&models.AgentSchedule{}).Where("id = ?", id).
			Select("name", "agent_id", "workflow", "revision", "cron", "timezone", "message", "required_tools", "enabled", "next_run_at", "async").
			Updates(&row)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.First(&row, "id = ?", id).Error
	})
	return row, err
}

func (s *Service) SetEnabled(id string, enabled bool) (models.AgentSchedule, error) {
	var row models.AgentSchedule
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error; err != nil {
			return err
		}
		if row.Enabled == enabled {
			return nil
		}
		changes := map[string]any{"enabled": enabled}
		if enabled {
			var agent models.Agent
			if err := tx.Select("id", "is_system").First(&agent, "id = ?", row.AgentID).Error; err != nil || agent.IsSystem {
				return errors.New("目标 Agent 已不可用")
			}
			if row.Async {
				if err := taskruntime.CheckAgent(tx.Statement.Context, row.AgentID); err != nil {
					return err
				}
			}
			next, err := nextRun(row.Cron, row.Timezone, time.Now())
			if err != nil {
				return err
			}
			changes["next_run_at"] = next
			row.NextRunAt = next
		}
		row.Enabled = enabled
		return tx.Model(&row).Updates(changes).Error
	})
	return row, err
}

func (s *Service) List() ([]models.AgentSchedule, error) {
	rows := []models.AgentSchedule{}
	err := s.db.Order("created_at DESC").Find(&rows).Error
	return rows, err
}

func (s *Service) Runs(id string) ([]models.AgentScheduleRun, error) {
	rows := []models.AgentScheduleRun{}
	err := s.db.Where("schedule_id = ?", id).Order("started_at DESC").Limit(50).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	changed := false
	for _, row := range rows {
		if row.TaskID != "" && row.FinishedAt == nil {
			if err = s.syncManagedRun(row); err != nil {
				return nil, err
			}
			changed = true
		}
	}
	if changed {
		err = s.db.Where("schedule_id = ?", id).Order("started_at DESC").Limit(50).Find(&rows).Error
	}
	return rows, err
}

func (s *Service) Start(ctx context.Context) {
	for range 3 {
		go s.worker(ctx)
	}
}

func (s *Service) worker(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.syncManagedRuns(); err != nil {
				log.Printf("scheduler: sync managed outcomes: %v", err)
			}
			row, run, err := s.claim()
			if err != nil {
				log.Printf("scheduler: %v", err)
				continue
			}
			if run.ID != "" && run.TaskID == "" {
				s.execute(ctx, row, run)
			}
		}
	}
}

func (s *Service) claim() (models.AgentSchedule, models.AgentScheduleRun, error) {
	var row models.AgentSchedule
	var run models.AgentScheduleRun
	now := time.Now().UTC()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Interrupted calls have an unknown outcome and must not be replayed.
		if err := tx.Model(&models.AgentScheduleRun{}).
			Where("status = ? AND COALESCE(task_id, '') = '' AND started_at < ?", "running", now.Add(-5*time.Minute)).
			Updates(map[string]any{"status": "interrupted", "finished_at": now, "error": "执行中断，结果未知"}).Error; err != nil {
			return err
		}
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("enabled = ? AND next_run_at <= ? AND (running_until IS NULL OR running_until <= ?)", true, now, now).
			Where("NOT EXISTS (SELECT 1 FROM agent_schedule_runs AS ar WHERE ar.schedule_id = agent_schedules.id AND ar.task_id <> '' AND ar.finished_at IS NULL)").
			Order("next_run_at, id").First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		next, err := nextRun(row.Cron, row.Timezone, now)
		if err != nil {
			return err
		}
		run = models.AgentScheduleRun{
			ID: uuid.NewString(), ScheduleID: row.ID, AgentID: row.AgentID,
			ScheduledAt: row.NextRunAt, StartedAt: now, Status: "running",
		}
		if row.Async {
			task, err := taskruntime.New(tx).Submit(taskruntime.Submission{AgentID: row.AgentID, Message: row.Message, OwnerID: "scheduler", IdempotencyKey: row.ID + ":" + row.NextRunAt.UTC().Format(time.RFC3339Nano),
				Metadata: models.JSONB{"schedule_id": row.ID, "schedule_run_id": run.ID, "workflow": row.Workflow, "revision": row.Revision}})
			if err != nil {
				return err
			}
			run.TaskID, run.SessionID, run.Status = task.TaskID, task.SessionID, task.Status
			run.RequiredTools = row.RequiredTools
			if err := tx.Create(&run).Error; err != nil {
				return err
			}
			return tx.Model(&row).Updates(map[string]any{"next_run_at": next, "running_until": nil}).Error
		}
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		return tx.Model(&row).Updates(map[string]any{"next_run_at": next, "running_until": now.Add(5 * time.Minute)}).Error
	})
	return row, run, err
}

func (s *Service) execute(ctx context.Context, row models.AgentSchedule, run models.AgentScheduleRun) {
	err := s.invoke(ctx, row, run)
	updates := map[string]any{"status": "completed", "finished_at": time.Now().UTC()}
	if err != nil {
		updates["status"] = "failed"
		updates["error"] = err.Error()
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&run).Where("status = ?", "running").Updates(updates)
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		return tx.Model(&row).Update("running_until", nil).Error
	})
	if err != nil {
		log.Printf("scheduler: cannot finish run %s: %v", run.ID, err)
	}
}

func (s *Service) invoke(ctx context.Context, row models.AgentSchedule, run models.AgentScheduleRun) error {
	id, err := uuid.Parse(row.AgentID)
	if err != nil || id.String() != row.AgentID {
		return errors.New("Agent ID 无效")
	}
	if _, err := s.online(row.AgentID); err != nil {
		return errors.New("Agent 未上线，未发送任务")
	}
	session, err := s.monitor.CreateSession(row.AgentID, map[string]any{
		"schedule_id": row.ID, "schedule_run_id": run.ID, "workflow": row.Workflow, "revision": row.Revision,
	})
	if err != nil {
		return errors.New("无法创建运行会话")
	}
	if err := s.db.Model(&run).Update("session_id", session.ID).Error; err != nil {
		return errors.New("无法关联运行会话，未发送任务")
	}
	body, err := json.Marshal(map[string]any{"message": row.Message, "session_id": session.ID, "stream": false})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://agent-"+id.String()+":8080/api/chat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := s.local.Do(req)
	if err != nil {
		return errors.New("Agent 请求未完成，结果可能未知")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Agent 返回 HTTP %d", response.StatusCode)
	}
	var result struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&result); err != nil || result.SessionID != session.ID {
		return errors.New("Agent 未返回可关联的任务结果")
	}
	if len(row.RequiredTools) > 0 {
		return s.checkRequiredTools(session.ID, row.RequiredTools)
	}
	return nil
}

func (s *Service) checkRequiredTools(sessionID string, required []string) error {
	roots, total, err := s.monitor.ListTaskExecutions(2, 0, "", sessionID, true)
	if err != nil || total != 1 || len(roots) != 1 || roots[0].Status != "completed" {
		return errors.New("无法确认本轮任务已完成")
	}
	return s.checkTaskTools(roots[0].TaskID, required)
}

func (s *Service) checkTaskTools(taskID string, required []string) error {
	graph, err := s.monitor.GetTaskGraph(taskID)
	if err != nil {
		return errors.New("无法读取本轮调用链")
	}
	observed := make(map[string]bool)
	for _, task := range graph.Tasks {
		if task.Status != "completed" {
			return errors.New("本轮调用链有任务未完成")
		}
		calls, err := s.monitor.GetToolCalls(task.TaskID)
		if err != nil {
			return errors.New("无法读取本轮 MCP 调用记录")
		}
		for _, call := range calls {
			if call.ToolType == "mcp" && call.Status == "completed" {
				observed[call.ToolName] = true
			}
		}
	}
	var missing []string
	for _, name := range required {
		if !observed[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("验收失败，本轮缺少成功的 MCP 调用：%s", strings.Join(missing, "、"))
	}
	return nil
}
