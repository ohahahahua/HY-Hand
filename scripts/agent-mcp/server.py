"""Local HY-Hand management MCP for trusted clients."""
import sys
from functools import partial
from contextvars import ContextVar
from typing import Literal
import json
import os
import re
import subprocess
import time
from pathlib import Path
from urllib.parse import urlsplit

import httpx
from mcp.server.fastmcp import FastMCP
sys.path.insert(0, str(Path(__file__).resolve().parent))
import workflow as wf
from workflow import Binding, Capability, Workflow, Key, Text

server = FastMCP("HY-Hand", stateless_http=True, json_response=True)
LOCAL_URL = "http://127.0.0.1:8081"
# One business turn can include several sequential A2A calls. Keep connection
# setup bounded separately from the time spent waiting for the final reply.
CHAT_TIMEOUT = httpx.Timeout(600, connect=10, write=35, pool=35)


def gateway_url():
    url = os.getenv("HY_HAND_URL", LOCAL_URL).rstrip("/")
    origin = urlsplit(url)
    is_loopback = origin.hostname in {"localhost", "127.0.0.1", "::1"}
    if (
        not origin.hostname
        or origin.username is not None or origin.password is not None
        or origin.path or origin.query or origin.fragment
        or not (origin.scheme == "https" or (origin.scheme == "http" and is_loopback))
    ):
        raise ValueError("HY_HAND_URL 必须是 HTTPS 站点地址或本机 HTTP 地址，不含 /api。")
    return url


request_token = ContextVar("request_token", default=None)


def connect():
    token = request_token.get()
    if token is not None:
        return httpx.Client(base_url=f"{gateway_url()}/api/", trust_env=False, timeout=35,
                            headers={"Authorization": "Bearer " + token})

    url = gateway_url()
    token = None
    credential_file = os.getenv("HY_HAND_SKILL_CREDENTIAL_FILE")
    if credential_file:
        result = subprocess.run(
            ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
             "(Import-Clixml -LiteralPath $env:HY_HAND_SKILL_CREDENTIAL_FILE) | "
             "ForEach-Object { [Net.NetworkCredential]::new('', $_).Password }"],
            capture_output=True, timeout=15, creationflags=subprocess.CREATE_NO_WINDOW,
        )
        if result.returncode or not result.stdout.strip():
            raise ValueError("无法读取 Skill 凭证。请用当前 Windows 用户重新运行安装命令。")
        token = result.stdout.decode("ascii").strip()
    else:
        token = os.getenv("HY_HAND_ACCESS_TOKEN")
    if not token:
        if url != LOCAL_URL:
            raise ValueError("连接其他 HY-Hand 地址时请设置短期 HY_HAND_ACCESS_TOKEN。")
        if os.name != "nt":
            raise ValueError("请设置 HY_HAND_ACCESS_TOKEN")
        script = Path(__file__).with_name("session.ps1")
        result = subprocess.run(
            ["powershell.exe", "-NoProfile", "-NonInteractive", "-File", str(script)],
            capture_output=True, timeout=15, creationflags=subprocess.CREATE_NO_WINDOW,
        )
        if result.returncode or not result.stdout.strip():
            raise ValueError("请检查本地服务，并运行 session.ps1 -Login 更新管理员登录。")
        token = result.stdout.decode("ascii").strip()
    return httpx.Client(base_url=f"{url}/api/", trust_env=False, timeout=35,
                        headers={"Authorization": "Bearer " + token})


def request(client, path, body=None, *, missing_ok=False):
    try:
        response = client.get(path) if body is None else client.post(path, json=body)
        if response.status_code == 429:
            # A read can be retried. Replay a write only when HY-Hand's middleware rejected it before execution.
            rate_limited = body is None or response.headers.get("content-type", "").startswith("application/json") and response.json().get("error") == "Rate limit exceeded"
            if rate_limited:
                retry_after = response.headers.get("Retry-After", "")
                delay = int(retry_after) if retry_after.isdecimal() else 61
                time.sleep(max(1, min(delay, 65)))
                response = client.get(path) if body is None else client.post(path, json=body)
    except httpx.RequestError:
        raise ValueError(f"{path} 连接失败。写入结果未知，请先查资源列表。") from None
    if missing_ok and response.status_code == 404:
        return None
    if not response.is_success:
        raise ValueError(f"{path} HTTP {response.status_code}，请检查登录、权限和服务状态。")
    try:
        return response.json()
    except ValueError:
        raise ValueError(f"{path} 返回了非 JSON 内容，请检查网关。") from None


def catalog(client):
    def rows(path, fields):
        return [{k: item.get(k) for k in fields.split()} for item in request(client, path) or []]
    return {
        "models": rows("llm/configs", "id name provider model enabled is_default"),
        "agents": rows("agents", "id name status is_system"),
        "servers": rows("mcp/servers", "id name enabled"),
    }


