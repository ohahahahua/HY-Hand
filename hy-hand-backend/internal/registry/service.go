package registry

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/hy-hand/backend/internal/a2a"
	"github.com/hy-hand/backend/pkg/logger"
)

// AgentExpiredCallback Agent 过期时的回调函数类型
type AgentExpiredCallback func(agentID string)

// Service Registry 服务
type Service struct {
	agents            map[string]*AgentEntry
	routes            map[string]*RouteEntry  // 路由表: path -> agent
	mu                sync.RWMutex
	logger            logger.Logger
	stopCh            chan struct{}
	cleanupInterval   time.Duration
	heartbeatTimeout  time.Duration
	onAgentExpired    AgentExpiredCallback  // Agent 过期时的回调
	traefikSync       *TraefikSync          // Traefik 配置同步器
}

// AgentEntry Agent 注册条目
type AgentEntry struct {
	Card          *a2a.AgentCard
	LastHeartbeat time.Time
	RegisteredAt  time.Time
}

// RouteEntry 路由条目
type RouteEntry struct {
	AgentID     string    `json:"agent_id"`
	Path        string    `json:"path"`        // 路由路径，如 /agents/my-agent
	TargetURL   string    `json:"target_url"`  // 目标 URL
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// NewService 创建 Registry 服务
func NewService(logger logger.Logger) *Service {
	// Traefik 配置文件路径（从环境变量读取，默认为容器内路径）
	traefikConfigPath := os.Getenv("TRAEFIK_CONFIG_PATH")
	if traefikConfigPath == "" {
		traefikConfigPath = "/etc/traefik/dynamic/agents.json"
	}

	// 心跳超时：Agent 超过此时长未发送心跳则从 Registry 移除并标记下线
	// 默认 120 秒（Agent 每 15 秒发一次，允许约 8 次缺失），过短会导致频繁误下线
	heartbeatTimeout := 120 * time.Second
	if v := os.Getenv("REGISTRY_HEARTBEAT_TIMEOUT"); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			heartbeatTimeout = time.Duration(sec) * time.Second
		}
	}
	
	return &Service{
		agents:           make(map[string]*AgentEntry),
		routes:           make(map[string]*RouteEntry),
		logger:           logger,
		stopCh:           make(chan struct{}),
		cleanupInterval:  30 * time.Second,
		heartbeatTimeout: heartbeatTimeout,
		traefikSync:      NewTraefikSync(traefikConfigPath, logger),
	}
}

// SetAgentExpiredCallback 设置 Agent 过期时的回调
func (s *Service) SetAgentExpiredCallback(callback AgentExpiredCallback) {
	s.onAgentExpired = callback
}

// Start 启动 Registry
func (s *Service) Start(ctx context.Context) error {
	s.logger.Info("Starting Registry service (heartbeat_timeout=%v)", s.heartbeatTimeout)
	
	// 启动清理协程
	go s.cleanupLoop()
	
	return nil
}

// Stop 停止 Registry
func (s *Service) Stop(ctx context.Context) error {
	s.logger.Info("Stopping Registry service")
	close(s.stopCh)
	return nil
}

// Register 注册 Agent
func (s *Service) Register(card *a2a.AgentCard) error {
	s.mu.Lock()
	
	s.logger.Info("Registering agent: %s (%s)", card.Name, card.ID)
	
	// 验证 Agent Card
	if err := s.validateCard(card); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("invalid agent card: %w", err)
	}
	
	now := time.Now()
	
	// 计算容器内部地址（Traefik 通过 Docker 网络直接访问容器）
	// Agent 容器名格式为 agent-{id}，内部端口固定为 8080
	internalURL := fmt.Sprintf("http://agent-%s:8080", card.ID)
	
	// 构建路由条目
	route := &RouteEntry{
		AgentID:     card.ID,
		Path:        fmt.Sprintf("/agents/%s", card.ID),
		TargetURL:   internalURL,
		Description: card.Description,
		CreatedAt:   now,
	}
	
	// 检查是否已存在
	if existing, exists := s.agents[card.ID]; exists {
		s.logger.Warn("Agent %s already registered, updating...", card.ID)
		existing.Card = card
		existing.LastHeartbeat = now
		s.routes[card.ID] = route
		// 添加/更新 Traefik 路由（独立文件）
		s.addTraefikRoute(route)
		s.mu.Unlock()
		return nil
	}
	
	// 添加到注册表
	s.agents[card.ID] = &AgentEntry{
		Card:          card,
		LastHeartbeat: now,
		RegisteredAt:  now,
	}
	
	// 自动注册路由
	s.routes[card.ID] = route
	
	// 添加 Traefik 路由（独立文件）
	s.addTraefikRoute(route)
	s.mu.Unlock()
	
	s.logger.Info("Agent registered successfully: %s, route: /agents/%s -> %s (external: %s)", 
		card.ID, card.ID, internalURL, card.Endpoint)
	return nil
}

