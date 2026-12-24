package container

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/hy-hand/backend/pkg/logger"
)

// Manager Docker 容器管理器
type Manager struct {
	client      *client.Client
	logger      logger.Logger
	networkName string
	imageName   string
	registryURL string
	projectName string // docker-compose 项目名称（用于标签）
}

// AgentContainerConfig Agent 容器配置（最小启动信息，完整配置由 Agent 通过 API 获取）
type AgentContainerConfig struct {
	BootstrapToken string `json:"-"`
	ID    string `json:"id"`    // Agent ID
	Name  string `json:"name"`  // Agent 名称（用于容器标签）
	Proxy string `json:"proxy"` // 代理地址（可选，如 http://host.docker.internal:7897）
}

// NewManager 创建容器管理器
func NewManager(logger logger.Logger) (*Manager, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}

	// 从环境变量获取配置
	networkName := os.Getenv("DOCKER_NETWORK")
	if networkName == "" {
		networkName = "hy-hand-dev"
	}

	imageName := os.Getenv("AGENT_IMAGE")
	if imageName == "" {
		imageName = "hy-hand-agent:latest"
	}

	registryURL := os.Getenv("REGISTRY_URL")
	if registryURL == "" {
		registryURL = "http://api:8080/api"
	}

	// docker-compose 项目名称（用于容器标签）
	projectName := os.Getenv("COMPOSE_PROJECT_NAME")
	if projectName == "" {
		projectName = "hy-hand"
	}

	return &Manager{
		client:      cli,
		logger:      logger,
		networkName: networkName,
		imageName:   imageName,
		registryURL: registryURL,
		projectName: projectName,
	}, nil
}

// StartAgent 启动 Agent 容器
func (m *Manager) StartAgent(ctx context.Context, config *AgentContainerConfig) error {
	containerName := fmt.Sprintf("agent-%s", config.ID)
	
	m.logger.Info("Starting agent container: %s", containerName)

	// 检查容器是否已存在
	existingContainer, err := m.getContainer(ctx, containerName)
	if err == nil && existingContainer != nil {
		// 容器已存在，检查状态
		if existingContainer.State == "running" {
			m.logger.Warn("Container %s is already running", containerName)
			return nil
		}
		// 先停止容器（处理 restarting 等状态）
		m.logger.Info("Stopping existing container: %s", containerName)
		timeout := 5
		_ = m.client.ContainerStop(ctx, existingContainer.ID, container.StopOptions{Timeout: &timeout})
		
		// 强制删除容器
		m.logger.Info("Removing existing container: %s", containerName)
		if err := m.client.ContainerRemove(ctx, existingContainer.ID, container.RemoveOptions{Force: true}); err != nil {
			return fmt.Errorf("failed to remove existing container: %w", err)
		}
	}

	// 准备环境变量（只传递最小必要信息，Agent 启动后通过 API 获取完整配置）
	externalURLBase := os.Getenv("AGENT_EXTERNAL_URL_BASE")
	if externalURLBase == "" {
		externalURLBase = "http://localhost:8081" // 默认值
	}
	env := []string{
		"AGENT_BOOTSTRAP_TOKEN=" + config.BootstrapToken,
		fmt.Sprintf("AGENT_ID=%s", config.ID),
		fmt.Sprintf("API_BASE_URL=%s", m.registryURL),          // 主服务 API 地址
		fmt.Sprintf("AGENT_EXTERNAL_URL_BASE=%s", externalURLBase), // 外部访问 URL 前缀
	}

	// 传递数据库配置，供 Agent 容器写入监控数据
	dbEnvKeys := []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME"}
	for _, key := range dbEnvKeys {
		if val := os.Getenv(key); val != "" {
			env = append(env, fmt.Sprintf("%s=%s", key, val))
		}
	}
	// 容器内连接 postgres 服务名（Docker 网络内）
	// 如果 DB_HOST 未设置，默认用 "postgres"（docker-compose 服务名）
	hasDBHost := false
	for _, e := range env {
		if len(e) > 8 && e[:8] == "DB_HOST=" {
			hasDBHost = true
			break
		}
	}
	if !hasDBHost {
		env = append(env, "DB_HOST=postgres")
	}
	
	// 如果配置了代理，添加代理环境变量
	if config.Proxy != "" {
		env = append(env, fmt.Sprintf("HTTP_PROXY=%s", config.Proxy))
		env = append(env, fmt.Sprintf("HTTPS_PROXY=%s", config.Proxy))
		env = append(env, "NO_PROXY=localhost,127.0.0.1,api,postgres")
		m.logger.Info("Agent container will use proxy: %s", config.Proxy)
	}

	// 容器内部端口固定为 8080，不暴露外部端口
	// 外部访问通过 Traefik 路由，Traefik 在同一 Docker 网络内通过容器名访问
	internalPort := "8080/tcp"
	exposedPorts := nat.PortSet{
		nat.Port(internalPort): struct{}{},
	}

	// 创建容器
	serviceName := fmt.Sprintf("agent-%s", config.ID[:8]) // 使用 ID 前8位作为服务名
	resp, err := m.client.ContainerCreate(ctx,
		&container.Config{
			Image:        m.imageName,
			Env:          env,
			ExposedPorts: exposedPorts,
			Labels: map[string]string{
				// 自定义标签（用于过滤查询）
				"hy-hand.agent.id":   config.ID,
				"hy-hand.agent.name": config.Name,
				"hy-hand.managed":    "true",
				// docker-compose 项目标签（用于 docker ps --filter）
				"com.docker.compose.project": m.projectName,
				"com.docker.compose.service": serviceName,
				// Traefik 路由标签（动态路由）
				"traefik.enable": "true",
				"traefik.http.routers.agent-" + config.ID + ".rule":                      "PathPrefix(`/agents/" + config.ID + "`)",
				"traefik.http.routers.agent-" + config.ID + ".entrypoints":               "web",
				"traefik.http.services.agent-" + config.ID + ".loadbalancer.server.port": "8080",
				// 路径重写：移除 /agents/{id} 前缀
				"traefik.http.middlewares.strip-agent-" + config.ID + ".stripprefix.prefixes": "/agents/" + config.ID,
				"traefik.http.routers.agent-" + config.ID + ".middlewares":                    "strip-agent-" + config.ID,
			},
		},
		&container.HostConfig{
			// 容器退出后自动删除（与重启策略互斥）
			AutoRemove: true,
			// 不绑定外部端口，只在 Docker 网络内部通信
			RestartPolicy: container.RestartPolicy{
				Name: container.RestartPolicyDisabled,
			},
		},
		&network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{
				m.networkName: {},
			},
		},
		nil,
		containerName,
	)
	if err != nil {
		return fmt.Errorf("failed to create container: %w", err)
	}

	m.logger.Info("Container created: %s", resp.ID[:12])

	// 启动容器
	if err := m.client.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("failed to start container: %w", err)
	}

	m.logger.Info("Agent container started: %s (routed via Traefik at /agents/%s)", containerName, config.ID)
	return nil
}