def live_tools(client, server_id, servers):
    if not re.fullmatch(r"[a-zA-Z0-9_-]+", server_id) or not any(
        s["id"] == server_id and s["enabled"] for s in servers
    ):
        raise ValueError("MCP Server 不存在或已禁用")
    data = request(client, f"mcp/servers/{server_id}/tools/live")
    return [item["name"] for item in data.get("tools") or []]


@server.tool()
def list_resources(server_id: str = "") -> str:
    """列出本地 HY-Hand 模型配置、Agent 和 MCP 服务。指定 server_id 可实时读取其工具名。"""
    with connect() as client:
        info = catalog(client)
        if server_id:
            info["tool_names"] = live_tools(client, server_id, info["servers"])
        return json.dumps(info, ensure_ascii=False)


@server.tool()
def create_agent(
    name: str, system_prompt: str, description: str = "", model_config_id: str = "",
    capabilities: list[Text | Capability] | None = None, collaborator_ids: list[str] | None = None,
    bindings: list[Binding] | None = None, start: bool = False, preview: bool = False,
    managed_tools: list[Literal["call_agent", "call_agent_async", "wait_for_callback", "register_callback", "request_approval"]] | None = None,
) -> str:
    """按用户要求创建普通 Agent。先 list_resources 选 ID。只绑定明确指定的工具和协作者。
    preview=true 只预览。默认下线，用户明确要求上线时才传 start=true。禁止在提示词中填写密钥。
    """
    name, system_prompt = name.strip(), system_prompt.strip()
    if not name or len(name) > 255 or not system_prompt:
        raise ValueError("请提供 1–255 字的名称和非空系统提示词")
    with connect() as client:
        info = catalog(client)
        if any(a["name"].strip().casefold() == name.casefold() for a in info["agents"]):
            raise ValueError("同名 Agent 已存在，请先查看资源列表，不会覆盖。")
        models = [m for m in info["models"] if m["enabled"]]
        if model_config_id:
            models = [m for m in models if m["id"] == model_config_id]
        elif len(models) > 1:
            models = [m for m in models if m["is_default"]]
        if len(models) != 1:
            raise ValueError("请指定一个已启用的 model_config_id")
        peers = {a["id"]: a for a in info["agents"]}
        calls = []
        for peer in dict.fromkeys(collaborator_ids or []):
            if peer not in peers:
                raise ValueError("协作 Agent ID 不存在")
            calls.append({"id": peer, "name": peers[peer]["name"], "block": True})
        policies = {}
        for binding in bindings or []:
            sid = binding.server_id
            names = list(dict.fromkeys(t.strip() for t in binding.tools))
            if sid in policies or not names or "" in names:
                raise ValueError("每个服务只能配置一次，必须填写工具名")
            if set(names) - set(live_tools(client, sid, info["servers"])):
                raise ValueError("工具名不在该服务的实时列表中")
            policies[sid] = {"llm_tools": names, "render_tools": names}
        config = {
            "llm_config_id": models[0]["id"], "system_prompt": system_prompt,
            "capabilities": wf.capability_config(capabilities or []),
            "callable_agents": calls, "auto_start_on_boot": False,
        }
        if managed_tools is not None:
            config["managed_tools"] = list(dict.fromkeys(managed_tools))
        payload = {"name": name, "description": description, "config": config}
        if preview:
            return json.dumps({"preview": payload, "bindings": policies, "start": start}, ensure_ascii=False)

        agent_id = request(client, "agents", payload)["id"]
        result = {"id": agent_id, "name": name, "model": models[0]["model"],
                  "url": f"{gateway_url()}/agents/{agent_id}/config",
                  "status": "stopped", "bound_servers": []}
        try:
            for priority, (sid, policy) in enumerate(policies.items()):
                request(client, "mcp/bindings", {
                    "agent_id": agent_id, "mcp_server_id": sid, "enabled": True,
                    "priority": priority, "config": {"tool_policies": policy},
                })
                result["bound_servers"].append(sid)
            if start:
                result["status"] = "unconfirmed"
                request(client, f"agents/{agent_id}/start", {})
                for _ in range(20):
                    if request(client, f"registry/agents/{agent_id}", missing_ok=True):
                        result["status"] = "registered"
                        break
                    time.sleep(0.5)
                else:
                    result["warning"] = "已请求启动，尚未确认注册，请检查容器日志。"
        except ValueError as error:
            result["error"] = f"已创建，后续操作未完成，请在配置页处理，勿重复创建。{error}"
        return json.dumps(result, ensure_ascii=False)


SKILL = Path(__file__).resolve().parents[2] / "skills" / "hy-hand-builder"


