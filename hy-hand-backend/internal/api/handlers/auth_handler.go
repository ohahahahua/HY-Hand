package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/api/middleware"
	"github.com/hy-hand/backend/internal/api/response"
	"github.com/hy-hand/backend/internal/user"
)

// AuthHandler 认证处理器
type AuthHandler struct {
	userService *user.Service
}

// NewAuthHandler 创建认证处理器
func NewAuthHandler(userService *user.Service) *AuthHandler {
	return &AuthHandler{userService: userService}
}

// Login 用户登录
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供用户名和密码")
		return
	}

	u, tokens, err := h.userService.Login(req.Username, req.Password)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusUnauthorized, err.Error())
		return
	}

	response.Success(c, gin.H{
		"user":          u,
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"expires_in":    tokens.ExpiresIn,
	})
}

// Register 用户注册
func (h *AuthHandler) Register(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Email    string `json:"email"`
		Password string `json:"password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供有效的注册信息（用户名、密码至少6位）")
		return
	}

	u, err := h.userService.Register(req.Username, req.Email, req.Password)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.Created(c, u)
}

// RefreshToken 刷新 access token
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供 refresh_token")
		return
	}

	tokens, err := h.userService.RefreshToken(req.RefreshToken)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusUnauthorized, err.Error())
		return
	}

	response.Success(c, gin.H{
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"expires_in":    tokens.ExpiresIn,
	})
}

// GetMe 获取当前用户信息
func (h *AuthHandler) GetMe(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == "" {
		response.ErrorWithMessage(c, http.StatusUnauthorized, "未认证")
		return
	}

	u, err := h.userService.GetProfile(userID)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusNotFound, err.Error())
		return
	}

	response.Success(c, u)
}

// UpdateProfile 更新当前用户资料
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == "" {
		response.ErrorWithMessage(c, http.StatusUnauthorized, "未认证")
		return
	}

	var req struct {
		Email  string `json:"email"`
		Avatar string `json:"avatar"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请求参数错误")
		return
	}

	u, err := h.userService.UpdateProfile(userID, req.Email, req.Avatar)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.Success(c, u)
}

// ChangePassword 修改密码
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == "" {
		response.ErrorWithMessage(c, http.StatusUnauthorized, "未认证")
		return
	}

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, "请提供原密码和新密码（至少6位）")
		return
	}

	if err := h.userService.ChangePassword(userID, req.OldPassword, req.NewPassword); err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessWithMessage(c, "密码修改成功", nil)
}
