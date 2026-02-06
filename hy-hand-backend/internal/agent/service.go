package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/hy-hand/backend/internal/container"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/internal/monitoring"
	"github.com/hy-hand/backend/pkg/logger"
	"gorm.io/gorm"
)

// Service Agent 管理服务
type Service struct {
	db               *gorm.DB
	llmService       *llm.ConfigService
	monitor          *monitoring.Service
	logger           logger.Logger
	agents           map[string]Agent // 保留用于跟踪运行中的 Agent（仅记录状态）
	agentsMu         sync.RWMutex
	registryURL      string
	containerManager *container.Manager
}

// NewService 创建 Agent 服务
func NewService(
	db *gorm.DB,
	llmService *llm.ConfigService,
	monitor *monitoring.Service,
	logger logger.Logger,
	registryURL string,
) *Service {
	s := &Service{
		db:          db,
		llmService:  llmService,
		monitor:     monitor,
		logger:      logger,
		agents:      make(map[string]Agent),
		registryURL: registryURL,
	}
	
	// 初始化容器管理器（Agent 统一使用容器模式运行）
	cm, err := container.NewManager(logger)
	if err != nil {
		logger.Error("Failed to initialize container manager: %v", err)
	} else {
		s.containerManager = cm
		logger.Info("Container manager initialized")
	}
	
	// 服务启动时，重置所有 running 状态的 Agent 为 stopped
	// 防止服务重启后状态不同步
	s.resetRunningAgents()
	
	return s
}

// resetRunningAgents 重置所有运行中的 Agent 状态为 stopped
func (s *Service) resetRunningAgents() {
	result := s.db.Model(&models.Agent{}).
		Where("status = ?", "running").
		Update("status", "stopped")
	
	if result.Error != nil {
		s.logger.Warn("Failed to reset running agents: %v", result.Error)
	} else if result.RowsAffected > 0 {
		s.logger.Info("Reset %d running agents to stopped on startup", result.RowsAffected)
	}
}

// CreateAgent 创建 Agent
func (s *Service) CreateAgent(config *models.Agent) error {
	return s.db.Create(config).Error
}

