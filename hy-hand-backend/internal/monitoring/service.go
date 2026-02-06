package monitoring

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
)

// Service 监控服务
type Service struct {
	db *gorm.DB
}

// NewService 创建监控服务
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// StartTask 开始任务
func (s *Service) StartTask(userInput string) (*models.TaskExecution, error) {
	task := &models.TaskExecution{
		ID:         uuid.New().String(),
		TaskID:     uuid.New().String(),
		UserInput:  userInput,
		Status:     "running",
		StartTime:  time.Now(),
		RootSpanID: uuid.New().String(),
	}

	if err := s.db.Create(task).Error; err != nil {
		return nil, err
	}

	return task, nil
}

// EndTask 结束任务
func (s *Service) EndTask(taskID string, status string, result map[string]interface{}, err error) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":   status,
		"end_time": now,
		"result":   result,
	}

	if err != nil {
		updates["error"] = err.Error()
	}

	// 计算执行时长
	var task models.TaskExecution
	if err := s.db.First(&task, "task_id = ?", taskID).Error; err != nil {
		return err
	}
	updates["duration"] = now.Sub(task.StartTime).Milliseconds()

	return s.db.Model(&models.TaskExecution{}).
		Where("task_id = ?", taskID).
		Updates(updates).Error
}

// StartAgentCall 开始 Agent 调用
func (s *Service) StartAgentCall(ctx context.Context, taskID, agentID, agentName string, input map[string]interface{}) (*models.AgentCall, error) {
	traceCtx := GetTraceContext(ctx)
	
	call := &models.AgentCall{
		ID:           uuid.New().String(),
		TaskID:       taskID,
		SpanID:       traceCtx.SpanID,
		ParentSpanID: traceCtx.ParentSpanID,
		AgentID:      agentID,
		AgentName:    agentName,
		Input:        input,
		Status:       "running",
		StartTime:    time.Now(),
	}

	if err := s.db.Create(call).Error; err != nil {
		return nil, err
	}

	return call, nil
}

// EndAgentCall 结束 Agent 调用
func (s *Service) EndAgentCall(spanID string, status string, output map[string]interface{}, handoffTo *string, err error) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":   status,
		"end_time": now,
		"output":   output,
	}

	if handoffTo != nil {
		updates["handoff_to"] = *handoffTo
	}

	if err != nil {
		updates["error"] = err.Error()
	}

	// 计算执行时长
	var call models.AgentCall
	if err := s.db.First(&call, "span_id = ?", spanID).Error; err != nil {
		return err
	}
	updates["duration"] = now.Sub(call.StartTime).Milliseconds()

	return s.db.Model(&models.AgentCall{}).
		Where("span_id = ?", spanID).
		Updates(updates).Error
}

// StartLLMCall 开始 LLM 调用
func (s *Service) StartLLMCall(ctx context.Context, taskID, agentID, provider, model string, messages []models.Message) (*models.LLMCall, error) {
	traceCtx := GetTraceContext(ctx)
	
	call := &models.LLMCall{
		ID:            uuid.New().String(),
		TaskID:        taskID,
		SpanID:        traceCtx.SpanID,
		AgentID:       agentID,
		Provider:      provider,
		Model:         model,
		InputMessages: messages,
		StartTime:     time.Now(),
	}

	if err := s.db.Create(call).Error; err != nil {
		return nil, err
	}

	return call, nil
}

// EndLLMCall 结束 LLM 调用
func (s *Service) EndLLMCall(id string, outputMessage *models.Message, thinking string, tokenUsage models.TokenUsage, cost float64, err error) error {
	now := time.Now()
	updates := map[string]interface{}{
		"end_time":          now,
		"output_message":    outputMessage,
		"thinking_process":  thinking,
		"prompt_tokens":     tokenUsage.PromptTokens,
		"completion_tokens": tokenUsage.CompletionTokens,
		"total_tokens":      tokenUsage.TotalTokens,
		"cost":              cost,
	}

	if err != nil {
		updates["error"] = err.Error()
	}

	// 计算执行时长
	var call models.LLMCall
	if err := s.db.First(&call, "id = ?", id).Error; err != nil {
		return err
	}
	updates["duration"] = now.Sub(call.StartTime).Milliseconds()

	return s.db.Model(&models.LLMCall{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// GetTaskExecution 获取任务执行记录
func (s *Service) GetTaskExecution(taskID string) (*models.TaskExecution, error) {
	var task models.TaskExecution
	if err := s.db.First(&task, "task_id = ?", taskID).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// ListTaskExecutions 列出任务执行记录
func (s *Service) ListTaskExecutions(limit, offset int) ([]models.TaskExecution, int64, error) {
	var tasks []models.TaskExecution
	var total int64

	if err := s.db.Model(&models.TaskExecution{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := s.db.Order("start_time DESC").Limit(limit).Offset(offset).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// GetAgentCalls 获取任务的所有 Agent 调用
func (s *Service) GetAgentCalls(taskID string) ([]models.AgentCall, error) {
	var calls []models.AgentCall
	if err := s.db.Where("task_id = ?", taskID).Order("start_time ASC").Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}

// GetLLMCalls 获取任务的所有 LLM 调用
func (s *Service) GetLLMCalls(taskID string) ([]models.LLMCall, error) {
	var calls []models.LLMCall
	if err := s.db.Where("task_id = ?", taskID).Order("start_time ASC").Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}

// QueryAgentCalls 查询 Agent 调用（支持多种过滤条件）
func (s *Service) QueryAgentCalls(taskID, agentID string, limit int) ([]models.AgentCall, error) {
	var calls []models.AgentCall
	query := s.db.Model(&models.AgentCall{})

	if taskID != "" {
		query = query.Where("task_id = ?", taskID)
	}
	if agentID != "" {
		query = query.Where("agent_id = ?", agentID)
	}
	if limit <= 0 {
		limit = 100
	}

	if err := query.Order("start_time DESC").Limit(limit).Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}

// QueryLLMCalls 查询 LLM 调用（支持多种过滤条件）
func (s *Service) QueryLLMCalls(taskID, agentID, provider string, limit int) ([]models.LLMCall, error) {
	var calls []models.LLMCall
	query := s.db.Model(&models.LLMCall{})

	if taskID != "" {
		query = query.Where("task_id = ?", taskID)
	}
	if agentID != "" {
		query = query.Where("agent_id = ?", agentID)
	}
	if provider != "" {
		query = query.Where("provider = ?", provider)
	}
	if limit <= 0 {
		limit = 100
	}

	if err := query.Order("start_time DESC").Limit(limit).Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}
