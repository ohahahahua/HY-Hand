# 变更：工具调用失败三次自动放弃

**日期**：2026年3月3日  
**类型**：✨ 新增

## 适用版本：v2.1+

## 变更概述

当工具调用（MCP / call_agent / fetch_media）连续失败累计 3 次时，系统自动放弃继续调用工具，改为强制 LLM 以纯文本方式回答用户，避免陷入无限重试。

## 影响范围

- 修改文件：`hy-hand-backend/internal/chat/executor.go`
- 主循环 `ExecuteChat`：累计工具失败次数，达 3 次时注入放弃提示并强制纯文本 Chat
- 计划执行 `runPlanExecute`：累计工具失败次数，达 3 次时中止计划并返回已有结果

## 详细说明

### 主循环逻辑

1. 新增 `toolFailureCount` 与常量 `maxToolFailures = 3`
2. 每次工具调用返回 `tool_error` 时，`toolFailureCount++`
3. 下一轮迭代开始前，若 `toolFailureCount >= 3`：
   - 注入用户消息：“工具调用已连续失败 3 次，已自动放弃...”
   - 使用 `Chat()` 纯文本调用获取最终回复
   - 若无 Chat 或调用失败，返回兜底提示

### 计划执行逻辑

1. 新增 `planToolFailureCount` 与 `planMaxToolFailures = 3`
2. 步骤内工具失败时累加，达 3 次时：
   - 设置 `stepConclusion = "工具调用已连续失败 3 次，计划执行中止。"`
   - 中止 `planLoop`，返回已有步骤结果

### 日志

- 主循环：`log.Warn("工具调用失败 (累计 %d/%d): %s - %s", ...)`
- 计划执行：`log.Warn("[runPlanExecute] 工具失败累计 %d 次，中止计划", ...)`

## 验证步骤

1. 配置一个不可达的 MCP Server，或 mock 返回错误的 call_agent
2. 发起需多次工具调用的对话
3. 确认第 3 次工具失败后，系统注入放弃提示并返回纯文本回复，不再继续调用工具
