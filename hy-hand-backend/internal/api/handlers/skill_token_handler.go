package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/user"
)

type SkillTokenHandler struct{ users *user.Service }

func NewSkillTokenHandler(users *user.Service) *SkillTokenHandler {
	return &SkillTokenHandler{users: users}
}

func (h *SkillTokenHandler) List(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	rows, err := h.users.ListSkillTokens(c.Request.Context(), middleware.GetCurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法读取 Skill Token"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *SkillTokenHandler) Create(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !middleware.SafeSkillTransport(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "请从 HTTPS 或本机地址创建 Skill Token"})
		return
	}
	var input struct {
		Name string `json:"name" binding:"required,max=80"`
		Days int    `json:"days" binding:"required,min=1,max=90"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入凭证名称，期限须为 1 到 90 天"})
		return
	}
	row, value, err := h.users.CreateSkillToken(c.Request.Context(), middleware.GetCurrentUserID(c), strings.TrimSpace(input.Name), input.Days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法创建 Skill Token"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"credential": row, "token": value})
}

func (h *SkillTokenHandler) Revoke(c *gin.Context) {
	ok, err := h.users.RevokeSkillToken(c.Request.Context(), middleware.GetCurrentUserID(c), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法撤销 Skill Token"})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "凭证不存在或已撤销"})
		return
	}
	c.Status(http.StatusNoContent)
}
