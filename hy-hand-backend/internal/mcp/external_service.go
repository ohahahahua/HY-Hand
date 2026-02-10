package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
)

// IssueExternalMCPID 生成外部 MCP 稳定标识（由平台签发）
func (s *Service) IssueExternalMCPID() string {
	return uuid.New().String()
}

// RegisterExternalMCP 注册外部 MCP Server（Push 模式）
// 1. 检查 external_mcp_id 是否已注册（幂等）
// 2. 调用 MCP URL 通过标准协议拉取信息
// 3. 生成 mcp_token
// 4. 保存到数据库
func (s *Service) RegisterExternalMCP(url string, externalMCPID string, versionToken string) (*models.MCPServer, string, bool, error) {
	if externalMCPID == "" {
		return nil, "", false, fmt.Errorf("external_mcp_id 不能为空")
	}

	// 优先按 external_mcp_id 检查是否已注册
	var existing models.MCPServer
	err := s.db.Where("source = ? AND external_mcp_id = ?", models.MCPSourcePush, externalMCPID).First(&existing).Error
	if err == nil {
		// 已存在且 URL 未变化，直接返回已有记录（幂等）
		if existing.URL == url {
			return &existing, existing.MCPToken, false, nil
		}

		// URL 变化：按最新 URL 重新拉取并更新信息
		parsed, parseErr := ParseServerFromURL(url)
		if parseErr != nil {
			return nil, "", false, fmt.Errorf("无法从 MCP URL 拉取信息: %w", parseErr)
		}
		config, toolsHash, toolsCount := buildMCPConfigAndStats(parsed)
		now := time.Now()
		updates := map[string]interface{}{
			"name":           parsed.Name,
			"description":    parsed.Description,
			"url":            url,
			"config":         config,
			"version_token":  versionToken,
			"tools_hash":     toolsHash,
			"tools_count":    toolsCount,
			"last_heartbeat": &now,
			"enabled":        true,
		}
		if updateErr := s.db.Model(&existing).Updates(updates).Error; updateErr != nil {
			return nil, "", false, fmt.Errorf("更新已注册 MCP Server 失败: %w", updateErr)
		}

		if reloadErr := s.db.First(&existing, "id = ?", existing.ID).Error; reloadErr != nil {
			return nil, "", false, fmt.Errorf("读取更新后的 MCP Server 失败: %w", reloadErr)
		}
		return &existing, existing.MCPToken, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", false, fmt.Errorf("查询 MCP Server 失败: %w", err)
	}

	// 向后兼容：历史数据可能尚未设置 external_mcp_id，此时按 URL 兜底匹配并绑定 external_mcp_id
	var byURL models.MCPServer
	urlErr := s.db.Where("url = ? AND source = ?", url, models.MCPSourcePush).First(&byURL).Error
	if urlErr == nil {
		updates := map[string]interface{}{
			"external_mcp_id": externalMCPID,
			"version_token":   versionToken,
		}
		if bindErr := s.db.Model(&byURL).Updates(updates).Error; bindErr != nil {
			return nil, "", false, fmt.Errorf("绑定 external_mcp_id 失败: %w", bindErr)
		}
		if reloadErr := s.db.First(&byURL, "id = ?", byURL.ID).Error; reloadErr != nil {
			return nil, "", false, fmt.Errorf("读取 MCP Server 失败: %w", reloadErr)
		}
		return &byURL, byURL.MCPToken, false, nil
	}
	if !errors.Is(urlErr, gorm.ErrRecordNotFound) {
		return nil, "", false, fmt.Errorf("按 URL 查询 MCP Server 失败: %w", urlErr)
	}

	// 调用 MCP URL 拉取信息
	s.log.Info("正在从 MCP URL 拉取信息: %s", url)
	parsed, err := ParseServerFromURL(url)
	if err != nil {
		s.log.Error("从 MCP URL 拉取信息失败: url=%s, error=%v", url, err)
		return nil, "", false, fmt.Errorf("无法从 MCP URL 拉取信息: %w", err)
	}
	s.log.Info("从 MCP URL 拉取信息成功: name=%s, tools=%d", parsed.Name, len(parsed.Tools))

	// 生成 MCP Token
	token, err := generateSecureToken()
	if err != nil {
		return nil, "", false, fmt.Errorf("生成 Token 失败: %w", err)
	}

	config, toolsHash, toolsCount := buildMCPConfigAndStats(parsed)

	now := time.Now()
	server := &models.MCPServer{
		ID:            uuid.New().String(),
		Name:          parsed.Name,
		Description:   parsed.Description,
		URL:           url,
		Type:          "external",
		Config:        config,
		Enabled:       true,
		Source:        models.MCPSourcePush,
		ExternalMCPID: externalMCPID,
		MCPToken:      token,
		VersionToken:  versionToken,
		LastHeartbeat: &now,
		ToolsHash:     toolsHash,
		ToolsCount:    toolsCount,
	}

	if err := s.db.Create(server).Error; err != nil {
		return nil, "", false, fmt.Errorf("保存 MCP Server 失败: %w", err)
	}

	return server, token, true, nil
}