@server.tool()
def get_builder_skill() -> dict:
    """读取跨客户端 SOP 建链指南、规范和脱敏示例。"""
    return {"instructions": (SKILL / "SKILL.md").read_text("utf-8"),
            "schema": Workflow.model_json_schema(),
            "example": json.loads((SKILL / "example.json").read_text("utf-8"))}


def prepare(client, spec):
    info = catalog(client)
    return wf.plan(spec, info, lambda sid: live_tools(client, sid, info["servers"]))


@server.tool()
def preview_workflow(spec: Workflow) -> dict:
    """只读检查 SOP 链路。核对 issues、依赖顺序及完整配置后使用返回的 revision。"""
    with connect() as c:
        return prepare(c, spec)


@server.tool()
def deploy_workflow(spec: Workflow, revision: str) -> dict:
    """按已确认的预览版本创建离线 Agent。不会启动或切换入口。"""
    with connect() as c, wf.ledger(spec.workflow) as (data, save):
        p = prepare(c, spec)
        if p["revision"] != revision:
            raise ValueError("版本改变，请重新预览")
        v = wf.deploy(partial(request, c), p, data, save)
        return {"revision": revision, "state": v["state"], "ids": v["ids"]}


def version(data, revision):
    if revision not in data["versions"]:
        raise ValueError("找不到指定版本")
    return data["versions"][revision]


@server.tool()
def list_workflows() -> list[dict]:
    """列出当前凭证下的候选及已发布版本。online 表示在线，verified 表示已通过全部发布检查。"""
    rows = []
    with connect() as client:
        running = {a["id"] for a in request(client, "agents") or [] if a["status"] == "running"}
    for path in sorted(wf.state_root.get().glob("flow-*.json")):
        key = path.stem.removeprefix("flow-")
        # ledger commits by atomic replacement. Listing should not wait for a long model call.
        data = json.loads(path.read_text("utf-8"))
        for revision, item in data["versions"].items():
            if item["state"] not in ("active", "ready"):
                continue
            spec = item["spec"]
            entry = spec["entry"]
            node = next(n for n in spec["nodes"] if n["key"] == entry)
            passed = all(item["runs"].get(str(index), {}).get("passed") for index in range(len(spec["cases"])))
            rows.append({"workflow": key, "revision": revision, "entry": node["name"],
                         "entry_id": item["ids"][entry], "verified": passed,
                         "active": data["active"] == revision, "online": set(item["ids"].values()) <= running,
                         "tools": [tool for n in spec["nodes"] for b in n["bindings"] for tool in b["tools"]]})
    return rows


@server.tool()
def search_knowledge(revision: str, query: str = "") -> dict:
    """读取工作流的知识版本，可按标题、原文或来源筛选。空查询返回全量。"""
    from urllib.parse import urlencode
    if not re.fullmatch(r"[a-f0-9]{64}", revision):
        raise ValueError("请使用完整的知识版本号")
    with connect() as c:
        return request(c, f"builder/knowledge/{revision}?" + urlencode({"q": query}))


@server.tool()
def workflow_status(workflow: Key, revision: str = "") -> dict:
    """查看版本、注册状态和验收摘要。指定版本时同时导出可修订的完整配置。"""
    with wf.ledger(workflow) as (data, _), connect() as c:
        result = {"active": data["active"], "versions": {}}
        versions = {revision: version(data, revision)} if revision else data["versions"]
        for rev, v in versions.items():
            item = {k: v[k] for k in ("ids", "state", "created", "runs")}
            item["online"] = {k: bool(request(c, f"registry/agents/{aid}", missing_ok=True))
                              for k, aid in v["ids"].items()}
            if revision:
                item["spec"] = v["spec"]
            result["versions"][rev] = item
        return result


def verify(c, v):
    if v["state"] not in ("ready", "active", "retired"):
        raise ValueError("部署不完整")
    p = prepare(c, Workflow.model_validate(v["spec"]))
    if p["issues"]:
        raise ValueError("资源已不可用，请重新预览")
    wf.check_version(partial(request, c), v)


@server.tool()
def manage_workflow(workflow: Key, revision: str,
                    action: Literal["start", "stop", "promote", "rollback"]) -> dict:
    """启动候选、停止指定版本、发布已验收版本或回滚到已发布历史版本。发布会切换 MCP 入口并停止旧链。"""
    with wf.ledger(workflow) as (data, save), connect() as c:
        api = partial(request, c)
        v = version(data, revision)
        old = data["active"]
        failed = []
        if action == "stop":
            if old == revision:
                data["active"] = None
                v["state"] = "retired"
                save()
            failed = wf.stop(api, v)
        else:
            verify(c, v)
            if action == "rollback" and v["state"] != "retired":
                raise ValueError("只能回滚到曾发布的历史版本")
            if action != "start" and not all(v["runs"].get(str(i), {}).get("passed")
                                             for i in range(len(v["spec"]["cases"]))):
                raise ValueError("该版本尚未通过全部验收")
            for aid in v["ids"].values():
                wf.wait_online(api, aid)
            if action != "start" and old != revision:
                data["active"] = revision
                v["state"] = "active"
                if old:
                    version(data, old)["state"] = "retired"
                save()
                if old:
                    failed = wf.stop(api, version(data, old))
        return {"active": data["active"], "state": v["state"], "stop_unconfirmed": failed}


