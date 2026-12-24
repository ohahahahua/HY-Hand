"""Prepare evidence snapshots and analyze women's jeans through read-only MCP tools."""

import csv
import json
import os
import re
from collections import OrderedDict
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Lock
from urllib.parse import urlsplit
from uuid import uuid4

from amazon_listing import collect_listing, fetch_status, robots_policy

ASIN = re.compile(r"[A-Z0-9]{10}")
LISTINGS = json.loads(Path(__file__).with_name("listings.json").read_text(encoding="utf-8"))
REVIEWS_PATH = Path(os.getenv("HY_JEANS_REVIEWS", "/data/reviews.csv"))
MAX_REVIEWS_PER_ASIN = 50
MAX_BODY = 64 * 1024
SNAPSHOTS = OrderedDict()
SNAPSHOT_LOCK = Lock()

FIELDS = ("variant", "rise", "leg", "inseam_in", "stretch", "fabric", "size_guidance", "features",
          "aggregate_rating", "offer")
TOPICS = {
    "裤长": r"\b(?:too long|way too long|too short|drag(?:s|ged|ging)? (?:on|the)|inseam)\b",
    "腰臀尺码": r"\b(?:runs? (?:small|large|big)|too (?:tight|loose|big|small)|waist gap|gap(?:s|ing)? at the waist)\b",
    "弹性与手感": r"\b(?:no stretch|not stretchy|too stiff|scratchy|too thin|too thick)\b",
    "洗后变化": r"\b(?:shrank|shrunk|shrink(?:s|age)?|color (?:bled|faded)|dye transfer)\b",
    "做工": r"\b(?:zipper broke|broken zipper|button fell off|seam split|split seam|loose threads)\b",
}


def review_samples(asins):
    samples = {asin: [] for asin in asins}
    if not REVIEWS_PATH.is_file():
        return samples, "no_review_file"
    if REVIEWS_PATH.stat().st_size > 2 * 1024 * 1024:
        raise ValueError("评论 CSV 超过 2 MiB，请先筛选本次 ASIN。")
    seen = {asin: set() for asin in asins}
    with REVIEWS_PATH.open(encoding="utf-8-sig", newline="") as file:
        reader = csv.DictReader(file)
        if not {"asin", "rating", "text", "source_url"} <= set(reader.fieldnames or []):
            raise ValueError("评论 CSV 需要 asin、rating、text、source_url 列。")
        for row in reader:
            asin = (row["asin"] or "").strip().upper()
            if asin not in samples:
                continue
            rating = (row["rating"] or "").strip()
            text = (row["text"] or "").strip()
            url = (row["source_url"] or "").strip()
            parsed = urlsplit(url)
            if rating not in {"1", "2", "3", "4", "5"} or not text or parsed.scheme != "https" or not parsed.hostname:
                continue
            if int(rating) > 3:
                continue
            key = " ".join(text.casefold().split())
            if key in seen[asin]:
                continue
            seen[asin].add(key)
            if len(samples[asin]) < MAX_REVIEWS_PER_ASIN:
                samples[asin].append({"rating": int(rating), "text": text[:1000], "source_url": url,
                                      "source_line": reader.line_num})
    return samples, "local_csv"


def collect_asin_snapshot(marketplace, asins):
    if not isinstance(marketplace, str) or marketplace.upper() != LISTINGS["marketplace"]:
        raise ValueError("当前数据源支持 US。")
    if not isinstance(asins, list) or not 1 <= len(asins) <= 10:
        raise ValueError("请提供 1–10 个 ASIN。")
    if any(not isinstance(asin, str) or not ASIN.fullmatch(asin.strip().upper()) for asin in asins):
        raise ValueError("每个 ASIN 必须是 10 位字母或数字。")
    asins = list(dict.fromkeys(asin.strip().upper() for asin in asins))
    reviews, review_source = review_samples(asins)
    try:
        policy, policy_error = robots_policy(), None
    except (OSError, ValueError) as error:
        policy, policy_error = None, "robots_" + fetch_status(error)

    def product(asin):
        error_code = policy_error
        listing = None
        if policy is not None:
            try:
                listing = collect_listing(asin, policy)
            except (OSError, ValueError) as error:
                error_code = fetch_status(error)
        status = "live"
        if listing is None:
            listing = LISTINGS["products"].get(asin)
            status = "snapshot_fallback" if listing else "unavailable"
        return {
            "asin": asin, "amazon_url": f"https://www.amazon.com/dp/{asin}",
            "listing_status": status, "collection_error": error_code,
            "listing": listing,
            "missing_fields": [field for field in FIELDS if not listing or not listing.get(field)
                               if field != "inseam_in" or not (listing or {}).get("variant_chart_inseam_in")],
            "review_status": "available" if reviews[asin] else "no_evidence",
            "low_star_sample_size": len(reviews[asin]),
        }

    with ThreadPoolExecutor(max_workers=3) as pool:
        products = list(pool.map(product, asins))
    snapshot = {
        "snapshot_id": uuid4().hex, "marketplace": "US", "created_at": datetime.now(timezone.utc).isoformat(),
        "fallback_checked_on": LISTINGS["checked_on"],
        "review_source": review_source, "products": products,
    }
    with SNAPSHOT_LOCK:
        SNAPSHOTS[snapshot["snapshot_id"]] = (snapshot, reviews)
        if len(SNAPSHOTS) > 64:
            SNAPSHOTS.popitem(last=False)
    return snapshot


def get_snapshot(snapshot_id):
    if not isinstance(snapshot_id, str):
        raise ValueError("需要 snapshot_id。")
    with SNAPSHOT_LOCK:
        result = SNAPSHOTS.get(snapshot_id)
    if result is None:
        raise ValueError("找不到该快照，请重新运行 collect_asin_snapshot。")
    return result


