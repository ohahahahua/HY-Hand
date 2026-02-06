package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/monitoring"
)

// MonitoringHandler 监控处理器
type MonitoringHandler struct {
	monitoringService *monitoring.Service
}

// NewMonitoringHandler 创建监控处理器
func NewMonitoringHandler(monitoringService *monitoring.Service) *MonitoringHandler {
	return &MonitoringHandler{monitoringService: monitoringService}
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

	tasks, total, err := h.monitoringService.ListTaskExecutions(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tasks": tasks,
		"total": total,
		"limit": limit,
		"offset": offset,
	})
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
