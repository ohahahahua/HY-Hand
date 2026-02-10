package handlers

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/llm/providers"
)

// DeepResearchHandler Deep Research 处理器
type DeepResearchHandler struct {
	configService *llm.ConfigService
	tasks         map[string]*ResearchTaskInfo
	mu            sync.RWMutex
}

// ResearchTaskInfo 研究任务信息
type ResearchTaskInfo struct {
	ID              string                      `json:"id"`
	LLMConfigID     string                      `json:"llm_config_id"`
	Query           string                      `json:"query"`
	Status          string                      `json:"status"` // pending, in_progress, completed, failed
	InteractionID   string                      `json:"interaction_id,omitempty"`
	Progress        *providers.ResearchProgress `json:"progress,omitempty"`
	ThinkingSummaries []providers.ThinkingSummary `json:"thinking_summaries,omitempty"`
	Report          string                      `json:"report,omitempty"`
	Citations       []providers.Citation        `json:"citations,omitempty"`
	Usage           *providers.InteractionUsage `json:"usage,omitempty"`
	Error           string                      `json:"error,omitempty"`
	CreatedAt       time.Time                   `json:"created_at"`
	CompletedAt     *time.Time                  `json:"completed_at,omitempty"`
	DurationSeconds int                         `json:"duration_seconds,omitempty"`
}

// NewDeepResearchHandler 创建处理器
func NewDeepResearchHandler(configService *llm.ConfigService) *DeepResearchHandler {
	return &DeepResearchHandler{
		configService: configService,
		tasks:         make(map[string]*ResearchTaskInfo),
	}
}

// StartResearchRequest 启动研究请求
type StartResearchRequest struct {
	LLMConfigID string   `json:"llm_config_id" binding:"required"`
	Query       string   `json:"query" binding:"required"`
	FileStores  []string `json:"file_stores,omitempty"`
}

// StartResearch 启动研究任务
func (h *DeepResearchHandler) StartResearch(c *gin.Context) {
	var req StartResearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取 LLM 配置
	config, err := h.configService.GetConfig(req.LLMConfigID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "LLM config not found"})
		return
	}

	// 检查是否为 Gemini 提供商
	if config.Provider != "gemini" && config.Provider != "gemini-agent" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Deep Research only supports Gemini provider"})
		return
	}

	// 创建 Deep Research 客户端
	client := providers.NewDeepResearchClient(config.APIKey)

	// 创建任务记录
	taskID := uuid.New().String()
	taskInfo := &ResearchTaskInfo{
		ID:          taskID,
		LLMConfigID: req.LLMConfigID,
		Query:       req.Query,
		Status:      "pending",
		CreatedAt:   time.Now(),
	}

	h.mu.Lock()
	h.tasks[taskID] = taskInfo
	h.mu.Unlock()

	// 异步启动研究任务
	go h.runResearch(taskID, client, req.Query, req.FileStores)

	c.JSON(http.StatusOK, gin.H{
		"task_id": taskID,
		"status":  "pending",
		"message": "Research task started",
	})
}

// runResearch 执行研究任务
func (h *DeepResearchHandler) runResearch(taskID string, client *providers.DeepResearchClient, query string, fileStores []string) {
	ctx := context.Background()

	// 更新状态为进行中
	h.updateTaskStatus(taskID, "in_progress", "")

	// 启动研究
	options := &providers.ResearchOptions{
		FileStores: fileStores,
	}

	task, err := client.StartResearch(ctx, query, options)
	if err != nil {
		h.updateTaskStatus(taskID, "failed", err.Error())
		return
	}

	// 保存 interaction ID
	h.mu.Lock()
	if t, ok := h.tasks[taskID]; ok {
		t.InteractionID = task.ID
	}
	h.mu.Unlock()

	// 轮询等待完成
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	timeout := time.After(60 * time.Minute)

	for {
		select {
		case <-timeout:
			h.updateTaskStatus(taskID, "failed", "Research timeout after 60 minutes")
			return
		case <-ticker.C:
			status, err := client.GetResearchStatus(ctx, task.ID)
			if err != nil {
				continue // 继续重试
			}

			// 更新进度
			h.mu.Lock()
			if t, ok := h.tasks[taskID]; ok {
				t.Progress = status.Progress
				t.ThinkingSummaries = status.ThinkingSummaries
			}
			h.mu.Unlock()

			switch status.Status {
			case "completed":
				now := time.Now()
				h.mu.Lock()
				if t, ok := h.tasks[taskID]; ok {
					t.Status = "completed"
					t.Report = status.Report
					t.Citations = status.Citations
					t.Usage = status.Usage
					t.CompletedAt = &now
					t.DurationSeconds = int(now.Sub(t.CreatedAt).Seconds())
				}
				h.mu.Unlock()
				return
			case "failed":
				errMsg := "Research failed"
				if status.Error != nil {
					errMsg = status.Error.Message
				}
				h.updateTaskStatus(taskID, "failed", errMsg)
				return
			}
		}
	}
}

