# 决策 007：MCP 协议集成

## 决策时间

2026年2月4日

## 决策背景

需要确定后端 API 接口的封装形式，以及 LLM 提供商的配置方式。

## 问题

**API 接口封装**：
- 后端 API 接口应该采用什么形式？
- 是否需要标准化协议？
- 如何支持工具和资源发现？

**LLM 配置**：
- LLM 提供商如何配置？
- 是否支持动态切换？
- 如何通过前端配置？
- 是否支持多种 LLM 提供商？

## 决策

**选择：MCP（Model Context Protocol）协议**

1. **API 接口封装**：后端所有对外 API 接口都要封装成 MCP 形式
2. **LLM 配置**：后端支持通过前端配置参数选用大语言模型，支持多种 LLM 提供商（不局限于 Gemini 和 Qwen，包括但不限于 OpenAI、Anthropic、Gemini、Qwen、Claude 等）

## 决策理由

### MCP 协议的优势

1. **标准化**：
   - ✅ MCP 是标准化的协议，用于连接 AI 应用和工具
   - ✅ 支持工具和资源发现
   - ✅ 与 A2A Protocol 互补（A2A 用于 Agent 间通信，MCP 用于工具和资源）
   - ✅ **Skill（A2A）描述 Agent 能力，MCP Tools 提供具体功能**：两者在不同层次工作

2. **工具集成**：
   - ✅ 支持动态工具发现
   - ✅ 支持资源访问（文件、数据库等）
   - ✅ 支持 OAuth 认证

3. **生态支持**：
   - ✅ 被多个框架支持（LangGraph、Agent Stack 等）
   - ✅ 有成熟的实现和文档

### LLM 配置的优势

1. **通用性和可扩展性**：
   - ✅ 支持多种 LLM 提供商（OpenAI、Anthropic、Gemini、Qwen、Claude 等）
   - ✅ 通过插件化架构，可以轻松添加新的 LLM 提供商
   - ✅ 统一的配置接口，不同提供商使用相同的配置方式

2. **灵活性**：
   - ✅ 可以通过前端动态配置和切换 LLM 提供商
   - ✅ 支持配置 API Key、Base URL、Model、Parameters 等参数
   - ✅ 支持多个配置并存，运行时选择使用

3. **用户体验**：
   - ✅ 用户可以在前端选择 LLM 提供商
   - ✅ 支持配置 API Key 和参数
   - ✅ 支持测试和验证配置有效性
   - ✅ 支持配置的启用/禁用

## 技术实现

### MCP 协议集成

**架构**：
```
前端 → HTTP API → MCP Server → 后端服务
                ↓
            MCP Tools/Resources
```

**实现要点**：
1. **MCP Server**：实现 MCP Server，暴露后端功能作为 MCP Tools
2. **工具定义**：将后端 API 封装为 MCP Tools
3. **资源访问**：支持通过 MCP 访问资源（文件、数据库等）
4. **认证**：支持 MCP 的认证机制

**代码示例**：
```go
// MCP Server 实现
type MCPServer struct {
    tools    []MCPTool
    resources []MCPResource
}

// 工具定义
type MCPTool struct {
    Name        string
    Description string
    Handler     func(params map[string]interface{}) (interface{}, error)
}

// 注册工具
func (s *MCPServer) RegisterTool(tool MCPTool) {
    s.tools = append(s.tools, tool)
}
```

### LLM 配置管理

**架构**：
```
前端配置 → API → 后端配置存储 → LLM 客户端
```

**实现要点**：
1. **配置存储**：在数据库中存储 LLM 配置
2. **配置管理 API**：提供 CRUD API 管理 LLM 配置
3. **LLM 客户端工厂**：根据配置创建对应的 LLM 客户端
4. **动态切换**：支持运行时切换 LLM 提供商

**配置结构**：
```go
type LLMConfig struct {
    ID          string
    Name        string
    Provider    string  // "openai", "anthropic", "gemini", "qwen", "claude", etc.
    APIKey      string
    BaseURL     string  // 可选，某些提供商可能需要自定义 Base URL
    Model       string
    Parameters  map[string]interface{}  // 温度、最大 tokens 等
    Enabled     bool
    CreatedAt   time.Time
    UpdatedAt   time.Time
}
```