// Unregister 注销 Agent
func (s *Service) Unregister(agentID string) error {
	s.mu.Lock()
	
	s.logger.Info("Unregistering agent: %s", agentID)
	
	if _, exists := s.agents[agentID]; !exists {
		s.mu.Unlock()
		return fmt.Errorf("agent not found: %s", agentID)
	}
	
	delete(s.agents, agentID)
	delete(s.routes, agentID)  // 同时移除路由
	
	// 删除 Traefik 路由文件
	s.removeTraefikRoute(agentID)
	s.mu.Unlock()
	
	s.logger.Info("Agent unregistered successfully: %s", agentID)
	return nil
}

// GetAgent 获取 Agent
func (s *Service) GetAgent(agentID string) (*a2a.AgentCard, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	entry, exists := s.agents[agentID]
	if !exists {
		return nil, fmt.Errorf("agent not found: %s", agentID)
	}
	
	// 获取路由信息（内部访问地址）
	route, routeExists := s.routes[agentID]
	
	// 复制 Card，避免修改原始数据
	card := *entry.Card
	
	// 如果有路由信息，使用内部地址替换 Endpoint（用于容器间通信）
	// 内部地址格式：http://agent-{id}:8080
	if routeExists && route.TargetURL != "" {
		// 构建完整的内部访问端点（去掉容器地址，改为通过 Traefik）
		// Traefik 容器名在 dev 环境是 hy-hand-traefik-dev，但我们用服务名 traefik
		externalURLBase := os.Getenv("AGENT_EXTERNAL_URL_BASE")
		if externalURLBase == "" {
			externalURLBase = "http://traefik:8081"
		}
		card.Endpoint = fmt.Sprintf("%s/agents/%s", externalURLBase, agentID)
	}
	
	return &card, nil
}

// ListAgents 列出所有 Agent
func (s *Service) ListAgents() []a2a.AgentCard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	agents := make([]a2a.AgentCard, 0, len(s.agents))
	for _, entry := range s.agents {
		agents = append(agents, *entry.Card)
	}
	
	return agents
}

// QueryCapability 查询具有特定能力的 Agent
func (s *Service) QueryCapability(capability string) []a2a.AgentCard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	var result []a2a.AgentCard
	for _, entry := range s.agents {
		for _, cap := range entry.Card.Capabilities {
			if cap.Name == capability {
				result = append(result, *entry.Card)
				break
			}
		}
	}
	
	return result
}

// UpdateAgent 更新 Agent 信息
func (s *Service) UpdateAgent(card *a2a.AgentCard) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	entry, exists := s.agents[card.ID]
	if !exists {
		return fmt.Errorf("agent not found: %s", card.ID)
	}
	
	// 验证更新
	if err := s.validateCard(card); err != nil {
		return fmt.Errorf("invalid agent card: %w", err)
	}
	
	entry.Card = card
	s.logger.Info("Agent updated: %s", card.ID)
	return nil
}

// Heartbeat 处理心跳
func (s *Service) Heartbeat(agentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	entry, exists := s.agents[agentID]
	if !exists {
		return fmt.Errorf("agent not found: %s", agentID)
	}
	
	entry.LastHeartbeat = time.Now()
	s.logger.Debug("Heartbeat received from agent: %s", agentID)
	return nil
}

// GetStats 获取统计信息
func (s *Service) GetStats() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	typeCount := make(map[string]int)
	statusCount := make(map[string]int)
	
	for _, entry := range s.agents {
		typeCount[entry.Card.Type]++
		statusCount[entry.Card.Status]++
	}
	
	return map[string]interface{}{
		"total_agents":  len(s.agents),
		"by_type":       typeCount,
		"by_status":     statusCount,
	}
}

