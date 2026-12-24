"""Remote acceptance for the cross-store month-end reconciliation showcase."""

import asyncio
import argparse
import json
import os
import sys
from functools import partial
from pathlib import Path

from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--client", required=True, type=Path, help="安装脚本生成的 mcp.json")
parser.add_argument("--workflow", default="public-monthly-settlement", help="独立客户端使用未占用的候选工作流名，续跑保持同名")
parser.add_argument("--resume", action="store_true", help="保留当前版本已通过的节点用例，重新执行完整业务会话")
parser.add_argument("--continue-session", action="store_true", help="核对已通过的全量月结，在同一会话重试定向复查")
parser.add_argument("--schedule-only", action="store_true", help="核查已通过的三轮业务会话，只重新执行定时验收")
args = parser.parse_args()
connector = json.loads(args.client.read_text("utf-8-sig"))
client_config, = connector["mcpServers"].values()
client_env = client_config["env"]
if client_env["HY_HAND_URL"].rstrip("/") != "https://39.108.88.224":
    raise ValueError("本演示要求使用指定公网 HTTPS 地址")
os.environ.update(client_env)
bridge = Path(client_config["args"][-1]).resolve().parent
os.environ["HY_HAND_BRIDGE_DIR"] = str(bridge)

import run_showcase as showcase
from run_showcase import BANK, EVIDENCE, FOLLOW_UP, demo


WORKFLOW = args.workflow
PAYOUT = "lookup_export_payout"
MISSING = "US-DEMO-MISSING-902"
FULL_RUN = (
    "完整月结（全量模式）：核对三个演示店铺 2026 年 11 月月结，截止 2026-12-03。"
    "逐条列出所有异常英文代码、证据键、批次状态和汇总。"
    "主管只委派质检、订单、银行、财务四个直接下游各一次。"
    "订单支路核验 US-DEMO-D04-011；银行支路扫描全部店铺，且只对 UK-DEMO-B24 做一次原始流水取证。"
    "其余批次以批量核对工具取得的证据为准，不额外下钻。请在一个完整任务中交付所有结果。"
)
SCHEDULE_MESSAGE = (
    "独立定时复查 EU-DEMO-B18。先调用 reconcile_bank_export 一次，参数 shop_id=EU-DEMO；"
    "再委派银行流水取证节点调用 lookup_export_payout 一次，参数 shop_id=EU-DEMO、batch_id=EU-DEMO-B18。"
    "必须依据两组取数结果返回原始流水、短款金额及差额，不额外查询其他批次。"
)
DUAL = (
    "跨店取证：复查 UK-DEMO-B24 两笔入账是否对平，并核验美国店补录订单号 "
    f"{MISSING} 是否存在。请保持两件事独立，逐条列出英国原始流水各自金额、批次合计和美国订单查询状态。"
)
DUAL_ONLY = DUAL + "本轮只直接委派银行核对和原始凭证各一次。禁止再做全量月结，禁止委派质检、订单核对或财务复核。"
EU_ONLY = (
    "本轮仅复查欧洲短款 EU-DEMO-B18，单批复查模式。忽略历史轮次的执行范围，本轮只委派银行核对一次。"
    "给银行的消息明确写 shop_id=EU-DEMO、batch_id=EU-DEMO-B18，只允许调用 reconcile_bank_export 和子节点 lookup_export_payout。"
    "禁止调用质检、订单核对、财务复核或英国流水。银行第一次回复含 BANK-EU-DEMO-B18 后，立即用该回复作最终答复。"
    "银行和取证 Agent 已完成 MCP 调用，你作为主管无需重复查询。返回 EUR 短款和银行流水证据。"
)
UK_CREDITS = {"BANK-UK-DEMO-B24-A": 176360, "BANK-UK-DEMO-B24-B": 176361}
UK_LINES = [f"CREDIT|{bank_id}|GBP|{minor}|{minor / 100:.2f}" for bank_id, minor in UK_CREDITS.items()]


