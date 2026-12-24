package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/taskruntime"
	"gorm.io/gorm"
)

type TaskRuntimeHandler struct {
	service *taskruntime.Service
	online  func(string) (string, error)
}

func NewTaskRuntimeHandler(service *taskruntime.Service, online func(string) (string, error)) *TaskRuntimeHandler {
	return &TaskRuntimeHandler{service: service, online: online}
}

func runtimeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "任务或回调不存在"})
	case errors.Is(err, taskruntime.ErrUnauthorized):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, taskruntime.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, taskruntime.ErrExpired):
		c.JSON(http.StatusGone, gin.H{"error": err.Error()})
	case errors.Is(err, taskruntime.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": "无法执行任务操作"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "任务状态暂时无法保存或读取"})
	}
}

func (h *TaskRuntimeHandler) Submit(c *gin.Context) {
	var req struct {
		AgentID string `json:"agent_id" binding:"required,uuid"`
		Message string `json:"message" binding:"required,max=12000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Agent ID 和任务内容不能为空"})
		return
	}
	if _, err := h.online(req.AgentID); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Agent 未上线"})
		return
	}
	if err := taskruntime.CheckAgent(c.Request.Context(), req.AgentID); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	task, err := h.service.Submit(taskruntime.Submission{AgentID: req.AgentID, Message: req.Message, OwnerID: middleware.GetCurrentUserID(c), IdempotencyKey: c.GetHeader("Idempotency-Key")})
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, task)
}

func (h *TaskRuntimeHandler) Get(c *gin.Context) {
	data, err := h.service.Snapshot(c.Param("task_id"))
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

func (h *TaskRuntimeHandler) Cancel(c *gin.Context) {
	if err := h.service.Cancel(c.Param("task_id")); err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

func (h *TaskRuntimeHandler) IssueToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !middleware.SafeSkillTransport(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "请使用 HTTPS 或本机地址签发回调凭证"})
		return
	}
	token, err := h.service.IssueToken(c.Param("callback_id"))
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"callback_id": c.Param("callback_id"), "token": token})
}

func (h *TaskRuntimeHandler) AdminEvent(c *gin.Context) {
	h.event(c, "", "admin:"+middleware.GetCurrentUserID(c))
}

func (h *TaskRuntimeHandler) ListApprovals(c *gin.Context) {
	rows, err := h.service.ListApprovals()
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}
func (h *TaskRuntimeHandler) DecideApproval(c *gin.Context) {
	var input taskruntime.ApprovalDecision
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "审批参数无效"})
		return
	}
	approval, err := h.service.DecideApproval(c.Param("approval_id"), middleware.GetCurrentUserID(c), input)
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusOK, approval)
}

func (h *TaskRuntimeHandler) ExternalEvent(c *gin.Context) {
	if !middleware.SafeSkillTransport(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "回调需要 HTTPS 或本机地址"})
		return
	}
	token := strings.TrimSpace(c.GetHeader("X-Callback-Token"))
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "缺少回调凭证"})
		return
	}
	h.event(c, token, "")
}

func (h *TaskRuntimeHandler) event(c *gin.Context, token, source string) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, (1<<20)+4096)
	var input taskruntime.EventInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的回调请求"})
		return
	}
	event, duplicate, err := h.service.Receive(c.Param("callback_id"), token, source, input)
	if err != nil {
		runtimeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"event": event, "duplicate": duplicate})
}
