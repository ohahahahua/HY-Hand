"""Verify the running Docker MCP and exercise review handling with an isolated fixture."""

import csv
import json
import os
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
from urllib.request import Request, build_opener, ProxyHandler

import mcp_server

ASINS = ["B0BPHK2S3H", "B0HV4BJ9Z4", "B0H5VHTN2Z"]
URL = os.environ.get("HY_JEANS_TEST_URL", "http://127.0.0.1:8097/mcp")


def rpc(method, params=None):
    payload = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}).encode()
    request = Request(URL, data=payload, headers={"Content-Type": "application/json"})
    with build_opener(ProxyHandler({})).open(request, timeout=45) as reply:
        return json.load(reply)["result"]


def call(name, **arguments):
    result = rpc("tools/call", {"name": name, "arguments": arguments})
    assert not result["isError"], result
    return json.loads(result["content"][0]["text"])


def test_docker():
    assert rpc("initialize")["serverInfo"]["name"] == "amazon-jeans-demo"
    assert {row["name"] for row in rpc("tools/list")["tools"]} == {
        "collect_asin_snapshot", "compare_listings", "analyze_reviews", "lookup_fit_rules"}
    assert call("lookup_fit_rules", topic="腰臀围")["rules"][0]["id"] == "FIT-02"
    assert not call("lookup_fit_rules", topic="未知主题")["rules"]
    snapshot = call("collect_asin_snapshot", marketplace="US", asins=ASINS)
    snapshot_id = snapshot["snapshot_id"]
    comparison = call("compare_listings", snapshot_id=snapshot_id)
    assert all(row["listing"]["source_url"] for row in comparison["products"])
    live = [row for row in comparison["products"] if row["listing_status"] == "live"]
    assert all(row["listing"]["title"] and row["listing"]["variant"]["size"] for row in live)
    if os.environ.get("HY_JEANS_REQUIRE_LIVE") == "1":
        assert len(live) == len(ASINS), [(p["asin"], p["collection_error"]) for p in comparison["products"]]
    reviews = call("analyze_reviews", snapshot_id=snapshot_id)
    if reviews["review_source"] == "no_review_file":
        assert all(row["review_status"] == "no_evidence" for row in reviews["products"])
    invalid = rpc("tools/call", {"name": "collect_asin_snapshot",
                                 "arguments": {"marketplace": "US", "asins": ["INVALID"]}})
    assert invalid["isError"]
    expired = rpc("tools/call", {"name": "analyze_reviews", "arguments": {"snapshot_id": "missing"}})
    assert expired["isError"]
    print(f"Docker MCP PASS: {len(live)}/3 live ASINs, shared snapshot, unknown inputs handled.")


def test_reviews():
    with TemporaryDirectory() as directory:
        mcp_server.REVIEWS_PATH = Path(directory) / "reviews.csv"
        source = "https://example.invalid/test-review"
        with mcp_server.REVIEWS_PATH.open("w", newline="", encoding="utf-8") as file:
            writer = csv.writer(file)
            writer.writerow(["asin", "rating", "text", "source_url"])
            writer.writerows([
                [ASINS[0], 2, "The pants are too long. The zipper broke.", source],
                [ASINS[0], 2, "The pants are too long. The zipper broke.", source],
                [ASINS[0], 3, "Runs small at the waist.", source],
                [ASINS[0], 5, "Great length.", source],
                [ASINS[1], 1, "Too long.", ""],
            ])
        with patch.object(mcp_server, "robots_policy", side_effect=OSError("offline fixture")):
            snapshot = mcp_server.collect_asin_snapshot("US", ASINS)
            unknown = mcp_server.collect_asin_snapshot("US", ["0000000000"])
        assert all(row["listing_status"] == "snapshot_fallback" for row in snapshot["products"])
        assert unknown["products"][0]["listing_status"] == "unavailable"
        mcp_server.REVIEWS_PATH.unlink()
        results = mcp_server.analyze_reviews(snapshot["snapshot_id"])["products"]
        assert [row["sample_size"] for row in results] == [2, 0, 0]
        assert {row["topic"]: row["mentions"] for row in results[0]["topics"]} == {
            "裤长": 1, "腰臀尺码": 1, "做工": 1}
        assert all(row["evidence"][0]["source_url"] == source for row in results[0]["topics"])
        print("Review fixture PASS: duplicate and invalid rows discarded, evidence retained in snapshot.")


if __name__ == "__main__":
    test_docker()
    test_reviews()