def specification(batch, order_evidence, payout_evidence):
    spec = showcase.specification(batch, order_evidence)
    spec["workflow"] = WORKFLOW
    spec["sop"] += (
        "\n公网上线验收：全量后复查欧洲短款，再同时核验英国拆分和美国补录单。"
        "对平必须核对两笔原始流水；不存在的订单保留 NOT_FOUND，不做任何写入。"
    )
    nodes = {node["key"]: node for node in spec["nodes"]}
    nodes["lead"]["calls"].append("evidence")
    nodes["lead"]["instructions"] = (
        "按请求类型执行唯一分支，所有业务数字只能来自工具。"
        "请求含「跨店取证」时：调用 bank，委派消息必须明确包含 shop_id=UK-DEMO、batch_id=UK-DEMO-B24；"
        f"并调用 evidence，委派消息必须包含 shop_id=US-DEMO、order_id={MISSING}。等待两方，"
        "将 bank 返回的每条 CREDIT 行和 PAYOUT_TOTAL 行逐字复制到最终答复，"
        "CREDIT 是每笔流水自己的金额，不可使用批次合计填充；另列美国订单的状态。该分支不做全量扫描。"
        "请求只复查 EU-DEMO-B18 时：只调用 bank，明确传 shop_id=EU-DEMO、batch_id=EU-DEMO-B18，等待并返回异常码、"
        "银行流水证据和 EUR 两位小数短款。此分支不做其他异常的复查。"
        "只有完整月结才按以下规则执行。入口只通过 A2A 委派，不直接持有六个 MCP 工具；"
        "必需工具清单由整个链路共同完成。全量仅依次调用 quality、orders、bank、review 各一次，"
        "不得直接调用 evidence，不得追加其他批次查询。给 quality 传原始业务任务，不能把工具缺失当成质检结果。"
        + demo.workflow_spec(batch)["nodes"][0]["instructions"]
        + "最后附美国原始订单和英国拆分流水的证据，但不得将它们重复计入异常。"
        "PAYOUT_OVERDUE 表示截至截止日无对应入账，禁止推测已经晚到账。"
    )
    nodes["bank"]["calls"] = ["payout"]
    nodes["bank"]["instructions"] = (
        "首先根据输入任务的范围选择唯一执行路径，两类路径互斥。只调用 reconcile_bank_export 一次，"
        "只调用 payout 一次，不得根据返回的其他异常再发起任何流水取证。全量月结使用空 shop_id，"
        "之后委派 payout 查英国批次，用完整消息 shop_id=UK-DEMO、batch_id=UK-DEMO-B24，保留全量银行异常及状态，并附拆分证据。"
        "全量即使出现欧洲短款，也不得在同一轮查询欧洲原始流水。只有入口明确要求单批复查 EU-DEMO-B18 或 UK-DEMO-B24 时，才将 shop_id 设成对应的 EU-DEMO 或 UK-DEMO，"
        "再委派 payout 查询指定批次的原始流水。委派消息必须分别写出 shop_id 和 batch_id 的值，"
        "比如 shop_id=UK-DEMO、batch_id=UK-DEMO-B24，不可省略 shop_id 或填入批次号。返回指定批次的原始流水 ID、"
        "宣告和实到金额、币种、差额（显示到两位小数）与拆分状态。"
        "流水取证节点会给出每笔 CREDIT|bank_id|currency|amount_minor|amount 行和 PAYOUT_TOTAL 行。"
        "必须逐字转发全部 CREDIT 行及 PAYOUT_TOTAL 行，不得省略逐笔金额或把合计写到每笔。"
        "全量模式的最终答复必须分成两部分，先逐条输出批量银行对账中的所有异常代码和证据键（包括 PAYOUT_SHORT），再附英国流水。保留欧洲短款，不能只报告英国批次。"
        "来源不一致时列出差异，禁止估算。"
    )
    nodes["bank"]["on_error"] = "任何必需工具或下游失败时，返回失败证据并注明无法确认金额。"
    spec["nodes"].append({
        "key": "payout", "name": "银行流水取证", "role": "按准确批次提取打款申报和银行原始流水。",
        "instructions": f"必须调用 {PAYOUT}，分别填入 shop_id 和 batch_id。"
        "shop_id 只能是 US-DEMO、EU-DEMO、UK-DEMO；batch_id 是完整批次号。"
        "例如英国批次 UK-DEMO-B24 对应参数 shop_id=UK-DEMO、batch_id=UK-DEMO-B24；"
        "欧洲批次 EU-DEMO-B18 对应参数 shop_id=EU-DEMO、batch_id=EU-DEMO-B18。"
        "即使委派只给批次号，也按该批次前缀确定店铺，调用前先核对参数。"
        "按工具结果逐条输出 CREDIT|bank_id|currency|amount_minor|amount，"
        "其中 amount_minor 必须来自当前 credits 元素的 amount_minor，amount 为它除以100后保留两位。"
        "禁止使用批次 actual_minor 替代任一行金额。然后另起一行 PAYOUT_TOTAL|batch_id|currency|expected_minor|actual_minor|delta_minor，"
        "最后用两位小数说明申报、实到及差额。",
        "inputs": "shop_id 与 batch_id", "outputs": "流水 ID、币种、金额、差额和来源",
        "on_error": "工具返回 NOT_FOUND 才报告 NOT_FOUND。参数错误或其他工具失败须报告真实错误，禁止推测。",
        "bindings": [{"server_id": payout_evidence, "tools": [PAYOUT]}],
    })
    next(case for case in spec["cases"] if case.get("node") == "bank")["delegates"] = ["payout"]
    nodes["evidence"]["instructions"] += (
        "shop_id 只能是 US-DEMO、EU-DEMO、UK-DEMO；order_id 是完整订单号。"
        "即使委派只给订单号，按订单号开头的店铺前缀填写 shop_id。"
        "即使未查到，也必须保留请求的完整订单号及 NOT_FOUND 状态。"
    )
    spec["cases"].extend([
        {"message": DUAL, "contains": [*UK_LINES, "PAYOUT_TOTAL|UK-DEMO-B24|GBP|352721|352721|0", "NOT_FOUND"],
         "delegates": ["bank", "evidence"]},
        {"node": "payout", "message": "查 UK-DEMO 的 UK-DEMO-B24 原始流水。",
         "contains": [*UK_LINES, "PAYOUT_TOTAL|UK-DEMO-B24|GBP|352721|352721|0"], "tools": [PAYOUT]},
        {"node": "evidence", "message": f"只查询 US-DEMO 的 {MISSING} 原始订单。",
         "contains": ["NOT_FOUND", MISSING], "tools": [EVIDENCE]},
    ])
    return spec


