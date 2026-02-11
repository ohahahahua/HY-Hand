package llm

import (
	"fmt"

	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
)

// ConfigService LLM 配置服务
type ConfigService struct {
	db *gorm.DB
}

// NewConfigService 创建配置服务
func NewConfigService(db *gorm.DB) *ConfigService {
	return &ConfigService{db: db}
}

// CreateConfig 创建 LLM 配置
func (s *ConfigService) CreateConfig(config *models.LLMConfig) error {
	// 如果设置为默认，取消其他默认配置
	if config.IsDefault {
		if err := s.db.Model(&models.LLMConfig{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
			return err
		}
	}

	return s.db.Create(config).Error
}

// GetConfig 获取 LLM 配置
func (s *ConfigService) GetConfig(id string) (*models.LLMConfig, error) {
	var config models.LLMConfig
	if err := s.db.First(&config, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &config, nil
}

// ListConfigs 列出所有 LLM 配置
func (s *ConfigService) ListConfigs() ([]models.LLMConfig, error) {
	var configs []models.LLMConfig
	if err := s.db.Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

// UpdateConfig 更新 LLM 配置
func (s *ConfigService) UpdateConfig(config *models.LLMConfig) error {
	// 如果设置为默认，取消其他默认配置
	if config.IsDefault {
		if err := s.db.Model(&models.LLMConfig{}).
			Where("is_default = ? AND id != ?", true, config.ID).
			Update("is_default", false).Error; err != nil {
			return err
		}
	}

	return s.db.Save(config).Error
}

// UpdateEnabled 只更新启用状态
func (s *ConfigService) UpdateEnabled(id string, enabled bool) error {
	return s.db.Model(&models.LLMConfig{}).Where("id = ?", id).Update("enabled", enabled).Error
}

// DeleteConfig 删除 LLM 配置
func (s *ConfigService) DeleteConfig(id string) error {
	return s.db.Delete(&models.LLMConfig{}, "id = ?", id).Error
}

// GetAgentsUsingConfig 获取使用指定 LLM 配置的 Agent 列表
func (s *ConfigService) GetAgentsUsingConfig(configID string) ([]models.Agent, error) {
	var agents []models.Agent
	// 查询 config JSONB 字段中 llm_config_id 等于指定值的 Agent
	if err := s.db.Where("config->>'llm_config_id' = ?", configID).Find(&agents).Error; err != nil {
		return nil, err
	}
	return agents, nil
}

// CanDeleteConfig 检查是否可以删除 LLM 配置
func (s *ConfigService) CanDeleteConfig(id string) (bool, []string, error) {
	agents, err := s.GetAgentsUsingConfig(id)
	if err != nil {
		return false, nil, err
	}
	
	if len(agents) > 0 {
		agentNames := make([]string, len(agents))
		for i, a := range agents {
			agentNames[i] = a.Name
		}
		return false, agentNames, nil
	}
	
	return true, nil, nil
}

// ClearAgentLLMConfig 清空使用指定 LLM 配置的 Agent 的配置
func (s *ConfigService) ClearAgentLLMConfig(configID string) error {
	// 使用 PostgreSQL JSONB 操作清空 llm_config_id
	return s.db.Exec(`
		UPDATE agents 
		SET config = config - 'llm_config_id'
		WHERE config->>'llm_config_id' = ?
	`, configID).Error
}

// GetDefaultConfig 获取默认 LLM 配置
func (s *ConfigService) GetDefaultConfig() (*models.LLMConfig, error) {
	var config models.LLMConfig
	if err := s.db.Where("is_default = ? AND enabled = ?", true, true).First(&config).Error; err != nil {
		return nil, err
	}
	return &config, nil
}

// CreateClientFromConfig 从配置创建 LLM 客户端
func (s *ConfigService) CreateClientFromConfig(configID string) (Client, error) {
	config, err := s.GetConfig(configID)
	if err != nil {
		return nil, err
	}

	if !config.Enabled {
		return nil, fmt.Errorf("LLM config is disabled")
	}

	return CreateClient(ClientConfig{
		Provider: config.Provider,
		APIKey:   config.APIKey,
		BaseURL:  config.BaseURL,
		ProxyURL: config.ProxyURL,
		Model:    config.Model,
		Options:  config.Parameters,
	})
}

// GetDefaultClient 获取默认 LLM 客户端
func (s *ConfigService) GetDefaultClient() (Client, error) {
	config, err := s.GetDefaultConfig()
	if err != nil {
		return nil, err
	}

	return CreateClient(ClientConfig{
		Provider: config.Provider,
		APIKey:   config.APIKey,
		BaseURL:  config.BaseURL,
		ProxyURL: config.ProxyURL,
		Model:    config.Model,
		Options:  config.Parameters,
	})
}

// Provider 提供商信息
type Provider struct {
	Name   string   `json:"name"`
	Models []string `json:"models"`
}

// GetProviders 获取所有可用的提供商
func (s *ConfigService) GetProviders() []Provider {
	return []Provider{
		{
			Name: "openai",
			Models: []string{
				"gpt-4-turbo-preview",
				"gpt-4",
				"gpt-4-0125-preview",
				"gpt-3.5-turbo",
				"gpt-3.5-turbo-0125",
			},
		},
		{
			Name: "gemini",
			Models: []string{
				"gemini-1.5-pro",
				"gemini-1.5-flash",
				"gemini-pro",
			},
		},
		{
			Name: "anthropic",
			Models: []string{
				"claude-3-5-sonnet-20241022",
				"claude-3-opus-20240229",
				"claude-3-haiku-20240307",
			},
		},
		{
			Name: "qwen",
			Models: []string{
				"qwen-max",
				"qwen-plus",
				"qwen-turbo",
				"qwen-long",
			},
		},
	}
}
