"""Fetch public Amazon US product pages and extract fields for the requested variant."""

import re
from html.parser import HTMLParser
from urllib.error import HTTPError
from urllib.request import Request, urlopen
from urllib.robotparser import RobotFileParser

ORIGIN = "https://www.amazon.com"
USER_AGENT = "HY-Hand-ProductDemo/1.0"
VOID = set("area base br col embed hr img input link meta param source track wbr".split())
TEXT_IDS = {
    "productTitle", "bylineInfo", "acrCustomerReviewText", "availability",
    "apex-pricetopay-accessibility-label",
    "inline-twister-expanded-dimension-text-color_name", "inline-twister-expanded-dimension-text-size_name",
}
SCOPES = {
    "voyagerLegacyFallback_productFacts", "productFactsDesktop_feature_div", "feature-bullets",
    "featurebullets_feature_div", "pqv-feature-bullets", "corePrice_feature_div", "corePriceDisplay_desktop_feature_div",
    "detailBullets_feature_div",
}


def fetch(url, max_bytes):
    request = Request(url, headers={"User-Agent": USER_AGENT, "Accept-Language": "en-US,en;q=0.9"})
    with urlopen(request, timeout=8) as response:
        if not response.url.startswith(ORIGIN + "/"):
            raise ValueError("unexpected_redirect")
        raw = response.read(max_bytes + 1)
        if len(raw) > max_bytes:
            raise ValueError("page_too_large")
        return raw.decode(response.headers.get_content_charset() or "utf-8", errors="replace")


def robots_policy():
    policy = RobotFileParser()
    policy.parse(fetch(ORIGIN + "/robots.txt", 128 * 1024).splitlines())
    return policy


class ProductPage(HTMLParser):
    def __init__(self):
        super().__init__()
        self.stack = []
        self.text = {}
        self.selected_asin = None
        self.rating = None
        self.rating_count_label = None
        self.facts = {}
        self.features = []
        self.tables = {}
        self.prices = []

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        item_id = attrs.get("id") or ""
        classes = (attrs.get("class") or "").split()
        if tag == "input" and item_id == "ASIN":
            self.selected_asin = attrs.get("value")
        if item_id == "acrPopover":
            rating = re.search(r"\b([0-5](?:\.\d+)?) out of 5", attrs.get("title") or "")
            self.rating = float(rating[1]) if rating else None
        if item_id == "acrCustomerReviewText":
            self.rating_count_label = attrs.get("aria-label")
        if tag in VOID:
            return
        parent = self.stack[-1] if self.stack else {}
        scope = item_id if item_id in SCOPES else parent.get("scope")
        table = parent.get("table")
        if tag == "table" and item_id.startswith("fit-sizechart"):
            table = item_id
            self.tables[table] = []
        row = [] if table and tag == "tr" else parent.get("row")
        fact = [] if "product-facts-detail" in classes else parent.get("fact")
        fact_column = "label" if "a-col-left" in classes else "value" if "a-col-right" in classes else None
        target = item_id if item_id in TEXT_IDS else None
        purpose = None
        if row is not None and tag in {"th", "td"}:
            purpose = "cell"
        elif fact is not None and fact_column:
            purpose = fact_column
        elif tag == "li" and scope and scope != "detailBullets_feature_div":
            if scope.startswith(("voyagerLegacyFallback_productFacts", "productFacts", "feature", "pqv-feature")):
                purpose = "feature"
        elif "a-offscreen" in classes and scope and scope.startswith("corePrice"):
            if not parent.get("reference_price"):
                purpose = "price"
        self.stack.append({
            "tag": tag, "target": target, "purpose": purpose, "chunks": [], "scope": scope, "table": table,
            "row": row, "fact": fact, "fact_root": "product-facts-detail" in classes,
            "reference_price": parent.get("reference_price") or "a-text-price" in classes,
        })

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag not in VOID:
            self.handle_endtag(tag)

    def handle_data(self, data):
        if self.stack and self.stack[-1]["tag"] not in {"script", "style"}:
            for frame in self.stack:
                if frame["target"] or frame["purpose"]:
                    frame["chunks"].append(data)

    def handle_endtag(self, tag):
        for index in range(len(self.stack) - 1, -1, -1):
            if self.stack[index]["tag"] == tag:
                while len(self.stack) > index:
                    self.close_frame(self.stack.pop())
                break

    def close_frame(self, frame):
        text = " ".join(" ".join(frame["chunks"]).split())
        purpose = frame["purpose"]
        if frame["target"] and text:
            self.text.setdefault(frame["target"], text)
        if purpose == "cell":
            frame["row"].append(text)
        if frame["tag"] == "tr" and frame["table"] and frame["row"]:
            self.tables[frame["table"]].append(frame["row"])
        if purpose in {"label", "value"}:
            frame["fact"].append(text)
        if frame["fact_root"] and len(frame["fact"]) == 2:
            label, value = frame["fact"]
            self.facts.setdefault(label, value)
        if purpose == "feature" and text and text not in self.features:
            self.features.append(text)
        if purpose == "price" and re.fullmatch(r"(?:[A-Z]{1,3})?\$\s*\d[\d,]*\.\d{2}", text):
            self.prices.append(text)


