"""Rebuild and verify the single HY-Hand monthly settlement showcase."""

import asyncio
import json
import os
import re
import sys
from functools import partial
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

import run_demo as demo


WORKFLOW = "monthly-settlement-showcase"
EVIDENCE = "lookup_export_order"
BANK = "reconcile_bank_export"
ORDER = "US-DEMO-D04-011"
FOLLOW_UP = "实时复查 EU-DEMO-B18，调用欧洲店银行核对，返回短款和银行流水证据。"
FULL_RUN = "核对三个演示店铺 2026 年 11 月月结，截止 2026-12-03，逐条列出所有异常的英文代码和证据键。"


def register_evidence():
    name = "跨境月结 · 原始凭证 MCP"
    url = "http://hy-order-evidence-demo-mcp:8099/mcp"
    with demo.connect() as client:
        for server in demo.catalog(client)["servers"]:
            if server["name"] == name:
                current = demo.request(client, f"mcp/servers/{server['id']}")
                if current["url"] != url or not current["enabled"]:
                    raise RuntimeError("已有凭证 MCP 同名但配置不同")
                return server["id"]
        return demo.request(client, "mcp/servers", {
            "name": name, "url": url, "type": "external", "enabled": True, "config": {},
            "description": "按店铺与订单号实时读取模拟订单原始行，仅供异常凭证复核。",
        })["id"]


def specification(batch, evidence):
    spec = demo.workflow_spec(batch)
    spec["workflow"] = WORKFLOW
    spec["sop"] += "\n演示补充：订单核对后由凭证 Agent 核验美国缺失结算订单。针对欧洲店单批复查只调用银行核对。"
    nodes = {node["key"]: node for node in spec["nodes"]}
    nodes["lead"]["instructions"] = (
        "先判断任务类型。仅复查 EU-DEMO-B18 时，只委派 bank 一次，明确要求 shop_id=EU-DEMO，"
        "等待返回。按工具结果回复批次号、异常码、银行流水证据和精确到小数点后两位的短款金额。"
        "该分支无需完整月结的 SUMMARY。全量月结按以下规则执行。"
        + nodes["lead"]["instructions"]
    )
    nodes["orders"]["calls"] = ["evidence"]
    nodes["orders"]["instructions"] += (
        f"工具返回全量结果后，通过 call_agent 委派 evidence，核验 US-DEMO 的 {ORDER} 原始订单，等待结果。"
        "原始凭证仅佐证 ORDER_UNSETTLED，不增加异常。"
    )
    nodes["bank"]["instructions"] += (
        "明确只核查 EU-DEMO-B18 时传 shop_id=EU-DEMO，报告银行流水证据键与 EUR 短款。"
    )
    spec["nodes"].append({
        "key": "evidence", "name": "原始凭证核验", "role": "直接读取异常指向的源订单。",
        "instructions": f"用 {EVIDENCE} 查询收到的店铺和订单，不允许改写参数。"
        "返回状态、订单号、币种、原始 gross_minor 与来源文件。",
        "inputs": "shop_id 与 order_id", "outputs": "原始凭证或 NOT_FOUND",
        "on_error": "返回工具错误，不推测订单内容。",
        "bindings": [{"server_id": evidence, "tools": [EVIDENCE]}],
    })
    next(case for case in spec["cases"] if case.get("node") == "orders")["delegates"] = ["evidence"]
    spec["cases"].append({
        "node": "evidence", "message": f"查询 US-DEMO 的 {ORDER} 原始凭证。",
        "contains": ["FOUND", ORDER], "tools": [EVIDENCE],
    })
    return spec


def raw_calls(trace):
    with demo.connect() as client:
        return [call for task in trace["tasks"] for call in
                demo.request(client, f"monitoring/tasks/{task['task_id']}/tool-calls") or []]


async def schedule_once(call, revision, *, workflow=WORKFLOW, name="演示 · 欧洲店短款复查",
                        required=(BANK,), message=FOLLOW_UP, agent_id=""):
    settings = dict(
        name=name,
        timezone="Asia/Shanghai", message=message, allow_tools=True, required_mcp_tools=list(required),
    )
    if agent_id:
        settings["agent_id"] = agent_id
    else:
        settings.update(workflow=workflow, revision=revision)
    existing = await call("list_schedules")
    schedule_id = next((row["id"] for row in existing["schedules"] if row["name"] == settings["name"]), "")
    previous_runs = await call("list_schedules", schedule_id=schedule_id) if schedule_id else {"runs": []}
    known = {entry["id"] for entry in previous_runs["runs"]}
    row = await call("configure_schedule", **settings, cron="* * * * *", schedule_id=schedule_id, enabled=True)
    schedule_id = row["id"]
    print("已分配调度", schedule_id, row["next_run_at"], flush=True)
    run = None
    try:
        for _ in range(34):
            current = await call("list_schedules", schedule_id=schedule_id)
            if run is None:
                run = next((entry for entry in current["runs"] if entry["id"] not in known), None)
                if run:
                    await call("pause_schedule", schedule_id=schedule_id)
            else:
                run = next(entry for entry in current["runs"] if entry["id"] == run["id"])
            if run and run["status"] != "running":
                if run["status"] != "completed" or not run["session_id"]:
                    raise RuntimeError(f"定时执行失败：{run}")
                return schedule_id, run
            await asyncio.sleep(4)
        raise TimeoutError("等待平台调度超过 136 秒")
    finally:
        await call("configure_schedule", **settings, cron="0 9 * * 1-5", schedule_id=schedule_id, enabled=False)