**LLM 客户端接口和工厂**：
```go
// 统一的 LLM 客户端接口
type LLMClient interface {
    Chat(messages []Message) (*Response, error)
    StreamChat(messages []Message) (<-chan *Response, error)
    GetModels() ([]string, error)
}

// LLM 客户端工厂（插件化）
type LLMClientFactory interface {
    CreateClient(config LLMConfig) (LLMClient, error)
    SupportedProviders() []string
}

// 具体实现示例
type OpenAIClient struct {
    apiKey string
    model  string
    baseURL string
}

type GeminiClient struct {
    apiKey string
    model  string
}

type QwenClient struct {
    apiKey string
    model  string
    baseURL string
}

// 工厂注册机制
type LLMClientRegistry struct {
    factories map[string]LLMClientFactory
}

func (r *LLMClientRegistry) Register(provider string, factory LLMClientFactory) {
    r.factories[provider] = factory
}

func (r *LLMClientRegistry) CreateClient(config LLMConfig) (LLMClient, error) {
    factory, ok := r.factories[config.Provider]
    if !ok {
        return nil, fmt.Errorf("unsupported provider: %s", config.Provider)
    }
    return factory.CreateClient(config)
}
```

## 架构设计

```
┌─────────────────────────────────────────┐
│  前端（配置界面）                        │
│  - LLM 配置表单                          │
│  - API Key 管理                          │
└─────────────────────────────────────────┘
           │
           ▼ HTTP API
┌─────────────────────────────────────────┐
│  Go 后端（MCP Server）                   │
│  - MCP Tools（封装后端 API）             │
│  - MCP Resources（资源访问）              │
│  - LLM 配置管理                          │
└─────────────────────────────────────────┘
           │
           ▼
┌─────────────────────────────────────────┐
│  LLM 客户端（插件化，动态创建）            │
│  - OpenAI Client                        │
│  - Anthropic Client                     │
│  - Gemini Client                        │
│  - Qwen Client                          │
│  - Claude Client                        │
│  - 其他提供商（可扩展）                   │
└─────────────────────────────────────────┘
```

## 实现要点

### 1. MCP Server 实现

**依赖**：
- MCP Go SDK（如果有）或自己实现 MCP 协议
- HTTP Server（Gin/Echo/Fiber）

**功能**：
- 工具注册和发现
- 资源访问
- 请求处理

### 2. LLM 配置管理

**数据库表**：
```sql
CREATE TABLE llm_configs (
    id VARCHAR PRIMARY KEY,
    name VARCHAR NOT NULL,
    provider VARCHAR NOT NULL,  -- openai, anthropic, gemini, qwen, claude, etc.
    api_key VARCHAR NOT NULL,   -- 加密存储
    base_url VARCHAR,            -- 可选，某些提供商可能需要自定义 Base URL
    model VARCHAR NOT NULL,
    parameters JSONB,           -- 温度、最大 tokens、top_p 等参数
    enabled BOOLEAN DEFAULT true,
    is_default BOOLEAN DEFAULT false,  -- 是否为默认配置
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    
    -- 索引
    INDEX idx_provider (provider),
    INDEX idx_enabled (enabled)
);
```

**支持的 LLM 提供商**（可扩展）：
- OpenAI（GPT-4, GPT-3.5 等）
- Anthropic（Claude 系列）
- Google（Gemini 系列）
- Alibaba（Qwen 系列）
- 其他兼容 OpenAI API 格式的提供商
- 自定义提供商（通过 Base URL 配置）

**API 接口**：
- `GET /api/llm-configs` - 获取所有配置
- `GET /api/llm-configs/:id` - 获取单个配置
- `POST /api/llm-configs` - 创建配置
- `PUT /api/llm-configs/:id` - 更新配置
- `DELETE /api/llm-configs/:id` - 删除配置
- `POST /api/llm-configs/:id/test` - 测试配置有效性
- `POST /api/llm-configs/:id/set-default` - 设置为默认配置
- `GET /api/llm-providers` - 获取支持的 LLM 提供商列表
- `GET /api/llm-providers/:provider/models` - 获取指定提供商的可用模型列表

