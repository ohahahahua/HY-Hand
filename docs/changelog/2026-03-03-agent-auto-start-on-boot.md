# 2026-03-03 普通 Agent「重启时自动上线」开关

## 变更概述

为普通 Agent 新增 `auto_start_on_boot` 配置项。开启后，API 每次重启时会自动启动该 Agent，行为与系统 Agent 一致。

## 影响范围

- 修改文件：`hy-hand-backend/internal/agent/service.go`、`hy-hand-frontend/src/views/agents/AgentConfig.vue`
- 新增配置：`config.auto_start_on_boot`（bool，默认 false）

## 详细说明

### 1. 后端逻辑

- `AutoStartSystemAgents` 现会同时启动：
  - 所有 `is_system = true` 的系统 Agent
  - 所有 `config.auto_start_on_boot = true` 的普通 Agent
- 新增 `getBool` 辅助函数解析 config 中的布尔字段

### 2. 前端开关

- 在 Agent 配置页「模型配置」区块中增加「重启时自动上线」开关
- 仅对非系统 Agent 显示（系统 Agent 固定自动启动，无需开关）

### 3. 配置存储

- 保存在 Agent 的 `config` JSON 中：`{"auto_start_on_boot": true}`

## 验证步骤

1. 创建或编辑一个普通 Agent，开启「重启时自动上线」
2. 保存后重启 API 服务
3. 观察日志：应出现 `Auto-starting agent: xxx (id)...` 和 `Agent xxx auto-started successfully`
