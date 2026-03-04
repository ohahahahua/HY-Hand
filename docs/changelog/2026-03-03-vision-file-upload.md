# 变更概述

新增 Agent 测试对话的**视觉能力**与**图片上传**支持：当所选 LLM 模型具备 vision 能力时，可启用视觉模式并上传图片进行多模态对话。

## 影响范围

- 修改：`hy-hand-backend/internal/llm/interface.go` - Message 增加 ContentParts 多模态
- 修改：`hy-hand-backend/internal/chat/executor.go` - ChatConfig 增加 UserAttachments
- 修改：`hy-hand-backend/internal/api/handlers/agent_handler.go` - TestChat 支持 attachments/use_vision
- 修改：`hy-hand-backend/internal/llm/providers/openai.go` - 支持 ContentParts
- 修改：`hy-hand-backend/internal/llm/providers/gemini.go` - 支持 ContentParts + inlineData
- 修改：`hy-hand-frontend/src/api/agent.ts` - testStream 支持 use_vision、attachments
- 修改：`hy-hand-frontend/src/views/agents/AgentConfig.vue` - 视觉开关 + 图片上传 UI

## 详细说明

### 后端

1. **LLM Message 多模态**：新增 `ContentPart`（text / image_url），`Message.ContentParts` 非空时优先于 `Content`
2. **TestChat API**：请求体新增 `use_vision`、`attachments[]`（base64 + mime_type）
3. **Provider 适配**：
   - OpenAI：content 为 `[{type:"text", text:...}, {type:"image_url", image_url:{url:...}}]`
   - Gemini：parts 为 `[{text:...}, {inlineData:{mimeType, data}}]`
   - Qwen / Anthropic：暂未适配，后续可按需扩展

### 前端

1. **vision 检测**：监听 `config.llm_config_id` 变化，调用 `getModelCapabilities`，根据 `detailed_capabilities` 中是否存在 `id === 'vision'` 显示视觉选项
2. **视觉开关**：`useVision`，仅当 `visionSupported` 时显示
3. **图片上传**：`el-upload` 不自动上传，`on-change` 将文件转为 base64 存入 `chatAttachments`，最多 4 张
4. **发送逻辑**：`use_vision && attachments.length > 0` 时，将 `use_vision`、`attachments` 传入 testStream

### 注意事项

- 仅 **Agent 配置页的测试对话** 支持此功能；已上线 Agent 的聊天接口暂未支持
- 图片以 base64 传递，体积较大时请求体可能较大，建议单张 < 4MB

## 验证步骤

1. 选择支持 vision 的 LLM（如 gpt-4o、gemini-1.5-pro）
2. 在测试对话区应看到「使用视觉」开关
3. 开启后点击「添加图片」，选择图片
4. 输入问题（如「这张图片里有什么？」）并发送
5. 应收到基于图片内容的回复
