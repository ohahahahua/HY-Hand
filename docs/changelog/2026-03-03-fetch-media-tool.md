# 变更概述

实现**方案 B**：内置工具 `fetch_media`，由 LLM 主动决定何时从用户输入中的 URL 拉取图片/视频并进行分析。

## 影响范围

- 修改：`hy-hand-backend/internal/chat/executor.go`
- 修改：`hy-hand-backend/internal/api/handlers/agent_handler.go`
- 修改：`hy-hand-backend/cmd/agent/main.go`
- 更新：`docs/features/media-url-auto-fetch.md`

## 详细说明

### 1. 流程

1. 用户输入：「分析这张图片 https://example.com/chart.png」
2. LLM 调用 `fetch_media(url="https://example.com/chart.png")`
3. 执行工具：HTTP GET 拉取，校验 Content-Type/扩展名，转 base64
4. 追加 assistant（tool_calls）、tool 消息
5. **注入合成 user 消息**：`ContentParts = [text, image_url]`，让模型「看到」图片
6. 继续主循环，LLM 下一轮收到带图 user 消息，完成 vision 分析

### 2. 新增配置

- `ChatConfig.VisionSupported`：模型是否支持 vision，为 true 时注入 `fetch_media` 工具
- `ChatConfig.FetchMediaProxyURL`：拉取 URL 时使用的代理（可选）

### 3. 安全与限制

- 仅允许 HTTP/HTTPS
- 单文件最大 10MB
- 超时 30 秒
- 根据 Content-Type 或扩展名判断 image/video

### 4. 验证步骤

1. 选择 vision 模型（如 gpt-4o、gemini-1.5-flash）进行测试
2. 输入「分析这张图：https://example.com/sample.png」
3. 确认 LLM 调用 fetch_media 并展示工具步骤
4. 确认最终回复包含对图片的分析

## 适用版本

v2.x+
