package user

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/config"
	"github.com/hy-hand/backend/internal/database/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// TokenPair access + refresh token 对
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Claims JWT 自定义声明
type Claims struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// Service 用户服务
type Service struct {
	db     *gorm.DB
	jwtCfg config.JWTConfig
}

// NewService 创建用户服务
func NewService(db *gorm.DB, jwtCfg config.JWTConfig) *Service {
	return &Service{db: db, jwtCfg: jwtCfg}
}

// Register 用户注册
func (s *Service) Register(username, email, password string) (*models.User, error) {
	if username == "" || password == "" {
		return nil, errors.New("用户名和密码不能为空")
	}
	if len(password) < 6 {
		return nil, errors.New("密码长度不能少于6位")
	}

	var count int64
	s.db.Model(&models.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		return nil, errors.New("用户名已存在")
	}

	if email != "" {
		s.db.Model(&models.User{}).Where("email = ?", email).Count(&count)
		if count > 0 {
			return nil, errors.New("邮箱已被使用")
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("密码加密失败: %w", err)
	}

	user := &models.User{
		ID:           uuid.New().String(),
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		Role:         models.RoleUser,
		Status:       models.UserStatusActive,
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}

	return user, nil
}

// Login 用户登录，返回 token 对
func (s *Service) Login(username, password string) (*models.User, *TokenPair, error) {
	var user models.User
	if err := s.db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, errors.New("用户名或密码错误")
		}
		return nil, nil, fmt.Errorf("查询用户失败: %w", err)
	}

	if !user.IsActive() {
		return nil, nil, errors.New("账户已被禁用")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, nil, errors.New("用户名或密码错误")
	}

	tokens, err := s.generateTokenPair(&user)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now()
	s.db.Model(&user).Update("last_login_at", now)
	user.LastLoginAt = &now

	return &user, tokens, nil
}

// RefreshToken 刷新 access token
func (s *Service) RefreshToken(refreshToken string) (*TokenPair, error) {
	claims, err := s.parseToken(refreshToken)
	if err != nil {
		return nil, errors.New("refresh token 无效或已过期")
	}

	var user models.User
	if err := s.db.First(&user, "id = ?", claims.UserID).Error; err != nil {
		return nil, errors.New("用户不存在")
	}

	if !user.IsActive() {
		return nil, errors.New("账户已被禁用")
	}

	return s.generateTokenPair(&user)
}

// GetProfile 获取用户资料
func (s *Service) GetProfile(userID string) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("用户不存在")
		}
		return nil, err
	}
	return &user, nil
}

// UpdateProfile 更新用户资料（用户自行修改）
func (s *Service) UpdateProfile(userID string, email, avatar string) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		return nil, errors.New("用户不存在")
	}

	updates := map[string]interface{}{}
	if email != "" && email != user.Email {
		var count int64
		s.db.Model(&models.User{}).Where("email = ? AND id != ?", email, userID).Count(&count)
		if count > 0 {
			return nil, errors.New("邮箱已被使用")
		}
		updates["email"] = email
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}

	if len(updates) > 0 {
		if err := s.db.Model(&user).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("更新资料失败: %w", err)
		}
	}

	s.db.First(&user, "id = ?", userID)
	return &user, nil
}

// ChangePassword 修改密码
func (s *Service) ChangePassword(userID, oldPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return errors.New("新密码长度不能少于6位")
	}

	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		return errors.New("用户不存在")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("原密码错误")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败: %w", err)
	}

	return s.db.Model(&user).Update("password_hash", string(hash)).Error
}

// --- 管理员操作 ---

// ListUsers 获取用户列表
func (s *Service) ListUsers() ([]models.User, error) {
	var users []models.User
	if err := s.db.Order("created_at DESC").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// GetUser 获取单个用户
func (s *Service) GetUser(userID string) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("用户不存在")
		}
		return nil, err
	}
	return &user, nil
}

