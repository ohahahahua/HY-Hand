"""Deploy and exercise the three read-only business SOPs through the installed management MCP."""
import argparse
import asyncio
import json
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

ROOT = Path(__file__).resolve().parent.parent
SCENARIOS = {
    "monthly": ("settlement-reconciliation", "月结异常复核", "跨境月结 · 银行流水 MCP", ["lookup_export_payout"],
                "复核欧洲短款 EU-DEMO-B18 和英国拆分到账 UK-DEMO-B24，列出差额和逐笔证据。",
                "分别调用 lookup_export_payout，传入 EU-DEMO、EU-DEMO-B18 和 UK-DEMO、UK-DEMO-B24。"
                "逐笔列出银行流水号和金额，按各自币种将最小单位除以100，保留两位小数。"
                "按 SOP 判定短款与对平，不推断其他批次的结论。", ["BANK-EU-DEMO-B18", "BANK-UK-DEMO-B24-A", "BANK-UK-DEMO-B24-B", "2.50"]),
    "fba": ("fba-replenishment", "FBA 补货复核", "FBA 补货模拟库存", ["review_restock"],
            "用模拟库存工具复核 DENIM-10 的补货建议，在途够不够，到仓前会不会断货？",
            "按输入 SKU 调用 review_restock。第一行必须原样写出 SKU，第二行列出到仓前缺口和常规建议量。"
            "列出计算依据，明确标明模拟数据。"
            "若未找到 SKU 返回 NOT_FOUND，不编造库存。", ["DENIM-10", "40", "20"]),
    "jeans": ("amazon-jeans", "牛仔裤选码复核", "Amazon 牛仔裤竞品与选码规则", ["collect_asin_snapshot", "compare_listings"],
              "对比美国站 B0BPHK2S3H、B0HV4BJ9Z4、B0H5VHTN2Z，找出尺码信息缺口并给出建议。",
              "调用 collect_asin_snapshot，传 marketplace=US 和全部 ASIN，再把返回的 snapshot_id 传给 compare_listings。"
              "逐款标注来源、采集状态和尺码表，按 FIT-02 核查腰臀围，不凭缺失推断产品缺陷。", ["B0BPHK2S3H", "B0HV4BJ9Z4", "B0H5VHTN2Z", "FIT-02"]),
}


def specification(key, server_id, prefix):
    folder, label, _, tools, message, instructions, expected = SCENARIOS[key]
    sop = (ROOT / folder / "SOP.md").read_text("utf-8")
    knowledge = [{"title": "处理口径", "source": folder + "/SOP.md", "text": sop}]
    if key == "jeans":
        rules = json.loads((ROOT / folder / "fit_rules.json").read_text("utf-8"))
        knowledge = [{"title": rule["id"] + " " + rule["topic"], "source": "fit_rules.json#" + rule["id"],
                      "text": rule["rule"]} for rule in rules]
    if key == "fba":
        knowledge = [{"title": "FBA 补货报表", "source": "https://developer-docs.amazon.com/sp-api/docs/report-type-values-fba",
                      "text": "补货报告提供建议补货数量和下单日期。跨系统复核还需核对实际到仓日期。"}]
    common = {"inputs": "用户提供的查询范围和标识", "outputs": "业务结论、原始数据依据和资料引用",
              "on_error": "缺少输入时要求补充，工具失败时明确说明，不编造数据。"}
    routing = {
        "fba": "第一步必须调用 call_agent 委派 analyst，通过其 review_restock 工具查库存。SKU 是唯一必需输入。"
               "当前没有库存数值，禁止自行模拟或计算。没有收到专员工具结果时只能返回无法核验。"
               "取得结果后逐字转发专员答复，保留 SKU 和数据来源。",
        "jeans": "只要有美国站 ASIN 就必须委派，专员已绑定联网采集和对比工具，无需用户提供尺码表。"
                 "已绑定的知识库包含 FIT-01 至 FIT-05，不再另查规则工具。必须原样转发专员本轮的三款对比结果，"
                 "列出各 ASIN、实际尺码、裤内长、来源及 FIT-02 建议。",
    }
    return {"workflow": prefix + "-" + key, "schema_version": 1, "entry": "lead", "sop": sop,
            "knowledge": knowledge, "nodes": [
                dict(common, key="lead", name=label + "主管", role="核对请求范围并交付只读建议。",
                     instructions="有完整标识时只委派 analyst 一次，原样转交请求。等待返回后保留每条证据、来源和规则编号。"
                                  "缺少标识时请用户补充，不委派。不得直接执行写入。" + routing.get(key, ""), calls=["analyst"]),
                dict(common, key="analyst", name=label + "专员", role="读取实际数据，按业务资料复核。",
                     instructions=instructions, bindings=[{"server_id": server_id, "tools": tools}])],
            "cases": [{"message": message + (" 请通过 call_agent 委派专员调用 review_restock，原样返回结果。" if key == "fba" else ""),
                       "delegates": ["analyst"], "contains": expected},
                      {"node": "analyst", "message": message, "tools": tools, "contains": expected}]}


async def main(args):
    connector, = json.loads(args.client.read_text("utf-8-sig"))["mcpServers"].values()
    async with stdio_client(StdioServerParameters(**connector)) as (reader, writer), ClientSession(reader, writer) as client:
        await client.initialize()

        async def call(name, **params):
            result = await client.call_tool(name, params)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        await call("get_builder_skill")
        resources = await call("list_resources")
        servers = {s["name"]: s["id"] for s in resources["servers"] if s["enabled"]}
        keys = SCENARIOS if args.scenario == "all" else [args.scenario]
        for key in keys:
            _, _, server, tools, message, _, _ = SCENARIOS[key]
            if server not in servers:
                raise RuntimeError("缺少已启用的只读 MCP：" + server)
            spec = specification(key, servers[server], args.prefix)
            preview = await call("preview_workflow", spec=spec)
            if preview["issues"]:
                raise RuntimeError(preview["issues"])
            scope = {"workflow": spec["workflow"], "revision": preview["revision"]}
            print(key, scope, flush=True)
            if args.action == "preview":
                continue
            if args.action == "deploy":
                deployed = await call("deploy_workflow", spec=preview["spec"], revision=scope["revision"])
                print("agents", deployed["ids"], flush=True)
                await call("manage_workflow", **scope, action="start")
                library = await call("search_knowledge", revision=scope["revision"])
                assert len(library["sections"]) == len(spec["knowledge"]) + 1
                for index in range(len(spec["cases"])):
                    result = await call("run_case", **scope, case_index=index, allow_tools=True)
                    print("case", index, result["passed"], result["monitor_url"], flush=True)
                    if not result["passed"]:
                        raise RuntimeError({"missing": result["missing"], "response": result["response"]})
            result = await call("run_workflow", **scope, message=args.message or message, allow_tools=True,
                                required_mcp_tools=tools)
            print(json.dumps(result, ensure_ascii=False), flush=True)
            if not result["acceptance"]["passed"]:
                raise RuntimeError(result["acceptance"])
            if not args.message and not all(term in result["response"] for term in spec["cases"][0]["contains"]):
                raise RuntimeError("工具调用通过，但业务答复缺少必要证据，请检查监控链接。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--scenario", choices=[*SCENARIOS, "all"], default="all")
    parser.add_argument("--action", choices=["preview", "deploy", "chat"], default="preview")
    parser.add_argument("--prefix", default="amazon-demo")
    parser.add_argument("--message")
    asyncio.run(main(parser.parse_args()))
