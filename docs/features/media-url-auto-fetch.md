# 从用户输入中的 URL 自动获取媒体并分析（设计稿）

> 需求：用户输入包含图片/视频链接时，让系统或 LLM 能够获取该媒体内容并进行 vision 分析。  
> 状态：**方案 B 已实现**（2026-03-03）

## 1. 场景示例

- 用户：「分析这张图片：https://example.com/chart.png」
- 用户：「看看这个视频里发生了什么 https://cdn.xxx/video.mp4」
- 用户直接粘贴图床链接，期望 Agent 理解图片内容并回答

## 2. 架构现状

- **用户消息入口**：`ExecuteChat(cfg, userMessage)`，`cfg.UserAttachments` 为显式上传的附件
- **Vision 路径**：`UserAttachments` 非空时，构建 `ContentParts = [text, image_url, ...]` 发送给 LLM
- **工具链**：已有 `call_agent`、MCP 工具，tool result 为**纯文本**（无法在 tool 消息中直接携带图片）

## 3. 两种实现路线

### 方案 A：预处理（系统侧解析 URL）

**流程**：在构建首轮 user message 之前，扫描 `userMessage` 中的 URL → 拉取 → 若为图片/视频则转为 base64 加入 `UserAttachments`。

```
用户输入 "分析 https://x.jpg"
    → 正则提取 URL
    → HTTP GET 拉取
    → Content-Type 为 image/* 或 video/*？
    → 转为 base64，加入 UserAttachments
    → 构建 ContentParts [text, image_url]
    → 首轮即发给 LLM 分析
```

**优点**：

- 实现简单：只需在 `ExecuteChat` 或上游 handler 增加一个 `extractAndFetchMediaURLs(userMessage) []ContentPart` 预处理
- 首轮即可分析，无额外 LLM 轮次
- 与现有 `UserAttachments` 流程完全兼容

**缺点**：

- 非「LLM 自己判断」，而是系统用正则/规则判断
- 可能误拉：短链接、非媒体 URL 若被误识别会浪费请求
- 需处理超时、403、重定向、大文件限制

**实现要点**：

- URL 匹配：扩展名（.jpg/.png/.gif/.webp/.mp4/.webm）或常见图床域名（如 imgur、cdn）
- 安全：仅允许 HTTP/HTTPS，可配置域名白名单
- 限制：单条消息最多 N 个 URL、单文件大小上限、总超时

---

### 方案 B：内置工具 fetch_media（LLM 决策）

**流程**：新增内置工具 `fetch_media(url: string)`，LLM 看到用户输入中的 URL 后，**决定**是否调用该工具；执行后需要把图片「喂」给下一轮 LLM 才能做 vision 分析。

**难点**：OpenAI/Gemini 的 tool/function 消息的 `content` 仅为文本，无法直接携带图片。需要**特殊编排**：

1. 用户：「分析 https://x.jpg」
2. LLM 输出：`tool_call fetch_media(url="https://x.jpg")`
3. 执行工具：拉取 URL，得到图片 bytes
4. 追加 `assistant` 消息（含 tool_calls）和 `tool` 消息（如 "已获取图片"）
5. **关键**：再追加一条**合成的 user 消息**，内容为 `ContentParts = [text: "请分析以下来自链接的图片", image_url: data:...]`
6. 继续主循环，调用 LLM → 模型本轮收到带图片的 user 消息，完成 vision 分析

```
messages 序列：
  user: "分析 https://x.jpg"
  assistant: { tool_calls: [fetch_media(url)] }
  tool: "已获取图片"
  user: [text + image]  ← 合成消息，让模型「看到」图片
  assistant: "根据图片分析，内容是..."
```

**优点**：

- LLM 自己决定何时需要拉取媒体，语义更准确
- 可处理模糊场景：如「如果第 2 个链接是图片请分析」——LLM 可选择性调用
- 与 MCP、call_agent 等工具链一致，易扩展

**缺点**：

- 多一轮 LLM 调用（先 tool_call，再带图分析）
- 需在 executor 中对 `fetch_media` 做特殊处理：识别工具返回成功 → 注入合成 user 消息
- 视频需考虑：部分 vision 模型支持视频，部分不支持，工具描述需说明

**实现要点**：

- 在 `buildAllTools` 中增加 `fetch_media` 内置工具（仅在模型具备 vision 能力时注入）
- 在 tool 执行分支：若 `tc.Name == "fetch_media"` 且执行成功，除追加 tool 消息外，再 append 一条带 `ContentParts` 的 user 消息
- 工具返回格式可约定：`{"status":"ok","media_type":"image","data":"base64..."}`，executor 据此构造 image_url

---

## 4. 视频支持

- **预处理**：与图片相同，匹配 `.mp4` / `.webm` 等，拉取后按 `video` 类型加入（若接口支持）
- **工具链**：`fetch_media` 可统一处理 image/video，根据 Content-Type 或扩展名区分
- **模型能力**：Gemini 等支持 video，需按 `capabilities` 判断；Qwen/OpenAI 的 video 支持需查具体模型

## 5. 推荐路线

| 场景 | 建议 |
|------|------|
| 快速上线、常见「贴链接分析」 | **方案 A** 预处理 |
| 强调「LLM 主动判断」、复杂决策 | **方案 B** 内置工具 |
| 折中 | 先做 **方案 A**，后续再补充 **方案 B** 作为增强（可配置开关） |

## 6. 方案 B 实现情况（2026-03-03）

- [x] 在 buildAllTools 中增加 fetch_media 内置工具（仅在 VisionSupported 时注入）
- [x] 在 tool 执行分支处理 fetch_media：HTTP 拉取 URL，校验 Content-Type/扩展名，转为 base64
- [x] 成功时注入合成 user 消息（ContentParts = [text, image_url]），下一轮 LLM 可见图分析
- [x] TestChat 与 cmd/agent 均根据 capabilities 设置 VisionSupported、FetchMediaProxyURL

涉及文件：
- `internal/chat/executor.go`：buildFetchMediaTool、executeFetchMediaTool、合成 user 注入
- `internal/api/handlers/agent_handler.go`：VisionSupported、FetchMediaProxyURL
- `cmd/agent/main.go`：同上

## 7. 后续待定

- [ ] URL 白名单 / 黑名单策略
- [ ] 视频在 Qwen / OpenAI 上的支持情况
- [ ] 是否与 MCP 的「网页抓取」等工具联动（如 MCP 提供 fetch_url）
