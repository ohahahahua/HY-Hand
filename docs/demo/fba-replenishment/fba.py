"""Read-only replenishment demo with simulated inventory and incoming shipments."""
from http.server import ThreadingHTTPServer
import mcp_server

INVENTORY = {
    "DENIM-10": {"available": 40, "daily_sales": 10, "incoming": 100, "arrival_day": 8, "lead_days": 14, "safety": 20},
    "DENIM-12": {"available": 80, "daily_sales": 5, "incoming": 40, "arrival_day": 6, "lead_days": 14, "safety": 10},
}


def review_restock(sku):
    if not isinstance(sku, str) or sku not in INVENTORY:
        return {"status": "NOT_FOUND", "source": "demo_inventory"}
    row = INVENTORY[sku]
    available = row["available"]
    daily = row["daily_sales"]
    lead = row["lead_days"]
    arrival = row["arrival_day"]
    incoming = row["incoming"] if arrival <= lead else 0
    return {"sku": sku, "source": "demo_inventory", "inputs": row,
            "gap_before_arrival": max(0, daily * min(arrival, lead) - available),
            "suggested_qty": max(0, lead * daily + row["safety"] - available - incoming)}


if __name__ == "__main__":
    mcp_server.TOOLS = {"review_restock": (review_restock, "复核模拟库存与在途，输入 DENIM-10 或 DENIM-12。",
                                           {"sku": {"type": "string"}})}
    ThreadingHTTPServer(("0.0.0.0", 8099), mcp_server.Handler).serve_forever()
