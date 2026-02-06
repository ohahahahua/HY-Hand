package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/hy-hand/backend/internal/llm"
)

// StreamChat 流式聊天（暂不实现）
func (c *QwenClient) StreamChat(ctx context.Context, messages []llm.Message, options *llm.Options) (<-chan *llm.Response, error) {
	return nil, fmt.Errorf("streaming not implemented")
}

// QwenModelsResponse 模型列表响应（OpenAI 兼容格式）
type QwenModelsResponse struct {
	Data []struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		OwnedBy string `json:"owned_by"`
	} `json:"data"`
}

// GetModels 获取可用模型列表（调用 API）
func (c *QwenClient) GetModels(ctx context.Context) ([]string, error) {
	// 阿里云 DashScope 支持 OpenAI 兼容模式
	// 尝试使用兼容模式端点获取模型列表
	compatibleURL := "https://dashscope.aliyuncs.com/compatible-mode/v1/models"
	
	// 如果用户自定义了 base_url，尝试用它
	if c.baseURL != "" && !strings.Contains(c.baseURL, "dashscope.aliyuncs.com/api") {
		compatibleURL = strings.TrimSuffix(c.baseURL, "/") + "/models"
	}

	req, err := http.NewRequestWithContext(ctx, "GET", compatibleURL, nil)
	if err != nil {
		return c.getDefaultModels(), nil
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return c.getDefaultModels(), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.getDefaultModels(), nil
	}

	var modelsResp QwenModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return c.getDefaultModels(), nil
	}

	if len(modelsResp.Data) == 0 {
		return c.getDefaultModels(), nil
	}

	models := make([]string, 0, len(modelsResp.Data))
	for _, m := range modelsResp.Data {
		models = append(models, m.ID)
	}
	return models, nil
}

// getDefaultModels 返回预定义的模型列表
func (c *QwenClient) getDefaultModels() []string {
	return []string{
		"qwen-max",
		"qwen-max-latest",
		"qwen-plus",
		"qwen-plus-latest",
		"qwen-turbo",
		"qwen-turbo-latest",
		"qwen-long",
		"qwen-vl-max",
		"qwen-vl-plus",
		"qwen-math-plus",
		"qwen-coder-plus",
	}
}
