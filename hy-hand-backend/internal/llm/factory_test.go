package llm

import (
	"testing"
)

func TestRegisterProvider(t *testing.T) {
	// 测试注册提供商
	RegisterProvider("test", func(config ClientConfig) (Client, error) {
		return nil, nil
	})

	providers := GetSupportedProviders()
	found := false
	for _, p := range providers {
		if p == "test" {
			found = true
			break
		}
	}

	if !found {
		t.Error("Provider 'test' not found in supported providers")
	}
}

func TestGetSupportedProviders(t *testing.T) {
	providers := GetSupportedProviders()
	if len(providers) == 0 {
		t.Error("No providers registered")
	}
}
