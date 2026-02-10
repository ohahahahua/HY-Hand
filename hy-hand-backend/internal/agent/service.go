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
	
	// 服务启动时，检查所有标记为 running 的 Agent 健康状态：
	// - 如果容器不健康：
	//   - 普通 Agent：标记为 stopped
	//   - 系统 Agent：尝试自动重启一次，失败则标记为 stopped
	// - 如果 Docker 客户端不可用：保持原有行为，将 running 全部置为 stopped
	s.reconcileAgentsOnStartup(context.Background())
	
	return s
}

// reconcileAgentsOnStartup 在服务启动时对 Agent 状态进行校正
// 1. 对所有标记为 running 的 Agent 做健康检查
// 2. 不健康的普通 Agent 标记为 stopped
// 3. 不健康的系统 Agent 尝试自动重启一次，失败则标记为 stopped
// 4. 如果容器管理器不可用，则退回到全部置为 stopped 的安全策略
func (s *Service) reconcileAgentsOnStartup(ctx context.Context) {
	// 如果容器管理器不可用，无法做健康检查，退回到原有行为
	if s.containerManager == nil {
		result := s.db.Model(&models.Agent{}).
			Where("status = ?", "running").
			Update("status", "stopped")

		if result.Error != nil {
			s.logger.Warn("Failed to reset running agents (no container manager): %v", result.Error)
		} else if result.RowsAffected > 0 {
			s.logger.Info("Reset %d running agents to stopped on startup (no container manager)", result.RowsAffected)
		}
		return
	}

	var runningAgents []models.Agent
	if err := s.db.Where("status = ?", "running").Find(&runningAgents).Error; err != nil {
		s.logger.Warn("Failed to query running agents on startup: %v", err)
		return
	}

	if len(runningAgents) == 0 {
		s.logger.Info("No running agents found on startup, nothing to reconcile")
		return
	}

	s.logger.Info("Reconciling %d running agent(s) on startup", len(runningAgents))

	for _, ag := range runningAgents {
		status, err := s.containerManager.GetAgentStatus(ctx, ag.ID)
		healthy := (err == nil && status == "running")

		if healthy {
			s.logger.Info("Agent %s (%s) is healthy (container status=%s), keep running", ag.ID, ag.Name, status)
			continue
		}

		// 容器不健康
		if ag.IsSystem {
			s.logger.Warn("System agent %s (%s) is unhealthy (container status=%s, err=%v), trying to auto-start once", ag.ID, ag.Name, status, err)
			if err := s.startAgentInContainer(ctx, &ag); err != nil {
				s.logger.Error("Failed to auto-start system agent %s (%s): %v", ag.ID, ag.Name, err)
				// 自动启动失败，则标记为 stopped
				s.MarkAgentStopped(ag.ID)
			} else {
				s.logger.Info("System agent %s (%s) auto-started successfully on startup", ag.ID, ag.Name)
			}
			continue
		}

		// 普通 Agent：不健康则标记为 stopped
		s.logger.Info("Agent %s (%s) is unhealthy (container status=%s, err=%v), marking as stopped", ag.ID, ag.Name, status, err)
		s.MarkAgentStopped(ag.ID)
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

	// 如果对应容器已经在运行，直接同步数据库状态为 running，避免状态不一致
	if status, err := s.containerManager.GetAgentStatus(ctx, id); err == nil && status == "running" {
		s.logger.Info("Agent container already running for %s, syncing status to 'running'", id)
		agentConfig.Status = "running"
		if err := s.UpdateAgent(agentConfig); err != nil {
			s.logger.Warn("Failed to sync agent status in database: %v", err)
		}
		return nil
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

// AutoStartSystemAgents 自动启动所有系统 Agent
// 在服务启动后调用，让系统 Agent 自动上线
func (s *Service) AutoStartSystemAgents(ctx context.Context) {
	var systemAgents []models.Agent
	if err := s.db.Where("is_system = ?", true).Find(&systemAgents).Error; err != nil {
		s.logger.Warn("Failed to query system agents for auto-start: %v", err)
		return
	}

	if len(systemAgents) == 0 {
		s.logger.Info("No system agents found for auto-start")
		return
	}

	s.logger.Info("Auto-starting %d system agent(s)...", len(systemAgents))

	for _, agent := range systemAgents {
		// 检查是否配置了 LLM（没有 LLM 配置的系统 Agent 无法正常工作，跳过）
		llmConfigID := getString(agent.Config, "llm_config_id")
		if llmConfigID == "" {
			s.logger.Warn("System agent %s (%s) has no LLM config, skipping auto-start", agent.Name, agent.ID)
			continue
		}

		s.logger.Info("Auto-starting system agent: %s (%s)", agent.Name, agent.ID)
		if err := s.StartAgent(ctx, agent.ID); err != nil {
			s.logger.Error("Failed to auto-start system agent %s: %v", agent.ID, err)
		} else {
			s.logger.Info("System agent %s auto-started successfully", agent.ID)
		}
	}
}

// Close 关闭服务，清理资源
func (s *Service) Close() error {
	if s.containerManager != nil {
		return s.containerManager.Close()
	}
	return nil
}