// updateTaskStatus 更新任务状态
func (h *DeepResearchHandler) updateTaskStatus(taskID, status, errMsg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t, ok := h.tasks[taskID]; ok {
		t.Status = status
		if errMsg != "" {
			t.Error = errMsg
		}
		if status == "completed" || status == "failed" {
			now := time.Now()
			t.CompletedAt = &now
			t.DurationSeconds = int(now.Sub(t.CreatedAt).Seconds())
		}
	}
}

// GetResearchStatus 获取研究任务状态
func (h *DeepResearchHandler) GetResearchStatus(c *gin.Context) {
	taskID := c.Param("task_id")

	h.mu.RLock()
	task, ok := h.tasks[taskID]
	h.mu.RUnlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}

	c.JSON(http.StatusOK, task)
}

// ListResearchTasks 列出所有研究任务
func (h *DeepResearchHandler) ListResearchTasks(c *gin.Context) {
	h.mu.RLock()
	tasks := make([]*ResearchTaskInfo, 0, len(h.tasks))
	for _, t := range h.tasks {
		tasks = append(tasks, t)
	}
	h.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{"tasks": tasks})
}

// StreamResearch 流式获取研究进度（SSE）
func (h *DeepResearchHandler) StreamResearch(c *gin.Context) {
	var req StartResearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取 LLM 配置
	config, err := h.configService.GetConfig(req.LLMConfigID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "LLM config not found"})
		return
	}

	if config.Provider != "gemini" && config.Provider != "gemini-agent" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Deep Research only supports Gemini provider"})
		return
	}

	// 创建客户端
	client := providers.NewDeepResearchClient(config.APIKey)

	// 设置 SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Transfer-Encoding", "chunked")

	ctx := c.Request.Context()

	// 启动流式研究
	options := &providers.ResearchOptions{
		Stream:     true,
		FileStores: req.FileStores,
	}

	eventChan, err := client.StreamResearch(ctx, req.Query, options)
	if err != nil {
		c.SSEvent("error", gin.H{"error": err.Error()})
		return
	}

	// 发送事件
	for event := range eventChan {
		switch event.EventType {
		case "interaction.start":
			c.SSEvent("start", gin.H{
				"interaction_id": event.Interaction.ID,
				"status":         event.Interaction.Status,
			})
		case "content.delta":
			if event.Delta != nil {
				if event.Delta.Type == "thought_summary" && event.Delta.Content != nil {
					c.SSEvent("thinking", gin.H{
						"content": event.Delta.Content.Text,
					})
				} else if event.Delta.Type == "text" {
					c.SSEvent("content", gin.H{
						"text": event.Delta.Text,
					})
				}
			}
		case "interaction.complete":
			c.SSEvent("complete", gin.H{
				"status": "completed",
			})
		case "error":
			if event.Delta != nil {
				c.SSEvent("error", gin.H{
					"error": event.Delta.Text,
				})
			}
		}
		c.Writer.Flush()
	}
}

// CancelResearch 取消研究任务（如果支持）
func (h *DeepResearchHandler) CancelResearch(c *gin.Context) {
	taskID := c.Param("task_id")

	h.mu.Lock()
	task, ok := h.tasks[taskID]
	if ok && (task.Status == "pending" || task.Status == "in_progress") {
		task.Status = "cancelled"
		now := time.Now()
		task.CompletedAt = &now
	}
	h.mu.Unlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Task cancelled"})
}

// DeleteResearchTask 删除研究任务记录
func (h *DeepResearchHandler) DeleteResearchTask(c *gin.Context) {
	taskID := c.Param("task_id")

	h.mu.Lock()
	_, ok := h.tasks[taskID]
	if ok {
		delete(h.tasks, taskID)
	}
	h.mu.Unlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Task deleted"})
}
