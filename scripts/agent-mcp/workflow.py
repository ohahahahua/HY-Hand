"""Versioned deployments over the existing HY-Hand management API."""
import hashlib
import json
import os
import re
import time
from contextlib import contextmanager
from graphlib import TopologicalSorter, CycleError
from pathlib import Path
from contextvars import ContextVar
from typing import Annotated, Literal

from filelock import FileLock
from pydantic import BaseModel, ConfigDict, Field, StringConstraints, model_validator

Key = Annotated[str, StringConstraints(pattern=r"^[a-z][a-z0-9_-]{0,47}$")]
Text = Annotated[str, StringConstraints(strip_whitespace=True, min_length=1, max_length=12000)]
Identifier = Annotated[str, StringConstraints(pattern=r"^[a-zA-Z0-9_-]{1,100}$")]


class Strict(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)


class Binding(Strict):
    server_id: Identifier
    tools: list[Text] = Field(min_length=1, max_length=64)


class Capability(Strict):
    name: Text = Field(max_length=120)
    description: Text
    tags: list[Text] = Field(default_factory=list, max_length=10)


def capability_config(capabilities):
    records = []
    names = set()
    for item in capabilities:
        record = {"name": item, "description": item} if isinstance(item, str) else item.model_dump()
        name = record["name"].casefold()
        if name in names:
            raise ValueError(f"重复的 Agent 能力：{record['name']}")
        names.add(name)
        records.append({**record, "source": "manual"})
    return records


class Node(Strict):
    key: Key
    name: Text = Field(max_length=120)
    role: Text
    instructions: Text
    inputs: Text
    outputs: Text
    on_error: Text
    model_config_id: Identifier | None = None
    capabilities: list[Text | Capability] = Field(default_factory=list)
    calls: list[Key] = Field(default_factory=list)
    bindings: list[Binding] = Field(default_factory=list)


class Case(Strict):
    node: Key | None = None
    message: Text
    contains: list[Text] = Field(min_length=1)
    delegates: list[Key] = Field(default_factory=list)
    tools: list[Text] = Field(default_factory=list)


class Passage(Strict):
    title: Text = Field(max_length=160)
    source: Text = Field(max_length=500)
    text: Text


class Workflow(Strict):
    schema_version: Literal[1]
    workflow: Key
    entry: Key
    sop: Text
    nodes: list[Node] = Field(min_length=1, max_length=20)
    cases: list[Case] = Field(min_length=1, max_length=60)
    missing: list[Text] = Field(default_factory=list)
    knowledge: list[Passage] = Field(default_factory=list, max_length=39)

    @model_validator(mode="after")
    def graph(self):
        graph = {n.key: n.calls for n in self.nodes}
        if len(graph) != len(self.nodes) or len({n.name.casefold() for n in self.nodes}) != len(graph):
            raise ValueError("节点 key 和名称必须唯一")
        if self.entry not in graph or any(k not in graph for links in graph.values() for k in links):
            raise ValueError("入口或协作对象不存在")
        try:
            order = list(TopologicalSorter(graph).static_order())
        except CycleError:
            raise ValueError("不允许循环委派") from None
        reachable = {self.entry}
        for key in reversed(order):
            if key in reachable:
                reachable.update(graph[key])
        if reachable != set(graph):
            raise ValueError("存在入口无法调用的节点")
        for n in self.nodes:
            capability_config(n.capabilities)
            names = [t for b in n.bindings for t in b.tools]
            if (len(set(names)) != len(names) or len(n.calls) != len(set(n.calls))
                    or len({b.server_id for b in n.bindings}) != len(n.bindings)):
                raise ValueError(f"{n.key} 存在重复工具、服务或调用边")
        if not any((c.node or self.entry) == self.entry for c in self.cases):
            raise ValueError("至少需要一条入口验收用例")
        if any(c.node and c.node not in graph for c in self.cases):
            raise ValueError("验收节点不存在")
        for n in self.nodes:
            cases = [c for c in self.cases if (c.node or self.entry) == n.key]
            if {k for c in cases for k in c.delegates} != set(n.calls):
                raise ValueError(f"{n.key} 的用例必须覆盖且只引用直接委派关系")
            if {t for c in cases for t in c.tools} != {t for b in n.bindings for t in b.tools}:
                raise ValueError(f"{n.key} 的用例必须覆盖且只引用本节点绑定工具")
        return self


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


