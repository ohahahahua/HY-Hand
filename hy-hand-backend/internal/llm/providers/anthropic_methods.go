package providers

import (
	"context"
	"fmt"

	"github.com/hy-hand/backend/internal/llm"
)

// StreamChat 流式聊天（暂不实现）
func (c *AnthropicClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("streaming not implemented")
}

// GetModels 获取可用模型列表
func (c *AnthropicClient) GetModels(ctx context.Context) ([]string, error) {
	return []string{
		"claude-3-5-sonnet-20241022",
		"claude-3-5-sonnet-latest",
		"claude-3-opus-20240229",
		"claude-3-opus-latest",
		"claude-3-haiku-20240307",
		"claude-3-haiku-latest",
	}, nil
}
