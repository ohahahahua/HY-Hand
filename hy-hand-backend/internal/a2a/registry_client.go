package a2a

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/hy-hand/backend/pkg/logger"
)

// RegistryClient Registry 客户端
type RegistryClient struct {
	baseURL    string
	httpClient *http.Client
	logger     logger.Logger
}

// NewRegistryClient 创建 Registry 客户端
func NewRegistryClient(baseURL string, logger logger.Logger) *RegistryClient {
	return &RegistryClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// Register 注册 Agent
func (c *RegistryClient) Register(ctx context.Context, card *AgentCard) error {
	c.logger.Info("Registering agent %s to registry", card.ID)
	
	data, err := json.Marshal(card)
	if err != nil {
		return fmt.Errorf("failed to marshal agent card: %w", err)
	}
	
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/registry/agents",
		bytes.NewBuffer(data),
	)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	c.logger.Info("Agent registered successfully")
	return nil
}

// Unregister 注销 Agent
func (c *RegistryClient) Unregister(ctx context.Context, agentID string) error {
	c.logger.Info("Unregistering agent %s from registry", agentID)
	
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodDelete,
		fmt.Sprintf("%s/registry/agents/%s", c.baseURL, agentID),
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	c.logger.Info("Agent unregistered successfully")
	return nil
}

// GetAgent 获取 Agent 信息
func (c *RegistryClient) GetAgent(ctx context.Context, agentID string) (*AgentCard, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("%s/registry/agents/%s", c.baseURL, agentID),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	var card AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	
	return &card, nil
}

// ListAgents 列出所有 Agent
func (c *RegistryClient) ListAgents(ctx context.Context) ([]AgentCard, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		c.baseURL+"/registry/agents",
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	var agents []AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&agents); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	
	return agents, nil
}

// QueryCapability 查询能力
func (c *RegistryClient) QueryCapability(ctx context.Context, capability string) ([]AgentCard, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("%s/registry/capabilities/%s", c.baseURL, capability),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	var agents []AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&agents); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	
	return agents, nil
}

// UpdateAgent 更新 Agent 信息
func (c *RegistryClient) UpdateAgent(ctx context.Context, card *AgentCard) error {
	data, err := json.Marshal(card)
	if err != nil {
		return fmt.Errorf("failed to marshal agent card: %w", err)
	}
	
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		fmt.Sprintf("%s/registry/agents/%s", c.baseURL, card.ID),
		bytes.NewBuffer(data),
	)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	return nil
}

// Heartbeat 发送心跳
func (c *RegistryClient) Heartbeat(ctx context.Context, agentID string) error {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("%s/registry/agents/%s/heartbeat", c.baseURL, agentID),
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registry error (status %d): %s", resp.StatusCode, string(body))
	}
	
	return nil
}