def collect_listing(asin, policy):
    url = ORIGIN + "/dp/" + asin
    if not policy.can_fetch(USER_AGENT, url):
        raise ValueError("robots_disallowed")
    parser = ProductPage()
    parser.feed(fetch(url, 8 * 1024 * 1024))
    parser.close()
    title = parser.text.get("productTitle")
    if not title:
        raise ValueError("product_page_not_available")
    if parser.selected_asin != asin:
        raise ValueError("requested_variant_not_confirmed")
    charts = [{"columns": rows[0], "rows": rows[1:30]} for rows in parser.tables.values() if len(rows) > 1]
    features = [text[:500] for text in parser.features[:10]]
    facts = {key: value for key, value in parser.facts.items() if key and value}
    description = " ".join(features)
    inseam = re.search(r"\binseam\s*(?:is\s*)?[:：]?\s*(\d+(?:\.\d+)?)\s*(?:inches?|inch|in\b|\")", description, re.I)
    if not inseam:
        inseam = re.search(r"\b(\d+(?:\.\d+)?)\s*(?:-inch|inches?)\s+inseam\b", description, re.I)
    brand = parser.text.get("bylineInfo", "")
    brand = re.sub(r"^(?:Visit the |Brand:\s*)| Store$", "", brand) or None
    measures = any(any("waist" in column.lower() for column in chart["columns"])
                   and any("hip" in column.lower() for column in chart["columns"]) for chart in charts)
    has_inseam_chart = any(any("inseam" in column.lower() for column in chart["columns"]) for chart in charts)
    size_label = parser.text.get("inline-twister-expanded-dimension-text-size_name")
    variant_inseams = set()
    for chart in charts:
        for index, column in enumerate(chart["columns"]):
            if "inseam (in)" not in column.lower():
                continue
            for row in chart["rows"]:
                if row[0].casefold() == (size_label or "").casefold() and len(row) > index:
                    if re.fullmatch(r"\d+(?:\.\d+)?", row[index]):
                        variant_inseams.add(float(row[index]))
    count = re.search(r"\d[\d,]*", parser.rating_count_label or parser.text.get("acrCustomerReviewText", ""))
    visible_price = re.match(r"(?:[A-Z]{1,3})?\$\s*\d[\d,]*\.\d{2}",
                             parser.text.get("apex-pricetopay-accessibility-label", ""))
    price = visible_price[0] if visible_price else parser.prices[0] if len(set(parser.prices)) == 1 else None
    return {
        "brand": brand, "title": title,
        "variant": {"color": parser.text.get("inline-twister-expanded-dimension-text-color_name"), "size": size_label},
        "rise": facts.get("Rise style"), "leg": facts.get("Leg style"),
        "inseam_in": float(inseam[1]) if inseam else None,
        "variant_chart_inseam_in": next(iter(variant_inseams)) if len(variant_inseams) == 1 else None,
        "stretch": facts.get("Fabric stretchability"),
        "fabric": facts.get("Fabric type"),
        "size_guidance": {"type": "measurement_chart" if measures else "size_chart",
                          "has_inseam": has_inseam_chart, "tables": charts} if charts else None,
        "features": features, "product_facts": facts,
        "aggregate_rating": {"stars": parser.rating, "count": int(count[0].replace(",", "")) if count else None},
        "offer": {"visible_price": price, "availability_text": parser.text.get("availability")},
        "source_url": url,
    }


def fetch_status(error):
    if isinstance(error, HTTPError):
        return "http_" + str(error.code)
    return str(error) if isinstance(error, ValueError) else type(error).__name__
