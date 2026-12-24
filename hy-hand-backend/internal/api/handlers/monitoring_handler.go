package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/monitoring"
	"gorm.io/gorm"
)

// MonitoringHandler 监控处理器
type MonitoringHandler struct {
	monitoringService *monitoring.Service
}

// NewMonitoringHandler 创建监控处理器
func NewMonitoringHandler(monitoringService *monitoring.Service) *MonitoringHandler {
	return &MonitoringHandler{monitoringService: monitoringService}
}

// CreateSession 创建空会话
func (h *MonitoringHandler) CreateSession(c *gin.Context) {
	var req struct {
		AgentID  string                 `json:"agent_id"`
		Metadata map[string]interface{} `json:"metadata"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		// 允许空 body（所有字段都是可选的）
		req.AgentID = ""
		req.Metadata = nil
	}

	session, err := h.monitoringService.CreateSession(req.AgentID, req.Metadata)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, session)
}

// GetSession 获取会话详情（含 token 用量统计）
func (h *MonitoringHandler) GetSession(c *gin.Context) {
	sessionID := c.Param("session_id")
	session, err := h.monitoringService.GetSession(sessionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Session not found"})
		return
	}
	resp := gin.H{}
	if data, err := json.Marshal(session); err == nil {
		_ = json.Unmarshal(data, &resp)
	}
	if stats, err := h.monitoringService.GetSessionTokenStats(sessionID); err == nil {
		resp["token_stats"] = stats
	}
	if activity, err := h.monitoringService.GetSessionActivity(sessionID); err == nil {
		resp["activity"] = activity
	}
	c.JSON(http.StatusOK, resp)
}

// UpdateSessionMetadata 更新会话 Metadata
func (h *MonitoringHandler) UpdateSessionMetadata(c *gin.Context) {
	sessionID := c.Param("session_id")

	var req struct {
		Metadata map[string]interface{} `json:"metadata" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "metadata is required"})
		return
	}

	if err := h.monitoringService.UpdateSessionMetadata(sessionID, req.Metadata); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

// CloseSession 关闭会话
func (h *MonitoringHandler) CloseSession(c *gin.Context) {
	sessionID := c.Param("session_id")

	if err := h.monitoringService.CloseSession(sessionID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

// SaveSessionMessages 保存会话的对话消息
func (h *MonitoringHandler) SaveSessionMessages(c *gin.Context) {
	sessionID := c.Param("session_id")

	// 读取 body 中的 messages 字段（JSON 数组），直接透传存储，不解析结构
	var req struct {
		Messages json.RawMessage `json:"messages" binding:"required"`
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}
	if err := json.Unmarshal(body, &req); err != nil || len(req.Messages) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "messages is required and must be a valid JSON array"})
		return
	}

	if err := h.monitoringService.SaveSessionMessages(sessionID, req.Messages); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

// GetSessionMessages 获取会话的对话消息
func (h *MonitoringHandler) GetSessionMessages(c *gin.Context) {
	sessionID := c.Param("session_id")

	messages, err := h.monitoringService.GetSessionMessages(sessionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Session not found"})
		return
	}

	// 直接返回原始 JSON，避免二次序列化
	c.Data(http.StatusOK, "application/json", messages)
}

// GetTask 获取任务详情
func (h *MonitoringHandler) GetTask(c *gin.Context) {
	taskID := c.Param("task_id")
	task, err := h.monitoringService.GetTaskExecution(taskID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}

	c.JSON(http.StatusOK, task)
}

// ListTasks 列出所有任务
func (h *MonitoringHandler) ListTasks(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	status := c.Query("status")
	sessionID := c.Query("session_id")

	tasks, total, err := h.monitoringService.ListTaskExecutions(limit, offset, status, sessionID, c.Query("scope") == "session_roots")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tasks":  tasks,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *MonitoringHandler) GetTaskGraph(c *gin.Context) {
	graph, err := h.monitoringService.GetTaskGraph(c.Param("task_id"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load task graph"})
		return
	}
	c.JSON(http.StatusOK, graph)
}

// ListSessions 列出会话摘要
func (h *MonitoringHandler) ListSessions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	sessions, total, err := h.monitoringService.ListSessions(limit, offset, c.Query("scope") == "entry", c.Query("q"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"sessions": sessions,
		"total":    total,
		"limit":    limit,
		"offset":   offset,
	})
}

// GetSessionGraph 获取会话调用关系图
func (h *MonitoringHandler) GetSessionGraph(c *gin.Context) {
	sessionID := c.Param("session_id")
	graph, err := h.monitoringService.GetSessionGraph(sessionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Session not found"})
		return
	}
	c.JSON(http.StatusOK, graph)
}

// GetAgentCalls 获取任务的所有 Agent 调用
func (h *MonitoringHandler) GetAgentCalls(c *gin.Context) {
	taskID := c.Param("task_id")
	calls, err := h.monitoringService.GetAgentCalls(taskID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}

// GetLLMCalls 获取任务的所有 LLM 调用
func (h *MonitoringHandler) GetLLMCalls(c *gin.Context) {
	taskID := c.Param("task_id")
	calls, err := h.monitoringService.GetLLMCalls(taskID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}

// QueryAgentCalls 查询 Agent 调用
func (h *MonitoringHandler) QueryAgentCalls(c *gin.Context) {
	taskID := c.Query("task_id")
	agentID := c.Query("agent_id")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))

	calls, err := h.monitoringService.QueryAgentCalls(taskID, agentID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}

// QueryLLMCalls 查询 LLM 调用
func (h *MonitoringHandler) QueryLLMCalls(c *gin.Context) {
	taskID := c.Query("task_id")
	agentID := c.Query("agent_id")
	provider := c.Query("provider")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))

	calls, err := h.monitoringService.QueryLLMCalls(taskID, agentID, provider, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}

// GetToolCalls 获取任务的所有工具调用
func (h *MonitoringHandler) GetToolCalls(c *gin.Context) {
	taskID := c.Param("task_id")
	calls, err := h.monitoringService.GetToolCalls(taskID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}

// QueryToolCalls 查询工具调用
func (h *MonitoringHandler) QueryToolCalls(c *gin.Context) {
	taskID := c.Query("task_id")
	toolType := c.Query("tool_type")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))

	calls, err := h.monitoringService.QueryToolCalls(taskID, toolType, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, calls)
}
