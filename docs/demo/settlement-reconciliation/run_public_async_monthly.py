"""Seven-agent full monthly reconciliation with two external waits and report approval."""

import argparse
import asyncio
import csv
import json
import os
import sys
import time
from collections import Counter
from datetime import datetime
from pathlib import Path
from uuid import uuid4

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

MARKER = "ASYNC-PUBLIC-20261224"
HERE = Path(__file__).resolve().parent
TOOLS = {"quality": "validate_batch_exports", "orders": "reconcile_order_export",
         "bank": "reconcile_bank_export", "review": "assemble_reconciliation_report",
         "evidence": "lookup_export_order", "payout": "lookup_export_payout"}
EDGES = {"quality": "lead", "orders": "lead", "bank": "lead", "review": "lead",
         "evidence": "orders", "payout": "bank"}
TERMINAL = {"completed", "failed", "cancelled", "timed_out", "outcome_unknown"}


def audit_business(graph, by_agent):
    calls = [call for entries in graph["calls_by_task"].values() for call in entries]
    def output(key):
        rows = [call for call in calls if call["tool_type"] == "mcp" and call["tool_name"] == TOOLS[key]]
        assert len(rows) == 1 and rows[0]["status"] == "completed", (key, rows)
        assert rows[0]["task_id"] == by_agent[key]["task_id"]
        return json.loads(rows[0]["output"])
    report = output("review")
    order = output("evidence")
    payout = output("payout")
    for key in ("quality", "orders", "bank"):
        output(key)
    assert len([c for c in calls if c["tool_type"] == "mcp"]) == 6
    with (HERE / "validation/expected_flags.csv").open(encoding="utf-8-sig", newline="") as handle:
        expected = {(r["code"], r["evidence_key"], r["delta_minor"]) for r in csv.DictReader(handle)}
    summary = json.loads((HERE / "validation/expected_summary.json").read_text("utf-8"))
    actual = {(r["code"], r["evidence_key"], str(r.get("delta_minor", ""))) for r in report["exceptions"]}
    assert actual == expected and report["exception_count"] == 11
    assert {name + ".csv": count for name, count in report["rows"].items()} == summary["rows"]
    assert report["blocked_batches"] == summary["blocked_batches"]
    assert report["not_yet_due_batches"] == summary["not_yet_due_batches"]
    assert report["matched_split_batches"] == [summary["matched_split_batch"]]
    assert order["status"] == "FOUND" and int(order["record"]["gross_minor"]) == 11001
    assert payout["status"] == "FOUND" and payout["currency"] == "GBP"
    assert (payout["expected_minor"], payout["actual_minor"], payout["delta_minor"]) == (352721, 352721, 0)
    assert {row["bank_id"]: int(row["amount_minor"]) for row in payout["credits"]} == {
        "BANK-UK-DEMO-B24-A": 176360, "BANK-UK-DEMO-B24-B": 176361}
    return report, order, payout, expected


