package mcp

import (
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/gorm"
)

// Service MCP 管理服务
type Service struct {
	db  *gorm.DB
	log logger.Logger
}

// NewService 创建 MCP 服务
func NewService(db *gorm.DB) *Service {
	return &Service{
		db:  db,
		log: logger.NewLogger("info"),
	}
}

// CreateMCPServer 创建 MCP Server
func (s *Service) CreateMCPServer(server *models.MCPServer) error {
	return s.db.Create(server).Error
}

// GetMCPServer 获取 MCP Server
func (s *Service) GetMCPServer(id string) (*models.MCPServer, error) {
	var server models.MCPServer
	if err := s.db.First(&server, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &server, nil
}

// ListMCPServers 列出所有 MCP Server
func (s *Service) ListMCPServers() ([]models.MCPServer, error) {
	var servers []models.MCPServer
	if err := s.db.Find(&servers).Error; err != nil {
		return nil, err
	}
	return servers, nil
}

// UpdateMCPServer 更新 MCP Server
func (s *Service) UpdateMCPServer(server *models.MCPServer) error {
	return s.db.Save(server).Error
}

// DeleteMCPServer 删除 MCP Server
func (s *Service) DeleteMCPServer(id string) error {
	return s.db.Delete(&models.MCPServer{}, "id = ?", id).Error
}

// BindAgentToMCPServer 绑定 Agent 到 MCP Server
func (s *Service) BindAgentToMCPServer(binding *models.AgentMCPServerBinding) error {
	// 检查是否已存在绑定
	var existing models.AgentMCPServerBinding
	err := s.db.Where("agent_id = ? AND mcp_server_id = ?", binding.AgentID, binding.MCPServerID).First(&existing).Error
	if err == nil {
		// 已存在，更新
		binding.ID = existing.ID
		return s.db.Save(binding).Error
	}

	// 不存在，创建
	return s.db.Create(binding).Error
}

// UnbindAgentFromMCPServer 解绑 Agent 和 MCP Server
func (s *Service) UnbindAgentFromMCPServer(agentID, mcpServerID string) error {
	return s.db.Where("agent_id = ? AND mcp_server_id = ?", agentID, mcpServerID).
		Delete(&models.AgentMCPServerBinding{}).Error
}

// GetAgentMCPServers 获取 Agent 绑定的所有 MCP Server
func (s *Service) GetAgentMCPServers(agentID string) ([]models.MCPServer, error) {
	var servers []models.MCPServer
	err := s.db.
		Joins("INNER JOIN agent_mcp_bindings ON agent_mcp_bindings.mcp_server_id = mcp_servers.id").
		Where("agent_mcp_bindings.agent_id = ? AND agent_mcp_bindings.enabled = ?", agentID, true).
		Order("agent_mcp_bindings.priority ASC").
		Find(&servers).Error
	
	if err != nil {
		return nil, err
	}
	return servers, nil
}

// GetMCPServerAgents 获取 MCP Server 绑定的所有 Agent
func (s *Service) GetMCPServerAgents(mcpServerID string) ([]models.Agent, error) {
	var agents []models.Agent
	err := s.db.
		Joins("INNER JOIN agent_mcp_bindings ON agent_mcp_bindings.agent_id = agents.id").
		Where("agent_mcp_bindings.mcp_server_id = ? AND agent_mcp_bindings.enabled = ?", mcpServerID, true).
		Order("agent_mcp_bindings.priority ASC").
		Find(&agents).Error
	
	if err != nil {
		return nil, err
	}
	return agents, nil
}

// GetBindings 获取 Agent 的所有绑定关系
func (s *Service) GetBindings(agentID string) ([]models.AgentMCPServerBinding, error) {
	var bindings []models.AgentMCPServerBinding
	err := s.db.
		Preload("MCPServer").
		Where("agent_id = ?", agentID).
		Order("priority ASC").
		Find(&bindings).Error
	
	if err != nil {
		return nil, err
	}
	return bindings, nil
}