### 3. LLM 客户端实现（插件化架构）

**统一的客户端接口**：
```go
type LLMClient interface {
    Chat(ctx context.Context, messages []Message) (*Response, error)
    StreamChat(ctx context.Context, messages []Message) (<-chan *Response, error)
    GetModels(ctx context.Context) ([]string, error)
    GetProvider() string
}
```

**具体实现示例**：

**OpenAI Client**：
```go
type OpenAIClient struct {
    apiKey string
    model  string
    baseURL string
    client *http.Client
}

func (c *OpenAIClient) Chat(ctx context.Context, messages []Message) (*Response, error) {
    // 调用 OpenAI API
}
```

**Gemini Client**：
```go
type GeminiClient struct {
    apiKey string
    model  string
    client *http.Client
}

func (c *GeminiClient) Chat(ctx context.Context, messages []Message) (*Response, error) {
    // 调用 Gemini API
}
```

**Qwen Client**：
```go
type QwenClient struct {
    apiKey string
    model  string
    baseURL string
    client *http.Client
}

func (c *QwenClient) Chat(ctx context.Context, messages []Message) (*Response, error) {
    // 调用 Qwen API
}
```

**插件注册机制**：
```go
// 在应用启动时注册所有 LLM 提供商
func init() {
    registry.Register("openai", &OpenAIFactory{})
    registry.Register("gemini", &GeminiFactory{})
    registry.Register("qwen", &QwenFactory{})
    registry.Register("anthropic", &AnthropicFactory{})
    // 可以动态添加新的提供商
}
```

## 影响

### 如果选择 MCP 协议

**优势**：
- ✅ 标准化协议，易于集成
- ✅ 支持工具和资源发现
- ✅ 与 A2A Protocol 互补

**挑战**：
- ⚠️ 需要实现 MCP Server
- ⚠️ 需要将现有 API 封装为 MCP Tools
- ⚠️ 可能需要学习 MCP 协议规范

### 如果支持 LLM 配置

**优势**：
- ✅ 灵活支持多个 LLM 提供商
- ✅ 用户可以在前端配置
- ✅ 支持动态切换

**挑战**：
- ⚠️ 需要实现多个 LLM 客户端（但可以通过插件化架构简化）
- ⚠️ 需要管理配置和 API Key（需要加密存储）
- ⚠️ 需要处理不同 LLM 的 API 差异（统一接口抽象）
- ⚠️ 需要支持动态添加新的 LLM 提供商（插件化架构）

## 后续行动

1. **MCP Server 实现**：
   - 调研 MCP 协议规范
   - 实现 MCP Server
   - 将后端 API 封装为 MCP Tools

2. **LLM 配置管理**：
   - 设计数据库表结构（支持多种提供商）
   - 实现配置管理 API（CRUD + 测试）
   - 实现 LLM 客户端工厂（插件化架构）
   - 实现统一的 LLM 客户端接口
   - 实现主要 LLM 提供商的客户端（OpenAI、Gemini、Qwen、Anthropic 等）

3. **前端集成**：
   - 实现 LLM 配置界面
   - 实现配置测试功能
   - 实现配置切换功能

## 待确认问题

1. **MCP SDK**：是否有 Go 语言的 MCP SDK？如果没有，需要自己实现
2. **LLM SDK**：各 LLM 提供商的 Go SDK 是否可用？是否需要自己实现？
3. **配置安全**：API Key 如何安全存储？（加密存储）
4. **配置验证**：如何验证 LLM 配置的有效性？（测试 API）
5. **提供商扩展**：如何设计插件化架构，方便添加新的 LLM 提供商？
6. **API 兼容性**：不同 LLM 提供商的 API 差异如何处理？（统一接口抽象）
7. **默认配置**：如何管理默认 LLM 配置？
