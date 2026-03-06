# 页面 vs 容器内聊天差异调研

## 问题现象

- **页面上**：调用正常
- **容器内**：调用失败，报错 `function_declarations[29].name: Invalid function name`（Gemini API）

## 根因假设（页面能成功调用 fetch_media，说明页面工具列表合法）

若页面已成功调用 fetch_media，则页面传给 Gemini 的工具列表应全部合法。容器报错说明**容器端的工具列表与页面不同**，可能多出或包含非法工具名。

### 工具来源差异

| 入口 | MCP 工具来源 | 网络环境 |
|------|--------------|----------|
| 页面 Test | `loadMCPToolsForAgent`：实时 `ListTools()`，失败时用 DB 缓存 | API 服务所在网络 |
| 容器 A2A | `initMCPTools`：bootstrap 的 `srv.Config["tools"]`，空则 `ListTools()` | Agent 容器所在网络 |

可能情况：某 MCP Server 在 API 侧连不上（`ListTools` 失败且无缓存），API 少该 Server 的工具；而 bootstrap 曾有该 Server 的缓存，容器启动时拿到了这些工具。容器因此多出一些工具，其中某个（如 index 29）名字不符合 Gemini 规范。

### 修复（已实现）

1. **tool_policies 下发**：bootstrap 现包含 `tool_policies`（llm_tools/render_tools 白名单），供容器在 ListTools 发现时过滤。
2. **initMCPTools 按策略过滤**：当 bootstrap 工具为空、走 `ListTools()` 发现时，按 `tool_policies` 过滤后再加入，与页面 `loadMCPToolsForAgent` 行为一致。
3. **sanitizeToolNameForLLM**：对 MCP 工具名做规范化，避免 Gemini 等 API 的非法字符问题。

## 调用路径对比

### 1. 页面「测试对话」（Agent Config Test Chat）

```
用户点击测试 → 前端 POST /api/v1/agents/:id/test
→ 主服务 API (agent_handler.Chat)
→ loadMCPToolsForAgent(agentID)     // 实时 ListTools() 或 DB 缓存
→ CreateClientFromConfig(req.LLMConfigID)  // 用户选择的 LLM
→ chat.ExecuteChat(cfg, message)
→ 在 API 进程内执行，不经过 Agent 容器
```

### 2. 容器内调用（A2A Execute）

```
其他 Agent 的 call_agent 或 A2A 客户端 → Agent 容器的 /a2a
→ AgentMessageHandler.HandleMessage
→ BuildChatConfig（使用 bootstrap 配置）
→ MCP 工具来自 initMCPTools（bootstrap 的 srv.Config["tools"] 或 ListTools）
→ LLM 来自 config.LLMConfig（Agent 的默认 LLM）
→ chat.ExecuteChat(cfg, message)
→ 在 Agent 容器内执行
```

## 可能差异点

| 维度 | 页面 Test | 容器 A2A |
|------|-----------|----------|
| 执行位置 | 主服务 API 进程 | Agent 容器进程 |
| MCP 工具来源 | `loadMCPToolsForAgent` 实时 ListTools | bootstrap 缓存或 init 时 ListTools |
| LLM 来源 | `req.LLMConfigID`（前端传入） |  Agent 的 `config.LLMConfig` |
| 网络可达性 | API 能访问的 MCP | 容器能访问的 MCP（可能不同） |

## 根因假设（需验证）

### 假设 A：不是同一个 Agent

- 页面测试的是 Agent A（无 MCP 或工具少 / 不同 LLM）
- 容器内被调用的是 Agent B（有 30+ 个 MCP 工具，且第 30 个名字非法）

**验证**：确认「页面上可用的」具体是哪个 Agent，以及容器报错的是哪个 Agent。

### 假设 B：LLM 不同

- 页面 Test 可手动选 `llm_config_id`，若选了 Qwen/OpenAI 等，对工具名限制更松
- 容器使用 Agent 默认 LLM（若为 Gemini），对 `function name` 校验更严

**验证**：对比页面请求里的 `llm_config_id` 与 Agent 配置里的 `llm_config_id`，以及二者对应的 provider。

### 假设 C：MCP 工具集合不同

- 页面：`loadMCPToolsForAgent` 从 MCP Server 实时拉工具，某些 Server 网络不通时工具更少
- 容器：bootstrap 从 `srv.Config["tools"]` 取缓存，或 init 时 ListTools；若网络/缓存不同，工具列表可能不同

**验证**：在 API 和容器启动时打日志，输出工具数量及第 29、30 个工具名，确认是否一致。

### 假设 D：工具名本身就非法（已修复）

- 第 30 个 MCP 工具名含 `/`、空格等 Gemini 非法字符
- 通过 `sanitizeToolNameForLLM` 统一规范后，两种路径都应用同一套工具名

**验证**：部署包含 sanitize 的版本后，页面和容器是否都能正常调用。

## 建议排查步骤

1. **确认 Agent 与 LLM**
   - 页面上成功的对话使用的是哪个 Agent ID？
   - 该 Agent 的 `llm_config_id` 对应的是哪个 provider（如 Gemini）？
   - 容器报错时正在处理的是同一个 Agent 吗？

2. **打日志定位第 30 个工具**
   - 在 `buildAllTools` 中临时加日志，打印每个工具的 `Name`
   - 确认 index 29 的完整工具名和来源 MCP Server

3. **对比工具列表**
   - 对同一 Agent，分别从「页面 Test」和「容器 A2A」触发一次调用
   - 对比两次 buildAllTools 得到的工具数量及名称列表

4. **验证修复效果**
   - 部署带 `sanitizeToolNameForLLM` 的版本
   - 同时验证页面和容器调用是否都正常
