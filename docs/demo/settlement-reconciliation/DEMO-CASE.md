# HY-Hand 公网演示用例｜七 Agent 异步月结

财务主管要完成美、欧、英三个虚构店铺的 2026 年 11 月月结。主用例由平台定时触发，七个 Agent 完成六次异步 A2A 委派。订单凭证和银行流水分两次等待外部回调，财务复核后由人工审批交付。整个演示使用同一份只读模拟结算快照。

[公网演示站](https://39.108.88.224/) · [业务 SOP](SOP.md) · [七 Agent 验收脚本](run_public_async_monthly.py)

## 0. 清理后的服务端准备

此前的测试 Agent、调度、运行记录、测试 Token 和三个演示 MCP 注册已清理。每次演示前，部署人员先恢复只读 MCP。演示电脑只需安装 Skill 和签发独立 Token，七个 Agent 和本次调度由验收脚本创建。

在运行 HY-Hand 的服务器上，从仓库根目录执行以下 PowerShell 命令。Docker 网络名以部署中的 API 容器所在网络为准，本次公网部署使用 `hy-hand_hy-hand-dev`。

```powershell
$demo = (Resolve-Path 'docs/demo/settlement-reconciliation').Path
docker build -t hy-monthly-api:1 -f (Join-Path $demo 'Dockerfile.api') $demo
$network = 'hy-hand_hy-hand-dev'
$image = 'hy-settlement-demo-mcp:replay'
docker run -d --name hy-monthly-api --network $network hy-monthly-api:1
$endpoint = 'HY_MONTHLY_API=http://hy-monthly-api:8080/v1/monthly'
docker build -t $image -f (Join-Path $demo 'Dockerfile.mcp') $demo
docker run -d --name hy-settlement-demo-mcp --network $network -e $endpoint $image
docker run -d --name hy-order-evidence-demo-mcp --network $network -e $endpoint -e HY_DEMO_ORDER_LOOKUP=1 $image
docker run -d --name hy-payout-evidence-demo-mcp --network $network -e $endpoint -e HY_DEMO_PAYOUT_LOOKUP=1 $image
```

管理员在 **MCP 管理**里注册并启用下面三个服务，类型为外部 MCP。已有同名容器或配置时复用并核对地址。

| 名称 | 服务端地址 |
|---|---|
| 跨境月结 · 批量对账 MCP | `http://hy-settlement-demo-mcp:8099/mcp` |
| 跨境月结 · 原始凭证 MCP | `http://hy-order-evidence-demo-mcp:8099/mcp` |
| 跨境月结 · 银行流水 MCP | `http://hy-payout-evidence-demo-mcp:8099/mcp` |

## 1. 从另一台电脑安装 Skill 和配置 Token

1. 打开公网演示站，以管理员身份登录，进入右上角 **用户名 → 安装 Skill**。确认 HTTPS 正常。
2. 为演示电脑签发独立短期 Skill Token（例如 1 天），复制页面给出的安装命令并在该电脑运行。完整 Token 仅在签发时显示，保存在当前用户的加密凭证文件或客户端安全配置中。
3. Windows 需要 Python 3.11+。安装程序从公网下载 Skill 和管理 MCP 包，安装 Python 依赖，生成 `mcp.json`。检测到 Codex CLI 时会注册 MCP。macOS/Linux 参照[公网接入说明](https://39.108.88.224/skills/hy-hand-builder/INSTALL.txt)。
4. 重开客户端会话，调用 `get_builder_skill`、`list_resources`、`list_schedules`，确认 Skill 说明、模型、三套 MCP 和现有调度均可读取。

服务器端应已启用模型，注册以下三个只读 MCP。客户端无需本机运行 HY-Hand 服务、Docker 或业务数据 MCP。

| MCP | 业务工具 |
|---|---|
| 跨境月结 · 批量对账 MCP | `validate_batch_exports`、`reconcile_order_export`、`reconcile_bank_export`、`assemble_reconciliation_report` |
| 跨境月结 · 原始凭证 MCP | `lookup_export_order` |
| 跨境月结 · 银行流水 MCP | `lookup_export_payout` |

## 2. 主用例｜定时触发七 Agent 异步月结

```mermaid
flowchart LR
    L[月结主管] --> Q[数据质检]
    L --> O[订单核对]
    O --> E[原始订单凭证]
    E --> W1[外部订单凭证回调]
    L --> B[银行核对]
    B --> P[原始银行流水]
    P --> W2[外部银行流水回调]
    L --> R[财务复核]
    R --> A[人工审批]
```

从[公网复跑包](https://39.108.88.224/skills/public-settlement-showcase.zip)解压后，在解压目录运行。客户端路径按安装输出调整，证据目录使用尚未创建的路径。

```powershell
$client = Join-Path $env:LOCALAPPDATA 'HY-Hand/builder-clients/39-108-88-224-443'
$evidence = Join-Path (Get-Location) ('monthly-evidence-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
& (Join-Path $client '.venv/Scripts/python.exe') -X utf8 ./run_public_async_monthly.py --client (Join-Path $client 'mcp.json') --evidence $evidence
```

| 阶段 | 现场操作与验收 |
|---|---|
| 定时触发 | 脚本创建七个 Agent 和临时每分钟调度。首次触发后暂停未来触发。用 `run.json` 中的会话 ID 在运行记录中定位本次月结。 |
| 订单凭证 | 出现 `evidence-ready.json` 后，查看主管、订单核对和原始订单凭证三个挂起任务。点选「外部回调」节点「等待美国订单原始凭证就绪」，生成凭证并提交就绪事件。确认取证、订单核对、主管依次恢复。 |
| 银行流水 | 出现 `payout-ready.json` 后，对「等待英国原始流水就绪」节点使用该节点自己的凭证。确认取证、银行核对、主管依次恢复。 |
| 财务审批 | 出现 `approval-ready.json` 后，在画布上点选「人工审批」节点，在右侧浮层核对月份、异常数量和批次状态后同意。财务先恢复，主管再交付。 |
| 完成核验 | 七个逻辑任务全部完成、会话空闲。图中有六个 A2A、六个 MCP、两个外部回调和一个人工审批节点。点选 A2A 节点可查看内部回调与执行尝试。点击「适应画布」可查看整条链。 |

外部回调使用 `POST /api/callbacks/<callback_id>/events`，请求头为 `X-Callback-Token`，请求体例如 `{"event_id":"monthly-order-ready","data":{"status":"ready"}}`。用同一个凭证和事件 ID 重发时，后续动作只执行一次。银行分支使用独立事件 ID，例如 `monthly-payout-ready`。

验收基准为五张表、7,737 行、11 条异常、4 个暂缓、6 个未到期、1 个拆分对平。正常路径共 16 次执行尝试（9 次挂起、7 次完成）。证据保存在 `transitions.json`、各等待快照和 `result.json`，结束后调度恢复为工作日 09:00 并保持暂停。

## 3. 补充用例｜同会话跨店取证

工作流名称 `public-monthly-settlement`，候选版本有七个 Agent、三个 MCP 服务、六个真实工具。

```mermaid
graph TD
    L[月结对账主管] --> Q[数据质检]
    L --> O[订单结算核对]
    L --> B[银行入账核对]
    L --> R[财务证据复核]
    L --> E[原始凭证核验]
    O --> E
    B --> P[银行流水取证]
    Q --> Q1[批量质检工具]
    O --> O1[订单核对工具]
    B --> B1[银行核对工具]
    R --> R1[财务复核工具]
    E --> E1[原始订单工具]
    P --> P1[原始流水工具]
```

预览候选配置，核对节点、A2A 关系、能力、工具绑定和缺项，部署后启动候选版本。全量运行时质检先于后续结论，订单与银行各自取数，汇总后保留结构异常暂缓状态。局部复查按请求路由，使用真实监控记录判断每轮执行情况。

### 现场演示和验收

| 步骤 | 操作 | 通过标准 |
|---|---|---|
| 1. 全量月结 | 提交首次核对请求。 | 五张表、7,737 行，11 条异常（订单侧 7、银行侧 4）、4 个暂缓批次、6 个未到期、1 个拆分对平。第一次调用树有 **6 次 A2A、6 次 MCP**。 |
| 2. 下钻订单和流水 | 打开第一轮运行记录。展开订单核对 → 原始凭证，以及银行核对 → 银行流水取证。 | `US-DEMO-D04-011` 的原始订单 USD 110.01。英国批次两笔原始流水合计 GBP 3,527.21，真实工具返回可查。 |
| 3. 同会话欧洲短款 | 使用第一轮 `session_id`，必需工具为 `reconcile_bank_export`、`lookup_export_payout`。 | 新 `trace_id`，2 次 A2A、2 次 MCP，只查欧洲支路。应到 EUR 3,660.36，实到 EUR 3,657.86，短款 EUR 2.50，流水 `BANK-EU-DEMO-B18`。 |
| 4. 同会话跨店取证 | 同一会话提交英国拆分和美国缺失订单请求，要求银行核对、流水取证、订单取证。 | 第三轮新 `trace_id`，3 次 A2A、3 次 MCP。英国两笔分别 GBP 1,763.60 与 GBP 1,763.61，对平；美国订单 `US-DEMO-MISSING-902` 返回 `NOT_FOUND`，禁止虚构补录数据。 |
| 5. 故意配置错误 | 调用管理 MCP，将必需工具替换为 `missing_showcase_binding`。 | `acceptance.passed=false`，原因 `required_mcp_not_bound`，无业务答复。 |
| 6. 平台真实定时 | 自动化 → 定时调度，创建或更新「演示 · 公网跨店月结复查」，目标固定为本版本的银行入账核对 Agent。演示临时每分钟触发，首次运行出现时暂停。 | 新独立会话，直接运行银行节点并向银行流水取证委派 1 次 A2A、2 次 MCP，欧洲短款原始流水符合基准。恢复 `0 9 * * 1-5` / `Asia/Shanghai`，保留暂停配置。 |

首次核对提示：

> 完整月结（全量模式）：核对三个演示店铺 2026 年 11 月月结，截止 2026-12-03。逐条列出所有异常英文代码、证据键、批次状态和汇总。主管只委派质检、订单、银行、财务四个直接下游各一次。订单支路核验 US-DEMO-D04-011；银行支路扫描全部店铺，且只对 UK-DEMO-B24 做一次原始流水取证。其余批次以批量核对工具取得的证据为准，不额外下钻。请在一个完整任务中交付所有结果。

第二轮提示：

> 实时复查 EU-DEMO-B18，调用欧洲店银行核对，返回短款和银行流水证据。

定时任务使用独立会话，需明确列出两步查询：

> 独立定时复查 EU-DEMO-B18。先调用 reconcile_bank_export 一次，参数 shop_id=EU-DEMO；再委派银行流水取证节点调用 lookup_export_payout 一次，参数 shop_id=EU-DEMO、batch_id=EU-DEMO-B18。必须依据两组取数结果返回原始流水、短款金额及差额，不额外查询其他批次。

第三轮提示：

> 跨店取证：复查 UK-DEMO-B24 两笔入账是否对平，并核验美国店补录订单号 US-DEMO-MISSING-902 是否存在。请保持两件事独立，逐条列出英国原始流水各自金额、批次合计和美国订单查询状态。

跨店取证的逐笔证据必须满足以下格式和数值，防止模型将同一个批次合计错误填入两条流水。

```text
CREDIT|BANK-UK-DEMO-B24-A|GBP|176360|1763.60
CREDIT|BANK-UK-DEMO-B24-B|GBP|176361|1763.61
PAYOUT_TOTAL|UK-DEMO-B24|GBP|352721|352721|0
```

### 自动复跑和证据

在安装 Skill 的电脑上，从[公网下载复跑包](https://39.108.88.224/skills/public-settlement-showcase.zip)并解压，进入解压目录，使用安装生成的虚拟环境 Python 和 `mcp.json` 运行。Windows PowerShell 示例（路径按安装实际输出调整）：

```powershell
$client = Join-Path $env:LOCALAPPDATA 'HY-Hand/builder-clients/39-108-88-224-443'
& (Join-Path $client '.venv/Scripts/python.exe') -X utf8 ./run_public_showcase.py --client (Join-Path $client 'mcp.json') --workflow public-monthly-settlement-my-demo
```

脚本通过公网安装的管理 MCP 读取已部署的平台工具、生成候选工作流、按序执行节点用例，再跑三轮业务请求和平台定时任务。新客户端将 `--workflow` 改为本次独有的候选名，续跑沿用同一个名字。全量运行由客户端核验新会话完整调用树及六个工具；同会话复查和调度由平台检查本轮必需工具。逐条与[预设异常表](validation/expected_flags.csv)、[预设汇总](validation/expected_summary.json)核对，保存本轮任务、会话、调用及响应在客户端 `artifacts/public-showcase.json`。若只读业务会话中断，可使用 `--resume` 保留当前版本已通过的基础用例，重新执行完整业务会话。

三层异步短款场景可单独运行 `run_public_async_schedule.py --client <mcp.json> --evidence <新证据目录>`。脚本在三层 Agent 都等待时写出 `callback-ready.json`。此时管理员可在本轮回溯图点选最下游的「外部回调」节点，提交 `{"status":"ready","job_id":"reconcile-eu-b18"}`。脚本记录父子恢复、最终金额和必需工具。

若全量审计已通过、后续定向复查失败，可沿用候选名并加 `--continue-session`。脚本重新核对已经通过的全量追踪，再从同一会话运行定向复查。失败尝试仍在原会话，额外追踪 ID 会写入验收记录。

## 4. 历史公网验收

以下结果来自测试数据清理前的验收，旧任务 ID 仅供核对。重新演示请使用本次脚本生成的会话 ID。

2026-12-24 新版前端与异步运行时已部署。9 条节点用例、全量月结、欧洲短款复查、英国与美国跨店取证、错误配置拦截、原定时调度，以及独立三层异步定时恢复均已通过。全量月结（任务 `b8745037-c017-46f1-939d-2714113d575e`） · 异步三层恢复（任务 `c92f0a8c-b32a-4ad7-af9e-add89321efb3`）。原会话保留三次未通过的定向复查。Windows Skill 移除后用独立新 Token 重装通过，隔离 Linux 客户端也从公网安装并完成异步验收。两套客户端位于同一物理电脑。

2026-12-23，使用全新 Windows 客户端目录下载并安装公网 Skill、独立短期 Token 和管理 MCP，候选版本 `8908f88a54`。九条基础用例均通过。独立 Linux 容器从公网下载安装 Skill 客户端及 Python 依赖，使用另一个短期 Token 连接管理 MCP，成功读取三套服务的六个工具和调度，再通过公网管理 API 执行已有流水取证节点并校验原始金额。Linux 容器与 Windows 位于同一台物理主机，第二台物理电脑的完整复跑尚未实测。

| 运行 | 平台真实记录 | 实测结果 |
|---|---|---|
| 首轮完整月结 | 首次核对任务（任务 `e2ace1ad-f536-47b2-a6e5-a58b07a579d8`） | 所有 7 项全量审计通过，6 次 A2A、6 次 MCP，11 条异常逐条匹配 |
| 第二轮欧洲复查 | 同会话复查（任务 `bcf5de83-767d-46d1-a8ce-87332c1a42f7`） | 2 次 A2A、2 次 MCP，短款 EUR 2.50 |
| 第三轮跨店取证 | 同会话跨店取证（任务 `2cc1a1ab-4bea-4eb0-8af5-73735b2f5f23`） | 3 次 A2A、3 次 MCP，英国两笔独立金额精确匹配，美国缺失订单 NOT_FOUND |
| 错误工具配置 | 同一会话调用管理 MCP | `required_mcp_not_bound`，无业务回复 |
| 平台真实定时 | 独立定时任务（任务 `e04d0fe5-ca82-4af0-8c50-b8e43fae21ef`） | 以银行核对节点为目标，1 次 A2A、2 次 MCP，欧洲短款及原始流水匹配；调度已恢复工作日 09:00 并暂停 |
| 独立 Linux 客户端 | 英国流水取证（任务 `93118a30-2e41-43ba-b778-ec2d8dac334b`） | 公网独立 Token 鉴权成功，1 次 MCP，英国两笔流水各自金额和对平结果精确匹配 |

首轮主管正文仍有一处对原始订单核验的描述偏差，写成待下钻。实际订单支路已经委派原始凭证节点并查到 USD 110.01，因此该项以监控中的原始工具记录为准。

验收期间也发现了真实失败：第一版将批次号当作店铺 ID，第二版把批次合计当作单笔金额，并出现非预期的额外流水调用；第三版调整了参数约束、逐笔证据格式、全量请求范围，保留失败记录后才完成上述三轮。首次定时运行漏掉聚合银行核对，平台判定失败；第二次平台判定完成，但客户端发现入口多委派了一次原始凭证节点；第三次入口转派后又漏掉银行聚合工具。因此最终定时方案直接绑定同版本的银行核对节点，由它委派流水取证节点，两个必需工具保持不变。首次调度失败记录（任务 `eec4a9a8-0ab9-4207-ac60-9ab010ba613c`） · 第二次调度记录（任务 `ee2da173-273c-4a80-88b6-3bade7c85a18`）。

以下为旧版演示的历史运行记录。

| 旧版运行 | 平台历史记录 |
|---|---|
| 全量月结 | 首次核对任务（任务 `0e55a462-0d12-4497-a4ac-4f9b22f0c3bc`） |
| 同会话复查 | 第二轮任务（任务 `5fa07fda-34cf-4c88-95ef-689be98182f0`） |
| 定时触发 | 独立任务（任务 `40ab252a-e413-4bf1-8a1f-669e5ee8ed44`） |