// GetAgent 获取 Agent 配置
func (s *Service) GetAgent(id string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.First(&agent, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// ListAgents 列出所有 Agent
func (s *Service) ListAgents() ([]models.Agent, error) {
	var agents []models.Agent
	if err := s.db.Find(&agents).Error; err != nil {
		return nil, err
	}
	return agents, nil
}

// UpdateAgent 更新 Agent
func (s *Service) UpdateAgent(agent *models.Agent) error {
	return s.db.Save(agent).Error
}

// DeleteAgent 删除 Agent
func (s *Service) DeleteAgent(id string) error {
	// 检查是否为系统 Agent
	agent, err := s.GetAgent(id)
	if err != nil {
		return err
	}
	if agent.IsSystem {
		return fmt.Errorf("cannot delete system agent: %s", agent.Name)
	}

	// 先停止 Agent（如果正在运行）
	if err := s.StopAgent(context.Background(), id); err != nil {
		s.logger.Warn("Failed to stop agent before deletion: %v", err)
	}
	
	return s.db.Delete(&models.Agent{}, "id = ?", id).Error
}

// StartAgent 启动 Agent（统一使用容器模式）
func (s *Service) StartAgent(ctx context.Context, id string) error {
	// 检查容器管理器
	if s.containerManager == nil {
		return fmt.Errorf("container manager not initialized")
	}
	
	// 获取 Agent 配置
	agentConfig, err := s.GetAgent(id)
	if err != nil {
		return fmt.Errorf("failed to get agent config: %w", err)
	}
	
	return s.startAgentInContainer(ctx, agentConfig)
}

// startAgentInContainer 在容器中启动 Agent
func (s *Service) startAgentInContainer(ctx context.Context, agentConfig *models.Agent) error {
	s.logger.Info("Starting agent in container mode: %s", agentConfig.ID)
	
	// 从 Agent config 读取代理配置
	proxy := ""
	if p, ok := agentConfig.Config["proxy"].(string); ok && p != "" {
		proxy = p
	}
	
	// 创建容器配置（只传递最小必要信息，Agent 启动后通过 API 获取完整配置）
	// 不需要分配外部端口，容器只在 Docker 网络内部通信，外部通过 Traefik 路由
	containerConfig := &container.AgentContainerConfig{
		ID:    agentConfig.ID,
		Name:  agentConfig.Name,
		Proxy: proxy,
	}
	
	// 启动容器
	if err := s.containerManager.StartAgent(ctx, containerConfig); err != nil {
		return fmt.Errorf("failed to start agent container: %w", err)
	}
	
	// 更新数据库状态
	agentConfig.Status = "running"
	if err := s.UpdateAgent(agentConfig); err != nil {
		s.logger.Warn("Failed to update agent status in database: %v", err)
	}
	
	s.logger.Info("Agent container started: %s (routed via Traefik)", agentConfig.ID)
	return nil
}

// StopAgent 停止 Agent（容器模式）
func (s *Service) StopAgent(ctx context.Context, id string) error {
	if s.containerManager == nil {
		return fmt.Errorf("container manager not initialized")
	}
	
	s.logger.Info("Stopping agent container: %s", id)
	
	// 停止容器
	if err := s.containerManager.StopAgent(ctx, id); err != nil {
		// 容器可能不存在，记录警告但继续更新数据库
		s.logger.Warn("Failed to stop agent container: %v", err)
	}
	
	// 更新数据库状态
	agentConfig, err := s.GetAgent(id)
	if err == nil {
		agentConfig.Status = "stopped"
		if err := s.UpdateAgent(agentConfig); err != nil {
			s.logger.Warn("Failed to update agent status in database: %v", err)
		}
	}
	
	return nil
}

// GetRunningAgent 获取运行中的 Agent 实例
func (s *Service) GetRunningAgent(id string) (Agent, error) {
	s.agentsMu.RLock()
	defer s.agentsMu.RUnlock()
	
	agentInstance, exists := s.agents[id]
	if !exists {
		return nil, fmt.Errorf("agent not running")
	}
	
	return agentInstance, nil
}

// ExecuteTask 执行任务
func (s *Service) ExecuteTask(ctx context.Context, agentID string, input *TaskInput) (*TaskOutput, error) {
	// 获取运行中的 Agent
	agentInstance, err := s.GetRunningAgent(agentID)
	if err != nil {
		return nil, fmt.Errorf("agent not available: %w", err)
	}
	
	// 执行任务
	return agentInstance.Execute(ctx, input)
}

// HandleHandoff 处理 Handoff 请求
func (s *Service) HandleHandoff(ctx context.Context, handoff *HandoffRequest, input *TaskInput) (*TaskOutput, error) {
	s.logger.Info("Handling handoff to agent: %s, reason: %s", handoff.TargetAgent, handoff.Reason)
	
	// 合并上下文
	if handoff.Context != nil {
		for k, v := range handoff.Context {
			input.Context[k] = v
		}
	}
	
	// 执行目标 Agent
	return s.ExecuteTask(ctx, handoff.TargetAgent, input)
}

// getString 从 map 中安全获取字符串
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// MarkAgentStopped 标记 Agent 为已停止（用于心跳超时回调）
func (s *Service) MarkAgentStopped(agentID string) {
	s.logger.Info("Marking agent as stopped due to heartbeat timeout: %s", agentID)
	
	// 从内存中移除（如果存在）
	s.agentsMu.Lock()
	delete(s.agents, agentID)
	s.agentsMu.Unlock()
	
	// 更新数据库状态
	result := s.db.Model(&models.Agent{}).
		Where("id = ? AND status = ?", agentID, "running").
		Update("status", "stopped")
	
	if result.Error != nil {
		s.logger.Warn("Failed to mark agent as stopped: %v", result.Error)
	} else if result.RowsAffected > 0 {
		s.logger.Info("Agent %s marked as stopped in database", agentID)
	}
}

// GetAgentContainerStatus 获取 Agent 容器状态
func (s *Service) GetAgentContainerStatus(ctx context.Context, agentID string) (string, error) {
	if s.containerManager == nil {
		return "", fmt.Errorf("container manager not available")
	}
	return s.containerManager.GetAgentStatus(ctx, agentID)
}

// GetAgentLogs 获取 Agent 日志（仅容器模式）
func (s *Service) GetAgentLogs(ctx context.Context, agentID string, tail int) (string, error) {
	if s.containerManager == nil {
		return "", fmt.Errorf("container manager not available")
	}
	return s.containerManager.GetAgentLogs(ctx, agentID, tail)
}

// ListAgentContainers 列出所有 Agent 容器（仅容器模式）
func (s *Service) ListAgentContainers(ctx context.Context) ([]container.AgentContainerInfo, error) {
	if s.containerManager == nil {
		return nil, fmt.Errorf("container manager not available")
	}
	return s.containerManager.ListAgentContainers(ctx)
}

// Close 关闭服务，清理资源
func (s *Service) Close() error {
	if s.containerManager != nil {
		return s.containerManager.Close()
	}
	return nil
}
