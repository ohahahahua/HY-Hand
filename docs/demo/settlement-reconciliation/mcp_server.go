// Read-only MCP server for the synthetic monthly settlement exercise.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

const cutoff = "2026-12-03"

type row = map[string]string
type object = map[string]any

var tables = []struct {
	name    string
	columns []string
}{
	{"orders", []string{"order_id", "shop_id", "expected_batch_id", "sale_date", "currency", "gross_minor"}},
	{"refunds", []string{"refund_id", "order_id", "shop_id", "currency", "refund_minor", "refund_date"}},
	{"settlements", []string{"settlement_id", "batch_id", "shop_id", "order_id", "settlement_date", "currency", "gross_minor", "fee_minor", "refund_minor"}},
	{"payouts", []string{"batch_id", "shop_id", "currency", "settlement_date", "expected_bank_date", "reported_payout_minor"}},
	{"bank_credits", []string{"bank_id", "reference", "shop_id", "booked_date", "currency", "amount_minor"}},
}

var feePercent = map[string]int64{"US-DEMO": 12, "EU-DEMO": 10, "UK-DEMO": 11}
var shopCurrency = map[string]string{"US-DEMO": "USD", "EU-DEMO": "EUR", "UK-DEMO": "GBP"}

type dataset struct {
	id     string
	tables map[string][]row
	counts map[string]int
}

func loadDataset(dir, shop string) (dataset, error) {
	if shop != "" && shopCurrency[shop] == "" {
		return dataset{}, errors.New("shop_id must be US-DEMO, EU-DEMO or UK-DEMO")
	}
	data := dataset{tables: make(map[string][]row), counts: make(map[string]int)}
	hash := sha256.New()
	for _, table := range tables {
		filename := table.name + ".csv"
		file, err := os.Open(filepath.Join(dir, filename))
		if err != nil {
			return dataset{}, fmt.Errorf("%s unavailable", filename)
		}
		contents, err := io.ReadAll(io.LimitReader(file, 4<<20))
		file.Close()
		if err != nil || len(contents) == 4<<20 {
			return dataset{}, fmt.Errorf("%s unreadable or too large", filename)
		}
		fmt.Fprintf(hash, "%s:%d:", filename, len(contents))
		hash.Write(contents)
		reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(contents, []byte{0xef, 0xbb, 0xbf})))
		header, err := reader.Read()
		if err != nil || !slices.Equal(header, table.columns) {
			return dataset{}, fmt.Errorf("%s header does not match the SOP", filename)
		}
		data.counts[table.name] = 0
		for line := 2; ; line++ {
			record, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return dataset{}, fmt.Errorf("%s line %d is malformed", filename, line)
			}
			r := row{}
			for i, key := range header {
				value := strings.TrimSpace(record[i])
				if value == "" {
					return dataset{}, fmt.Errorf("%s line %d %s is empty", filename, line, key)
				}
				if strings.HasSuffix(key, "_minor") {
					amount, err := strconv.ParseInt(value, 10, 64)
					if err != nil || amount < 0 || amount > 1_000_000_000_000 {
						return dataset{}, fmt.Errorf("%s line %d has invalid amount", filename, line)
					}
				}
				if strings.HasSuffix(key, "_date") {
					if _, err := time.Parse("2006-01-02", value); err != nil {
						return dataset{}, fmt.Errorf("%s line %d has invalid date", filename, line)
					}
				}
				r[key] = value
			}
			if shopCurrency[r["shop_id"]] == "" ||
				!(r["currency"] == "USD" || r["currency"] == "EUR" || r["currency"] == "GBP") {
				return dataset{}, fmt.Errorf("%s line %d has unknown shop or currency", filename, line)
			}
			if shop == "" || r["shop_id"] == shop {
				data.tables[table.name] = append(data.tables[table.name], r)
				data.counts[table.name]++
			}
		}
	}
	data.id = fmt.Sprintf("%x", hash.Sum(nil))
	return data, nil
}

func minor(r row, field string) int64 {
	value, _ := strconv.ParseInt(r[field], 10, 64)
	return value
}

func key(r row, field string) string { return r["shop_id"] + "|" + r[field] }

type exception struct {
	Code     string `json:"code"`
	Shop     string `json:"shop_id"`
	Batch    string `json:"batch_id,omitempty"`
	Evidence string `json:"evidence_key"`
	Records  string `json:"source"`
	Currency string `json:"currency"`
	Expected *int64 `json:"expected_minor,omitempty"`
	Actual   *int64 `json:"actual_minor,omitempty"`
	Delta    *int64 `json:"delta_minor,omitempty"`
}

func flag(code, shop, batch, evidence, source, currency string) exception {
	return exception{Code: code, Shop: shop, Batch: batch, Evidence: evidence, Records: source, Currency: currency}
}

