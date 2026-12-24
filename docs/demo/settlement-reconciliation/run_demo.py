"""Deploy and verify the synthetic SOP via the HY-Hand management MCP."""

import asyncio
import csv
import json
import os
import re
import sys
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

HERE = Path(__file__).resolve().parent
BRIDGE = (Path(os.environ["HY_HAND_BRIDGE_DIR"]) if "HY_HAND_BRIDGE_DIR" in os.environ
          else HERE.parents[2] / "scripts" / "agent-mcp")
sys.path.insert(0, str(BRIDGE))
from server import catalog, connect, gateway_url, request  # noqa: E402

WORKFLOW = "settlement-sop-demo"
TOOLS = {
    "quality": ("数据质检", "validate_batch_exports", "校验五张导出表并报告快照、截止日和各表行数。"),
    "orders": ("订单结算核对", "reconcile_order_export", "执行订单、费用、退款和平台结算明细匹配，返回异常与隔离批次。"),
    "bank": ("银行入账核对", "reconcile_bank_export", "核对银行到款、重复流水、逾期与拆分打款。"),
    "review": ("财务证据复核", "assemble_reconciliation_report", "复算各支路，逐条给出异常码与证据键，生成待审核草稿。"),
}


def register_server():
    name = "跨境月结 · 批量对账 MCP"
    url = "http://hy-settlement-demo-mcp:8099/mcp"
    with connect() as client:
        for server in catalog(client)["servers"]:
            if server["name"] == name:
                current = request(client, f"mcp/servers/{server['id']}")
                if current["url"] != url or not current["enabled"]:
                    raise RuntimeError("现有 MCP 服务同名但地址不同或已停用")
                return server["id"]
        return request(client, "mcp/servers", {
            "name": name,
            "url": url,
            "type": "external",
            "enabled": True,
            "config": {},
            "description": "只读虚构月结导出表。可校验、匹配账目并形成可逐条回查的异常清单。",
        })["id"]


def workflow_spec(server_id):
    entry = {
        "key": "lead", "name": "月结对账主管", "role": "按月结 SOP 受理、分派并汇总三个演示店铺的对账任务。",
        "instructions": (
            "完整月结必须分别使用 call_agent 调用 quality、orders、bank、review 四个 Agent，各一次，"
            "将任务原文传给他们并等待。质检失败时停止。只把工具实测作为证据。"
            "用 orders 和 bank 的结果核对 review 的证据清单。最终列出每条异常的英文代码和证据键，"
            "每条各占一行，可使用 CODE | evidence_key 格式。不要省略或重复。"
            "逐字抄录 review 返回的 SUMMARY 行。其格式为 SUMMARY|exceptions=N|blocked=N|pending=N|split=N，"
            "分别表示异常数、暂缓批次、未到期批次、拆分对平批次数。紧接着逐字抄录 SPLIT 行，列出拆分对平批次。"
            "如果 review 缺少任何一行，报告汇总不完整。不要根据异常有无猜测批次状态。"
            "不要把暂缓与未到期重复计作异常。结论是只读草稿。"
        ),
        "inputs": "结算月份、核对截止日、店铺范围与关注点",
        "outputs": "每条异常的代码和证据键、数量、批次状态及待人工确认项",
        "on_error": "任一必要支路失败时如实报告不完整，禁止给出已完成结论。",
        "calls": list(TOOLS),
    }
    nodes = [entry]
    cases = [{
        "message": "核对三个演示店铺 2026 年 11 月月结，截止 2026-12-03，请逐条列出异常证据。",
        "contains": ["ORDER_UNSETTLED", "PAYOUT_SHORT", "UK-DEMO-B24"],
        "delegates": list(TOOLS),
    }]
    checks = {"quality": "DATA_READY", "orders": "ORDER_UNSETTLED", "bank": "PAYOUT_SHORT",
              "review": "UNMATCHED_BANK_CREDIT"}
    for key, (name, tool, role) in TOOLS.items():
        nodes.append({
            "key": key, "name": name, "role": role,
            "instructions": (
                f"必须调用 MCP 工具 {tool}。全店铺任务使用空 shop_id，不按店铺拆多次查询。"
                "直接依据 MCP 返回值作答。输出紧凑，但必须保留状态、所有异常码与证据键、"
                "异常数量和适用的批次状态。可省略长快照哈希。不要凭常识补造或省略异常。"
                + (
                    "在开头输出一行 SUMMARY|exceptions=N|blocked=N|pending=N|split=N，"
                    "把 N 依次填为工具原始响应中的 exception_count、blocked_count、pending_count、split_match_count。"
                    "第二行输出 SPLIT| 后接工具字段 matched_split_batches 中的批次号，用逗号分隔。"
                    "这两行不能用自然语言替代，随后逐条列出所有异常代码和证据键。"
                    if key == "review" else ""
                )
            ),
            "inputs": "对账主管委派的原始范围和截止日",
            "outputs": "以工具返回为准的检查结果，差异保留英文代码及源记录键",
            "on_error": "工具失败则报告失败原因，禁止估算缺失数字。",
            "bindings": [{"server_id": server_id, "tools": [tool]}],
        })
        cases.append({"node": key, "message": "检查三个演示店铺的 2026 年 11 月月结。",
                      "contains": [checks[key]], "tools": [tool]})
    return {
        "schema_version": 1, "workflow": WORKFLOW, "entry": "lead",
        "sop": (HERE / "SOP.md").read_text("utf-8"),
        "nodes": nodes, "cases": cases,
    }