// HandleHeartbeat 处理心跳请求（Push 模式）
// 1. 更新 last_heartbeat
// 2. 比对 version_token
// 3. 变化时重新拉取
// 4. 恢复 Enabled 状态
func (s *Service) HandleHeartbeat(server *models.MCPServer, versionToken string) (bool, int, error) {
	now := time.Now()
	updates := map[string]interface{}{
		"last_heartbeat": now,
	}

	// 如果之前因超时被禁用，恢复启用
	if !server.Enabled {
		updates["enabled"] = true
	}

	refreshed := false
	toolsCount := server.ToolsCount

	// 比对 version_token
	if versionToken != "" && versionToken != server.VersionToken {
		// 版本变化，重新拉取
		parsed, err := ParseServerFromURL(server.URL)
		if err != nil {
			// 拉取失败，仍然更新心跳时间
			s.db.Model(server).Updates(updates)
			return false, toolsCount, fmt.Errorf("重新拉取 MCP 信息失败: %w", err)
		}

		// 更新信息
		newToolsHash := computeToolsHash(parsed.Tools)
		config := models.JSONB{}
		if parsed.Config != nil {
			config = models.JSONB(parsed.Config)
		}
		if parsed.Tools != nil {
			toolsJSON, _ := json.Marshal(parsed.Tools)
			var toolsInterface []interface{}
			json.Unmarshal(toolsJSON, &toolsInterface)
			config["tools"] = toolsInterface
		}

		updates["name"] = parsed.Name
		updates["description"] = parsed.Description
		updates["config"] = config
		updates["version_token"] = versionToken
		updates["tools_hash"] = newToolsHash
		updates["tools_count"] = len(parsed.Tools)
		refreshed = true
		toolsCount = len(parsed.Tools)
	}

	if err := s.db.Model(server).Updates(updates).Error; err != nil {
		return false, toolsCount, fmt.Errorf("更新心跳信息失败: %w", err)
	}

	return refreshed, toolsCount, nil
}

// buildMCPConfigAndStats 生成 config、toolsHash 和 toolsCount
func buildMCPConfigAndStats(parsed *ParsedServerInfo) (models.JSONB, string, int) {
	config := models.JSONB{}
	if parsed.Config != nil {
		config = models.JSONB(parsed.Config)
	}
	if parsed.Tools != nil {
		toolsJSON, _ := json.Marshal(parsed.Tools)
		var toolsInterface []interface{}
		_ = json.Unmarshal(toolsJSON, &toolsInterface)
		config["tools"] = toolsInterface
	}
	return config, computeToolsHash(parsed.Tools), len(parsed.Tools)
}