def monitor_link(session_id, task_id=None):
    from urllib.parse import urlencode
    params = {"session_id": session_id}
    if task_id:
        params["task_id"] = task_id
    return gateway_url() + "/runs/detail?" + urlencode(params)


def execute(c, v, message, allow_tools, node, session_id=None, *, include_trace=False, history=None):
    verify(c, v)
    if any(n["bindings"] for n in v["spec"]["nodes"]) and not allow_tools:
        raise ValueError("链路有外部工具，确认权限和副作用后才能传 allow_tools=true")
    if node not in v["ids"]:
        raise ValueError("不存在该节点")
    for aid in v["ids"].values():
        if not request(c, f"registry/agents/{aid}", missing_ok=True):
            raise ValueError("存在未注册节点，请先启动")
    # Never forward the management credential to an Agent.
    body = {"message": message, "stream": False}
    if history:
        if any(row.get("role") not in ("user", "assistant") or not row.get("content") for row in history):
            raise ValueError("历史消息只允许非空 user 和 assistant 内容")
        body["history"] = history
    if session_id:
        from uuid import UUID
        session_id = str(UUID(session_id))
        session = request(c, f"monitoring/sessions/{session_id}")
        if session.get("agent_id") != v["ids"][node]:
            raise ValueError("会话不属于该版本的入口")
        body["session_id"] = session_id
    auth = c.headers.get("Authorization", "")
    if auth.startswith("Bearer hy_skill_"):
        with httpx.Client(base_url=c.base_url, headers={"Authorization": auth}, trust_env=False, timeout=CHAT_TIMEOUT) as gateway:
            out = request(gateway, f"builder/agents/{v['ids'][node]}/chat", body)
    else:
        with httpx.Client(base_url=c.base_url, trust_env=False, timeout=CHAT_TIMEOUT) as gateway:
            out = request(gateway, f"gateway/{v['ids'][node]}/api/chat", body)
    if include_trace:
        # The gateway returns trace metadata separately from model-generated text.
        trace_ids = {step["trace_id"] for step in out.get("steps") or [] if step.get("trace_id")}
        turn_id = next(iter(trace_ids)) if len(trace_ids) == 1 else None
        return out["response"], out["session_id"], turn_id
    return out["response"], out["session_id"]


def payout_receipt(call, answer):
    """Format only the verified bank records from this turn, without another model call."""
    result = call["output"]
    if isinstance(result, str):
        result = json.loads(result)
    args = call["input"]
    shop, batch = args["shop_id"], args["batch_id"]
    if result["shop_id"] != shop or result["batch_id"] != batch:
        raise ValueError("打款凭证与查询参数不一致")
    if result["status"] == "NOT_FOUND":
        return f"**{shop} · {batch}**　未找到打款记录，待核实。"
    if result["status"] != "FOUND":
        raise ValueError("打款凭证状态无效")
    currency = result["currency"]
    if currency not in {"USD", "EUR", "GBP"}:
        raise ValueError("不支持的币种")

    def money(minor):
        amount = int(minor)
        whole, cents = divmod(abs(amount), 100)
        return f"{'-' if amount < 0 else ''}{whole:,}.{cents:02d}"

    rows = [f"**{shop} · {batch}（{currency}）**", "", "| 银行流水号 | 入账日 | 金额 |", "|---|---|---:|"]
    total = 0
    complete = bool(result["credits"])
    for credit in result["credits"]:
        if (credit["shop_id"], credit["reference"], credit["currency"]) != (shop, batch, currency):
            raise ValueError("流水与打款凭证不一致")
        total += int(credit["amount_minor"])
        complete = complete and all(field in answer for field in (
            credit["bank_id"], credit["booked_date"], money(credit["amount_minor"])))
        rows.append(f"| {credit['bank_id']} | {credit['booked_date']} | {money(credit['amount_minor'])} |")
    if not result["credits"]:
        rows.append("| 截止日内无匹配流水 | — | — |")
    expected = int(result["expected_minor"])
    if total != int(result["actual_minor"]) or total - expected != int(result["delta_minor"]):
        raise ValueError("流水合计或差额不一致")
    rows.extend(["", f"申报 {money(expected)}，实到 {money(total)}，差额 {money(total - expected)}。"])
    return "" if complete else "\n".join(rows)


