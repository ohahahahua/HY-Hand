package llm

import (
	"fmt"
	"sync"
)

// DefaultFactory 默认客户端工厂（插件化架构）
type DefaultFactory struct {
	providers map[string]ProviderConstructor
	mu        sync.RWMutex
}

// ProviderConstructor 提供商构造函数
type ProviderConstructor func(config ClientConfig) (Client, error)

var globalFactory = &DefaultFactory{
	providers: make(map[string]ProviderConstructor),
}

// RegisterProvider 注册提供商（插件注册）
func RegisterProvider(name string, constructor ProviderConstructor) {
	globalFactory.mu.Lock()
	defer globalFactory.mu.Unlock()
	globalFactory.providers[name] = constructor
}

// CreateClient 创建客户端实例
func CreateClient(config ClientConfig) (Client, error) {
	globalFactory.mu.RLock()
	constructor, ok := globalFactory.providers[config.Provider]
	globalFactory.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unsupported provider: %s", config.Provider)
	}

	return constructor(config)
}

// GetSupportedProviders 获取支持的提供商列表
func GetSupportedProviders() []string {
	globalFactory.mu.RLock()
	defer globalFactory.mu.RUnlock()

	providers := make([]string, 0, len(globalFactory.providers))
	for name := range globalFactory.providers {
		providers = append(providers, name)
	}
	return providers
}

// ProviderInfo 提供商信息
type ProviderInfo struct {
	Name       string   `json:"name"`
	Models     []string `json:"models"`
	DefaultURL string   `json:"default_url"`
}

// 提供商配置
type providerConfig struct {
	Models     []string
	DefaultURL string
}

// 预定义的提供商配置
var providerConfigs = map[string]providerConfig{
	"openai": {
		DefaultURL: "https://api.openai.com/v1",
		Models: []string{
			"gpt-4o",
			"gpt-4o-mini",
			"gpt-4-turbo",
			"gpt-4",
			"gpt-3.5-turbo",
			"gpt-3.5-turbo-16k",
		},
	},
	"anthropic": {
		DefaultURL: "https://api.anthropic.com",
		Models: []string{
			"claude-3-5-sonnet-20241022",
			"claude-3-5-haiku-20241022",
			"claude-3-opus-20240229",
			"claude-3-sonnet-20240229",
			"claude-3-haiku-20240307",
		},
	},
	"gemini": {
		DefaultURL: "https://generativelanguage.googleapis.com/v1beta",
		Models: []string{
			"gemini-2.0-flash-exp",
			"gemini-1.5-pro",
			"gemini-1.5-flash",
			"gemini-1.0-pro",
		},
	},
	"qwen": {
		DefaultURL: "https://dashscope.aliyuncs.com/api/v1",
		Models: []string{
			"qwen-turbo",
			"qwen-plus",
			"qwen-max",
			"qwen-max-longcontext",
			"qwen-vl-plus",
		},
	},
	"custom": {
		DefaultURL: "",
		Models:     []string{},
	},
}

// GetProvidersWithModels 获取提供商及其支持的模型列表
func GetProvidersWithModels() []ProviderInfo {
	globalFactory.mu.RLock()
	defer globalFactory.mu.RUnlock()

	providers := make([]ProviderInfo, 0, len(globalFactory.providers))
	for name := range globalFactory.providers {
		config, ok := providerConfigs[name]
		if !ok {
			config = providerConfig{Models: []string{}, DefaultURL: ""}
		}
		providers = append(providers, ProviderInfo{
			Name:       name,
			Models:     config.Models,
			DefaultURL: config.DefaultURL,
		})
	}
	return providers
}

// GetProviderDefaultURL 获取提供商默认 URL
func GetProviderDefaultURL(provider string) string {
	if config, ok := providerConfigs[provider]; ok {
		return config.DefaultURL
	}
	return ""
}