def require_report(result):
    if not result["acceptance"]["passed"]:
        raise RuntimeError(f"缺少本轮真实 MCP 证据：{result['acceptance']}")
    answer = result["response"] or ""
    if "BANK-EU-DEMO-B18" not in answer or not re.search(r"\b2\.50\b", answer):
        raise RuntimeError(f"欧洲短款答复不符合预期：{answer}")


async def main():
    batch = demo.register_server()
    evidence = register_evidence()
    tools = [item[1] for item in demo.TOOLS.values()]
    params = StdioServerParameters(command=sys.executable, args=["-I", "-X", "utf8", str(demo.BRIDGE / "server.py")])
    async with stdio_client(params) as (reader, writer), ClientSession(reader, writer) as client:
        await client.initialize()

        async def call(tool, /, **kwargs):
            result = await client.call_tool(tool, kwargs)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        skill = await call("get_builder_skill")
        assert "preview_workflow" in skill["instructions"]
        assert set((await call("list_resources", server_id=batch))["tool_names"]) == set(tools)
        assert (await call("list_resources", server_id=evidence))["tool_names"] == [EVIDENCE]
        preview = await call("preview_workflow", spec=specification(batch, evidence))
        if preview["issues"]:
            raise RuntimeError(preview["issues"])
        revision = preview["revision"]
        deployed = await call("deploy_workflow", spec=preview["spec"], revision=revision)
        scope = partial(call, workflow=WORKFLOW, revision=revision)
        await scope("manage_workflow", action="start")
        print("候选版本上线", revision, deployed["ids"], flush=True)
        initial = await scope("run_workflow", message=FULL_RUN, allow_tools=True, required_mcp_tools=tools + [EVIDENCE])
        first = await scope("trace_workflow", session_id=initial["session_id"])
        demo.audit(deployed, initial, first)
        proof = next(call for call in raw_calls(first) if call["tool_name"] == EVIDENCE and call["status"] == "completed")
        order = json.loads(proof["output"])
        assert order["status"] == "FOUND" and order["order_id"] == ORDER and int(order["record"]["gross_minor"]) == 11001
        print("首次验收通过，原始凭证订单金额 110.01 USD。", flush=True)
        follow = await scope("run_workflow", message=FOLLOW_UP, session_id=initial["session_id"], allow_tools=True,
                             require_fresh_mcp=True, required_mcp_tools=[BANK])
        require_report(follow)
        assert follow["session_id"] == initial["session_id"]
        assert follow["acceptance"]["trace_id"] != initial["acceptance"]["trace_id"]
        combined = await scope("trace_workflow", session_id=initial["session_id"])
        recent = [t for t in combined["tasks"] if t["trace_id"] == follow["acceptance"]["trace_id"]]
        assert len(recent) == 2
        rejected = await scope("run_workflow", message=FOLLOW_UP, session_id=initial["session_id"],
                               allow_tools=True, required_mcp_tools=["unknown_demo_tool"])
        assert not rejected["response"] and rejected["acceptance"]["reason"] == "required_mcp_not_bound"
        print("同会话复查通过，缺少绑定工具的验收请求已拒绝。", flush=True)

        schedule_id, scheduled = await schedule_once(call, revision)
        scheduled_trace = await scope("trace_workflow", session_id=scheduled["session_id"])
        scheduled_root = next(task for task in scheduled_trace["tasks"] if not task["parent_span_id"])
        assert any(item["tool_name"] == BANK and item["status"] == "completed" for item in scheduled_trace["calls"])
        outcome = dict(revision=revision, agents=deployed["ids"], mcps={"batch": batch, "evidence": evidence},
                       first=initial, second=follow, trace=combined, negative=rejected,
                       schedule_id=schedule_id, schedule_run=scheduled, schedule_root=scheduled_root["task_id"])
        path = Path(os.getenv("LOCALAPPDATA", str(Path.home()))) / "HY-Hand" / f"showcase-{initial['session_id']}.json"
        path.write_text(json.dumps(outcome, indent=2, ensure_ascii=False), "utf-8")
        print("完整验收记录", path, flush=True)


if __name__ == "__main__":
    asyncio.run(main())