ROOT = Path(os.getenv("HY_HAND_STATE", Path(os.getenv("LOCALAPPDATA", Path.home())) / "HY-Hand" / "workflows"))


state_root = ContextVar("state_root", default=ROOT)


@contextmanager
def ledger(key):
    if not re.fullmatch("[a-z][a-z0-9_-]{0,47}", key):
        raise ValueError("流程标识无效")
    root = state_root.get()
    root.mkdir(mode=0o700, parents=True, exist_ok=True)
    path = root / f"flow-{key}.json"
    with FileLock(str(path) + ".lock", timeout=3):
        data = json.loads(path.read_text("utf-8")) if path.exists() else {"active": None, "versions": {}}

        def save():
            tmp = path.with_suffix(".tmp")
            with tmp.open("w", encoding="utf-8") as f:
                json.dump(data, f, ensure_ascii=False, indent=2)
                f.flush()
                os.fsync(f.fileno())
            tmp.replace(path)
        yield data, save


def plan(spec, resources, get_tools):
    spec = spec.model_copy(deep=True)
    models = [m for m in resources["models"] if m["enabled"]]
    defaults = models if len(models) == 1 else [m for m in models if m["is_default"]]
    cache, issues = {}, list(spec.missing)
    for node in spec.nodes:
        if not node.capabilities:
            node.capabilities = [Capability(name=node.name, description="\n".join([
                node.role[:2400],
                "输入要求：" + node.inputs[:2400],
                "交付要求：" + node.outputs[:2400],
                "异常处理：" + node.on_error[:2400],
            ]))]
        if not node.model_config_id and len(defaults) == 1:
            node.model_config_id = defaults[0]["id"]
        if not any(m["id"] == node.model_config_id for m in models):
            issues.append(f"{node.key} 需要指定已启用模型")
        for b in node.bindings:
            if b.server_id not in cache:
                cache[b.server_id] = get_tools(b.server_id)
            for t in b.tools:
                if t not in cache[b.server_id]:
                    issues.append(f"{node.key} 缺少工具 {t}")
    body = spec.model_dump()
    if not body["knowledge"]:
        del body["knowledge"]
    for case in body["cases"]:
        if case["node"] is None:
            del case["node"]
    return {
        "revision": digest(body),
        "order": list(TopologicalSorter({n.key: n.calls for n in spec.nodes}).static_order()),
        "issues": issues,
        "spec": body,
        "configuration": {n.key: {
            "model_config_id": n.model_config_id,
            "a2a": n.calls,
            "mcp": [b.model_dump() for b in n.bindings],
            "capabilities": capability_config(n.capabilities),
        } for n in spec.nodes},
    }


def compile_node(n, version, nodes):
    peers = [{"id": version["ids"][k], "name": version["names"][k],
              "description": nodes[k].role, "block": True} for k in n.calls]
    prompt = "\n".join([n.role, n.instructions, "输入要求：" + n.inputs, "交付要求：" + n.outputs,
                        "异常处理：" + n.on_error] +
                       [f"委派 {key} 时使用 call_agent，agent_id={peer['id']}，职责为 {peer['description']}"
                        for key, peer in zip(n.calls, peers)])
    payload = {"name": version["names"][n.key], "description": n.role, "config": {
        "llm_config_id": n.model_config_id, "system_prompt": prompt,
        "capabilities": capability_config(n.capabilities),
        "callable_agents": peers, "auto_start_on_boot": False}}
    if version["spec"].get("knowledge"):
        payload["config"]["knowledge_revision"] = digest(version["spec"])
    return payload