async def run():
    server_id = register_server()
    params = StdioServerParameters(command=sys.executable, args=["-I", "-X", "utf8", str(BRIDGE / "server.py")])
    async with stdio_client(params) as (reader, writer), ClientSession(reader, writer) as client:
        await client.initialize()

        async def call(name, **kwargs):
            result = await client.call_tool(name, kwargs)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        skill = await call("get_builder_skill")
        if "preview_workflow" not in skill["instructions"]:
            raise RuntimeError("当前管理 MCP 未提供 Builder 规范")
        resources = await call("list_resources", server_id=server_id)
        required = [item[1] for item in TOOLS.values()]
        if not set(required).issubset(resources["tool_names"]):
            raise RuntimeError("批量 MCP 服务未注册全部工具")
        preview = await call("preview_workflow", spec=workflow_spec(server_id))
        if preview["issues"]:
            raise RuntimeError(preview["issues"])
        revision = preview["revision"]
        deployed = await call("deploy_workflow", spec=preview["spec"], revision=revision)
        print("候选版本", revision, deployed["ids"], flush=True)
        await call("manage_workflow", workflow=WORKFLOW, revision=revision, action="start")
        result = await call(
            "run_workflow", workflow=WORKFLOW, revision=revision, allow_tools=True, required_mcp_tools=required,
            message="核对三个演示店铺 2026 年 11 月月结，截止 2026-12-03，逐条列出所有异常的英文代码和证据键。",
        )
        print("运行结果", result, flush=True)
        trace = await call("trace_workflow", workflow=WORKFLOW, revision=revision, session_id=result["session_id"])
        return deployed, result, trace


def audit(deployed, result, trace, *, fresh_tools_verified=None, recorded_calls=None):
    root = next(t for t in trace["tasks"] if not t["parent_span_id"])
    links = [r for r in trace["calls"] if r["tool_type"] == "a2a" and r["status"] == "completed"]
    expected_agents = {aid for key, aid in deployed["ids"].items() if key != "lead"}
    calls = recorded_calls
    if calls is None:
        with connect() as client:
            calls = [record for task in trace["tasks"]
                     for record in request(client, f"monitoring/tasks/{task['task_id']}/tool-calls") or []]
    with (HERE / "validation" / "expected_flags.csv").open(encoding="utf-8-sig", newline="") as excel:
        truth = list(csv.DictReader(excel))
    raw = next((r["output"] for r in calls
                if r["tool_name"] == "assemble_reconciliation_report" and r["status"] == "completed"), "")
    report = json.loads(raw) if raw else {}
    with (HERE / "validation" / "expected_summary.json").open(encoding="utf-8") as f:
        expected_summary = json.load(f)
    expected_flags = {(r["code"], r["evidence_key"], r["delta_minor"]) for r in truth}
    actual_flags = {(r["code"], r["evidence_key"], str(r.get("delta_minor", "")))
                    for r in report.get("exceptions", [])}
    answer = result["response"] or ""
    mentioned = {(r["code"], r["evidence_key"]) for r in truth
                 if any(r["code"] in line and re.search(r"\b" + re.escape(r["evidence_key"]) + r"\b", line)
                        for line in answer.splitlines())}
    checks = {
        "fresh_tools": (result["acceptance"]["passed"] if fresh_tools_verified is None
                        else fresh_tools_verified),
        "all_agents": {r["agent_id"] for r in links} == expected_agents and len(links) == len(expected_agents),
        "source_facts_match": actual_flags == expected_flags and report.get("exception_count") == len(truth),
        "counts_match": (
            {name + ".csv": count for name, count in report.get("rows", {}).items()} == expected_summary["rows"]
            and all(report.get(key) == expected_summary[key]
                    for key in ("blocked_batches", "not_yet_due_batches"))
        ),
        "split_matched": expected_summary["matched_split_batch"] in report.get("matched_split_batches", []),
        "agent_lists_every_exception": len(mentioned) == len(truth),
        "agent_summary_matches": (
            f"SUMMARY|exceptions={len(truth)}|blocked={len(expected_summary['blocked_batches'])}"
            f"|pending={len(expected_summary['not_yet_due_batches'])}|split=1" in answer.replace(" ", "")
            and f"SPLIT|{expected_summary['matched_split_batch']}" in answer.replace(" ", "")
        ),
    }
    link = f"{gateway_url()}/runs/detail?session_id={result['session_id']}&task_id={root['task_id']}"
    artifact = Path(os.environ.get("LOCALAPPDATA", str(Path.home()))) / "HY-Hand" / f"settlement-sop-{result['session_id']}.json"
    artifact.parent.mkdir(parents=True, exist_ok=True)
    artifact.write_text(json.dumps(dict(result=result, checks=checks, trace=trace, calls=calls, link=link),
                                   ensure_ascii=False, indent=2), "utf-8")
    print("验收", checks, "\n调用链", link, "\n记录", artifact)
    if not all(checks.values()):
        raise RuntimeError("未通过全部演示验收")


if __name__ == "__main__":
    audit(*asyncio.run(run()))