// validateCard 验证 Agent Card
func (s *Service) validateCard(card *a2a.AgentCard) error {
	if card.ID == "" {
		return fmt.Errorf("agent ID is required")
	}
	if card.Name == "" {
		return fmt.Errorf("agent name is required")
	}
	if card.Type == "" {
		return fmt.Errorf("agent type is required")
	}
	if card.Endpoint == "" {
		return fmt.Errorf("agent endpoint is required")
	}
	return nil
}

// cleanupLoop 清理过期的 Agent
func (s *Service) cleanupLoop() {
	ticker := time.NewTicker(s.cleanupInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-s.stopCh:
			return
		}
	}
}

// cleanup 清理过期的 Agent
func (s *Service) cleanup() {
	s.mu.Lock()
	
	now := time.Now()
	var expired []string
	
	for id, entry := range s.agents {
		if now.Sub(entry.LastHeartbeat) > s.heartbeatTimeout {
			expired = append(expired, id)
		}
	}
	
	for _, id := range expired {
		s.logger.Warn("Removing expired agent: %s", id)
		delete(s.agents, id)
		delete(s.routes, id)  // 同时删除路由
		// 删除对应的 Traefik 路由文件
		s.removeTraefikRoute(id)
	}
	
	// 先释放锁再调用回调，避免死锁
	callback := s.onAgentExpired
	s.mu.Unlock()
	
	// 调用回调同步数据库状态
	if callback != nil {
		for _, id := range expired {
			callback(id)
		}
	}
	
	if len(expired) > 0 {
		s.logger.Info("Cleaned up %d expired agents", len(expired))
	}
}

// FindBestAgent 查找最合适的 Agent
func (s *Service) FindBestAgent(capability string, filters map[string]interface{}) (*a2a.AgentCard, error) {
	agents := s.QueryCapability(capability)
	if len(agents) == 0 {
		return nil, fmt.Errorf("no agent found with capability: %s", capability)
	}
	
	// TODO: 实现更智能的选择策略（负载均衡、评分等）
	// 当前简单返回第一个
	return &agents[0], nil
}

// GetRoute 获取路由
func (s *Service) GetRoute(agentID string) (*RouteEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	route, exists := s.routes[agentID]
	if !exists {
		return nil, fmt.Errorf("route not found for agent: %s", agentID)
	}
	return route, nil
}

// ListRoutes 列出所有路由
func (s *Service) ListRoutes() []*RouteEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	routes := make([]*RouteEntry, 0, len(s.routes))
	for _, route := range s.routes {
		routes = append(routes, route)
	}
	return routes
}

// GetTargetURL 根据 Agent ID 获取目标 URL
func (s *Service) GetTargetURL(agentID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	route, exists := s.routes[agentID]
	if !exists {
		return "", fmt.Errorf("route not found for agent: %s", agentID)
	}
	return route.TargetURL, nil
}

// addTraefikRoute 添加单个 Agent 的 Traefik 路由
// 注意：调用此方法时应该已经持有 s.mu 锁
func (s *Service) addTraefikRoute(route *RouteEntry) {
	if s.traefikSync == nil || !s.traefikSync.IsEnabled() {
		return
	}
	
	if err := s.traefikSync.AddRoute(route); err != nil {
		s.logger.Warn("Failed to add Traefik route for agent %s: %v", route.AgentID, err)
	}
}

// removeTraefikRoute 移除单个 Agent 的 Traefik 路由
// 注意：调用此方法时应该已经持有 s.mu 锁
func (s *Service) removeTraefikRoute(agentID string) {
	if s.traefikSync == nil || !s.traefikSync.IsEnabled() {
		return
	}
	
	if err := s.traefikSync.RemoveRoute(agentID); err != nil {
		s.logger.Warn("Failed to remove Traefik route for agent %s: %v", agentID, err)
	}
}

// syncTraefikConfig 同步所有路由配置到 Traefik（用于启动时批量同步）
// 注意：调用此方法时应该已经持有 s.mu 锁
func (s *Service) syncTraefikConfig() {
	if s.traefikSync == nil || !s.traefikSync.IsEnabled() {
		return
	}
	
	if err := s.traefikSync.SyncRoutes(s.routes); err != nil {
		s.logger.Warn("Failed to sync routes to Traefik: %v", err)
	}
}

// IsTraefikEnabled 检查 Traefik 是否启用
func (s *Service) IsTraefikEnabled() bool {
	return s.traefikSync != nil && s.traefikSync.IsEnabled()
}
