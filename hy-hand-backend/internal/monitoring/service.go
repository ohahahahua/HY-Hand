package monitoring

import (
	"context"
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
	SessionID        string    `json:"session_id"`
	TaskCount        int64     `json:"task_count"`
	StartTime        time.Time `json:"start_time"`
	LastTime         time.Time `json:"last_time"`
	LastStatus       string    `json:"last_status"`
	UsedTokens       int     `json:"used_tokens"`        // 该会话 LLM 调用 total_tokens 之和
	MaxContextTokens int     `json:"max_context_tokens"` // Agent 配置阈值，默认 32000
	TokenPercent     float64 `json:"token_percent"`     // used/max*100
	TokenEstimated   bool    `json:"token_estimated"`    // true 时 used 来自 messages 估算（llm_calls 无记录）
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
	SessionID string                 `json:"session_id"`
	Tasks     []models.TaskExecution `json:"tasks"`
	Nodes     []SessionGraphNode     `json:"nodes"`
	Edges     []SessionGraphEdge     `json:"edges"`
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
func (s *Service) StartTask(userInput, sessionID string) (*models.TaskExecution, error) {
	task := &models.TaskExecution{
		ID:         uuid.New().String(),
		TaskID:     uuid.New().String(),
		SessionID:  sessionID,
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
func (s *Service) ListTaskExecutions(limit, offset int, status, sessionID string) ([]models.TaskExecution, int64, error) {
	var tasks []models.TaskExecution
	var total int64
	query := s.db.Model(&models.TaskExecution{})

	if status != "" {
		query = query.Where("status = ?", status)
	}
	if sessionID != "" {
		query = query.Where("session_id = ?", sessionID)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := query.Order("start_time DESC").Limit(limit).Offset(offset).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// ListSessions 列出会话摘要
func (s *Service) ListSessions(limit, offset int) ([]SessionSummary, int64, error) {
	var sessions []SessionSummary
	var total int64

	base := s.db.Model(&models.TaskExecution{}).Where("session_id <> ''")
	if err := base.Distinct("session_id").Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows, err := s.db.Raw(`
		SELECT te.session_id,
			   COUNT(*) AS task_count,
			   MIN(te.start_time) AS start_time,
			   MAX(te.start_time) AS last_time,
			   COALESCE((
			       SELECT te2.status
			       FROM task_executions te2
			       WHERE te2.session_id = te.session_id
			       ORDER BY te2.start_time DESC
			       LIMIT 1
			   ), '') AS last_status,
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
		FROM task_executions te
		WHERE te.session_id <> ''
		GROUP BY te.session_id
		ORDER BY last_time DESC
		LIMIT ? OFFSET ?`, limit, offset).Rows()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var item SessionSummary
		if err := rows.Scan(&item.SessionID, &item.TaskCount, &item.StartTime, &item.LastTime, &item.LastStatus, &item.UsedTokens, &item.MaxContextTokens); err != nil {
			return nil, 0, err
		}
		if item.MaxContextTokens > 0 {
			item.TokenPercent = float64(item.UsedTokens) / float64(item.MaxContextTokens) * 100
		}
		sessions = append(sessions, item)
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

	taskIDs := make([]string, 0, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.TaskID)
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

	var toolCalls []models.ToolCall
	if err := s.db.Where("task_id IN ?", taskIDs).Find(&toolCalls).Error; err != nil {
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

	for _, tc := range toolCalls {
		parentAgent, ok := agentBySpan[derefString(tc.ParentSpanID)]
		if !ok {
			continue
		}
		source := "agent:" + parentAgent.AgentID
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
			mcpKey := tc.ServerURL
			if mcpKey == "" {
				mcpKey = tc.ToolName
			}
			target := "mcp:" + mcpKey
			label := tc.ToolName
			if label == "" {
				label = mcpKey
			}
			addNode(target, label, "mcp")
			addEdge(source, target, "mcp")
		}
	}

	graph := &SessionGraph{
		SessionID: sessionID,
		Tasks:     tasks,
		Nodes:     make([]SessionGraphNode, 0, len(nodes)),
		Edges:     make([]SessionGraphEdge, 0, len(edges)),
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