func (e exception) amounts(expected, actual int64) exception {
	delta := actual - expected
	e.Expected, e.Actual, e.Delta = &expected, &actual, &delta
	return e
}

func orderChecks(data dataset) ([]exception, map[string]bool, error) {
	found := []exception{}
	blocked := map[string]bool{}
	orders, refunds, refundKeys := map[string]row{}, map[string]int64{}, map[string]string{}
	for _, r := range data.tables["orders"] {
		id := key(r, "order_id")
		if orders[id] != nil {
			return nil, nil, fmt.Errorf("duplicate order key: %s", id)
		}
		orders[id] = r
	}
	refundIDs := map[string]bool{}
	for _, r := range data.tables["refunds"] {
		id, refundID := key(r, "order_id"), key(r, "refund_id")
		if refundIDs[refundID] || orders[id] == nil || orders[id]["currency"] != r["currency"] {
			return nil, nil, fmt.Errorf("invalid refund: %s", refundID)
		}
		refundIDs[refundID] = true
		if r["refund_date"] <= cutoff {
			refunds[id] += minor(r, "refund_minor")
			if refundKeys[id] == "" {
				refundKeys[id] = r["refund_id"]
			}
		}
	}
	seenOrders, seenEntries := map[string]bool{}, map[string]row{}
	for _, r := range data.tables["settlements"] {
		if r["settlement_date"] > cutoff {
			continue
		}
		id, eid, shop, batch := key(r, "order_id"), key(r, "settlement_id"), r["shop_id"], r["batch_id"]
		ordersRow := orders[id]
		if earlier := seenEntries[eid]; earlier != nil {
			if !reflect.DeepEqual(earlier, r) {
				return nil, nil, fmt.Errorf("conflicting settlement ID: %s", eid)
			}
			found = append(found, flag("DUPLICATE_SETTLEMENT", shop, batch, r["settlement_id"], "settlements.csv", r["currency"]))
			blocked[batch] = true
			continue
		}
		seenEntries[eid] = r
		if ordersRow == nil {
			found = append(found, flag("ORPHAN_SETTLEMENT", shop, batch, r["settlement_id"], "settlements.csv", r["currency"]))
			blocked[batch] = true
			continue
		}
		if seenOrders[id] {
			return nil, nil, fmt.Errorf("multiple settlement records for order: %s", id)
		}
		seenOrders[id] = true
		currency := ordersRow["currency"]
		add := func(code string, want, got int64) {
			found = append(found, flag(code, shop, batch, r["settlement_id"], "settlements.csv|orders.csv", currency).amounts(want, got))
		}
		if currency != r["currency"] {
			found = append(found, flag("CURRENCY_MISMATCH", shop, batch, r["settlement_id"], "settlements.csv|orders.csv", currency))
			blocked[batch] = true
			continue
		}
		gross := minor(ordersRow, "gross_minor")
		fee := (gross*feePercent[shop] + 50) / 100
		if got := minor(r, "gross_minor"); got != gross {
			add("GROSS_MISMATCH", gross, got)
		}
		if got := minor(r, "fee_minor"); got != fee {
			add("FEE_MISMATCH", fee, got)
		}
		if got, want := minor(r, "refund_minor"), refunds[id]; got != want {
			if got == 0 {
				found = append(found, flag("REFUND_MISSING", shop, batch, refundKeys[id], "refunds.csv|settlements.csv", currency).amounts(want, got))
			} else {
				found = append(found, flag("REFUND_MISMATCH", shop, batch, r["settlement_id"], "refunds.csv|settlements.csv", currency).amounts(want, got))
			}
		}
	}
	for _, r := range data.tables["orders"] {
		sold, _ := time.Parse("2006-01-02", r["sale_date"])
		if !seenOrders[key(r, "order_id")] && sold.AddDate(0, 0, 2).Format(time.DateOnly) <= cutoff {
			batch := r["expected_batch_id"]
			found = append(found, flag("ORDER_UNSETTLED", r["shop_id"], batch, r["order_id"], "orders.csv|settlements.csv", r["currency"]))
			blocked[batch] = true
		}
	}
	return found, blocked, nil
}

