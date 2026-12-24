# HY-Hand 通用 Agent 构建器

由接入端的模型阅读 SOP、设计配置和复核结果。管理 MCP 负责校验配置、调用 HY-Hand、读取监控及切换版本。业务 Agent 使用平台中选定的模型，两种模型可以不同。

## 在当前机器使用

打开 shop 工作区的新会话，输入以下请求，并附上脱敏 SOP。

> 使用 hy-hand-builder 读取附件，把每一步对应到 Agent、工具和人工审批。先只预览，列出还缺的资源和验收条件。

> 按已核对的版本创建候选链，启动并用脱敏样例验收。给出真实委派和异常证据，暂不发布。

> 将通过验收的指定版本切为正式入口，返回版本号和回滚步骤。

原生支持 Agent Skills 的客户端可安装仓库 skills/hy-hand-builder 整个目录。仅支持 MCP 的客户端可以这样启动任务。

> 先调用 hy_hand 的 get_builder_skill，遵照 instructions，根据 schema 和附件生成流程并预览。不要把 example 里的业务规则当成我的要求。

只有聊天能力的模型需由宿主加载 SKILL.md 并代为执行工具。普通模型 API 本身不会自动安装技能。

## 安装

需要 Python 3.11+、本机 HY-Hand 管理 API（127.0.0.1 端口 8081）、Docker 和平台中已启用的模型。Windows 仓库根目录执行以下命令。

```powershell
python -m venv scripts/agent-mcp/.venv
./scripts/agent-mcp/.venv/Scripts/python.exe -m pip install -r scripts/agent-mcp/requirements.lock
./scripts/agent-mcp/session.ps1 -Login
```

requirements.lock 为当前 Windows 环境快照，其他平台用 requirements.txt。登录脚本使用 Windows 当前用户加密保存刷新令牌到 %LOCALAPPDATA%\HY-Hand\localhost-8081.xml。登录过期时重新执行最后一步。也可通过进程环境变量 HY_HAND_ACCESS_TOKEN 提供短期访问令牌，非 Windows 必须使用此方式。

### stdio

Codex 使用工作区 .codex/config.toml。其他客户端使用相同的 command 和 args。请按本机路径修改。

```toml
[mcp_servers.hy_hand]
command = 'E:\project\studio\shop\HY-Hand\scripts\agent-mcp\.venv\Scripts\python.exe'
args = ['-I', '-X', 'utf8', 'E:\project\studio\shop\HY-Hand\scripts\agent-mcp\server.py']
startup_timeout_sec = 30
tool_timeout_sec = 420
```

### 可选的本机 Streamable HTTP

在密码管理器中生成 32 个随机字节的无填充 base64url 令牌，保存至客户端的安全凭证设置。在 PowerShell 中输入同一令牌启动服务。

```powershell
$secret = Read-Host "MCP token" -AsSecureString
$env:HY_HAND_BUILDER_TOKEN = [System.Net.NetworkCredential]::new('', $secret).Password
try {
  ./scripts/agent-mcp/.venv/Scripts/python.exe -I -X utf8 scripts/agent-mcp/server.py --http
} finally {
  Remove-Item Env:HY_HAND_BUILDER_TOKEN
}
```

连接 http://127.0.0.1:8765/mcp ，使用 Authorization 请求头和 Bearer 令牌。仅支持本机非浏览器客户端，拒绝带 Origin 的请求。该令牌可使用管理功能，禁止公开端口、写入仓库、提供给业务 Agent 或复用模型密钥。默认不开启 HTTP。

## 运行边界

- 平台「自动化」提供定时调度和 Skill 接入。管理 MCP 提供 list_schedules、configure_schedule 和 pause_schedule。调度数据与历史保存在 PostgreSQL，由 HY-Hand API 服务执行。启用后每次向指定入口 Agent 创建新会话。使用工作流参数时，调度固定当前入口和版本。部署新版本后可用原任务 ID 更新。
- 调度使用五段 Cron 与明确时区。错过的时段合并触发一次，同一调度不会同时执行两轮。已上线的目标负责执行任务，离线或故障会记录失败。暂停不会中止已发出的任务。复查时指定 required_mcp_tools，缺少本轮工具成功记录会判失败。平台保留会话以追查实际执行。
- 修改通用 Skill 后运行 sync-skill.ps1，更新前端公开下载的 ZIP 和接入说明。