def wait_online(api, aid):
    if api(f"registry/agents/{aid}", missing_ok=True):
        return
    api(f"agents/{aid}/start", {})
    for _ in range(30):
        time.sleep(.5)
        if api(f"registry/agents/{aid}", missing_ok=True):
            return
    raise ValueError(f"{aid} 未完成注册")


def stop(api, version):
    failed = []
    for aid in reversed(list(version["ids"].values())):
        try:
            api(f"agents/{aid}/stop", {})
            if api(f"registry/agents/{aid}", missing_ok=True):
                failed.append(aid)
        except Exception:
            failed.append(aid)
    return failed


def check_version(api, v):
    for key, aid in v["ids"].items():
        agent = api(f"agents/{aid}")
        bindings = api(f"mcp/agents/{aid}/bindings") or []
        policies = {b["mcp_server_id"]: b["config"]["tool_policies"] for b in bindings if b["enabled"]}
        actual = {k: agent[k] for k in ("name", "description", "config")}
        if agent["is_system"] or digest([actual, policies]) != v["fingerprints"][key]:
            raise ValueError(f"{key} 配置与已保存版本不一致，请检查手动变更")


def deploy(api, p, data, save):
    rev = p["revision"]
    if p["issues"]:
        raise ValueError("存在未解决的依赖，拒绝部署")
    spec = Workflow.model_validate(p["spec"])
    versions = data["versions"]
    if rev in versions:
        v = versions[rev]
        if v["state"] not in ("ready", "active", "retired"):
            raise ValueError("该版本曾中断，请先检查版本记录并清理或修订方案")
        check_version(api, v)
        return v
    nodes = {n.key: n for n in spec.nodes}
    if spec.knowledge:
        sections = [{"title": "业务 SOP", "source": spec.workflow + "/SOP", "text": spec.sop}]
        sections.extend(entry.model_dump() for entry in spec.knowledge)
        api("builder/knowledge", {"revision": rev, "workflow": spec.workflow, "sections": sections})
    names = {k: f"{n.name} [{spec.workflow}@{rev[:10]}]" for k, n in nodes.items()}
    existing = [a for a in api("agents") or [] if a["name"] in names.values()]
    if existing:
        by_name = {a["name"]: a["id"] for a in existing}
        if len(existing) != len(names) or set(by_name) != set(names.values()):
            raise ValueError("平台同名版本不完整或重名，无法复用")
        recovered = {"state": "ready", "spec": p["spec"], "names": names,
                     "ids": {key: by_name[name] for key, name in names.items()},
                     "fingerprints": {}, "created": int(time.time()), "runs": {}}
        for key, node in nodes.items():
            policies = {b.server_id: {"llm_tools": b.tools, "render_tools": b.tools} for b in node.bindings}
            recovered["fingerprints"][key] = digest([compile_node(node, recovered, nodes), policies])
        check_version(api, recovered)
        versions[rev] = recovered
        save()
        return recovered
    v = versions[rev] = {"state": "building", "spec": p["spec"], "names": names,
                         "ids": {}, "fingerprints": {}, "created": int(time.time()), "runs": {}}
    save()
    try:
        for key in p["order"]:
            node = nodes[key]
            payload = compile_node(node, v, nodes)
            aid = api("agents", payload)["id"]
            v["ids"][key] = aid
            save()
            policies = {}
            for index, b in enumerate(node.bindings):
                policy = {"llm_tools": b.tools, "render_tools": b.tools}
                policies[b.server_id] = policy
                api("mcp/bindings", {"agent_id": aid, "mcp_server_id": b.server_id,
                    "priority": index, "enabled": True, "config": {"tool_policies": policy}})
            v["fingerprints"][key] = digest([payload, policies])
            save()
        check_version(api, v)
        v["state"] = "ready"
    except Exception:
        v["state"] = "incomplete"
        raise
    finally:
        save()
    return v