func bankChecks(data dataset, blocked map[string]bool) ([]exception, []string, []string, error) {
	found, pending, split := []exception{}, []string{}, []string{}
	payouts, seen := map[string]row{}, map[string]row{}
	credits := map[string][]row{}
	for _, r := range data.tables["payouts"] {
		id := key(r, "batch_id")
		if payouts[id] != nil {
			return nil, nil, nil, fmt.Errorf("duplicate payout: %s", id)
		}
		payouts[id] = r
	}
	for _, r := range data.tables["bank_credits"] {
		if r["booked_date"] > cutoff {
			continue
		}
		id := key(r, "bank_id")
		shop, batch, currency := r["shop_id"], r["reference"], r["currency"]
		if earlier := seen[id]; earlier != nil {
			if !reflect.DeepEqual(earlier, r) {
				return nil, nil, nil, fmt.Errorf("conflicting bank ID: %s", id)
			}
			found = append(found, flag("DUPLICATE_BANK_CREDIT", shop, batch, r["bank_id"], "bank_credits.csv", currency))
			continue
		}
		seen[id] = r
		payout := payouts[key(r, "reference")]
		if payout == nil {
			found = append(found, flag("UNMATCHED_BANK_CREDIT", shop, "", r["bank_id"], "bank_credits.csv|payouts.csv", currency))
			continue
		}
		if payout["currency"] != currency {
			return nil, nil, nil, fmt.Errorf("bank credit currency conflicts with payout: %s", id)
		}
		credits[key(r, "reference")] = append(credits[key(r, "reference")], r)
	}
	for _, r := range data.tables["payouts"] {
		batch, shop, currency := r["batch_id"], r["shop_id"], r["currency"]
		if blocked[batch] {
			continue
		}
		if r["expected_bank_date"] > cutoff {
			pending = append(pending, batch)
			continue
		}
		lines := credits[key(r, "batch_id")]
		if len(lines) == 0 {
			found = append(found, flag("PAYOUT_OVERDUE", shop, batch, batch, "payouts.csv|bank_credits.csv", currency))
			continue
		}
		var amount int64
		for _, line := range lines {
			amount += minor(line, "amount_minor")
		}
		want := minor(r, "reported_payout_minor")
		if amount != want {
			code := "PAYOUT_SHORT"
			if amount > want {
				code = "PAYOUT_OVER"
			}
			found = append(found, flag(code, shop, batch, lines[0]["bank_id"], "payouts.csv|bank_credits.csv", currency).amounts(want, amount))
		} else if len(lines) > 1 {
			split = append(split, batch)
		}
	}
	return found, pending, split, nil
}

var tools = map[string]string{
	"validate_batch_exports":         "校验五张结算演示导出表，返回数据快照、行数和截止日。",
	"reconcile_order_export":         "批量核对订单、退款和平台结算，返回订单异常及隔离批次。",
	"reconcile_bank_export":          "批量核对批次与银行入账，逐笔去重后返回银行异常、未到期及已匹配拆分打款。",
	"assemble_reconciliation_report": "按统一数据快照复算各支路，返回全量结构化异常和可回查证据。",
}

func callTool(dir, name, shop string) (object, error) {
	if _, ok := tools[name]; !ok {
		return nil, errors.New("unknown tool")
	}
	data, err := loadDataset(dir, shop)
	if err != nil {
		return nil, err
	}
	result := object{"snapshot": data.id, "as_of": cutoff, "shop_id": shop, "rows": data.counts}
	if name == "validate_batch_exports" {
		result["status"] = "DATA_READY"
		return result, nil
	}
	orderFlags, blocked, err := orderChecks(data)
	if err != nil {
		return nil, err
	}
	blockedIDs := make([]string, 0, len(blocked))
	for batch := range blocked {
		blockedIDs = append(blockedIDs, batch)
	}
	slices.Sort(blockedIDs)
	result["blocked_batches"] = blockedIDs
	result["blocked_count"] = len(blockedIDs)
	if name == "reconcile_order_export" {
		result["exceptions"], result["exception_count"] = orderFlags, len(orderFlags)
		return result, nil
	}
	bankFlags, pending, split, err := bankChecks(data, blocked)
	if err != nil {
		return nil, err
	}
	slices.Sort(pending)
	slices.Sort(split)
	result["not_yet_due_batches"], result["matched_split_batches"] = pending, split
	result["pending_count"], result["split_match_count"] = len(pending), len(split)
	if name == "reconcile_bank_export" {
		result["exceptions"], result["exception_count"] = bankFlags, len(bankFlags)
		return result, nil
	}
	all := append(orderFlags, bankFlags...)
	result["exceptions"], result["exception_count"] = all, len(all)
	return result, nil
}

func lookupOrder(dir, shop, order string) (object, error) {
	if shop == "" || order == "" {
		return nil, errors.New("shop_id and order_id are required")
	}
	data, err := loadDataset(dir, shop)
	if err != nil {
		return nil, err
	}
	result := object{"status": "NOT_FOUND", "source": "orders.csv", "shop_id": shop,
		"order_id": order, "snapshot": data.id}
	for _, record := range data.tables["orders"] {
		if record["order_id"] != order {
			continue
		}
		if result["status"] == "FOUND" {
			return nil, errors.New("duplicate order ID for shop")
		}
		result["status"] = "FOUND"
		result["record"] = record
	}
	return result, nil
}

