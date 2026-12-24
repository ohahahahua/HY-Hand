package monitoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
)

// Service 监控服务
type Service struct {
	db *gorm.DB
}

// SessionSummary 会话级任务摘要
type SessionSummary struct {
	SessionID        string          `json:"session_id"`
	TaskCount        int64           `json:"task_count"`
	TotalTaskCount   int64           `json:"total_task_count"`
	AgentID          string          `json:"agent_id"`
	AgentName        string          `json:"agent_name"`
	LastTaskID       string          `json:"last_task_id"`
	Managed          bool            `json:"managed"`
	ScheduleID       string          `json:"schedule_id,omitempty"`
	ScheduleName     string          `json:"schedule_name,omitempty"`
	StartTime        time.Time       `json:"start_time"`
	LastTime         time.Time       `json:"last_time"`
	LastStatus       string          `json:"last_status"`
	LastInput        string          `json:"last_input"`
	LastResult       string          `json:"last_result"`
	UsedTokens       int             `json:"used_tokens"`        // 该会话 LLM 调用 total_tokens 之和
	MaxContextTokens int             `json:"max_context_tokens"` // Agent 配置阈值，默认 32000
	TokenPercent     float64         `json:"token_percent"`      // used/max*100
	TokenEstimated   bool            `json:"token_estimated"`    // true 时 used 来自 messages 估算（llm_calls 无记录）
	Activity         SessionActivity `json:"activity"`
}

type SessionActivity struct {
	Status  string `json:"status"`
	Running int64  `json:"running"`
	Waiting int64  `json:"waiting_callback"`
	Pending int64  `json:"pending"`
	Unknown int64  `json:"outcome_unknown"`
}

func (a *SessionActivity) add(status string, count int64) {
	switch status {
	case "running":
		a.Running += count
	case "waiting_callback":
		a.Waiting += count
	case "pending", "retrying":
		a.Pending += count
	case "outcome_unknown":
		a.Unknown += count
	}
}

func (a *SessionActivity) summarize() {
	switch {
	case a.Unknown > 0:
		a.Status = "outcome_unknown"
	case a.Running > 0:
		a.Status = "running"
	case a.Waiting > 0:
		a.Status = "waiting_callback"
	case a.Pending > 0:
		a.Status = "pending"
	default:
		a.Status = "idle"
	}
}

func (s *Service) sessionActivities(ids []string) (map[string]SessionActivity, error) {
	activities := make(map[string]SessionActivity, len(ids))
	if len(ids) == 0 {
		return activities, nil
	}
	var rows []struct {
		SessionID string
		Status    string
		Count     int64
	}
	if err := s.db.Model(&models.TaskExecution{}).Select("session_id, status, count(*) as count").Where("session_id IN ? AND status IN ?", ids, []string{"running", "waiting_callback", "pending", "retrying", "outcome_unknown"}).Group("session_id, status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		a := activities[row.SessionID]
		a.add(row.Status, row.Count)
		activities[row.SessionID] = a
	}
	for _, id := range ids {
		a := activities[id]
		a.summarize()
		activities[id] = a
	}
	return activities, nil
}

func (s *Service) GetSessionActivity(id string) (SessionActivity, error) {
	activities, err := s.sessionActivities([]string{id})
	return activities[id], err
}

// SessionGraphNode 会话图节点
type SessionGraphNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"` // "agent" | "mcp"
}

// SessionGraphEdge 会话图连线
type SessionGraphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"`  // "a2a" | "mcp"
	Count  int    `json:"count"` // 出现次数
}

// SessionGraph 会话调用关系图
type SessionGraph struct {
	CallsByTask    map[string][]models.ToolCall    `json:"calls_by_task,omitempty"`
	Attempts       []models.TaskAttempt            `json:"attempts,omitempty"`
	AttemptsByTask map[string][]models.TaskAttempt `json:"attempts_by_task,omitempty"`
	SessionID      string                          `json:"session_id"`
	Tasks          []models.TaskExecution          `json:"tasks"`
	Nodes          []SessionGraphNode              `json:"nodes"`
	Edges          []SessionGraphEdge              `json:"edges"`
	Activity       SessionActivity                 `json:"activity"`
}