def successful_output(trace, name):
    matches = [call for call in trace["calls"] if call["tool_name"] == name and call["status"] == "completed"]
    if len(matches) != 1:
        raise RuntimeError(f"本轮 {name} 成功调用次数有误：{len(matches)}")
    return json.loads(matches[0]["output"])


def expect_payout(raw, expected, actual, bank_ids, currency):
    assert raw["status"] == "FOUND" and raw["currency"] == currency
    assert raw["expected_minor"] == expected and raw["actual_minor"] == actual
    assert raw["delta_minor"] == actual - expected
    assert {row["bank_id"] for row in raw["credits"]} == set(bank_ids)
    assert sum(int(row["amount_minor"]) for row in raw["credits"]) == actual
    if currency == "GBP":
        assert {row["bank_id"]: int(row["amount_minor"]) for row in raw["credits"]} == UK_CREDITS


def get_turn(trace, trace_id, *, a2a, mcp):
    tasks = [task for task in trace["tasks"] if task["trace_id"] == trace_id]
    ids = {task["task_id"] for task in tasks}
    calls = [item for item in trace["calls"] if item["task_id"] in ids]
    assert len(tasks) == a2a + 1 and all(task["status"] == "completed" for task in tasks)
    assert all(item["status"] == "completed" for item in calls)
    assert sum(item["tool_type"] == "a2a" for item in calls) == a2a
    assert sum(item["tool_type"] == "mcp" for item in calls) == mcp
    root = next(task for task in tasks if not task["parent_span_id"])
    links = {item["span_id"]: item["agent_id"] for item in calls if item["tool_type"] == "a2a"}
    assert len(links) == a2a
    assert {task["parent_span_id"]: task["agent_id"] for task in tasks if task["parent_span_id"]} == links
    return {"tasks": tasks, "calls": calls, "root": root["task_id"]}


def read_session(session_id):
    with demo.connect() as client:
        tasks = demo.request(client, f"monitoring/tasks?session_id={session_id}&limit=100")["tasks"]
    assert len(tasks) < 100 and all(task["session_id"] == session_id for task in tasks)
    return [dict(task, **{key: task["result"].get(key) for key in ("trace_id", "parent_span_id")}) for task in tasks]