def verify_fresh_mcp(c, sid, turn_id, entry_id, bindings, required, requested_ids=(), answer=""):
    """Verify successful tool calls attached to this turn's server-generated trace."""
    from uuid import UUID

    evidence = {"passed": False, "trace_id": turn_id, "observed": [], "missing": sorted(required)}
    if not turn_id:
        return {**evidence, "reason": "missing_turn_trace"}
    sid, turn_id = str(UUID(sid)), str(UUID(turn_id))
    recent_tasks = request(c, f"monitoring/tasks?session_id={sid}&limit=100")["tasks"] or []
    tasks = [t for t in recent_tasks if t["session_id"] == sid
             and (t.get("result") or {}).get("trace_id") == turn_id]
    roots = [t for t in tasks if not t["result"].get("parent_span_id")]
    if (len(roots) != 1 or roots[0]["result"].get("agent_id") != entry_id
            or any(t["status"] != "completed" for t in tasks)):
        return {**evidence, "reason": "incomplete_turn_trace"}

    children = {}
    for task in tasks:
        parent = task["result"].get("parent_span_id")
        if parent:
            children.setdefault(parent, []).append(task)
    pending = [roots[0]]
    visited, observed = set(), set()
    queried_ids = set()
    receipts = {}
    while pending:
        task = pending.pop()
        task_id = str(UUID(task["task_id"]))
        if task_id in visited:
            return {**evidence, "reason": "invalid_turn_trace"}
        visited.add(task_id)
        agent_id = task["result"].get("agent_id")
        for call in request(c, f"monitoring/tasks/{task_id}/tool-calls") or []:
            if call.get("parent_span_id") != task["root_span_id"] or call["status"] != "completed":
                continue
            if call["tool_type"] == "a2a":
                pending.extend(t for t in children.get(call["span_id"], [])
                               if t["result"].get("agent_id") == call["agent_id"])
            elif call["tool_type"] == "mcp":
                tool = call["tool_name"]
                if (agent_id, call["server_url"], tool) in bindings:
                    observed.add(tool)
                    if tool == "lookup_export_payout" and tool in required:
                        try:
                            receipt = payout_receipt(call, answer)
                            key = (call["input"]["shop_id"], call["input"]["batch_id"])
                        except (ValueError, TypeError, KeyError):
                            return {**evidence, "root_task_id": roots[0]["task_id"], "reason": "invalid_payout_evidence"}
                        if key in receipts and receipts[key] != receipt:
                            return {**evidence, "root_task_id": roots[0]["task_id"], "reason": "conflicting_payout_evidence"}
                        receipts[key] = receipt
                    if tool in required and isinstance(call.get("input"), dict):
                        queried_ids.update(value for key, value in call["input"].items()
                                           if key.endswith("_id") and key != "shop_id" and isinstance(value, str))
    missing = required - observed
    if requested_ids and set(requested_ids) != queried_ids:
        return {**evidence, "root_task_id": roots[0]["task_id"], "observed": sorted(observed),
                "reason": "query_scope_mismatch", "missing_ids": sorted(set(requested_ids) - queried_ids),
                "unexpected_ids": sorted(queried_ids - set(requested_ids))}
    passed = bool(observed) and not missing and len(visited) == len(tasks)
    if passed and receipts:
        evidence["payout_receipts"] = [receipt for receipt in receipts.values() if receipt]
    return {**evidence, "root_task_id": roots[0]["task_id"], "passed": passed, "observed": sorted(observed), "missing": sorted(missing),
            "reason": None if passed else "missing_fresh_mcp" if len(visited) == len(tasks)
            else "incomplete_turn_trace"}


def trace(c, sid):
    from uuid import UUID
    sid = str(UUID(sid))
    tasks = request(c, f"monitoring/tasks?session_id={sid}&limit=100")["tasks"] or []
    calls, tokens, models, turns = [], 0, set(), []
    ok = 0 < len(tasks) < 100
    for task in tasks:
        if task["session_id"] != sid:
            raise ValueError("监控会话不匹配")
        ok &= task["status"] == "completed"
        prefix = f"monitoring/tasks/{UUID(task['task_id'])}/"
        for row in request(c, prefix + "tool-calls") or []:
            calls.append({**{k: row.get(k) for k in ("tool_type", "tool_name", "agent_id", "status",
                                                      "span_id", "parent_span_id", "duration")},
                          "task_id": task["task_id"]})
            ok &= row["status"] == "completed"
        for row in request(c, prefix + "llm-calls") or []:
            tokens += row.get("total_tokens") or 0
            models.add(row.get("agent_id"))
        result = task.get("result") or {}
        turns.append({**{k: task.get(k) for k in ("task_id", "root_span_id", "status", "start_time")},
                      **{k: result.get(k) for k in ("agent_id", "trace_id", "parent_span_id")}})
    return {"session_id": sid, "monitor_url": monitor_link(sid), "task_ids": [t["task_id"] for t in tasks], "tasks": turns,
            "calls": calls, "observed_tokens": tokens, "llm_agents": list(models), "completed": ok}


