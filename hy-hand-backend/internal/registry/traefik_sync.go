package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hy-hand/backend/pkg/logger"
	"gopkg.in/yaml.v3"
)

// TraefikSync Traefik 配置同步器
// 每个 Agent 使用独立的配置文件，避免并发写入冲突
type TraefikSync struct {
	configDir string // 配置目录，如 /etc/traefik/dynamic
	enabled   bool
	mu        sync.Mutex
	logger    logger.Logger
}

// TraefikConfig Traefik 动态配置结构（单个 Agent）
type TraefikConfig struct {
	HTTP TraefikHTTP `json:"http" yaml:"http"`
}

// TraefikHTTP HTTP 配置
type TraefikHTTP struct {
	Routers     map[string]TraefikRouter     `json:"routers" yaml:"routers"`
	Services    map[string]TraefikService    `json:"services" yaml:"services"`
	Middlewares map[string]TraefikMiddleware `json:"middlewares,omitempty" yaml:"middlewares,omitempty"`
}

// TraefikRouter 路由配置
type TraefikRouter struct {
	Rule        string   `json:"rule" yaml:"rule"`
	Service     string   `json:"service" yaml:"service"`
	EntryPoints []string `json:"entryPoints" yaml:"entryPoints"`
	Middlewares []string `json:"middlewares,omitempty" yaml:"middlewares,omitempty"`
	Priority    int      `json:"priority,omitempty" yaml:"priority,omitempty"`
}

// TraefikMiddleware 中间件配置
type TraefikMiddleware struct {
	StripPrefix *TraefikStripPrefix `json:"stripPrefix,omitempty" yaml:"stripPrefix,omitempty"`
}

// TraefikStripPrefix StripPrefix 中间件配置
type TraefikStripPrefix struct {
	Prefixes []string `json:"prefixes" yaml:"prefixes"`
}

// TraefikService 服务配置
type TraefikService struct {
	LoadBalancer TraefikLoadBalancer `json:"loadBalancer" yaml:"loadBalancer"`
}

// TraefikLoadBalancer 负载均衡配置
type TraefikLoadBalancer struct {
	Servers []TraefikServer `json:"servers" yaml:"servers"`
}

// TraefikServer 服务器配置
type TraefikServer struct {
	URL string `json:"url" yaml:"url"`
}

// NewTraefikSync 创建 Traefik 同步器
func NewTraefikSync(configPath string, logger logger.Logger) *TraefikSync {
	enabled := os.Getenv("TRAEFIK_ENABLED") == "true"

	// 从配置路径提取目录
	configDir := filepath.Dir(configPath)

	sync := &TraefikSync{
		configDir: configDir,
		enabled:   enabled,
		logger:    logger,
	}

	if enabled {
		// 确保配置目录存在
		if err := os.MkdirAll(configDir, 0755); err != nil {
			logger.Warn("Failed to create traefik config directory: %v", err)
		}

		// 清理旧的 agents.yml 和 agents.json 文件（如果存在）
		oldFiles := []string{
			filepath.Join(configDir, "agents.yml"),
			filepath.Join(configDir, "agents.json"),
		}
		for _, oldFile := range oldFiles {
			if _, err := os.Stat(oldFile); err == nil {
				if err := os.Remove(oldFile); err != nil {
					logger.Warn("Failed to remove old config file %s: %v", oldFile, err)
				} else {
					logger.Info("Removed old config file: %s", oldFile)
				}
			}
		}

		logger.Info("Traefik sync enabled (per-agent file mode), config dir: %s", configDir)
	}

	return sync
}

