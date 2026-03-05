# 变更概述

修复 Qwen 在调用 fetch_media 查看图片/视频后「直接停」的问题：视频必须使用 `video_url` 而非 `image_url`。

## 影响范围

- 修改：`hy-hand-backend/internal/llm/interface.go` - ContentPart 新增 VideoURL 字段
- 修改：`hy-hand-backend/internal/chat/executor.go` - executeFetchMediaTool 区分图片/视频返回类型
- 修改：`hy-hand-backend/internal/llm/providers/openai.go` - buildOpenAIContent 支持 video_url
- 修改：`hy-hand-backend/internal/llm/providers/gemini.go` - buildGenaiParts 支持 video_url

## 详细说明

### 问题

阿里云 DashScope 文档要求：
- 图片：`{"type": "image_url", "image_url": {"url": "..."}}`
- 视频：`{"type": "video_url", "video_url": {"url": "..."}}`

此前 fetch_media 对图片和视频均使用 `image_url`，Qwen 收到视频时无法正确解析，导致直接停止输出。

### 修复

1. **ContentPart**：新增 `VideoURL` 字段，用于 `type=video_url`；新增 `FPS` 字段，DashScope 要求视频携带 fps
2. **executeFetchMediaTool**：根据 `isVideo` 返回 `Type="video_url"` 或 `Type="image_url"`；视频 part 设置 `FPS: 2`
3. **OpenAI provider**（Qwen3 兼容模式）：`buildOpenAIContent` 输出 `video_url` 类型且携带 `fps: 2`（或 `p.FPS`）
4. **Gemini provider**：`buildGenaiParts` 支持解析 video_url 的 data URL 转为 InlineData

**适用范围**：fps 为 DashScope 视觉 API 对视频的通用要求，适用于 qwen3.5-plus、qwen3-vl-plus、qwen3-vl-flash、qwen-vl-max 等所有支持视频的模型。

### 验证步骤

1. 选择 vision 模型（如 qwen3-vl-plus、qwen3.5-plus）
2. 输入「分析这个视频：https://example.com/sample.mp4」
3. 确认 fetch_media 拉取成功后，模型正常输出分析内容（不再直接停）

## 适用版本

v2.x+
