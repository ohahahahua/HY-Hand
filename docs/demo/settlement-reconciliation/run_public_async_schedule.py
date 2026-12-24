"""Run a scheduled real-model EU reconciliation through a clean Builder installation."""

import argparse
import asyncio
import json
import os
import sys
import time
from contextlib import asynccontextmanager
from datetime import datetime
from pathlib import Path
from uuid import uuid4

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

MARKER = "ASYNC-PUBLIC-20261224"
BANK = "reconcile_bank_export"
PAYOUT = "lookup_export_payout"
TERMINAL = {"completed", "failed", "cancelled", "timed_out", "outcome_unknown"}


async def main(client_path, evidence):
    connector, = json.loads(client_path.read_text("utf-8-sig"))["mcpServers"].values()
    env = connector["env"]
    if env["HY_HAND_URL"].rstrip("/") != "https://39.108.88.224":
        raise ValueError("请使用指定公网安装配置")
    if "HY_HAND_ACCESS_TOKEN" in os.environ:
        env.setdefault("HY_HAND_ACCESS_TOKEN", os.environ["HY_HAND_ACCESS_TOKEN"])
    os.environ.update(env)
    bridge = Path(connector["args"][-1]).parent
    sys.path.insert(0, str(bridge))
    from server import connect, request

    evidence.mkdir(parents=True, exist_ok=False)

    def save(name, value):
        temporary = evidence / (name + ".tmp")
        temporary.write_text(json.dumps(value, ensure_ascii=False, indent=2), "utf-8")
        temporary.replace(evidence / (name + ".json"))

    @asynccontextmanager
    async def monitoring_client():
        with connect() as api:
            yield api

    async with stdio_client(StdioServerParameters(**connector)) as (reader, writer), ClientSession(reader, writer) as mcp, monitoring_client() as api:
        await mcp.initialize()

        async def call(tool, **args):
            result = await mcp.call_tool(tool, args)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        await call("get_builder_skill")
        resources = await call("list_resources")
        await call("list_schedules")
        servers = {server["name"]: server["id"] for server in resources["servers"] if server["enabled"]}
        batch = servers["跨境月结 · 批量对账 MCP"]
        payout = servers["跨境月结 · 银行流水 MCP"]
        nonce = uuid4().hex[:8]

        async def agent(name, prompt, managed_tools, peers=(), binding=None):
            row = await call("create_agent", name=f"异步月结 {nonce} · {name}", system_prompt=prompt,
                             collaborator_ids=list(peers), bindings=[binding] if binding else [], start=True,
                             managed_tools=managed_tools)
            if row["status"] != "registered":
                raise RuntimeError(row)
            return row

        leaf = await agent("原始流水", "你负责复查 EU-DEMO-B18 原始银行流水。第一步单独调用 wait_for_callback，"
                           "description 填等待外部银行流水就绪，timeout_seconds=240。收到回调后，必须调用 "
                           f"{PAYOUT} 恰好一次，shop_id=EU-DEMO，batch_id=EU-DEMO-B18。"
                           "返回流水号、应到及实到和短款。外部回调只表示取证数据已就绪，金额必须取自 MCP。",
                           managed_tools=["wait_for_callback"], binding={"server_id": payout, "tools": [PAYOUT]})
        bank = await agent("银行核对", f"先调用 {BANK} 恰好一次，shop_id=EU-DEMO。随后单独调用 call_agent_async，"
                           f"agent_id={leaf['id']}，timeout_seconds=300，message 明确写上 {MARKER}、"
                           "shop_id=EU-DEMO 和 batch_id=EU-DEMO-B18。必须用 call_agent_async 以等待子任务完成。"
                           "恢复后汇总两份工具证据，保留银行流水 ID 和以 EUR 显示的两位小数短款。",
                           managed_tools=["call_agent_async"], peers=(leaf["id"],), binding={"server_id": batch, "tools": [BANK]})
        lead = await agent("月结主管", f"收到定时复查指令后，第一步单独调用 call_agent_async，agent_id={bank['id']}，"
                           f"timeout_seconds=360，message 明确包含 {MARKER}、shop_id=EU-DEMO 和 batch_id=EU-DEMO-B18。"
                           "必须用 call_agent_async。恢复后把银行核对的原始流水号和 EUR 短款金额写进最终回复。",
                           managed_tools=["call_agent_async"], peers=(bank["id"],))
        agents = {"lead": lead, "bank": bank, "payout": leaf}
        save("agents", agents)
        settings = dict(name=f"演示 · 异步月结逐级恢复 · {nonce}", agent_id=lead["id"], timezone="Asia/Shanghai",
                        message=f"{MARKER} 按异步流程复查 EU-DEMO-B18 的短款和原始流水。",
                        allow_tools=True, required_mcp_tools=[BANK, PAYOUT], async_execution=True)
        schedule = await call("configure_schedule", **settings, cron="* * * * *", enabled=True)
        sid = schedule["id"]
        print("scheduled", sid, schedule["next_run_at"], flush=True)
        try:
            run = None
            deadline = time.monotonic() + 115
            while not run and time.monotonic() < deadline:
                current = await call("list_schedules", schedule_id=sid)
                if current["runs"]:
                    assert len(current["runs"]) == 1
                    run = current["runs"][0]
                else:
                    await asyncio.sleep(2)
            if not run or not run["task_id"]:
                raise RuntimeError("未观察到异步调度领取")
            await call("pause_schedule", schedule_id=sid)
            task_id = run["task_id"]
            print("run", run["session_id"], task_id, flush=True)

            def graph():
                return request(api, f"monitoring/tasks/{task_id}/graph")

            observations = []
            waiting = False
            deadline = time.monotonic() + 310
            while time.monotonic() < deadline:
                state = graph()
                by_agent = {task["result"]["agent_id"]: task for task in state["tasks"]}
                statuses = {name: by_agent.get(row["id"], {}).get("status") for name, row in agents.items()}
                observed = {"activity": state["activity"], "tasks": statuses}
                if not observations or observed != observations[-1]:
                    observations.append(observed)
                    save("transitions", observations)
                if not waiting and all(value == "waiting_callback" for value in statuses.values()):
                    waits = [item for calls in state["calls_by_task"].values() for item in calls
                             if item["tool_type"] == "a2a"]
                    assert len(waits) == 2 and all(item["status"] == "accepted" for item in waits)
                    assert state["activity"]["waiting_callback"] == 3
                    leaf_task = by_agent[leaf["id"]]
                    assert leaf_task["wait_kind"] == "external_job"
                    save("waiting", state)
                    save("callback-ready", {"id": leaf_task["current_callback_id"], "task_id": leaf_task["task_id"]})
                    print("waiting for external callback", flush=True)
                    waiting = True
                if statuses["lead"] in TERMINAL:
                    save("terminal", state)
                    assert waiting and all(value == "completed" for value in statuses.values()), statuses
                    break
                await asyncio.sleep(0.65)
            else:
                raise TimeoutError("异步月结未在测试时间内结束")

            current = await call("list_schedules", schedule_id=sid)
            assert len(current["runs"]) == 1
            assert current["runs"][0]["status"] == "completed", current["runs"][0]
            assert state["activity"]["status"] == "idle"
            calls = [item for task_calls in state["calls_by_task"].values() for item in task_calls]
            assert len([item for item in calls if item["tool_type"] == "a2a" and item["status"] == "completed"]) == 2
            business = [item for item in calls if item["tool_type"] == "mcp" and item["status"] == "completed"]
            assert sorted(item["tool_name"] for item in business) == sorted([BANK, PAYOUT])
            answer = by_agent[lead["id"]]["result"]["response"]
            assert "2.50" in answer and "BANK-EU-DEMO-B18" in answer, answer
            for parent, child in ((lead, bank), (bank, leaf)):
                parent_task = by_agent[parent["id"]]
                child_task = by_agent[child["id"]]
                assert child_task["parent_task_id"] == parent_task["task_id"]
                view = request(api, f"monitoring/tasks/{parent_task['task_id']}/graph")
                attempts = view["attempts"]
                assert len(attempts) == 2 and attempts[0]["status"] == "suspended"
                assert datetime.fromisoformat(attempts[1]["started_at"]) >= datetime.fromisoformat(child_task["end_time"])
            save("result", {"schedule": current, "graph": state, "answer": answer})
            print("completed", run["session_id"], task_id, flush=True)
        finally:
            await call("configure_schedule", **settings, cron="0 9 * * 1-5", schedule_id=sid, enabled=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--evidence", type=Path, required=True)
    arguments = parser.parse_args()
    asyncio.run(main(arguments.client, arguments.evidence))