- 多轮运行时，把 `run_workflow` 返回的 `session_id` 传给下一次调用。会话与入口 Agent 绑定，发布切换后用新入口另开会话。可用 `trace_workflow` 指定版本及会话 ID，按 `trace_id` 分轮，并用下游任务的 `parent_span_id` 对应上游 A2A 调用的 `span_id`。管理 MCP 返回调用摘要，具体入参和结果可在平台任务监控中查看。旧记录缺少追踪字段时无法完整回溯。
- 复查时给 `run_workflow` 传 `require_fresh_mcp=true`。常见的重新查询措辞也会启用检查。用 `required_mcp_tools` 指定需要全部成功的工具名。省略工具清单时至少需要一次本轮已绑定工具的成功记录。缺失证据时返回 `acceptance.passed=false` 和空回复。可传 `revision` 测试已启动的候选版本，无需发布。此检查覆盖管理 MCP 的运行入口。

- list_resources 查看真实资源。create_agent 是兼容旧客户端的独立创建接口，不参与工作流版本管理。工作流走 preview_workflow、deploy_workflow、manage_workflow、run_case、workflow_status 和 run_workflow。
- 工作流节点和 create_agent 支持结构化 capabilities。填 name、description 和可选 tags。旧版字符串列表仍可用。Docker Agent 启动时将这些字段发布到 `/.well-known/agent-card.json` 的 `skills`。已在运行的容器需用新版镜像重建后才会更新 Agent Card。
- 工作流预览在 `configuration` 中逐节点列出模型、A2A、MCP 和能力。节点未声明能力时，预览从职责、输入、输出和异常处理生成一项能力并纳入版本。按节点职责决定 A2A 和 MCP 是否为空。现有部署保留原配置，更新需预览并部署新版本。
- 新版本有独立节点。预览摘要用于检查配置变更，不能证明人工授权。按用户授权操作，生产写入另需业务系统强制审批。start 会启动真实可访问的 Agent。工具验收可能产生真实副作用，优先使用只读沙箱。
- 验收按每个节点所在会话核对直接委派和工具集合、任务完成状态、模型记录及输出子串。它不能证明任意输入都正确，也不能替代财务规则或语义审核。异常时核对平台监控中的 session_id。调用超时先查状态，避免重复写入。
- promote 仅切换此 MCP 的 run_workflow 路由，再停止旧版。rollback 指向曾发布且验收通过的版本。外部直连、历史数据和已经执行的操作不会回退。stop_unconfirmed 非空时逐一检查容器。容器未设置开机自启，重启后用 start 恢复。
- 版本、脱敏业务配置和最近一次用例证据默认保存在 %LOCALAPPDATA%\HY-Hand\workflows，可用 HY_HAND_STATE 指定受限目录。同机客户端需共享该目录。备份时与平台数据库一起保存。部署中断会留下标为 incomplete 的记录，核对 ID 后停止残留节点，修订配置重新预览。不会自动删除已有 Agent。

## 本地订单台账 MCP

`demo/fixture.go` 提供 `order_due` 和 `payment_received`。每次调用都重新读取 `/ledger/orders.csv`。用 `demo/orders.example.csv` 初始化台账，金额为人民币。CSV 列名为 `order_id,due_cny,received_cny`。订单不存在时返回 `NOT_FOUND`，台账无法读取或命中重复订单时返回工具错误。

当前本机台账保存在 `%LOCALAPPDATA%\HY-Hand\order-ledger\orders.csv`。Docker 容器将台账目录以只读方式挂载到 `/ledger`。在 Docker 项目网络内沿用 `http://hy-mcp-fixture:8099/mcp`。可在主机更新 CSV，再通过 HY-Hand 重新查询。台账样例用于本地联调。
