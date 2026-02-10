# MCP 外部注册与自动发现 — 功能进度跟踪

> **设计文档**：[mcp-external-registration.md](./mcp-external-registration.md)  
> **创建日期**：2026-02-10  
> **负责人**：—  
> **当前状态**：🟢 Phase 1 + Phase 2 后端完成  
> **整体进度**：**45%**

---

## 进度总览

| 阶段 | 状态 | 进度 | 说明 |
|------|------|------|------|
| Phase 1: 基础设施 | ✅ 完成 | 100% | 模型变更 + 配置 + 认证中间件 |
| Phase 2: Push 模式 | ✅ 完成 | 100% | 注册/心跳/注销接口 + 超时检测 + API文档 |
| Phase 3: Pull 模式 | ⏳ 待开发 | 20% | 手动刷新已完成，Pull 调度器待开发 |
| Phase 4: 前端适配 | ⏳ 待开发 | 0% | MCP 管理页面区分展示 |
| Phase 5: 文档与示例 | 🟢 进行中 | 80% | 协议文档 + 接入示例 + API 在线文档 |

---

## Phase 1: 基础设施

### 1.1 MCPServer 模型扩展

- [x] 在 `internal/database/models/mcp_server.go` 中新增字段
  - [x] `Source` (manual/push/pull) + 常量定义
  - [x] `MCPToken` (Push 模式身份 Token)
  - [x] `VersionToken` (版本标识)
  - [x] `LastHeartbeat` (最后心跳时间)
  - [x] `PullInterval` (Pull 轮询间隔)
  - [x] `LastPullAt` (最后拉取时间)
  - [x] `LastPullError` (最后拉取错误)
  - [x] `ToolsHash` (工具列表 hash)
  - [x] `ToolsCount` (工具数量)
- [x] GORM 自动迁移兼容（新字段有默认值/允许 NULL）

### 1.2 配置扩展

- [x] 在 `internal/config/config.go` 中新增 `MCPConfig` 结构体
  - [x] `MCP_REGISTER_API_KEY`
  - [x] `MCP_HEARTBEAT_TIMEOUT` (默认 180s)
  - [x] `MCP_PULL_SCAN_INTERVAL` (默认 30s)
  - [x] `MCP_PULL_MAX_FAILURES` (默认 5)
- [x] 更新 `.env.example` 新增配置项
- [x] 更新 `.env` 新增配置项（dev-test-key-12345）

### 1.3 认证中间件

- [x] 创建 `internal/api/middleware/apikey_auth.go`
  - [x] 从 `X-API-Key` 请求头提取 Key
  - [x] 与环境变量中的 Key 比对
  - [x] 无效/缺失时返回 401
- [x] 创建 `internal/api/middleware/mcp_token_auth.go`
  - [x] 从 `Authorization: Bearer <token>` 提取 Token
  - [x] 查数据库验证 Token 有效性
  - [x] 将对应的 MCPServer 信息注入 Gin Context
  - [x] 无效时返回 401

---

## Phase 2: Push 模式

### 2.1 MCP Service 层扩展

- [x] 在 `internal/mcp/external_service.go` 中实现方法
  - [x] `RegisterExternalMCP(url, versionToken) → (*MCPServer, token, created, error)`
    - URL 幂等检查 + ParseServerFromURL 拉取 + Token 生成 + 保存
  - [x] `HandleHeartbeat(mcpServer, versionToken) → (refreshed, toolsCount, error)`
    - 更新 last_heartbeat + 比对 version_token + 变化时重新拉取 + 恢复 Enabled
  - [x] `UnregisterExternalMCP(mcpServerID) → error`
    - 级联删除绑定关系 + 删除记录
  - [x] `GetMCPServerByToken(token) → (*MCPServer, error)`
  - [x] `RefreshMCPServer(serverID) → (*MCPServer, changed, error)` — 手动刷新

### 2.2 外部注册 Handler

- [x] 创建 `internal/api/handlers/mcp_external_handler.go`
  - [x] `Register` — POST /api/external/mcp/register（API Key 认证）
  - [x] `Heartbeat` — POST /api/external/mcp/heartbeat（MCP Token 认证）
  - [x] `GetInfo` — GET /api/external/mcp/info（MCP Token 认证）
  - [x] `Unregister` — DELETE /api/external/mcp/unregister（MCP Token 认证）
  - [x] `APIDocs` — GET /api/external/mcp/docs（无需认证，返回完整 API 文档）

### 2.3 路由注册

