# 统一模型接口架构设计

## 1. 概述

本系统采用**统一模型接口 + 能力扩展**的架构设计：

- **基础层**：以 OpenAI 兼容接口为底座，支持标准对话功能
- **扩展层**：根据模型特有能力，调用专用接口实现高级功能
- **发现层**：通过调研 + API 探测，动态识别模型能力

```
┌─────────────────────────────────────────────────────────────┐
│                        前端 UI                              │
│  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐           │
│  │ 基础对话 │ │深度思考 │ │Deep     │ │ 视觉    │  ...      │
│  │         │ │         │ │Research │ │         │           │
│  └────┬────┘ └────┬────┘ └────┬────┘ └────┬────┘           │
└───────┼──────────┼──────────┼──────────┼───────────────────┘
        │          │          │          │
        ▼          ▼          ▼          ▼
┌─────────────────────────────────────────────────────────────┐
│                    统一模型接口层                            │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              UnifiedModelClient                       │  │
│  │  - Chat()           基础对话（OpenAI 兼容）           │  │
│  │  - ChatWithThinking() 深度思考（扩展）                │  │
│  │  - DeepResearch()   深度研究（扩展）                  │  │
│  │  - Vision()         视觉理解（扩展）                  │  │
│  │  - GetCapabilities() 获取模型能力                     │  │
│  └──────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
        │
        ▼
┌─────────────────────────────────────────────────────────────┐
│                    提供商适配层                              │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐       │
│  │ OpenAI   │ │ Gemini   │ │ Anthropic│ │  Qwen    │       │
│  │ Adapter  │ │ Adapter  │ │ Adapter  │ │ Adapter  │       │
│  └──────────┘ └──────────┘ └──────────┘ └──────────┘       │
└─────────────────────────────────────────────────────────────┘
```

## 2. 模型能力定义

### 2.1 能力枚举

```go
// ModelCapability 模型能力
type ModelCapability string

const (
    // 基础能力
    CapChat           ModelCapability = "chat"            // 基础对话
    CapStreaming      ModelCapability = "streaming"       // 流式输出
    CapFunctionCall   ModelCapability = "function_call"   // 函数调用
    
    // 多模态能力
    CapVision         ModelCapability = "vision"          // 图像理解
    CapAudio          ModelCapability = "audio"           // 音频理解
    CapVideo          ModelCapability = "video"           // 视频理解
    CapImageGen       ModelCapability = "image_gen"       // 图像生成
    CapAudioGen       ModelCapability = "audio_gen"       // 音频生成
    
    // 高级能力
    CapThinking       ModelCapability = "thinking"        // 深度思考
    CapDeepResearch   ModelCapability = "deep_research"   // 深度研究
    CapWebSearch      ModelCapability = "web_search"      // 网页搜索
    CapCodeExecution  ModelCapability = "code_execution"  // 代码执行
    CapFileSearch     ModelCapability = "file_search"     // 文件搜索
    
    // 上下文能力
    CapLongContext    ModelCapability = "long_context"    // 长上下文 (>100k tokens)
    CapCaching        ModelCapability = "caching"         // 上下文缓存
)
```

### 2.2 模型信息结构

```go
// ModelInfo 模型信息
type ModelInfo struct {
    ID              string            `json:"id"`
    Provider        string            `json:"provider"`
    DisplayName     string            `json:"display_name"`
    Description     string            `json:"description"`
    Capabilities    []ModelCapability `json:"capabilities"`
    InputTokenLimit int               `json:"input_token_limit"`
    OutputTokenLimit int              `json:"output_token_limit"`
    
    // 能力特定配置
    ThinkingConfig      *ThinkingConfig      `json:"thinking_config,omitempty"`
    DeepResearchConfig  *DeepResearchConfig  `json:"deep_research_config,omitempty"`
    VisionConfig        *VisionConfig        `json:"vision_config,omitempty"`
}

// ThinkingConfig 深度思考配置
type ThinkingConfig struct {
    ParameterName string `json:"parameter_name"` // 如 "thinking" 或 "extended_thinking"
    DefaultBudget int    `json:"default_budget"` // 默认思考 token 预算
}

// DeepResearchConfig 深度研究配置
type DeepResearchConfig struct {
    AgentName     string `json:"agent_name"`      // 如 "deep-research-pro-preview-12-2025"
    APIEndpoint   string `json:"api_endpoint"`    // 专用 API 端点
    IsAsync       bool   `json:"is_async"`        // 是否异步执行
    MaxDuration   int    `json:"max_duration"`    // 最大执行时间（秒）
}
```