// UnregisterExternalMCP 注销外部 MCP Server（Push 模式）
func (s *Service) UnregisterExternalMCP(serverID string) error {
	// 先删除绑定关系
	s.db.Where("mcp_server_id = ?", serverID).Delete(&models.AgentMCPServerBinding{})
	// 再删除 MCP Server
	return s.db.Delete(&models.MCPServer{}, "id = ?", serverID).Error
}

// GetMCPServerByToken 根据 MCP Token 查找 MCP Server
func (s *Service) GetMCPServerByToken(token string) (*models.MCPServer, error) {
	var server models.MCPServer
	if err := s.db.Where("mcp_token = ?", token).First(&server).Error; err != nil {
		return nil, err
	}
	return &server, nil
}

// StartHeartbeatChecker 启动心跳超时检测 goroutine
// 定期扫描 source=push 的 MCP Server，超时未心跳则标记 Enabled=false
func (s *Service) StartHeartbeatChecker(ctx context.Context, timeoutSeconds int) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 180
	}

	go func() {
		ticker := time.NewTicker(60 * time.Second) // 每分钟检查一次
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				s.log.Info("MCP 心跳超时检测已停止")
				return
			case <-ticker.C:
				s.checkHeartbeatTimeouts(timeoutSeconds)
			}
		}
	}()

	s.log.Info("MCP 心跳超时检测已启动 (超时: %ds)", timeoutSeconds)
}

// checkHeartbeatTimeouts 检查心跳超时
func (s *Service) checkHeartbeatTimeouts(timeoutSeconds int) {
	threshold := time.Now().Add(-time.Duration(timeoutSeconds) * time.Second)
	result := s.db.Model(&models.MCPServer{}).
		Where("source = ? AND enabled = ? AND last_heartbeat IS NOT NULL AND last_heartbeat < ?",
			models.MCPSourcePush, true, threshold).
		Update("enabled", false)

	if result.RowsAffected > 0 {
		s.log.Info("MCP 心跳超时：已禁用 %d 个 MCP Server", result.RowsAffected)
	}
}

// RefreshMCPServer 手动刷新 MCP Server 信息（从 URL 重新拉取）
func (s *Service) RefreshMCPServer(serverID string) (*models.MCPServer, bool, error) {
	server, err := s.GetMCPServer(serverID)
	if err != nil {
		return nil, false, fmt.Errorf("MCP Server 不存在: %w", err)
	}

	parsed, err := ParseServerFromURL(server.URL)
	if err != nil {
		return nil, false, fmt.Errorf("拉取 MCP 信息失败: %w", err)
	}

	newHash := computeToolsHash(parsed.Tools)
	changed := newHash != server.ToolsHash

	// 更新信息
	config := models.JSONB{}
	if parsed.Config != nil {
		config = models.JSONB(parsed.Config)
	}
	if parsed.Tools != nil {
		toolsJSON, _ := json.Marshal(parsed.Tools)
		var toolsInterface []interface{}
		json.Unmarshal(toolsJSON, &toolsInterface)
		config["tools"] = toolsInterface
	}
	if parsed.Version != "" {
		config["server_version"] = parsed.Version
	}

	now := time.Now()
	updates := map[string]interface{}{
		"name":            parsed.Name,
		"description":     parsed.Description,
		"config":          config,
		"tools_hash":      newHash,
		"tools_count":     len(parsed.Tools),
		"last_pull_at":    &now,
		"last_pull_error": "",
	}

	if err := s.db.Model(server).Updates(updates).Error; err != nil {
		return nil, false, fmt.Errorf("保存刷新结果失败: %w", err)
	}

	// 重新读取最新记录
	server, _ = s.GetMCPServer(serverID)
	return server, changed, nil
}

// generateSecureToken 生成安全的随机 Token
func generateSecureToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// computeToolsHash 计算 tools 列表的 hash
func computeToolsHash(tools []ToolInfo) string {
	if len(tools) == 0 {
		return ""
	}
	data, err := json.Marshal(tools)
	if err != nil {
		return ""
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:16])
}