// DelegatedSession resolves only a live delegation to the receiving Agent.
// Never take a session ID directly from caller-supplied metadata.
func (s *Service) DelegatedSession(span, receiver string) string {
	if _, err := uuid.Parse(span); err != nil || receiver == "" {
		return ""
	}
	var parent models.TaskExecution
	err := s.db.Model(&models.TaskExecution{}).Select("task_executions.session_id").
		Joins("JOIN tool_calls AS tc ON tc.task_id = task_executions.task_id").
		Where("tc.span_id = ? AND tc.agent_id = ? AND tc.tool_type = ? AND tc.status = ?", span, receiver, "a2a", "running").
		Take(&parent).Error
	if err != nil {
		return ""
	}
	return parent.SessionID
}

// NewService 创建监控服务
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// CreateSession 创建空会话，返回由后端生成的 SessionID
// [做什么] 主动创建一个会话实体，供前端在对话开始前获取 SessionID
// [关键逻辑] agentID 标识发起对话的 Agent；metadata 可传入第三方接口信息等扩展数据（可选）
// [陷阱提示] metadata 为可选参数，传 nil 不会报错
func (s *Service) CreateSession(agentID string, metadata map[string]interface{}) (*models.Session, error) {
	session := &models.Session{
		ID:       uuid.New().String(),
		AgentID:  agentID,
		Status:   "active",
		Metadata: metadata,
	}

	if err := s.db.Create(session).Error; err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	return session, nil
}