## 3. 统一接口定义

### 3.1 Go 接口

```go
// UnifiedModelClient 统一模型客户端接口
type UnifiedModelClient interface {
    // 基础能力
    Chat(ctx context.Context, messages []Message, options *ChatOptions) (*ChatResponse, error)
    StreamChat(ctx context.Context, messages []Message, options *ChatOptions) (<-chan *ChatResponse, error)
    
    // 能力查询
    GetCapabilities() []ModelCapability
    HasCapability(cap ModelCapability) bool
    GetModelInfo() *ModelInfo
    
    // 扩展能力（仅在支持时可用）
    ChatWithThinking(ctx context.Context, messages []Message, options *ThinkingOptions) (*ThinkingResponse, error)
    DeepResearch(ctx context.Context, query string, options *DeepResearchOptions) (*DeepResearchResponse, error)
    VisionAnalyze(ctx context.Context, images []Image, prompt string, options *VisionOptions) (*VisionResponse, error)
}

// ChatOptions 对话选项
type ChatOptions struct {
    Temperature   float64
    MaxTokens     int
    TopP          float64
    Tools         []Tool           // 函数调用
    ResponseFormat *ResponseFormat // 结构化输出
}

// ThinkingOptions 深度思考选项
type ThinkingOptions struct {
    ChatOptions
    ThinkingBudget int  `json:"thinking_budget"` // 思考 token 预算
    ShowThinking   bool `json:"show_thinking"`   // 是否返回思考过程
}

// DeepResearchOptions 深度研究选项
type DeepResearchOptions struct {
    OutputFormat   string   `json:"output_format"`   // 输出格式要求
    MaxSearches    int      `json:"max_searches"`    // 最大搜索次数
    FileStores     []string `json:"file_stores"`     // 文件存储（可选）
    StreamProgress bool     `json:"stream_progress"` // 是否流式返回进度
}
```

### 3.2 响应结构

```go
// ChatResponse 对话响应
type ChatResponse struct {
    Message     Message    `json:"message"`
    TokenUsage  TokenUsage `json:"token_usage"`
    FinishReason string    `json:"finish_reason"`
}

// ThinkingResponse 深度思考响应
type ThinkingResponse struct {
    ChatResponse
    ThinkingContent string `json:"thinking_content,omitempty"` // 思考过程
    ThinkingTokens  int    `json:"thinking_tokens"`
}

// DeepResearchResponse 深度研究响应
type DeepResearchResponse struct {
    InteractionID string   `json:"interaction_id"`
    Status        string   `json:"status"` // "in_progress", "completed", "failed"
    Report        string   `json:"report,omitempty"`
    Citations     []Citation `json:"citations,omitempty"`
    TokenUsage    TokenUsage `json:"token_usage"`
    Duration      int      `json:"duration"` // 执行时长（秒）
}
```

## 4. 前端适配方案

### 4.1 模型能力展示

在 LLM 配置页面，获取模型列表时同时返回能力信息：

```typescript
interface ModelInfo {
  id: string
  provider: string
  displayName: string
  capabilities: string[]  // ["chat", "vision", "thinking", ...]
  inputTokenLimit: number
  outputTokenLimit: number
}

// 能力标签组件
const capabilityLabels = {
  chat: { label: '对话', color: 'blue' },
  vision: { label: '视觉', color: 'green' },
  thinking: { label: '深度思考', color: 'purple' },
  deep_research: { label: 'Deep Research', color: 'orange' },
  long_context: { label: '长上下文', color: 'cyan' },
  // ...
}
```

### 4.2 Agent 配置页面适配

根据选中的 LLM 模型能力，动态显示/隐藏功能：

```vue
<template>
  <!-- 基础对话：始终显示 -->
  <ChatPanel />
  
  <!-- 深度思考：仅当模型支持时显示 -->
  <ThinkingPanel v-if="hasCapability('thinking')" />
  
  <!-- Deep Research：仅当模型支持时显示 -->
  <DeepResearchPanel v-if="hasCapability('deep_research')" />
  
  <!-- 视觉输入：仅当模型支持时显示 -->
  <ImageUpload v-if="hasCapability('vision')" />
</template>

<script setup>
const hasCapability = (cap: string) => {
  return selectedModel.value?.capabilities?.includes(cap)
}
</script>
```