@server.tool()
def run_case(workflow: Key, revision: str, case_index: int, allow_tools: bool = False) -> dict:
    """从 0 开始按编号真实执行验收。核对输出片段、委派与工具监控，会产生模型费用。"""
    with wf.ledger(workflow) as (data, save), connect() as c:
        v = version(data, revision)
        spec = v["spec"]
        if not 0 <= case_index < len(spec["cases"]):
            raise ValueError("用例编号超出范围")
        case = spec["cases"][case_index]
        idx = str(case_index)
        v["runs"][idx] = {"passed": False, "pending_or_interrupted": True}
        save()
        node = case.get("node") or spec["entry"]
        answer, sid = execute(c, v, case["message"], allow_tools, node)
        evidence = trace(c, sid)
        roots = {t["task_id"] for t in evidence["tasks"] if not t["parent_span_id"]}
        direct = [r for r in evidence["calls"] if r["task_id"] in roots]
        delegated = {r["agent_id"] for r in direct if r["tool_type"] == "a2a"}
        tools = {r["tool_name"] for r in direct if r["tool_type"] == "mcp"}
        missing = [s for s in case["contains"] if s not in answer]
        missing += [k for k in case["delegates"] if v["ids"][k] not in delegated]
        missing += [t for t in case["tools"] if t not in tools]
        passed = (evidence["completed"] and len(roots) == 1 and v["ids"][node] in evidence["llm_agents"]
                  and not missing and delegated == {v["ids"][k] for k in case["delegates"]}
                  and tools == set(case["tools"]))
        v["runs"][idx] = {**evidence, "passed": passed, "at": int(time.time())}
        save()
        return {**v["runs"][idx], "missing": missing, "response": answer}


@server.tool()
def run_workflow(workflow: Key, message: Text, allow_tools: bool = False,
                 session_id: str | None = None, require_fresh_mcp: bool = False,
                 required_mcp_tools: list[Text] | None = None, revision: str = "",
                 history: list[dict[str, str]] | None = None) -> dict:
    """运行已发布版本或用户明确指定的在线候选版本。候选版本需传完整 revision，不会切换入口。续轮传 session_id，复查时指定 require_fresh_mcp 和必需工具名。
    history 可提供该会话中相关的实际用户或助手消息，省略时由平台恢复会话历史。
    """
    fresh = (require_fresh_mcp or bool(required_mcp_tools)
             or bool(re.search(r"重新[查核]|再(?:查|核对)|复查|复核|重查|实时查|\bre[- ]?(?:check|query|fetch)\b",
                               message, re.IGNORECASE)))
    required = set(required_mcp_tools or [])
    with wf.ledger(workflow) as (data, _), connect() as c:
        revision = revision or data["active"]
        v = version(data, revision)
        entry = v["spec"]["entry"]
        result = {"revision": revision}
        if not fresh:
            answer, sid = execute(c, v, message, allow_tools, entry, session_id, history=history)
            return {**result, "session_id": sid, "monitor_url": monitor_link(sid), "response": answer}

        approved = set()
        urls = {}
        for node in v["spec"]["nodes"]:
            for binding in node["bindings"]:
                server_id = binding["server_id"]
                if server_id not in urls:
                    urls[server_id] = request(c, f"mcp/servers/{server_id}")["url"]
                approved.update((v["ids"][node["key"]], urls[server_id], t) for t in binding["tools"])
        if not approved or required - {tool for _, _, tool in approved}:
            return {**result, "session_id": session_id, "response": None,
                    "acceptance": {"passed": False, "reason": "required_mcp_not_bound"}}

        # Pass the requirement to the entry Agent, then verify independently of its reply.
        instruction = ("本轮需要真实 MCP 取数，不能沿用历史结果。入口可将查询委派给绑定工具的授权下游。"
                       "下游已完成本轮查询并返回证据时，直接使用本轮结果，不要重复调用。")
        requested_ids = set()
        if required:
            # Only enforce explicit object identifiers for the monthly evidence tools.
            if required <= {"lookup_export_order", "lookup_export_payout"}:
                requested_ids = set(re.findall(r"(?<![A-Za-z0-9-])(?:US|EU|UK)-DEMO-[A-Z0-9]+(?:-[A-Z0-9]+)*(?![A-Za-z0-9-])", message))
                if requested_ids:
                    instruction += "逐字保留用户给出的业务编号，禁止自行猜测或扩展查询范围。"
                    for identifier in sorted(requested_ids):
                        shop = identifier[:7]
                        field = "batch_id" if "lookup_export_payout" in required and "lookup_export_order" not in required else "order_id"
                        if len(required) == 1:
                            instruction += f"查询参数 shop_id={shop}，{field}={identifier}。委派时原样传递这两个字段。"
            instruction += "最终答复应保留用户要求的逐笔明细。 本轮调用链必须包含：" + "、".join(sorted(required)) + "。"
            # Resolve the first hop from the deployed graph, without assuming any job titles.
            nodes = {node["key"]: node for node in v["spec"]["nodes"]}
            owners = {tool: {key for key, node in nodes.items()
                             for binding in node["bindings"] if tool in binding["tools"]}
                      for tool in required}
            for tool, keys in sorted(owners.items()):
                if entry in keys:
                    continue
                reachable = set(keys)
                for _ in nodes:
                    reachable.update(key for key, node in nodes.items()
                                     if reachable.intersection(node["calls"]))
                routes = [key for key in nodes[entry]["calls"] if key in reachable]
                if routes:
                    targets = "、".join(nodes[key]["name"] + "（" + key + "）" for key in routes)
                    instruction += f"入口没有绑定 {tool}，请先用 call_agent 将原问题和查询条件委派给 {targets}，要求实际调用 {tool} 并返回原始证据。其他工具的汇总不能代替该查询。"
        answer, sid, turn_id = execute(c, v, message + "\n\n" + instruction, allow_tools, entry,
                                       session_id, include_trace=True, history=history)
        try:
            evidence = verify_fresh_mcp(c, sid, turn_id, v["ids"][entry], approved, required, requested_ids, answer)
        except (httpx.HTTPError, ValueError, KeyError):
            evidence = {"passed": False, "reason": "trace_unavailable", "trace_id": turn_id}
        receipts = evidence.pop("payout_receipts", [])
        if receipts:
            answer += "\n\n### 本轮银行流水明细\n\n" + "\n\n".join(receipts)
        return {**result, "session_id": sid, "monitor_url": monitor_link(sid, evidence.get("root_task_id")),
                "response": answer if evidence["passed"] else None,
                "acceptance": evidence}


