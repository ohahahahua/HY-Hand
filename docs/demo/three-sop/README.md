# HY-Hand 三个业务场景

从 [HY-Hand](https://39.108.88.224/) 登录管理员账号，右上角「安装 Skill」为当前客户端签发独立 Token。运行页面安装命令，重开客户端。其他支持 stdio MCP 的 Agent 使用安装输出的 mcp.json。Token 放在客户端凭证配置中，不放进业务对话。

将以下资料交给已安装 Skill 的 Agent。

* 月结：settlement-reconciliation/SOP.md，店铺、订单和流水为模拟数据。演示只复核欧洲短款和英国拆分到账，不做全量月结。
* 补货：fba-replenishment/SOP.md，包含 Amazon 报表引用。工具返回模拟库存和在途数据。
* 选码：amazon-jeans/SOP.md 和 amazon-jeans/fit_rules.json，联网读取 Amazon 美国站商品资料，保留实际来源和回退状态。

**建队指令**

> 根据附件的三套 SOP 分别创建只读工作流，先检查已注册工具。把规则、原文和来源整理到各自的 knowledge 字段，预览后部署、启动并验收。每个场景保留一个主管和一个业务专员。缺少数据时说明缺项，不要编造。完成后告诉我工作流名称和版本。

**对话示例**

> 帮我核对欧洲 EU-DEMO-B18 和英国 UK-DEMO-B24 的到账差异。

> 帮我看看 DENIM-10 在途够不够，到仓前会不会断货。

> 对比美国站 B0BPHK2S3H、B0HV4BJ9Z4、B0H5VHTN2Z，给出有尺码表和规则依据的选码建议。

每次对话调用 run_workflow，返回 session_id 和 monitor_url。独立客户端的工作流登记在各自的本地目录，不共用 Token。部署时需要在平台预先注册只读业务 MCP 和模型。

## 固定演示复跑

附件中的 run.py 是可选的可重复测试入口。Windows 在解压后的根目录执行，路径按安装输出调整。首次用独有前缀，后续沿用相同前缀。

```powershell
$client = Join-Path $env:LOCALAPPDATA 'HY-Hand/builder-clients/39-108-88-224-443'
$python = Join-Path $client '.venv/Scripts/python.exe'
$config = Join-Path $client 'mcp.json'
& $python -X utf8 ./three-sop/run.py --client $config --prefix interview-01 --action preview
& $python -X utf8 ./three-sop/run.py --client $config --prefix interview-01 --action deploy
& $python -X utf8 ./three-sop/run.py --client $config --prefix interview-01 --action chat --scenario fba --message '帮我查一下 DENIM-10 到仓前会不会断货'
```

脚本按已知业务模板使用管理 MCP 创建候选版本，逐个运行两条验收用例并发起入口对话。它不会自动发布版本。新客户端可用相同前缀和资料执行 deploy，校验已有同名版本的配置和工具绑定后复用 Agent。要独立建队则换前缀。
