package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/scheduling"
	"gorm.io/gorm"
)

type ScheduleHandler struct {
	service *scheduling.Service
}

func NewScheduleHandler(service *scheduling.Service) *ScheduleHandler {
	return &ScheduleHandler{service: service}
}

func (h *ScheduleHandler) List(c *gin.Context) {
	rows, err := h.service.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法加载定时任务"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *ScheduleHandler) Save(c *gin.Context) {
	id := c.Param("id")
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 无效"})
			return
		}
	}
	var config scheduling.Config
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写名称、Agent、Cron、时区和任务输入"})
		return
	}
	row, err := h.service.Save(id, config)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "定时任务不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *ScheduleHandler) Runs(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 无效"})
		return
	}
	rows, err := h.service.Runs(id.String())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法加载运行历史"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *ScheduleHandler) SetEnabled(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var input struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err != nil || c.ShouldBindJSON(&input) != nil || input.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供有效任务 ID 和启停状态"})
		return
	}
	row, err := h.service.SetEnabled(id.String(), *input.Enabled)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "定时任务不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}