@server.tool()
def trace_workflow(workflow: Key, revision: str, session_id: str) -> dict:
    """从会话 ID 回查版本的任务、跨 Agent 委派和 MCP 工具调用，不返回业务内容。"""
    from uuid import UUID
    sid = str(UUID(session_id))
    with wf.ledger(workflow) as (data, _), connect() as c:
        v = version(data, revision)
        session = request(c, f"monitoring/sessions/{sid}")
        if session.get("agent_id") not in v["ids"].values():
            raise ValueError("会话不属于该工作流版本")
        return trace(c, sid)


@server.tool()
def list_schedules(schedule_id: str = "") -> dict:
    """列出 HY-Hand 定时任务。指定 schedule_id 同时返回最近 50 条运行记录。"""
    from uuid import UUID

    with connect() as c:
        rows = request(c, "schedules") or []
        if not schedule_id:
            return {"schedules": rows}
        sid = str(UUID(schedule_id))
        row = next((item for item in rows if item["id"] == sid), None)
        if row is None:
            raise ValueError("找不到定时任务")
        return {"schedule": row, "runs": request(c, f"schedules/{sid}/runs") or []}


def write_schedule(c, method, path, payload):
    response = c.request(method, path, json=payload)
    if response.status_code == 400:
        raise ValueError(response.json().get("error", "定时任务配置无效"))
    if not response.is_success:
        raise ValueError(f"定时任务请求失败（HTTP {response.status_code}）")
    return response.json()