// StopAgent 停止 Agent 容器
func (m *Manager) StopAgent(ctx context.Context, agentID string) error {
	containerName := fmt.Sprintf("agent-%s", agentID)
	
	m.logger.Info("Stopping agent container: %s", containerName)

	// 查找容器
	containerInfo, err := m.getContainer(ctx, containerName)
	if err != nil {
		return fmt.Errorf("container not found: %w", err)
	}

	// 停止容器
	timeout := 10
	if err := m.client.ContainerStop(ctx, containerInfo.ID, container.StopOptions{Timeout: &timeout}); err != nil {
		return fmt.Errorf("failed to stop container: %w", err)
	}

	// 删除容器
	if err := m.client.ContainerRemove(ctx, containerInfo.ID, container.RemoveOptions{}); err != nil {
		m.logger.Warn("Failed to remove container: %v", err)
	}

	m.logger.Info("Agent container stopped: %s", containerName)
	return nil
}

// GetAgentStatus 获取 Agent 容器状态
func (m *Manager) GetAgentStatus(ctx context.Context, agentID string) (string, error) {
	containerName := fmt.Sprintf("agent-%s", agentID)
	
	containerInfo, err := m.getContainer(ctx, containerName)
	if err != nil {
		return "not_found", nil
	}

	return containerInfo.State, nil
}

// GetAgentLogs 获取 Agent 容器日志
func (m *Manager) GetAgentLogs(ctx context.Context, agentID string, tail int) (string, error) {
	containerName := fmt.Sprintf("agent-%s", agentID)
	
	containerInfo, err := m.getContainer(ctx, containerName)
	if err != nil {
		return "", fmt.Errorf("container not found: %w", err)
	}

	options := container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       fmt.Sprintf("%d", tail),
	}

	logs, err := m.client.ContainerLogs(ctx, containerInfo.ID, options)
	if err != nil {
		return "", fmt.Errorf("failed to get logs: %w", err)
	}
	defer logs.Close()

	content, err := io.ReadAll(logs)
	if err != nil {
		return "", fmt.Errorf("failed to read logs: %w", err)
	}

	return string(content), nil
}

// ListAgentContainers 列出所有 Agent 容器
func (m *Manager) ListAgentContainers(ctx context.Context) ([]AgentContainerInfo, error) {
	// 使用标签过滤
	filterArgs := filters.NewArgs()
	filterArgs.Add("label", "hy-hand.agent.id")
	
	containers, err := m.client.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filterArgs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}

	var agents []AgentContainerInfo
	for _, c := range containers {
		agents = append(agents, AgentContainerInfo{
			ContainerID:   c.ID[:12],
			ContainerName: strings.TrimPrefix(c.Names[0], "/"),
			AgentID:       c.Labels["hy-hand.agent.id"],
			AgentName:     c.Labels["hy-hand.agent.name"],
			State:         c.State,
			Status:        c.Status,
		})
	}

	return agents, nil
}

// ContainerSummary 容器摘要信息（用于 getContainer）
type ContainerSummary struct {
	ID    string
	State string
}

// getContainer 根据名称获取容器
func (m *Manager) getContainer(ctx context.Context, name string) (*ContainerSummary, error) {
	filterArgs := filters.NewArgs()
	filterArgs.Add("name", name)
	
	containers, err := m.client.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filterArgs,
	})
	if err != nil {
		return nil, err
	}

	for _, c := range containers {
		for _, n := range c.Names {
			if n == "/"+name || n == name {
				return &ContainerSummary{
					ID:    c.ID,
					State: c.State,
				}, nil
			}
		}
	}

	return nil, fmt.Errorf("container not found: %s", name)
}

// Close 关闭客户端
func (m *Manager) Close() error {
	return m.client.Close()
}

// AgentContainerInfo Agent 容器信息
type AgentContainerInfo struct {
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
	AgentID       string `json:"agent_id"`
	AgentName     string `json:"agent_name"`
	State         string `json:"state"`
	Status        string `json:"status"`
}