// GetSession 获取会话详情
func (s *Service) GetSession(sessionID string) (*models.Session, error) {
	var session models.Session
	if err := s.db.First(&session, "id = ?", sessionID).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// SessionTokenStats 会话 Token 用量统计
// [做什么] 供前端监控「已用 token / 预期 token」占比，便于判断是否会触发上下文总结
type SessionTokenStats struct {
	UsedTokens       int     `json:"used_tokens"`        // 该会话下所有 LLM 调用的 total_tokens 之和
	MaxContextTokens int     `json:"max_context_tokens"` // Agent 配置的 max_context_tokens，默认 32000
	Percent          float64 `json:"percent"`            // used/max*100，>=100 表示已超阈值
	Estimated        bool    `json:"estimated"`          // true 时 used 来自 sessions.messages 启发式估算（因 llm_calls 无记录）
}

// estimateTokensFromMessages 从 ChatMessage[] 估算 token 数（与 executor.estimateTokensForMessages 逻辑一致）
// [关键逻辑] 中英混合约 2 字/token；content_parts、tool_calls 计入
func estimateTokensFromMessages(data []byte) int {
	if len(data) == 0 || string(data) == "null" {
		return 0
	}
	var arr []map[string]interface{}
	if err := json.Unmarshal(data, &arr); err != nil {
		return 0
	}
	sum := 0
	for _, m := range arr {
		n := 0
		if c, ok := m["content"].(string); ok {
			n += len([]rune(c))
		}
		if parts, ok := m["content_parts"].([]interface{}); ok {
			for _, p := range parts {
				if pm, ok := p.(map[string]interface{}); ok {
					if t, ok := pm["text"].(string); ok {
						n += len([]rune(t))
					}
				}
			}
		}
		if tcs, ok := m["tool_calls"].([]interface{}); ok {
			for _, tc := range tcs {
				if tm, ok := tc.(map[string]interface{}); ok {
					if name, ok := tm["name"].(string); ok {
						n += 4 + len([]rune(name))
					}
					if fn, ok := tm["function"].(map[string]interface{}); ok {
						if args, ok := fn["arguments"].(string); ok {
							n += len([]rune(args))
						}
					}
				}
			}
		}
		if n <= 0 {
			n = 4
		}
		sum += (n + 1) / 2
	}
	return sum
}

// GetSessionTokenStats 获取会话的 Token 用量与预期阈值
// [关键逻辑] 优先从 llm_calls 聚合；无记录时从 sessions.messages 启发式估算（常见于容器/代理场景未落库）
func (s *Service) GetSessionTokenStats(sessionID string) (*SessionTokenStats, error) {
	var used int
	err := s.db.Raw(`
		SELECT COALESCE(SUM(lc.total_tokens), 0)
		FROM task_executions te
		JOIN llm_calls lc ON lc.task_id = te.task_id
		WHERE te.session_id = ?
	`, sessionID).Scan(&used).Error
	if err != nil {
		return nil, err
	}

	var session models.Session
	if err := s.db.Select("agent_id", "messages").First(&session, "id = ?", sessionID).Error; err != nil {
		return nil, err
	}

	estimated := false
	if used == 0 && len(session.Messages) > 0 {
		used = estimateTokensFromMessages(session.Messages)
		estimated = used > 0
	}

	maxContext := 32000
	if session.AgentID != "" {
		var agent models.Agent
		if err := s.db.Select("config").First(&agent, "id = ?", session.AgentID).Error; err == nil {
			if mct, ok := agent.Config["max_context_tokens"].(float64); ok && mct > 0 {
				maxContext = int(mct)
			}
		}
	}

	percent := 0.0
	if maxContext > 0 {
		percent = float64(used) / float64(maxContext) * 100
	}

	return &SessionTokenStats{
		UsedTokens:       used,
		MaxContextTokens: maxContext,
		Percent:          percent,
		Estimated:        estimated,
	}, nil
}

// UpdateSessionMetadata 更新会话的 Metadata
func (s *Service) UpdateSessionMetadata(sessionID string, metadata map[string]interface{}) error {
	return s.db.Model(&models.Session{}).
		Where("id = ?", sessionID).
		Update("metadata", models.JSONB(metadata)).Error
}

// SaveSessionMessages 保存会话的对话消息（整体覆盖写入）
// [做什么] 将前端的 ChatMessage[] 完整存入 sessions.messages 字段，用于后续还原会话
// [关键逻辑] messages 为 json.RawMessage，直接透传前端 JSON，后端不解析具体结构
// [陷阱提示] 调用方需确保传入的是合法 JSON 数组
func (s *Service) SaveSessionMessages(sessionID string, messages json.RawMessage) error {
	return s.db.Model(&models.Session{}).
		Where("id = ?", sessionID).
		Update("messages", models.JSONRaw(messages)).Error
}

// GetSessionMessages 获取会话的对话消息
func (s *Service) GetSessionMessages(sessionID string) (json.RawMessage, error) {
	var session models.Session
	if err := s.db.Select("messages").First(&session, "id = ?", sessionID).Error; err != nil {
		return nil, err
	}
	return json.RawMessage(session.Messages), nil
}

// CloseSession 关闭会话
func (s *Service) CloseSession(sessionID string) error {
	now := time.Now()
	return s.db.Model(&models.Session{}).
		Where("id = ?", sessionID).
		Updates(map[string]interface{}{
			"status":    "closed",
			"closed_at": now,
		}).Error
}

// StartTask 开始任务
func (s *Service) StartTask(userInput, sessionID string, trace *TraceContext, agentID string) (*models.TaskExecution, error) {
	task := &models.TaskExecution{
		ID:         uuid.New().String(),
		TaskID:     uuid.New().String(),
		SessionID:  sessionID,
		UserInput:  userInput,
		Status:     "running",
		StartTime:  time.Now(),
		RootSpanID: uuid.New().String(),
		Result: models.JSONB{
			"trace_id": trace.TraceID, "agent_id": agentID, "parent_span_id": trace.ParentSpanID,
		},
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
		"thinking_process":  thinking,
		"prompt_tokens":     tokenUsage.PromptTokens,
		"completion_tokens": tokenUsage.CompletionTokens,
		"total_tokens":      tokenUsage.TotalTokens,
		"cost":              cost,
	}
	if outputMessage != nil {
		b, marshalErr := json.Marshal(outputMessage)
		if marshalErr != nil {
			return marshalErr
		}
		updates["output_message"] = gorm.Expr("?::jsonb", string(b))
	} else {
		updates["output_message"] = nil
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

// StartToolCall 开始工具调用（MCP / A2A）
func (s *Service) StartToolCall(ctx context.Context, taskID, toolType, toolName, serverURL, agentID string, input map[string]interface{}) (*models.ToolCall, error) {
	traceCtx := GetTraceContext(ctx)

	call := &models.ToolCall{
		ID:           uuid.New().String(),
		TaskID:       taskID,
		SpanID:       traceCtx.SpanID,
		ParentSpanID: traceCtx.ParentSpanID,
		ToolType:     toolType,
		ToolName:     toolName,
		ServerURL:    serverURL,
		AgentID:      agentID,
		Input:        input,
		Status:       "running",
		StartTime:    time.Now(),
	}

	if err := s.db.Create(call).Error; err != nil {
		return nil, err
	}

	return call, nil
}

// EndToolCall 结束工具调用
func (s *Service) EndToolCall(id string, status string, output string, err error) error {
	now := time.Now()
	updates := map[string]interface{}{
		"status":   status,
		"end_time": now,
		"output":   output,
	}

	if err != nil {
		updates["error"] = err.Error()
	}

	// 计算执行时长
	var call models.ToolCall
	if dbErr := s.db.First(&call, "id = ?", id).Error; dbErr != nil {
		return dbErr
	}
	updates["duration"] = now.Sub(call.StartTime).Milliseconds()

	return s.db.Model(&models.ToolCall{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// GetToolCalls 获取任务的所有工具调用
func (s *Service) GetToolCalls(taskID string) ([]models.ToolCall, error) {
	var calls []models.ToolCall
	if err := s.db.Where("task_id = ?", taskID).Order("start_time ASC").Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
}

// QueryToolCalls 查询工具调用（支持多种过滤条件）
func (s *Service) QueryToolCalls(taskID, toolType string, limit int) ([]models.ToolCall, error) {
	var calls []models.ToolCall
	query := s.db.Model(&models.ToolCall{})

	if taskID != "" {
		query = query.Where("task_id = ?", taskID)
	}
	if toolType != "" {
		query = query.Where("tool_type = ?", toolType)
	}
	if limit <= 0 {
		limit = 100
	}

	if err := query.Order("start_time DESC").Limit(limit).Find(&calls).Error; err != nil {
		return nil, err
	}
	return calls, nil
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
func (s *Service) ListTaskExecutions(limit, offset int, status, sessionID string, sessionRootsOnly bool) ([]models.TaskExecution, int64, error) {
	var tasks []models.TaskExecution
	var total int64
	query := s.db.Model(&models.TaskExecution{})

	if status != "" {
		query = query.Where("status = ?", status)
	}
	if sessionID != "" {
		query = query.Where("session_id = ?", sessionID)
	}
	if sessionRootsOnly {
		query = query.Where("session_id <> '' AND COALESCE(result->>'parent_span_id', '') = ''")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := query.Order("start_time DESC, task_id DESC").Limit(limit).Offset(offset).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// ListSessions 列出会话摘要
func (s *Service) ListSessions(limit, offset int, entryOnly bool, keyword string) ([]SessionSummary, int64, error) {
	var sessions []SessionSummary
	var total int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessions, total, err = NewService(tx).listSessions(limit, offset, entryOnly, keyword)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return sessions, total, err
}

func (s *Service) listSessions(limit, offset int, entryOnly bool, keyword string) ([]SessionSummary, int64, error) {
	var sessions []SessionSummary
	var total int64

	base := s.db.Model(&models.TaskExecution{}).Where("session_id <> ''")
	if entryOnly {
		base = base.Where("COALESCE(result->>'parent_span_id', '') = ''")
	}
	// Match the session without reducing its round or task counts.
	const search = `(? = '' OR EXISTS (
		SELECT 1 FROM task_executions root
		LEFT JOIN sessions sess ON sess.id = root.session_id
		LEFT JOIN agents ag ON ag.id = COALESCE(NULLIF(root.result->>'agent_id', ''), sess.agent_id)
		LEFT JOIN agent_schedules sch ON sch.id = sess.metadata->>'schedule_id'
		WHERE root.session_id = task_executions.session_id
		AND COALESCE(root.result->>'parent_span_id', '') = ''
		AND STRPOS(LOWER(CONCAT_WS(' ', root.session_id, root.task_id, root.user_input, ag.name, sess.agent_id, root.result->>'agent_id', sch.name)), LOWER(?)) > 0
	))`
	base = base.Where(search, keyword, keyword)
	if err := base.Distinct("session_id").Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows, err := s.db.Raw(`
		WITH page AS (
		    SELECT session_id, COUNT(*) AS task_count, MIN(start_time) AS start_time,
		           MAX(start_time) AS last_time
		    FROM task_executions
		    WHERE session_id <> '' AND (NOT ? OR COALESCE(result->>'parent_span_id', '') = '') AND `+search+`
		    GROUP BY session_id
		    ORDER BY last_time DESC, session_id
		    LIMIT ? OFFSET ?
		)
		SELECT te.session_id, te.task_count, te.start_time, te.last_time,
		       (SELECT COUNT(*) FROM task_executions all_tasks WHERE all_tasks.session_id = te.session_id),
		       COALESCE(NULLIF(latest.result->>'agent_id', ''), NULLIF(ss.agent_id, ''), historical.agent_id, '') AS agent_id,
		       COALESCE(NULLIF(historical.agent_name, ''), NULLIF(a.name, ''), '') AS agent_name,
		       COALESCE(latest.task_id, ''), COALESCE(latest.managed, false),
		       COALESCE(ss.metadata->>'schedule_id', ''), COALESCE(schedule.name, ''),
			   COALESCE(latest.status, '') AS last_status,
			   COALESCE(LEFT(latest.user_input, 500), '') AS last_input,
			   COALESCE(LEFT(latest.result->>'response', 200), '') AS last_result,
			   COALESCE((
			       SELECT SUM(lc.total_tokens)
			       FROM task_executions te2
			       JOIN llm_calls lc ON lc.task_id = te2.task_id
			       WHERE te2.session_id = te.session_id
			   ), 0)::int AS used_tokens,
			   COALESCE(NULLIF((
			       SELECT (a.config->>'max_context_tokens')::int
			       FROM sessions ss
			       LEFT JOIN agents a ON a.id = ss.agent_id
			       WHERE ss.id = te.session_id
			       LIMIT 1
			   ), 0), 32000) AS max_context_tokens
		FROM page te
		LEFT JOIN LATERAL (
		    SELECT task_id, root_span_id, managed, status, user_input, result
		    FROM task_executions
		    WHERE session_id = te.session_id AND COALESCE(result->>'parent_span_id', '') = ''
		    ORDER BY start_time DESC, task_id DESC
		    LIMIT 1
		) latest ON TRUE
		LEFT JOIN sessions ss ON ss.id = te.session_id
		LEFT JOIN LATERAL (
		    SELECT agent_id, agent_name FROM agent_calls
		    WHERE task_id = latest.task_id AND (span_id = latest.root_span_id OR parent_span_id IS NULL OR parent_span_id = '')
		    ORDER BY (span_id = latest.root_span_id) DESC, start_time ASC, id ASC LIMIT 1
		) historical ON TRUE
		LEFT JOIN agents a ON a.id = COALESCE(NULLIF(latest.result->>'agent_id', ''), NULLIF(ss.agent_id, ''), historical.agent_id)
		LEFT JOIN agent_schedules schedule ON schedule.id = ss.metadata->>'schedule_id'
		ORDER BY te.last_time DESC, te.session_id`, entryOnly, keyword, keyword, limit, offset).Rows()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var item SessionSummary
		if err := rows.Scan(&item.SessionID, &item.TaskCount, &item.StartTime, &item.LastTime,
			&item.TotalTaskCount, &item.AgentID, &item.AgentName, &item.LastTaskID, &item.Managed, &item.ScheduleID, &item.ScheduleName, &item.LastStatus,
			&item.LastInput, &item.LastResult, &item.UsedTokens, &item.MaxContextTokens); err != nil {
			return nil, 0, err
		}
		if item.MaxContextTokens > 0 {
			item.TokenPercent = float64(item.UsedTokens) / float64(item.MaxContextTokens) * 100
		}
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.SessionID)
	}
	activities, err := s.sessionActivities(ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range sessions {
		sessions[i].Activity = activities[sessions[i].SessionID]
	}

	// 当 llm_calls 无记录时，从 sessions.messages 估算（常见于容器/代理场景）
	var zeroIDs []string
	for _, item := range sessions {
		if item.UsedTokens == 0 {
			zeroIDs = append(zeroIDs, item.SessionID)
		}
	}
	if len(zeroIDs) > 0 {
		var sessList []models.Session
		if err := s.db.Select("id", "messages").Where("id IN ?", zeroIDs).Find(&sessList).Error; err == nil {
			estByID := make(map[string]int)
			for _, sess := range sessList {
				if est := estimateTokensFromMessages([]byte(sess.Messages)); est > 0 {
					estByID[sess.ID] = est
				}
			}
			for i := range sessions {
				if est, ok := estByID[sessions[i].SessionID]; ok {
					sessions[i].UsedTokens = est
					sessions[i].TokenEstimated = true
					if sessions[i].MaxContextTokens > 0 {
						sessions[i].TokenPercent = float64(est) / float64(sessions[i].MaxContextTokens) * 100
					}
				}
			}
		}
	}

	return sessions, total, nil
}

// GetSessionGraph 获取会话调用关系图
func (s *Service) GetSessionGraph(sessionID string) (*SessionGraph, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}

	var tasks []models.TaskExecution
	if err := s.db.Where("session_id = ?", sessionID).Order("start_time ASC").Find(&tasks).Error; err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	return s.buildTaskGraph(sessionID, tasks)
}

// GetTaskGraph follows recorded A2A spans, beginning with exactly one task.
func (s *Service) GetTaskGraph(taskID string) (*SessionGraph, error) {
	var graph *SessionGraph
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		graph, err = NewService(tx).getTaskGraph(taskID)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return graph, err
}

func (s *Service) getTaskGraph(taskID string) (*SessionGraph, error) {
	root, err := s.GetTaskExecution(taskID)
	if err != nil {
		return nil, err
	}
	var tasks []models.TaskExecution
	err = s.db.Raw(`
		WITH RECURSIVE chain AS (
		    SELECT * FROM task_executions WHERE task_id = ?
		    UNION
		    SELECT child.* FROM chain parent
		    JOIN tool_calls tc ON tc.task_id = parent.task_id AND tc.tool_type = 'a2a'
		    JOIN task_executions child ON child.result->>'parent_span_id' = tc.span_id
		        AND child.result->>'agent_id' = tc.agent_id
		        AND child.session_id = parent.session_id
		        AND child.result->>'trace_id' = parent.result->>'trace_id'
		)
		SELECT * FROM chain ORDER BY (task_id = ?) DESC, start_time ASC, task_id ASC
	`, taskID, taskID).Scan(&tasks).Error
	if err != nil {
		return nil, err
	}
	graph, err := s.buildTaskGraph(root.SessionID, tasks)
	if err != nil {
		return nil, err
	}
	if root.Managed {
		ids := make([]string, 0, len(tasks))
		for _, task := range tasks {
			ids = append(ids, task.TaskID)
		}
		var attempts []models.TaskAttempt
		if err := s.db.Where("task_id IN ?", ids).Order("started_at, id").Find(&attempts).Error; err != nil {
			return nil, err
		}
		graph.AttemptsByTask = make(map[string][]models.TaskAttempt)
		for _, attempt := range attempts {
			graph.AttemptsByTask[attempt.TaskID] = append(graph.AttemptsByTask[attempt.TaskID], attempt)
		}
		graph.Attempts = graph.AttemptsByTask[taskID]
	}
	return graph, nil
}

func (s *Service) buildTaskGraph(sessionID string, tasks []models.TaskExecution) (*SessionGraph, error) {
	taskIDs := make([]string, 0, len(tasks))
	taskAgents := make(map[string]string, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.TaskID)
		if agentID, ok := t.Result["agent_id"].(string); ok && t.RootSpanID != "" {
			taskAgents[t.RootSpanID] = agentID
		}
	}

	var agentCalls []models.AgentCall
	if err := s.db.Where("task_id IN ?", taskIDs).Find(&agentCalls).Error; err != nil {
		return nil, err
	}
	agentBySpan := make(map[string]models.AgentCall, len(agentCalls))
	agentNameByID := make(map[string]string, len(agentCalls))
	for _, a := range agentCalls {
		agentBySpan[a.SpanID] = a
		if _, ok := agentNameByID[a.AgentID]; !ok && a.AgentName != "" {
			agentNameByID[a.AgentID] = a.AgentName
		}
	}
	var agentIDs []string
	for _, id := range taskAgents {
		if agentNameByID[id] == "" {
			agentIDs = append(agentIDs, id)
		}
	}
	if len(agentIDs) > 0 {
		var agents []models.Agent
		if err := s.db.Select("id", "name").Where("id IN ?", agentIDs).Find(&agents).Error; err != nil {
			return nil, err
		}
		for _, agent := range agents {
			agentNameByID[agent.ID] = agent.Name
		}
	}

	var toolCalls []models.ToolCall
	if err := s.db.Where("task_id IN ?", taskIDs).Order("start_time ASC, id ASC").Find(&toolCalls).Error; err != nil {
		return nil, err
	}

	nodes := make(map[string]SessionGraphNode)
	edges := make(map[string]*SessionGraphEdge)
	addNode := func(id, label, typ string) {
		if id == "" {
			return
		}
		if _, ok := nodes[id]; ok {
			return
		}
		nodes[id] = SessionGraphNode{ID: id, Label: label, Type: typ}
	}
	addEdge := func(source, target, typ string) {
		if source == "" || target == "" || source == target {
			return
		}
		key := source + "->" + target + ":" + typ
		if e, ok := edges[key]; ok {
			e.Count++
			return
		}
		edges[key] = &SessionGraphEdge{
			Source: source,
			Target: target,
			Type:   typ,
			Count:  1,
		}
	}

	for _, a := range agentCalls {
		label := a.AgentName
		if label == "" {
			label = a.AgentID
		}
		addNode("agent:"+a.AgentID, label, "agent")
	}
	for _, id := range taskAgents {
		label := agentNameByID[id]
		if label == "" {
			label = id
		}
		addNode("agent:"+id, label, "agent")
	}

	delegationCallbacks := make(map[string]bool)
	for _, tc := range toolCalls {
		if id, ok := tc.Input["callback_id"].(string); tc.ToolType == "a2a" && ok && id != "" {
			delegationCallbacks[tc.TaskID+":"+id] = true
		}
	}
	for _, tc := range toolCalls {
		parentSpan := derefString(tc.ParentSpanID)
		sourceID := agentBySpan[parentSpan].AgentID
		if sourceID == "" {
			sourceID = taskAgents[parentSpan]
		}
		if sourceID == "" {
			continue
		}
		source := "agent:" + sourceID
		label := agentNameByID[sourceID]
		if label == "" {
			label = sourceID
		}
		addNode(source, label, "agent")
		if tc.ToolType == "a2a" && tc.AgentID != "" {
			targetLabel := agentNameByID[tc.AgentID]
			if targetLabel == "" {
				targetLabel = tc.AgentID
			}
			target := "agent:" + tc.AgentID
			addNode(target, targetLabel, "agent")
			addEdge(source, target, "a2a")
			continue
		}
		if tc.ToolType == "mcp" {
			mcpKey := tc.ServerURL + "#" + tc.ToolName
			target := "mcp:" + mcpKey
			label := tc.ToolName
			if label == "" {
				label = mcpKey
			}
			addNode(target, label, "mcp")
			addEdge(source, target, "mcp")
		}
		if tc.ToolType == "callback" {
			if id, ok := tc.Input["callback_id"].(string); tc.Input["kind"] == "a2a_task" && ok && delegationCallbacks[tc.TaskID+":"+id] {
				continue
			}
			target := "callback:" + tc.ID
			addNode(target, tc.ToolName, "callback")
			addEdge(source, target, "callback")
		}
	}

	graph := &SessionGraph{
		SessionID: sessionID,
		Tasks:     tasks,
		Nodes:     make([]SessionGraphNode, 0, len(nodes)),
		Edges:     make([]SessionGraphEdge, 0, len(edges)),
	}
	graph.CallsByTask = make(map[string][]models.ToolCall, len(taskIDs))
	for _, id := range taskIDs {
		graph.CallsByTask[id] = []models.ToolCall{}
	}
	for _, call := range toolCalls {
		graph.CallsByTask[call.TaskID] = append(graph.CallsByTask[call.TaskID], call)
	}
	if sessionID != "" {
		activity, err := s.GetSessionActivity(sessionID)
		if err != nil {
			return nil, err
		}
		graph.Activity = activity
	}
	for _, n := range nodes {
		graph.Nodes = append(graph.Nodes, n)
	}
	for _, e := range edges {
		graph.Edges = append(graph.Edges, *e)
	}
	return graph, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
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