- [x] 在 `internal/api/routes.go` 中新增路由组
  ```
  GET  /api/external/mcp/docs        — 无需认证
  POST /api/external/mcp/register    — APIKey 中间件
  POST /api/external/mcp/heartbeat   — MCPToken 中间件
  GET  /api/external/mcp/info        — MCPToken 中间件
  DELETE /api/external/mcp/unregister — MCPToken 中间件
  POST /api/mcp/servers/:id/refresh  — 手动刷新（内部管理接口）
  ```

### 2.4 心跳超时检测

- [x] `StartHeartbeatChecker` 后台 goroutine
  - [x] 每 60 秒扫描 `source=push` 且 `Enabled=true` 的记录
  - [x] `last_heartbeat` 超过阈值则标记 `Enabled=false`
  - [x] 在 `SetupRoutes` 中启动（读取 MCP_HEARTBEAT_TIMEOUT 环境变量）

### 2.5 编译验证

- [x] `go build ./...` 编译通过
- [x] 无 linter 错误

---

## Phase 3: Pull 模式

### 3.1 Pull 调度器

- [ ] 创建 `internal/mcp/pull_scheduler.go`
  - [ ] `PullScheduler` 结构体
  - [ ] `Start(ctx)` — 启动调度循环
  - [ ] `Stop()` — 优雅关闭
  - [ ] 定时扫描 `source=pull` 且 `Enabled=true` 的记录
  - [ ] 按 `pull_interval` 判断是否需要拉取
  - [ ] 拉取后对比 `tools_hash` 检测变更
  - [ ] 连续失败计数与自动禁用
- [ ] 在 `SetupRoutes` 中启动 Pull 调度器

### 3.2 手动刷新接口

- [ ] 在 `internal/api/handlers/mcp_handler.go` 中新增
  - [ ] `RefreshMCPServer` — POST /api/mcp/servers/:id/refresh
- [ ] 在 `internal/api/routes.go` 中注册路由

### 3.3 创建 Pull 类型 MCP 的增强

- [ ] 修改 `CreateMCPServer` 逻辑
  - [ ] 当 `source=pull` 时，创建后立即调用 URL 拉取信息
  - [ ] 自动填充 name、description、config
  - [ ] 计算初始 `tools_hash`

---

## Phase 4: 前端适配

### 4.1 MCP 管理页面

- [ ] MCP 列表增加 `来源` 列（手动/外部注册/定时拉取）
- [ ] 根据 source 展示不同的操作按钮
  - [ ] manual：编辑、删除
  - [ ] push：查看详情、禁用、删除
  - [ ] pull：修改轮询间隔、手动刷新、禁用、删除
- [ ] Push 类型增加心跳状态指示灯（🟢在线/🔴离线/⚪未知）
- [ ] Pull 类型增加上次拉取时间和错误信息展示

### 4.2 新增 Pull 类型创建流程

- [ ] 创建 MCP Server 对话框增加 `source` 选择
- [ ] 选择 `pull` 时显示轮询间隔配置
- [ ] 选择 `pull` 时提交后自动拉取并预览信息

### 4.3 类型定义更新

- [ ] 更新 `src/types/index.ts` 中 `MCPServer` 接口
  - [ ] 新增 source、version_token、last_heartbeat 等字段

### 4.4 API 接口更新

- [ ] 更新 `src/api/mcp.ts`
  - [ ] 新增 `refreshMCPServer(id)` 方法

---

## Phase 5: 文档与示例

### 5.1 协议设计文档

- [x] 架构设计
- [x] 数据模型变更
- [x] Push 模式协议规范（注册/心跳/查询/注销）
- [x] Pull 模式规范
- [x] 统一响应格式
- [x] 安全考虑
- [x] 前端展示变更

### 5.2 接入示例

- [x] Python 接入示例
- [x] curl 接入示例
- [ ] Go 接入示例

### 5.3 运维文档

- [ ] 配置说明
- [ ] 故障排查指南
- [ ] 监控指标建议

---

## 变更日志

| 日期 | 变更内容 |
|------|---------|
| 2026-02-10 | 完成功能设计文档和进度文件创建 |
| 2026-02-10 | 完成 Phase 1（基础设施）+ Phase 2（Push 模式）后端实现，编译通过 |

---

## 备注

- 本功能不影响已有 `source=manual` 的 MCP Server
- GORM 自动迁移会自动添加新字段，已有数据的新字段为默认值/NULL
- Push 模式和 Pull 模式可独立开发，互不依赖
- 前端适配可在后端接口就绪后再开始