async def main(client_path, evidence):
    connector, = json.loads(client_path.read_text("utf-8-sig"))["mcpServers"].values()
    env = connector["env"]
    assert env["HY_HAND_URL"].rstrip("/") == "https://39.108.88.224"
    if "HY_HAND_ACCESS_TOKEN" in os.environ:
        env.setdefault("HY_HAND_ACCESS_TOKEN", os.environ["HY_HAND_ACCESS_TOKEN"])
    os.environ.update(env)
    sys.path.insert(0, str(Path(connector["args"][-1]).parent))
    from server import connect, request

    evidence.mkdir(parents=True, exist_ok=False)

    def save(name, value):
        temporary = evidence / (name + ".tmp")
        temporary.write_text(json.dumps(value, indent=2, ensure_ascii=False), "utf-8")
        temporary.replace(evidence / (name + ".json"))

    nonce = uuid4().hex[:8]
    marker = f"{MARKER}-{nonce}"
    scope = "三个虚构店铺 US-DEMO、EU-DEMO、UK-DEMO 的 2026 年 11 月月结，截止 2026-12-03"
    async with stdio_client(StdioServerParameters(**connector)) as (reader, writer), ClientSession(reader, writer) as mcp:
        await mcp.initialize()

        async def call(tool, **args):
            result = await mcp.call_tool(tool, args)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        await call("get_builder_skill")
        resources = await call("list_resources")
        await call("list_schedules")
        servers = {row["name"]: row["id"] for row in resources["servers"] if row["enabled"]}
        required_servers = ("跨境月结 · 批量对账 MCP", "跨境月结 · 原始凭证 MCP", "跨境月结 · 银行流水 MCP")
        missing = [name for name in required_servers if name not in servers]
        if missing:
            raise RuntimeError(f"缺少已启用的演示 MCP：{'、'.join(missing)}。请参照 DEMO-CASE.md 第 0 节恢复服务。")
        batch, order_server, payout_server = (servers[name] for name in required_servers)
        for sid, names in ((batch, {TOOLS[k] for k in ("quality", "orders", "bank", "review")}),
                           (order_server, {TOOLS["evidence"]}), (payout_server, {TOOLS["payout"]})):
            assert names <= set((await call("list_resources", server_id=sid))["tool_names"])
        agents = {}
        common = f"{scope}。只读数据，禁止编造结果。遇工具或下游失败即如实报告。"

        async def agent(key, label, prompt, policy, peers=(), server_id=None):
            settings = dict(name=f"全量异步月结 {nonce} · {label}", system_prompt=common + prompt,
                            description=label, collaborator_ids=[agents[peer]["id"] for peer in peers],
                            managed_tools=policy, bindings=[{"server_id": server_id, "tools": [TOOLS[key]]}] if server_id else [],
                            capabilities=[{"name": label, "description": prompt}])
            preview = await call("create_agent", **settings, preview=True)
            assert preview["preview"]["config"]["managed_tools"] == policy
            row = await call("create_agent", **settings, start=True)
            assert row["status"] == "registered", row
            agents[key] = row
            save("agents", agents)

        await agent("quality", "数据质检", "调用 validate_batch_exports 一次，全店铺使用空 shop_id。根据结果返回 DATA_READY 和五张表行数。", [], server_id=batch)
        await agent("evidence", "原始订单凭证", "先单独调用 wait_for_callback，描述等待美国订单原始凭证就绪，timeout_seconds=900。收到 status=ready 后调用 lookup_export_order 一次，shop_id=US-DEMO，order_id=US-DEMO-D04-011。返回 FOUND、订单号及原始 gross_minor。", ["wait_for_callback"], server_id=order_server)
        await agent("payout", "原始银行流水", "先单独调用 wait_for_callback，描述等待英国原始流水就绪，timeout_seconds=900。收到 status=ready 后调用 lookup_export_payout 一次，shop_id=UK-DEMO，batch_id=UK-DEMO-B24。逐笔返回 CREDIT|bank_id|currency|amount_minor|amount 和 PAYOUT_TOTAL|batch_id|currency|expected_minor|actual_minor|delta_minor。", ["wait_for_callback"], server_id=payout_server)
        await agent("orders", "订单核对", f"先调用 reconcile_order_export 一次，shop_id为空；随后单独调用 call_agent_async 一次，agent_id={agents['evidence']['id']}，timeout_seconds=1200，message={marker} 核验 US-DEMO-D04-011。恢复后保留订单侧全部异常代码、证据键与原订单 USD 金额。", ["call_agent_async"], ("evidence",), batch)
        await agent("bank", "银行核对", f"先调用 reconcile_bank_export 一次，shop_id为空；随后单独调用 call_agent_async 一次，agent_id={agents['payout']['id']}，timeout_seconds=1200，message={marker} 核验 UK-DEMO-B24 两笔原始流水。恢复后逐条保留全量银行异常与证据键，并附两笔 CREDIT 行与 PAYOUT_TOTAL 行。", ["call_agent_async"], ("payout",), batch)
        await agent("review", "财务复核及审批", "先调用 assemble_reconciliation_report 一次，shop_id为空。根据工具实际返回的异常数、暂缓、未到期、拆分对平数创建审批，单独调用 request_approval，timeout_seconds=1200。action 必须包含 action_type=approve_readonly_monthly_report、period=2026-11、exceptions、blocked、pending、split，四个数量均填写实际工具结果中的整数；描述为审批本轮只读月结草稿。收到 decision=approved 后，返回 APPROVED，逐条列出所有英文异常代码和证据键，输出 SUMMARY|exceptions=N|blocked=N|pending=N|split=N 与 SPLIT|批次号。驳回则返回 REJECTED，不交付报告。", ["request_approval"], server_id=batch)
        peers = ("quality", "orders", "bank", "review")
        commands = "\n".join(f"第{i}步单独调用 call_agent_async，agent_id={agents[key]['id']}，timeout_seconds=1800，message={marker} {scope}。" for i, key in enumerate(peers, 1))
        await agent("lead", "月结主管", "必须严格依序各委派一次，收到当前子任务终态才继续。如下：\n" + commands + "\n质检成功才继续。收到财务复核 APPROVED 后才交付完整月结；驳回或子任务失败停止。逐字保留财务节点 SUMMARY 与 SPLIT 行，每个异常码和证据键同行写出，保留订单金额和英国拆分证据。最终报告第一行必须是 APPROVED。", ["call_agent_async"], peers)

        settings = dict(name=f"演示 · 七节点全量异步月结 · {nonce}", agent_id=agents["lead"]["id"], timezone="Asia/Shanghai",
                        message=f"{marker} 执行{scope}。按照上述七节点异步工作流和审批依次完成。",
                        allow_tools=True, required_mcp_tools=list(TOOLS.values()), async_execution=True)
        schedule = await call("configure_schedule", **settings, cron="* * * * *", enabled=True)
        sid = schedule["id"]
        save("schedule", schedule)
        print("scheduled", sid, schedule["next_run_at"], flush=True)
        try:
            run = None
            deadline = time.monotonic() + 120
            while not run and time.monotonic() < deadline:
                current = await call("list_schedules", schedule_id=sid)
                if current["runs"]:
                    assert len(current["runs"]) == 1
                    run = current["runs"][0]
                else:
                    await asyncio.sleep(2)
            assert run and run["task_id"]
            await call("pause_schedule", schedule_id=sid)
            print("run", run["session_id"], run["task_id"], flush=True)
            save("run", run)
            observed, waits = [], set()
            with connect() as api:
                def graph(task_id=run["task_id"]):
                    return request(api, f"monitoring/tasks/{task_id}/graph")
                deadline = time.monotonic() + 1800
                while time.monotonic() < deadline:
                    state = graph()
                    id_to_key = {row["id"]: key for key, row in agents.items()}
                    by_agent = {id_to_key[row["result"]["agent_id"]]: row for row in state["tasks"]}
                    assert len(by_agent) == len(state["tasks"]), "duplicate agent task"
                    statuses = {key: by_agent.get(key, {}).get("status") for key in agents}
                    counts = Counter(statuses.values())
                    for label in ("running", "pending", "waiting_callback", "outcome_unknown"):
                        assert state["activity"][label] == counts[label]
                    item = {"activity": state["activity"], "tasks": statuses}
                    if not observed or observed[-1] != item:
                        observed.append(item)
                        save("transitions", observed)
                    for key, parent in (("evidence", "orders"), ("payout", "bank"), ("review", "lead")):
                        row = by_agent.get(key, {})
                        kind = "approval" if key == "review" else "external_job"
                        if key in waits or row.get("status") != "waiting_callback" or row.get("wait_kind") != kind:
                            continue
                        assert statuses[parent] == "waiting_callback" and statuses["lead"] == "waiting_callback"
                        assert state["activity"]["waiting_callback"] == (2 if key == "review" else 3)
                        node, = [c for c in state["calls_by_task"][row["task_id"]] if c["tool_type"] == "callback" and c["status"] == "waiting_callback"]
                        assert node["input"]["callback_id"] == row["current_callback_id"]
                        if key == "review":
                            report, _, _, _ = audit_business(state, by_agent)
                            action = node["input"]["action"]
                            expected = {"action_type": "approve_readonly_monthly_report", "period": "2026-11", "exceptions": 11, "blocked": 4, "pending": 6, "split": 1}
                            assert all(action.get(k) == v for k, v in expected.items()), action
                            save("approval-ready", {"task_id": row["task_id"], "approval": node["input"], "report": report})
                        else:
                            save(f"{key}-ready", {"id": row["current_callback_id"], "task_id": row["task_id"]})
                        save(f"{key}-waiting", state)
                        waits.add(key)
                        print("waiting", key, row["task_id"], flush=True)
                    if statuses["lead"] in TERMINAL:
                        save("terminal", state)
                        assert waits == {"evidence", "payout", "review"} and all(value == "completed" for value in statuses.values()), statuses
                        break
                    await asyncio.sleep(1.5)
                else:
                    raise TimeoutError("full asynchronous monthly reconciliation deadline")

                report, order, payout, flags = audit_business(state, by_agent)
                all_calls = [call for entries in state["calls_by_task"].values() for call in entries]
                a2a = [c for c in all_calls if c["tool_type"] == "a2a"]
                callbacks = [c for c in all_calls if c["tool_type"] == "callback"]
                assert len(a2a) == 6 and all(c["status"] == "completed" and c["input"]["mode"] == "managed_async" for c in a2a)
                assert len(callbacks) == 9 and all(c["status"] == "completed" for c in callbacks)
                visible_callbacks = {n["id"] for n in state["nodes"] if n["type"] == "callback"}
                expected_callbacks = {"callback:" + c["id"] for c in callbacks if c["input"].get("kind") != "a2a_task"}
                assert len(expected_callbacks) == 3 and visible_callbacks == expected_callbacks
                assert state["activity"]["status"] == "idle"
                assert len({r["result"]["trace_id"] for r in by_agent.values()}) == 1
                expected_attempts = {"lead": 5, "quality": 1, "orders": 2, "bank": 2, "review": 2, "evidence": 2, "payout": 2}
                attempts = {key: graph(row["task_id"])["attempts"] for key, row in by_agent.items()}
                for key, rows in attempts.items():
                    assert len(rows) == expected_attempts[key] and all(row["status"] == "suspended" for row in rows[:-1])
                    assert rows[-1]["status"] == "completed"
                for child, parent in EDGES.items():
                    assert by_agent[child]["parent_task_id"] == by_agent[parent]["task_id"]
                    link, = [c for c in a2a if c["input"]["child_task_id"] == by_agent[child]["task_id"]]
                    assert by_agent[child]["result"]["parent_span_id"] == link["span_id"]
                    end = datetime.fromisoformat(by_agent[child]["end_time"])
                    assert any(datetime.fromisoformat(a["started_at"]) >= end for a in attempts[parent][1:])
                answer = by_agent["lead"]["result"]["response"]
                assert "APPROVED" in answer and "SUMMARY|exceptions=11|blocked=4|pending=6|split=1" in answer.replace(" ", "")
                assert "SPLIT|UK-DEMO-B24" in answer.replace(" ", "")
                assert all(any(code in line and key in line for line in answer.splitlines()) for code, key, _ in flags)
                current = await call("list_schedules", schedule_id=sid)
                assert len(current["runs"]) == 1 and current["runs"][0]["status"] == "completed"
                save("result", dict(graph=state, attempts=attempts, schedule=current, report=report, order=order, payout=payout, answer=answer))
                print("completed", run["session_id"], run["task_id"], flush=True)
        finally:
            await call("configure_schedule", **settings, cron="0 9 * * 1-5", schedule_id=sid, enabled=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--evidence", type=Path, required=True)
    args = parser.parse_args()
    asyncio.run(main(args.client, args.evidence))
