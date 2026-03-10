package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/api/response"
	"github.com/hy-hand/backend/internal/user"
)

// UserHandler 用户管理处理器（管理员专用）
type UserHandler struct {
	userService *user.Service
}

// NewUserHandler 创建用户管理处理器
func NewUserHandler(userService *user.Service) *UserHandler {
	return &UserHandler{userService: userService}
}

// ListUsers 获取用户列表
func (h *UserHandler) ListUsers(c *gin.Context) {
	users, err := h.userService.ListUsers()
	if err != nil {
		response.ErrorWithMessage(c, http.StatusInternalServerError, "获取用户列表失败")
		return
	}

	response.Success(c, users)
}

// GetUser 获取单个用户
func (h *UserHandler) GetUser(c *gin.Context) {
	userID := c.Param("id")

	u, err := h.userService.GetUser(userID)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusNotFound, err.Error())
		return
	}

	response.Success(c, u)
}

// CreateUser 创建用户
func (h *UserHandler) CreateUser(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Email    string `json:"email"`
		Password string `json:"password" binding:"required,min=6"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供有效的用户信息（用户名、密码至少6位）")
		return
	}

	u, err := h.userService.CreateUser(req.Username, req.Email, req.Password, req.Role)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.Created(c, u)
}

// UpdateUser 更新用户
func (h *UserHandler) UpdateUser(c *gin.Context) {
	userID := c.Param("id")

	var req struct {
		Email  string `json:"email"`
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请求参数错误")
		return
	}

	u, err := h.userService.UpdateUser(userID, req.Email, req.Role, req.Status)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.Success(c, u)
}

// DeleteUser 删除用户
func (h *UserHandler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	operatorID := middleware.GetCurrentUserID(c)

	if err := h.userService.DeleteUser(userID, operatorID); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessWithMessage(c, "用户已删除", nil)
}

// ResetPassword 重置用户密码
func (h *UserHandler) ResetPassword(c *gin.Context) {
	userID := c.Param("id")

	var req struct {
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供新密码（至少6位）")
		return
	}

	if err := h.userService.ResetPassword(userID, req.NewPassword); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessWithMessage(c, "密码已重置", nil)
}