// AddRoute 添加单个 Agent 的路由配置（创建独立文件）
func (t *TraefikSync) AddRoute(route *RouteEntry) error {
	if !t.enabled {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// 生成配置文件名：agent-{id}.yml
	filename := fmt.Sprintf("agent-%s.yml", route.AgentID)
	filePath := filepath.Join(t.configDir, filename)

	// 构建该 Agent 的 Traefik 配置
	routerName := fmt.Sprintf("agent-%s-router", route.AgentID)
	serviceName := fmt.Sprintf("agent-%s-service", route.AgentID)
	middlewareName := fmt.Sprintf("agent-%s-stripprefix", route.AgentID)

	// 使用容器内部地址
	internalURL := fmt.Sprintf("http://agent-%s:8080", route.AgentID)

	// 路由规则排除浏览器页面请求（Accept: text/html），避免与前端 SPA 路由冲突
	// 浏览器刷新页面时发送 Accept: text/html → 不匹配此规则 → 由前端处理
	// A2A 协议调用发送 Accept: application/json → 匹配此规则 → 转发到 Agent 容器
	routeRule := fmt.Sprintf("PathPrefix(`%s`) && !HeaderRegexp(`Accept`, `text/html`)", route.Path)

	config := TraefikConfig{
		HTTP: TraefikHTTP{
			Routers: map[string]TraefikRouter{
				routerName: {
					Rule:        routeRule,
					Service:     serviceName,
					EntryPoints: []string{"web"},
					Middlewares: []string{middlewareName},
					Priority:    100,
				},
			},
			Services: map[string]TraefikService{
				serviceName: {
					LoadBalancer: TraefikLoadBalancer{
						Servers: []TraefikServer{
							{URL: internalURL},
						},
					},
				},
			},
			Middlewares: map[string]TraefikMiddleware{
				middlewareName: {
					StripPrefix: &TraefikStripPrefix{
						Prefixes: []string{route.Path},
					},
				},
			},
		},
	}

	// 写入配置文件
	if err := t.writeConfigFile(filePath, &config); err != nil {
		return fmt.Errorf("failed to add route for agent %s: %w", route.AgentID, err)
	}

	t.logger.Info("Added Traefik route file: %s (path: %s -> %s)", filename, route.Path, internalURL)
	return nil
}

// RemoveRoute 移除单个 Agent 的路由配置（删除文件）
func (t *TraefikSync) RemoveRoute(agentID string) error {
	if !t.enabled {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// 生成配置文件名
	filename := fmt.Sprintf("agent-%s.yml", agentID)
	filePath := filepath.Join(t.configDir, filename)

	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.logger.Debug("Route file not found, skipping removal: %s", filename)
		return nil
	}

	// 删除文件
	if err := os.Remove(filePath); err != nil {
		return fmt.Errorf("failed to remove route file %s: %w", filename, err)
	}

	t.logger.Info("Removed Traefik route file: %s", filename)
	return nil
}

// SyncRoutes 同步所有路由（用于启动时或批量同步）
// 会清理不在 routes 中的旧 Agent 配置文件
func (t *TraefikSync) SyncRoutes(routes map[string]*RouteEntry) error {
	if !t.enabled {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// 获取目录中现有的 agent-*.yml 文件
	existingFiles := make(map[string]bool)
	files, err := os.ReadDir(t.configDir)
	if err != nil {
		return fmt.Errorf("failed to read config directory: %w", err)
	}

	for _, file := range files {
		if strings.HasPrefix(file.Name(), "agent-") && strings.HasSuffix(file.Name(), ".yml") {
			existingFiles[file.Name()] = true
		}
	}

	// 为每个 route 创建/更新配置文件
	expectedFiles := make(map[string]bool)
	for _, route := range routes {
		filename := fmt.Sprintf("agent-%s.yml", route.AgentID)
		expectedFiles[filename] = true

		filePath := filepath.Join(t.configDir, filename)

		routerName := fmt.Sprintf("agent-%s-router", route.AgentID)
		serviceName := fmt.Sprintf("agent-%s-service", route.AgentID)
		middlewareName := fmt.Sprintf("agent-%s-stripprefix", route.AgentID)
		internalURL := fmt.Sprintf("http://agent-%s:8080", route.AgentID)

		// 路由规则排除浏览器页面请求，避免与前端 SPA 路由冲突
		routeRule := fmt.Sprintf("PathPrefix(`%s`) && !HeaderRegexp(`Accept`, `text/html`)", route.Path)

		config := TraefikConfig{
			HTTP: TraefikHTTP{
				Routers: map[string]TraefikRouter{
					routerName: {
						Rule:        routeRule,
						Service:     serviceName,
						EntryPoints: []string{"web"},
						Middlewares: []string{middlewareName},
						Priority:    100,
					},
				},
				Services: map[string]TraefikService{
					serviceName: {
						LoadBalancer: TraefikLoadBalancer{
							Servers: []TraefikServer{
								{URL: internalURL},
							},
						},
					},
				},
				Middlewares: map[string]TraefikMiddleware{
					middlewareName: {
						StripPrefix: &TraefikStripPrefix{
							Prefixes: []string{route.Path},
						},
					},
				},
			},
		}

		if err := t.writeConfigFile(filePath, &config); err != nil {
			t.logger.Warn("Failed to write config for agent %s: %v", route.AgentID, err)
			continue
		}
	}

	// 删除不再需要的文件
	for filename := range existingFiles {
		if !expectedFiles[filename] {
			filePath := filepath.Join(t.configDir, filename)
			if err := os.Remove(filePath); err != nil {
				t.logger.Warn("Failed to remove stale config file %s: %v", filename, err)
			} else {
				t.logger.Info("Removed stale Traefik route file: %s", filename)
			}
		}
	}

	t.logger.Debug("Synced %d Traefik route files", len(routes))
	return nil
}

// writeConfigFile 写入配置文件
func (t *TraefikSync) writeConfigFile(filePath string, config *TraefikConfig) error {
	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// IsEnabled 检查是否启用
func (t *TraefikSync) IsEnabled() bool {
	return t.enabled
}

// GetConfigDir 获取配置目录
func (t *TraefikSync) GetConfigDir() string {
	return t.configDir
}
