package agent

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"sync"
	"time"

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
	bootstrapTokens sync.Map // Agent ID -> 本次容器启动凭证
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
	
	// 服务启动时，停掉所有旧容器并将状态置为 stopped：
	// 因为后端重启后 Registry 是全新的，旧容器无法与新 Registry 通信。
	// 系统 Agent 后续由 AutoStartSystemAgents 创建新容器并重新注册。
	s.reconcileAgentsOnStartup(context.Background())
	
	return s
}

// reconcileAgentsOnStartup 在服务启动时对 Agent 状态进行校正
//
// 核心问题：后端重启后 Registry 是全新的（内存态），但旧容器可能还活着。
// 旧容器连接的是上一轮的 Registry，新 Registry 不认识它们。
// 因此必须停掉旧容器，后续由 AutoStartSystemAgents 创建新容器重新注册。
//
// 逻辑：
// 1. 所有标记为 running 的 Agent，停掉旧容器并标记为 stopped
// 2. 系统 Agent 后续由 AutoStartSystemAgents 重新启动（会创建新容器并注册到新 Registry）
// 3. 普通 Agent 保持 stopped，需用户手动上线
// 4. 如果容器管理器不可用，直接将数据库中的 running 置为 stopped
func (s *Service) reconcileAgentsOnStartup(ctx context.Context) {
	// 如果容器管理器不可用，直接置 stopped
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

	s.logger.Info("Reconciling %d running agent(s) on startup: stopping old containers", len(runningAgents))

	for _, ag := range runningAgents {
		// 无论容器是否还在运行，都先尝试停掉旧容器
		// 因为旧容器连接的是旧 Registry，留着会导致状态混乱
		s.logger.Info("Stopping old container for agent %s (%s) on startup", ag.ID, ag.Name)
		if err := s.containerManager.StopAgent(ctx, ag.ID); err != nil {
			// 容器可能已经不存在（AutoRemove），忽略错误
			s.logger.Info("Old container for agent %s not found or already stopped: %v", ag.ID, err)
		}

		// 标记为 stopped
		s.MarkAgentStopped(ag.ID)

		if ag.IsSystem {
			s.logger.Info("System agent %s (%s) will be auto-started later by AutoStartSystemAgents", ag.ID, ag.Name)
		}
	}
}

// CreateAgent 创建 Agent
func (s *Service) CreateAgent(config *models.Agent) error {
	return s.db.Create(config).Error
}

// LoadKnowledge returns the immutable passages bound to an Agent.
func (s *Service) LoadKnowledge(revision string) (models.JSONRaw, error) {
	var item models.KnowledgeRevision
	if err := s.db.First(&item, "revision = ?", revision).Error; err != nil {
		return nil, err
	}
	return item.Sections, nil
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
		BootstrapToken: rand.Text(),
		ID:    agentConfig.ID,
		Name:  agentConfig.Name,
		Proxy: proxy,
	}
	
	// 启动容器
	s.bootstrapTokens.Store(agentConfig.ID, containerConfig.BootstrapToken)
	if err := s.containerManager.StartAgent(ctx, containerConfig); err != nil {
		s.bootstrapTokens.CompareAndDelete(agentConfig.ID, containerConfig.BootstrapToken)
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
	s.bootstrapTokens.Delete(id)
	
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

func getBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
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

// AutoStartSystemAgents 自动启动系统 Agent 及开启 auto_start_on_boot 的普通 Agent
// 在服务启动后异步调用，让这些 Agent 自动上线。
// reconcileAgentsOnStartup 已将不健康的 Agent 标记为 stopped，本函数负责重新启动它们。
func (s *Service) AutoStartSystemAgents(ctx context.Context) {
	// 等待一小段时间，让 Docker 清理完旧容器、让其他服务就绪
	time.Sleep(3 * time.Second)

	var allAgents []models.Agent
	if err := s.db.Find(&allAgents).Error; err != nil {
		s.logger.Warn("Failed to query agents for auto-start: %v", err)
		return
	}

	var toStart []models.Agent
	for _, agent := range allAgents {
		// 系统 Agent 或 config.auto_start_on_boot = true 的普通 Agent
		if agent.IsSystem {
			toStart = append(toStart, agent)
		} else if getBool(agent.Config, "auto_start_on_boot") {
			toStart = append(toStart, agent)
		}
	}

	if len(toStart) == 0 {
		s.logger.Info("No agents found for auto-start")
		return
	}

	s.logger.Info("Auto-starting %d agent(s) (system + auto_start_on_boot)...", len(toStart))

	for _, agent := range toStart {
		// 已经在运行的跳过
		if agent.Status == "running" {
			s.logger.Info("Agent %s (%s) is already running, skipping", agent.Name, agent.ID)
			continue
		}

		// 检查是否配置了 LLM（没有 LLM 配置的 Agent 无法正常工作，跳过）
		llmConfigID := getString(agent.Config, "llm_config_id")
		if llmConfigID == "" {
			s.logger.Warn("Agent %s (%s) has no LLM config, skipping auto-start", agent.Name, agent.ID)
			continue
		}

		s.logger.Info("Auto-starting agent: %s (%s)", agent.Name, agent.ID)
		if err := s.StartAgent(ctx, agent.ID); err != nil {
			s.logger.Error("Failed to auto-start agent %s: %v", agent.ID, err)
		} else {
			s.logger.Info("Agent %s auto-started successfully", agent.ID)
		}
	}
}

func (s *Service) ValidBootstrapToken(id, token string) bool {
	expected, ok := s.bootstrapTokens.Load(id)
	return ok && token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(expected.(string))) == 1
}

// Close 关闭服务，清理资源
func (s *Service) Close() error {
	if s.containerManager != nil {
		return s.containerManager.Close()
	}
	return nil
}