def compare_listings(snapshot_id):
    snapshot, _ = get_snapshot(snapshot_id)
    rows = []
    for product in snapshot["products"]:
        listing = product["listing"]
        gaps = []
        if listing:
            if listing.get("inseam_in") is None and not (listing.get("size_guidance") or {}).get("has_inseam"):
                gaps.append("已采集字段未发现具体裤内长。建议核对原商品页，并考虑按尺寸标注英寸和厘米。")
            if (listing.get("size_guidance") or {}).get("type") != "measurement_chart":
                gaps.append("已采集字段未发现含腰围和臀围的尺码表。建议核对原商品页及测量方法。")
        rows.append({**product, "observable_listing_gaps": gaps})
    lengths = [row["listing"]["inseam_in"] for row in rows if row["listing"] and row["listing"]["inseam_in"] is not None]
    return {"snapshot_id": snapshot_id, "products": rows, "inseam_values_available": len(lengths),
            "observed_inseam_spread_in": max(lengths) - min(lengths) if len(lengths) > 1 else None,
            "scope_note": "裤内长差值仅比较卖点中的标注，尺码表读数单列。缺失表示当前采集未取得。"}


def analyze_reviews(snapshot_id):
    snapshot, reviews = get_snapshot(snapshot_id)
    results = []
    for product in snapshot["products"]:
        asin = product["asin"]
        sample = reviews[asin]
        matches = []
        for topic, pattern in TOPICS.items():
            evidence = [row for row in sample if re.search(pattern, row["text"], re.IGNORECASE)]
            if evidence:
                matches.append({"topic": topic, "mentions": len(evidence), "evidence": evidence[:3]})
        matches.sort(key=lambda row: -row["mentions"])
        results.append({"asin": asin, "review_status": product["review_status"], "sample_size": len(sample),
                        "topics": matches, "raw_sample": sample[:3]})
    return {"snapshot_id": snapshot_id, "review_source": snapshot["review_source"], "products": results,
            "scope_note": "仅统计导入的 1–3 星样本。主题为英文关键词匹配，可能重叠，提及不等于已证实缺陷。"}


FIT_RULES = json.loads(Path(__file__).with_name("fit_rules.json").read_text(encoding="utf-8"))


def lookup_fit_rules(topic):
    if not isinstance(topic, str) or not topic.strip():
        raise ValueError("请输入规则主题。")
    query = topic.strip()
    return {"rules": [rule for rule in FIT_RULES if query == "全部" or query in rule["topic"] or query == rule["id"]]}


TEXT = {"type": "string"}
SNAPSHOT_INPUT = {"snapshot_id": TEXT}
TOOLS = {
    "lookup_fit_rules": (lookup_fit_rules, "检索选码业务规则，主题为裤长、腰臀围、面料、报价、证据、全部或规则编号。", {"topic": TEXT}),
    "collect_asin_snapshot": (collect_asin_snapshot, "联网采集 Amazon 美国站公开商品页，合并可选本地评论 CSV。失败时如实标明，并可回退至已保存资料。",
                              {"marketplace": {"type": "string", "enum": ["US"]},
                               "asins": {"type": "array", "items": TEXT, "minItems": 1, "maxItems": 10}}),
    "compare_listings": (compare_listings, "比较同一快照中的尺码、裤长、面料与可追踪信息缺口。", SNAPSHOT_INPUT),
    "analyze_reviews": (analyze_reviews, "统计同一快照内低星样本的主题并返回原文证据。", SNAPSHOT_INPUT),
}


class Handler(BaseHTTPRequestHandler):
    def reply(self, value, status=200):
        body = json.dumps(value, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self.reply({"status": "ok"})
        else:
            self.send_error(404)

    def do_POST(self):
        if self.path != "/mcp":
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= MAX_BODY:
                raise ValueError
            request = json.loads(self.rfile.read(length))
            if not isinstance(request, dict):
                raise ValueError
        except (UnicodeError, ValueError):
            self.send_error(400)
            return
        method = request.get("method")
        response = {"jsonrpc": "2.0", "id": request.get("id")}
        if method == "notifications/initialized":
            self.send_response(202)
            self.end_headers()
            return
        if method == "initialize":
            response["result"] = {"protocolVersion": "2024-11-05", "capabilities": {"tools": {}},
                                  "serverInfo": {"name": "amazon-jeans-demo", "version": "1.0.0"}}
        elif method == "tools/list":
            response["result"] = {"tools": [
                {"name": name, "description": description,
                 "inputSchema": {"type": "object", "properties": fields, "required": list(fields),
                                 "additionalProperties": False}}
                for name, (_, description, fields) in TOOLS.items()
            ]}
        elif method == "tools/call":
            try:
                params = request.get("params")
                if not isinstance(params, dict):
                    raise ValueError("需要工具参数。")
                tool = params.get("name")
                if not isinstance(tool, str) or tool not in TOOLS:
                    raise ValueError("未知工具。")
                function, _, fields = TOOLS[tool]
                arguments = params.get("arguments")
                if not isinstance(arguments, dict) or arguments.keys() != fields.keys():
                    raise ValueError("工具参数与 schema 不匹配。")
                result, failed = function(**arguments), False
            except (ValueError, csv.Error) as error:
                result, failed = {"error": str(error)}, True
            response["result"] = {"content": [{"type": "text", "text": json.dumps(result, ensure_ascii=False)}],
                                  "isError": failed}
        else:
            response["error"] = {"code": -32601, "message": "Method not found"}
        self.reply(response)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8099), Handler).serve_forever()
