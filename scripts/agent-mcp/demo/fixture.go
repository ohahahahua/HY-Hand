// Read-only CSV ledger MCP. Run on the private Docker network without published ports.
package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

type obj = map[string]any

var amountPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,2})?$`)

func lookupAmount(orderID string, column int) (string, error) {
	file, err := os.Open("/ledger/orders.csv")
	if err != nil {
		return "", err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = 3
	header, err := reader.Read()
	if err != nil || strings.Join(header, ",") != "order_id,due_cny,received_cny" {
		return "", errors.New("invalid CSV ledger header")
	}
	var amount string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if record[0] != orderID {
			continue
		}
		if amount != "" || !amountPattern.MatchString(record[column]) {
			return "", errors.New("duplicate order or invalid amount")
		}
		amount = record[column]
	}
	if amount == "" {
		return "NOT_FOUND", nil
	}
	return amount, nil
}

func serve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     any
		Method string
		Params struct {
			Name      string
			Arguments struct {
				Order string `json:"order_id"`
			}
		}
	}
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req) != nil {
		w.WriteHeader(400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	reply := obj{"jsonrpc": "2.0", "id": req.ID}
	switch req.Method {
	case "initialize":
		reply["result"] = obj{"protocolVersion": "2024-11-05", "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "hy-ledger", "version": "2"}}
	case "notifications/initialized":
		w.WriteHeader(202)
		return
	case "tools/list":
		tools := []obj{}
		for name, desc := range map[string]string{"order_due": "查询订单应收金额，单位元", "payment_received": "查询订单实收金额，单位元"} {
			tools = append(tools, obj{"name": name, "description": desc, "inputSchema": obj{"type": "object", "properties": obj{"order_id": obj{"type": "string", "description": "订单号"}}, "required": []string{"order_id"}}})
		}
		reply["result"] = obj{"tools": tools}
	case "tools/call":
		id, name := strings.TrimSpace(req.Params.Arguments.Order), req.Params.Name
		column, ok := map[string]int{"order_due": 1, "payment_received": 2}[name]
		if !ok {
			reply["error"] = obj{"code": -32602, "message": "unknown tool"}
			break
		}
		if id == "" {
			reply["error"] = obj{"code": -32602, "message": "order_id is required"}
			break
		}
		value, err := lookupAmount(id, column)
		if err != nil {
			log.Printf("ledger read failed: %v", err)
			reply["error"] = obj{"code": -32603, "message": "ledger unavailable or invalid"}
			break
		}
		text := id + " " + name + "=" + value
		log.Printf("%q", text)
		reply["result"] = obj{"content": []obj{{"type": "text", "text": text}}, "isError": false}
	default:
		reply["error"] = obj{"code": -32601, "message": "method not found"}
	}
	json.NewEncoder(w).Encode(reply)
}
func main() {
	http.HandleFunc("/mcp", serve)
	server := http.Server{Addr: ":8099", ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
