"""Read-only simulated commerce and banking API for the monthly MCP services."""
import hashlib
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

from generate_dataset import AS_OF, STORES, build_records


def encode(value):
    return json.dumps(value, default=str, separators=(",", ":"), sort_keys=True).encode()


records = {name.removesuffix(".csv"): rows for name, rows in build_records()[0].items()}
snapshot = hashlib.sha256(encode(records)).hexdigest()
shops = {shop for shop, _, _ in STORES}


class MonthlyAPI(BaseHTTPRequestHandler):
    def do_GET(self):
        request = urlsplit(self.path)
        if request.path != "/v1/monthly":
            self.send_error(404)
            return
        filters = parse_qs(request.query, keep_blank_values=True)
        if any(key not in {"shop_id", "order_id", "batch_id"} or len(values) != 1 or not values[0]
               for key, values in filters.items()):
            self.send_error(400)
            return
        shop = filters.get("shop_id", [""])[0]
        order = filters.get("order_id", [""])[0]
        batch = filters.get("batch_id", [""])[0]
        if (shop and shop not in shops) or (order and batch) or ((order or batch) and not shop):
            self.send_error(400)
            return
        tables = {}
        for name, rows in records.items():
            if order and name != "orders":
                continue
            if batch and name not in {"payouts", "bank_credits"}:
                continue
            tables[name] = [
                {key: str(value) for key, value in row.items()}
                for row in rows
                if (not shop or row["shop_id"] == shop)
                and (not order or row["order_id"] == order)
                and (not batch or row.get("batch_id", row.get("reference")) == batch)
            ]
        body = encode(dict(snapshot=snapshot, as_of=AS_OF, tables=tables))
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8080), MonthlyAPI).serve_forever()