func lookupPayout(dir, shop, batch string) (object, error) {
	if shop == "" || batch == "" {
		return nil, errors.New("shop_id and batch_id are required")
	}
	data, err := loadDataset(dir, shop)
	if err != nil {
		return nil, err
	}
	result := object{"status": "NOT_FOUND", "shop_id": shop, "batch_id": batch,
		"snapshot": data.id, "as_of": cutoff}
	var payout row
	for _, record := range data.tables["payouts"] {
		if record["batch_id"] == batch {
			if payout != nil {
				return nil, errors.New("duplicate payout ID for shop")
			}
			payout = record
		}
	}
	if payout == nil {
		return result, nil
	}
	var observed int64
	credits := []row{}
	seen := map[string]row{}
	for _, record := range data.tables["bank_credits"] {
		if record["reference"] != batch || record["booked_date"] > cutoff || record["currency"] != payout["currency"] {
			continue
		}
		if prior := seen[record["bank_id"]]; prior != nil {
			if !reflect.DeepEqual(prior, record) {
				return nil, errors.New("conflicting bank credit records")
			}
			continue
		}
		seen[record["bank_id"]] = record
		credits = append(credits, record)
		observed += minor(record, "amount_minor")
	}
	expected := minor(payout, "reported_payout_minor")
	result["status"], result["currency"] = "FOUND", payout["currency"]
	result["payout"], result["credits"] = payout, credits
	result["expected_minor"], result["actual_minor"], result["delta_minor"] = expected, observed, observed-expected
	return result, nil
}

const (
	orderEvidenceTool  = "lookup_export_order"
	payoutEvidenceTool = "lookup_export_payout"
)

func handler(dir, evidenceTool string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any
			Method string
			Params struct {
				Name      string
				Arguments struct {
					ShopID  string `json:"shop_id"`
					OrderID string `json:"order_id"`
					BatchID string `json:"batch_id"`
				}
			}
		}
		if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply := object{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			reply["result"] = object{"protocolVersion": "2024-11-05", "capabilities": object{"tools": object{}},
				"serverInfo": object{"name": "hy-settlement-demo", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
			return
		case "tools/list":
			if evidenceTool != "" {
				key, description := "order_id", "按店铺和订单号查询月结导出表中的原始订单凭证。"
				if evidenceTool == payoutEvidenceTool {
					key, description = "batch_id", "按店铺和批次查询打款申报与银行原始流水，返回按币种计算的差额。"
				}
				reply["result"] = object{"tools": []object{{
					"name": evidenceTool, "description": description,
					"inputSchema": object{"type": "object", "required": []string{"shop_id", key},
						"properties": object{"shop_id": object{"type": "string"}, key: object{"type": "string"}}},
				}}}
				break
			}
			list := []object{}
			names := []string{"validate_batch_exports", "reconcile_order_export", "reconcile_bank_export", "assemble_reconciliation_report"}
			for _, name := range names {
				list = append(list, object{"name": name, "description": tools[name], "inputSchema": object{
					"type": "object", "properties": object{"shop_id": object{"type": "string", "description": "店铺 ID。空字符串表示全部店铺。"}},
				}})
			}
			reply["result"] = object{"tools": list}
		case "tools/call":
			var result object
			var err error
			switch {
			case evidenceTool == "":
				result, err = callTool(dir, req.Params.Name, req.Params.Arguments.ShopID)
			case req.Params.Name == evidenceTool && evidenceTool == orderEvidenceTool:
				result, err = lookupOrder(dir, req.Params.Arguments.ShopID, req.Params.Arguments.OrderID)
			case req.Params.Name == evidenceTool && evidenceTool == payoutEvidenceTool:
				result, err = lookupPayout(dir, req.Params.Arguments.ShopID, req.Params.Arguments.BatchID)
			default:
				err = errors.New("unknown tool")
			}
			if err != nil {
				reply["error"] = object{"code": -32603, "message": err.Error()}
				break
			}
			payload, _ := json.Marshal(result)
			log.Printf("tool=%s snapshot=%s shop=%q", req.Params.Name, result["snapshot"], req.Params.Arguments.ShopID)
			reply["result"] = object{"content": []object{{"type": "text", "text": string(payload)}}, "isError": false}
		default:
			reply["error"] = object{"code": -32601, "message": "method not found"}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply)
	}
}

func main() {
	mux := http.NewServeMux()
	var evidenceTool string
	if os.Getenv("HY_DEMO_ORDER_LOOKUP") == "1" {
		evidenceTool = orderEvidenceTool
	}
	if os.Getenv("HY_DEMO_PAYOUT_LOOKUP") == "1" {
		evidenceTool = payoutEvidenceTool
	}
	mux.Handle("/mcp", handler("/data", evidenceTool))
	server := http.Server{Addr: ":8099", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