def read_turn(roots, trace_id, *, a2a, mcp):
    root, = [task for task in roots if task["trace_id"] == trace_id and not task["parent_span_id"]]
    with demo.connect() as client:
        graph = demo.request(client, f"monitoring/tasks/{root['task_id']}/graph")
    assert graph["session_id"] == root["session_id"]
    tasks = [dict(task, **{key: task["result"].get(key) for key in ("agent_id", "trace_id", "parent_span_id")})
             for task in graph["tasks"]]
    calls = [call for entries in graph["calls_by_task"].values() for call in entries]
    return get_turn({"tasks": tasks, "calls": calls}, trace_id, a2a=a2a, mcp=mcp)


async def main():
    origin = demo.gateway_url()
    artifact = args.client.resolve().parent / "artifacts/public-showcase.json"
    artifact.parent.mkdir(parents=True, exist_ok=True)
    skill_dir = bridge.parents[1] / "skills/hy-hand-builder"
    installed_skill = (skill_dir / "SKILL.md").read_text("utf-8")
    params = StdioServerParameters(command=client_config["command"], args=client_config["args"],
                                   env=client_env)
    async with stdio_client(params) as (reader, writer), ClientSession(reader, writer) as client:
        await client.initialize()

        async def call(tool, /, **kwargs):
            result = await client.call_tool(tool, kwargs)
            if result.isError:
                raise RuntimeError(result.content[0].text)
            return json.loads(result.content[0].text)

        skill = await call("get_builder_skill")
        assert skill["instructions"] == installed_skill
        resources = await call("list_resources")
        await call("list_schedules")
        server_ids = {server["name"]: server["id"] for server in resources["servers"] if server["enabled"]}
        catalog = (
            ("跨境月结 · 批量对账 MCP", [item[1] for item in demo.TOOLS.values()]),
            ("跨境月结 · 原始凭证 MCP", [EVIDENCE]),
            ("跨境月结 · 银行流水 MCP", [PAYOUT]),
        )
        for name, tools in catalog:
            observed = await call("list_resources", server_id=server_ids[name])
            assert set(observed["tool_names"]) == set(tools)
        preview = await call("preview_workflow", spec=specification(*(server_ids[name] for name, _ in catalog)))
        if preview["issues"]:
            raise RuntimeError(preview["issues"])
        revision = preview["revision"]
        deployed = await call("deploy_workflow", spec=preview["spec"], revision=revision)
        scope = partial(call, workflow=WORKFLOW, revision=revision)
        await scope("manage_workflow", action="start")
        result = {"origin": origin, "skill": str(skill_dir), "revision": revision, "agents": deployed["ids"], "steps": {}}
        if args.resume or args.schedule_only or args.continue_session:
            previous = json.loads(artifact.read_text("utf-8"))
            if previous["revision"] != revision or previous["agents"] != deployed["ids"]:
                raise RuntimeError("不能沿用其他版本的验收记录")
            status = await scope("workflow_status")
            runs = status["versions"][revision]["runs"]
            result["steps"] = {key: value for key, value in previous["steps"].items()
                               if key.startswith("case_") and value.get("passed") and
                               runs.get(key.removeprefix("case_"), {}).get("passed")}
            if args.schedule_only:
                for key in ("full", "eu_short", "dual_evidence", "missing_binding"):
                    result["steps"][key] = previous["steps"][key]
                if "previous_retries" in previous["steps"]:
                    result["steps"]["previous_retries"] = previous["steps"]["previous_retries"]
            elif args.continue_session:
                result["steps"]["full"] = previous["steps"]["full"]
                for key in ("eu_short", "dual_evidence", "missing_binding"):
                    if key in previous["steps"]:
                        result["steps"][key] = previous["steps"][key]

        def checkpoint(key, **proof):
            result["steps"][key] = proof
            artifact.write_text(json.dumps(result, ensure_ascii=False, indent=2), "utf-8")
            print(key, proof.get("task_id", ""), proof.get("session_id", ""), flush=True)

        async def schedule_step(session_id):
            schedule_name = "演示 · 公网跨店月结复查"
            if WORKFLOW != "public-monthly-settlement":
                schedule_name += f" · {WORKFLOW}"
            schedule_id, run = await showcase.schedule_once(
                call, revision, workflow=WORKFLOW, name=schedule_name,
                required=(BANK, PAYOUT), message=SCHEDULE_MESSAGE, agent_id=deployed["ids"]["bank"])
            tasks = read_session(run["session_id"])
            trace_id, = {task["trace_id"] for task in tasks}
            turn = read_turn(tasks, trace_id, a2a=1, mcp=2)
            assert next(task["agent_id"] for task in turn["tasks"] if task["task_id"] == turn["root"]) == deployed["ids"]["bank"]
            expect_payout(successful_output(turn, PAYOUT), 366036, 365786, ["BANK-EU-DEMO-B18"], "EUR")
            assert run["session_id"] != session_id
            saved = await call("list_schedules", schedule_id=schedule_id)
            assert saved["schedule"]["enabled"] is False and saved["schedule"]["cron"] == "0 9 * * 1-5"
            checkpoint("scheduled", task_id=turn["root"], session_id=run["session_id"], schedule_id=schedule_id,
                       proof=turn, paused=True)

        if args.schedule_only:
            session_id = result["steps"]["full"]["session_id"]
            tasks = read_session(session_id)
            accepted_traces = set()
            for key, count in (("full", 6), ("eu_short", 2), ("dual_evidence", 3)):
                saved = result["steps"][key]
                assert saved["session_id"] == session_id
                trace_id = next(task["trace_id"] for task in tasks if task["task_id"] == saved["task_id"])
                assert read_turn(tasks, trace_id, a2a=count, mcp=count)["root"] == saved["task_id"]
                accepted_traces.add(trace_id)
            assert len(accepted_traces) == 3
            extra_traces = {task["trace_id"] for task in tasks} - accepted_traces
            assert extra_traces == set(result["steps"].get("previous_retries", {}).get("trace_ids", []))
            assert result["steps"]["missing_binding"]["acceptance"]["reason"] == "required_mcp_not_bound"
            checkpoint("installed_and_deployed", tool_servers=server_ids)
            await schedule_step(session_id)
            return

        checkpoint("installed_and_deployed", tool_servers=server_ids)
        for index, case in enumerate(preview["spec"]["cases"]):
            if result["steps"].get(f"case_{index}", {}).get("passed"):
                continue
            for attempt in range(2):
                checked = await scope("run_case", case_index=index, allow_tools=True)
                key = f"case_{index}" if checked["passed"] or attempt else f"case_{index}_first_failure"
                checkpoint(key, session_id=checked["session_id"],
                           passed=checked["passed"], missing=checked["missing"], response=checked["response"],
                           proof={name: checked[name] for name in ("tasks", "calls", "observed_tokens")})
                if checked["passed"]:
                    break
            if not checked["passed"]:
                raise RuntimeError(f"用例 {index} 未通过：{checked['missing']}")
        saved_full = result["steps"].get("full")
        first = {"session_id": saved_full["session_id"], "response": saved_full["reply"]} if saved_full else await scope("run_workflow", message=FULL_RUN, allow_tools=True)
        session_id = first["session_id"]
        history = read_session(session_id)
        if saved_full:
            first_trace_id = next(task["trace_id"] for task in history if task["task_id"] == saved_full["task_id"])
        else:
            first_trace_id, = {task["trace_id"] for task in history}
        first_turn = read_turn(history, first_trace_id, a2a=6, mcp=6)
        required_full = {tool for _, tools in catalog for tool in tools}
        observed_full = {item["tool_name"] for item in first_turn["calls"] if item["tool_type"] == "mcp"}
        assert observed_full == required_full
        demo.audit(deployed, first, first_turn, fresh_tools_verified=observed_full == required_full,
                   recorded_calls=first_turn["calls"])
        order = successful_output(first_turn, EVIDENCE)
        assert order["status"] == "FOUND" and int(order["record"]["gross_minor"]) == 11001
        uk_ids = ("BANK-UK-DEMO-B24-A", "BANK-UK-DEMO-B24-B")
        uk = successful_output(first_turn, PAYOUT)
        expect_payout(uk, 352721, 352721, uk_ids, "GBP")
        assert uk["batch_id"] == "UK-DEMO-B24"
        checkpoint("full", task_id=first_turn["root"], session_id=session_id, reply=first["response"], proof=first_turn)

        evidence_history = [{"role": "user", "content": FULL_RUN},
                            {"role": "assistant", "content": "\n".join(line for line in first["response"].splitlines()
                                if "EU-DEMO-B18" in line or "BANK-EU-DEMO-B18" in line or "SUMMARY|" in line)}]
        assert evidence_history[-1]["content"]
        bank_instruction = ("请先实际调用 reconcile_bank_export，参数 shop_id=EU-DEMO；完成后再委派 payout，"
                            "查询 shop_id=EU-DEMO、batch_id=EU-DEMO-B18，并返回两份工具证据。")
        eu_message = EU_ONLY + f"\n请将以下完整消息原样作为 call_agent 的 message 参数，agent_id={deployed['ids']['bank']}：{bank_instruction}"
        saved_eu = result["steps"].get("eu_short")
        if saved_eu:
            assert saved_eu["session_id"] == session_id
            eu_trace_id = next(task["trace_id"] for task in read_session(session_id) if task["task_id"] == saved_eu["task_id"])
            eu_reply = saved_eu["reply"]
        else:
            eu = await scope("run_workflow", message=eu_message, allow_tools=True, session_id=session_id, history=evidence_history,
                             require_fresh_mcp=True, required_mcp_tools=[BANK, PAYOUT])
            showcase.require_report(eu)
            assert eu["session_id"] == session_id
            eu_trace_id = eu["acceptance"]["trace_id"]
            eu_reply = eu["response"]
        assert eu_trace_id != first_trace_id and "BANK-EU-DEMO-B18" in eu_reply and "2.50" in eu_reply
        eu_turn = read_turn(read_session(session_id), eu_trace_id, a2a=2, mcp=2)
        eu_raw = successful_output(eu_turn, PAYOUT)
        expect_payout(eu_raw, 366036, 365786, ["BANK-EU-DEMO-B18"], "EUR")
        assert eu_raw["batch_id"] == "EU-DEMO-B18"
        checkpoint("eu_short", task_id=eu_turn["root"], session_id=session_id, reply=eu_reply, proof=eu_turn)

        saved_dual = result["steps"].get("dual_evidence")
        if saved_dual:
            assert saved_dual["session_id"] == session_id
            dual_trace_id = next(task["trace_id"] for task in read_session(session_id) if task["task_id"] == saved_dual["task_id"])
            dual_reply = saved_dual["reply"]
        else:
            dual_message = DUAL_ONLY + (f"\ncall_agent 的 agent_id={deployed['ids']['bank']}，message 原样传："
                "先实际调用 reconcile_bank_export，参数 shop_id=UK-DEMO；再委派 payout 查询 shop_id=UK-DEMO、batch_id=UK-DEMO-B24。"
                f"另一次 call_agent 的 agent_id={deployed['ids']['evidence']}，message=请使用 lookup_export_order 查询 shop_id=US-DEMO、order_id={MISSING}。"
                "两个下游都返回后立即汇总，逐字保留流水行，禁止重复调用。")
            dual = await scope("run_workflow", message=dual_message, session_id=session_id, allow_tools=True, history=evidence_history,
                               required_mcp_tools=[BANK, PAYOUT, EVIDENCE])
            if not dual["acceptance"]["passed"]:
                raise RuntimeError(dual["acceptance"])
            assert dual["session_id"] == session_id
            dual_trace_id = dual["acceptance"]["trace_id"]
            dual_reply = dual["response"]
        latest = read_session(session_id)
        dual_turn = read_turn(latest, dual_trace_id, a2a=3, mcp=3)
        accepted_traces = {first_trace_id, eu_trace_id, dual_trace_id}
        assert len(accepted_traces) == 3
        extra_traces = {task["trace_id"] for task in latest} - accepted_traces
        if args.continue_session:
            checkpoint("previous_retries", trace_ids=sorted(extra_traces))
        else:
            assert not extra_traces
        expect_payout(successful_output(dual_turn, PAYOUT), 352721, 352721, uk_ids, "GBP")
        missing = successful_output(dual_turn, EVIDENCE)
        assert missing["status"] == "NOT_FOUND" and missing["order_id"] == MISSING and "record" not in missing
        assert all(value in dual_reply for value in (*UK_LINES, "PAYOUT_TOTAL|UK-DEMO-B24|GBP|352721|352721|0", "NOT_FOUND"))
        checkpoint("dual_evidence", task_id=dual_turn["root"], session_id=session_id, reply=dual_reply, proof=dual_turn)

        rejected = await scope("run_workflow", message=FOLLOW_UP, session_id=session_id, allow_tools=True,
                               required_mcp_tools=["missing_showcase_binding"])
        assert not rejected["response"] and rejected["acceptance"]["reason"] == "required_mcp_not_bound"
        checkpoint("missing_binding", acceptance=rejected["acceptance"])

        await schedule_step(session_id)


if __name__ == "__main__":
    asyncio.run(main())