### 4.3 API 调用适配

```typescript
// 根据能力选择调用方式
async function sendMessage(message: string, options: any) {
  const model = selectedModel.value
  
  if (options.useDeepResearch && hasCapability('deep_research')) {
    // 调用 Deep Research API
    return await agentApi.deepResearch(agentId, {
      query: message,
      ...options.deepResearchOptions
    })
  }
  
  if (options.useThinking && hasCapability('thinking')) {
    // 调用深度思考 API
    return await agentApi.chatWithThinking(agentId, {
      message,
      thinking_budget: options.thinkingBudget
    })
  }
  
  // 默认：基础对话
  return await agentApi.chat(agentId, { message })
}
```

## 5. 模型接入流程

当需要接入新模型时，按以下流程进行：

### 5.1 调研阶段

1. **API 文档调研**
   - 基础对话 API（是否兼容 OpenAI 格式）
   - 特殊能力 API（深度思考、Deep Research 等）
   - 模型列表 API（是否返回能力信息）

2. **能力识别**
   - 确定模型支持的能力列表
   - 记录每个能力的 API 调用方式
   - 确定参数格式和响应格式

### 5.2 实现阶段

1. **创建适配器**
   ```
   internal/llm/providers/{provider}.go
   internal/llm/providers/{provider}_methods.go  // 特殊能力方法
   ```

2. **实现统一接口**
   - 实现 `UnifiedModelClient` 接口
   - 基础能力使用 OpenAI 兼容格式
   - 扩展能力调用专用 API

3. **注册模型信息**
   - 在 `init()` 中注册提供商
   - 提供 `GetModelInfo()` 返回能力信息

### 5.3 前端适配

1. 更新模型能力展示
2. 添加新能力的 UI 组件
3. 适配 API 调用逻辑

## 6. 已支持模型能力矩阵

| 模型 | 对话 | 流式 | 视觉 | 思考 | Deep Research | 长上下文 |
|------|------|------|------|------|---------------|----------|
| gpt-4o | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| gpt-4o-mini | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| claude-3-5-sonnet | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ |
| gemini-2.0-flash | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ |
| gemini-3-pro | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ |
| deep-research-pro | ❌ | ❌ | ❌ | ❌ | ✅ | - |
| qwen-max | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ |

> 注：此表需要根据实际调研结果持续更新

## 7. 新模型接入示例

### 示例：接入 Gemini Deep Research

**调研结果**：
- API：Interactions API（非 generateContent）
- Agent 名称：`deep-research-pro-preview-12-2025`
- 执行模式：异步（background=true）
- 特殊参数：stream, agent_config.thinking_summaries

**能力配置**：
```go
DeepResearchConfig: &DeepResearchConfig{
    AgentName:   "deep-research-pro-preview-12-2025",
    APIEndpoint: "https://generativelanguage.googleapis.com/v1beta/interactions",
    IsAsync:     true,
    MaxDuration: 3600, // 60 分钟
}
```

**实现文件**：
- `internal/llm/providers/gemini_deep_research.go`

---

## 8. Deep Research 集成（已实现）

### 8.1 后端实现

**文件结构：**
```
hy-hand-backend/internal/llm/providers/
├── gemini.go               # 标准 Gemini 模型（generateContent）
└── gemini_deep_research.go # Deep Research（Interactions API）

hy-hand-backend/internal/api/handlers/
└── deep_research_handler.go # Deep Research API 处理器
```

**API 端点：**
| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/research/start` | 启动研究任务 |
| POST | `/api/research/stream` | 流式研究（SSE） |
| GET | `/api/research/tasks` | 列出所有任务 |
| GET | `/api/research/tasks/:task_id` | 获取任务状态 |
| POST | `/api/research/tasks/:task_id/cancel` | 取消任务 |
| DELETE | `/api/research/tasks/:task_id` | 删除任务 |

### 8.2 前端实现

**文件：**
- `src/views/research/DeepResearch.vue` - Deep Research 页面
- `src/api/research.ts` - API 客户端

**路由：** `/research`

### 8.3 使用流程

1. 在 LLM 配置中添加 Gemini API Key
2. 进入 Deep Research 页面
3. 选择 Gemini 配置，输入研究主题
4. 启动研究，等待完成（5-20分钟）
5. 查看包含引用的研究报告

---

## 下一步

请提供需要接入的具体模型，我将进行调研并实现对应的接口扩展。