// CreateUser 管理员创建用户
func (s *Service) CreateUser(username, email, password, role string) (*models.User, error) {
	if username == "" || password == "" {
		return nil, errors.New("用户名和密码不能为空")
	}
	if len(password) < 6 {
		return nil, errors.New("密码长度不能少于6位")
	}
	if role == "" {
		role = models.RoleUser
	}
	if role != models.RoleAdmin && role != models.RoleUser {
		return nil, errors.New("无效的角色类型")
	}

	var count int64
	s.db.Model(&models.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		return nil, errors.New("用户名已存在")
	}

	if email != "" {
		s.db.Model(&models.User{}).Where("email = ?", email).Count(&count)
		if count > 0 {
			return nil, errors.New("邮箱已被使用")
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("密码加密失败: %w", err)
	}

	user := &models.User{
		ID:           uuid.New().String(),
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		Role:         role,
		Status:       models.UserStatusActive,
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}

	return user, nil
}

// UpdateUser 管理员更新用户
func (s *Service) UpdateUser(userID string, email, role, status string) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		return nil, errors.New("用户不存在")
	}

	updates := map[string]interface{}{}

	if email != "" && email != user.Email {
		var count int64
		s.db.Model(&models.User{}).Where("email = ? AND id != ?", email, userID).Count(&count)
		if count > 0 {
			return nil, errors.New("邮箱已被使用")
		}
		updates["email"] = email
	}

	if role != "" && role != user.Role {
		if role != models.RoleAdmin && role != models.RoleUser {
			return nil, errors.New("无效的角色类型")
		}
		updates["role"] = role
	}

	if status != "" && status != user.Status {
		if status != models.UserStatusActive && status != models.UserStatusDisabled {
			return nil, errors.New("无效的状态")
		}
		updates["status"] = status
	}

	if len(updates) > 0 {
		if err := s.db.Model(&user).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("更新用户失败: %w", err)
		}
	}

	s.db.First(&user, "id = ?", userID)
	return &user, nil
}

// DeleteUser 删除用户（不允许删除自己）
func (s *Service) DeleteUser(userID, operatorID string) error {
	if userID == operatorID {
		return errors.New("不能删除自己的账户")
	}

	var user models.User
	if err := s.db.First(&user, "id = ?", userID).Error; err != nil {
		return errors.New("用户不存在")
	}

	return s.db.Delete(&user).Error
}

// ResetPassword 管理员重置用户密码
func (s *Service) ResetPassword(userID, newPassword string) error {
	if len(newPassword) < 6 {
		return errors.New("新密码长度不能少于6位")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败: %w", err)
	}

	result := s.db.Model(&models.User{}).Where("id = ?", userID).Update("password_hash", string(hash))
	if result.RowsAffected == 0 {
		return errors.New("用户不存在")
	}
	return result.Error
}

// --- JWT 工具方法 ---

func (s *Service) generateTokenPair(user *models.User) (*TokenPair, error) {
	accessExpiry := time.Duration(s.jwtCfg.AccessExpiry) * time.Hour
	refreshExpiry := time.Duration(s.jwtCfg.RefreshExpiry) * 24 * time.Hour

	accessClaims := &Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(accessExpiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID,
		},
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessStr, err := accessToken.SignedString([]byte(s.jwtCfg.Secret))
	if err != nil {
		return nil, fmt.Errorf("生成 access token 失败: %w", err)
	}

	refreshClaims := &Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(refreshExpiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID,
		},
	}

	refreshTokenObj := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshStr, err := refreshTokenObj.SignedString([]byte(s.jwtCfg.Secret))
	if err != nil {
		return nil, fmt.Errorf("生成 refresh token 失败: %w", err)
	}

	return &TokenPair{
		AccessToken:  accessStr,
		RefreshToken: refreshStr,
		ExpiresIn:    int64(accessExpiry.Seconds()),
	}, nil
}

// ParseToken 解析并验证 JWT token（公开方法，供中间件使用）
func (s *Service) ParseToken(tokenStr string) (*Claims, error) {
	return s.parseToken(tokenStr)
}

func (s *Service) parseToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.jwtCfg.Secret), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}