@server.tool()
def configure_schedule(name: Text, cron: Text, timezone: Text, message: Text,
                       workflow: str = "", revision: str = "", agent_id: str = "",
                       enabled: bool = False, schedule_id: str = "",
                       allow_tools: bool = False, required_mcp_tools: list[Text] | None = None,
                       async_execution: bool | None = None) -> dict:
    """新建或更新定时任务。使用五段 Cron 和 IANA 时区。指定 Agent ID，或指定工作流及可选版本。
    默认暂停。工作流在保存时绑定入口 Agent 和版本。required_mcp_tools 指定每轮必须成功的工具。
    async_execution=true 使用持久队列，支持等待回调；更新时省略此字段保留已有设置。
    """
    from uuid import UUID

    if bool(workflow) == bool(agent_id) or (revision and not workflow):
        raise ValueError("请指定一个工作流或 Agent ID")
    sid = str(UUID(schedule_id)) if schedule_id else ""
    with connect() as c:
        agent_ids = []
        if workflow:
            with wf.ledger(workflow) as (data, _):
                revision = revision or data["active"]
                v = version(data, revision)
                verify(c, v)
                agent_id = v["ids"][v["spec"]["entry"]]
                agent_ids = list(v["ids"].values())
                known = {t for n in v["spec"]["nodes"] for binding in n["bindings"] for t in binding["tools"]}
                if set(required_mcp_tools or []) - known:
                    raise ValueError("指定的验收工具未绑定到该版本")
        else:
            agent_id = str(UUID(agent_id))
            # Check explicitly configured downstream Agents as well as the entry.
            visited = set()
            pending = [agent_id]
            while pending:
                aid = pending.pop()
                if aid in visited:
                    continue
                visited.add(aid)
                config = request(c, f"agents/{aid}")["config"]
                pending.extend(str(UUID(peer["id"])) for peer in config.get("callable_agents") or [])
            agent_ids = list(visited)
        if enabled and not allow_tools and any(
            any(b["enabled"] for b in request(c, f"mcp/agents/{aid}/bindings") or [])
            for aid in agent_ids
        ):
            raise ValueError("链路绑定了 MCP 工具。核对定时运行的授权后传 allow_tools=true。")
        payload = {"name": name, "cron": cron, "timezone": timezone, "message": message,
                   "agent_id": agent_id, "workflow": workflow, "revision": revision, "enabled": enabled,
                   "required_tools": list(dict.fromkeys(required_mcp_tools or []))}
        if async_execution is not None:
            payload["async"] = async_execution
        elif sid:
            previous = next((row for row in request(c, "schedules") or [] if row["id"] == sid), None)
            if previous is not None:
                payload["async"] = bool(previous.get("async", False))
        if sid:
            return write_schedule(c, "PUT", f"schedules/{sid}", payload)
        return write_schedule(c, "POST", "schedules", payload)


@server.tool()
def pause_schedule(schedule_id: str) -> dict:
    """暂停未来的定时触发。已经发出的任务会继续运行。重新启用通过 configure_schedule 更新。"""
    from uuid import UUID

    with connect() as c:
        return write_schedule(c, "PATCH", f"schedules/{UUID(schedule_id)}", {"enabled": False})


def serve_http():
    import hmac
    import uvicorn
    from starlette.responses import PlainTextResponse
    secret = os.getenv("HY_HAND_BUILDER_TOKEN", "")
    if not re.fullmatch("[A-Za-z0-9_-]{43,128}", secret):
        raise SystemExit("请先设置独立的随机 HY_HAND_BUILDER_TOKEN (43-128 位 base64url)")
    app = server.streamable_http_app()

    async def protected(scope, receive, send):
        if scope["type"] == "http":
            headers = dict(scope["headers"])
            if b"origin" in headers or not hmac.compare_digest(
                    headers.get(b"authorization", b""), b"Bearer " + secret.encode()):
                return await PlainTextResponse("Unauthorized", status_code=401)(scope, receive, send)
        await app(scope, receive, send)

    uvicorn.run(protected, host="127.0.0.1", port=8765, access_log=False)


def serve_remote():
    import hashlib
    import uvicorn
    from starlette.responses import PlainTextResponse

    base = gateway_url()
    if not base.startswith("https://"):
        raise SystemExit("远程 MCP 需要配置 HTTPS 平台地址")
    server.settings.transport_security.allowed_hosts = [urlsplit(base).netloc]
    app = server.streamable_http_app()

    async def protected(scope, receive, send):
        if scope["type"] != "http":
            return await app(scope, receive, send)
        headers = dict(scope["headers"])
        auth = headers.get(b"authorization", b"")
        if b"origin" in headers or not re.fullmatch(rb"Bearer hy_skill_[A-Za-z0-9_-]{43}", auth):
            return await PlainTextResponse("Unauthorized", 401)(scope, receive, send)
        token = auth[7:].decode("ascii")
        async with httpx.AsyncClient(timeout=10, trust_env=False) as client:
            try:
                response = await client.get(base + "/api/agents", headers={"Authorization": auth.decode("ascii")})
            except httpx.RequestError:
                return await PlainTextResponse("Platform unavailable", 503)(scope, receive, send)
        if response.status_code != 200:
            status = 401 if response.status_code in (401, 403) else 503
            return await PlainTextResponse("Authorization failed", status)(scope, receive, send)
        current = request_token.set(token)
        state = wf.state_root.set(wf.ROOT / hashlib.sha256(auth).hexdigest())
        try:
            await app(scope, receive, send)
        finally:
            wf.state_root.reset(state)
            request_token.reset(current)

    uvicorn.run(protected, host="0.0.0.0", port=8765, access_log=False, proxy_headers=False)


if __name__ == "__main__":
    import argparse
    parser = argparse.ArgumentParser()
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--http", action="store_true")
    modes.add_argument("--remote", action="store_true")
    args = parser.parse_args()
    if args.remote:
        serve_remote()
    elif args.http:
        serve_http()
    else:
        server.run(transport="stdio")
