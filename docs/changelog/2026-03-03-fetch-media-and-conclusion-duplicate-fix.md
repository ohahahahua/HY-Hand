# 2026-03-03 fetch_media 主动调用与结论重复修复

## 变更概述

1. 强化 fetch_media 系统提示，要求 Agent 在分析图片/视频时主动调用 fetch_media 拉取媒体，而非凭 URL 猜测。
2. 修复流式场景下非 create_plan 路径的回复重复问题。

## 影响范围

- 修改文件：`hy-hand-backend/internal/chat/executor.go`
- 关联问题：Agent 不主动拉取媒体、非 create_plan 时回复重复

## 详细说明

### 1. fetch_media 提示强化

原先 fetchMediaBlock 中写「由你自行判断是否需要查看，非必要可先不拉取」，导致 Agent 倾向不调用 fetch_media。现改为：

- 明确：要真实「看到」并分析图片/视频像素内容，必须先调用 fetch_media 拉取媒体。
- 明确：出现图片/视频 URL 且需分析时，必须调用 fetch_media 后再回答，不能仅根据 URL 猜测或凭经验推演。

与 `buildFetchMediaTool` 中已有说明「你必须调用此工具获取实际媒体后再回答，不能仅根据 URL 猜测」保持一致。

### 2. 结论重复修复

流式场景下，OnToken 已逐 token 推送内容，之后又 emit conclusion 导致同一内容展示两次。修改为：

- 当 `thinkingStreamed == true`（使用了流式推送）且 `len(response.ToolCalls) == 0` 时，不再 emit conclusion。
- 非流式场景下 `thinkingStreamed == false`，仍会 emit conclusion，保证内容能正常展示。

## 验证步骤

1. **fetch_media 主动调用**：发送含图片 URL 且要求分析内容的对话，观察 Agent 是否先调用 fetch_media 再回答。
2. **结论重复**：在未使用 create_plan 的情况下发起流式对话，确认回复不再重复展示。
