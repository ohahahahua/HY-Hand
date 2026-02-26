package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// MCPClient MCP 协议客户端（Streamable HTTP 传输）
type MCPClient struct {
	baseURL    string
	httpClient *http.Client
	sessionID  string // MCP Session ID（由服务端在 initialize 响应中返回）
}

// NewMCPClient 创建 MCP 客户端
func NewMCPClient(baseURL string) *MCPClient {
	return &MCPClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// InitializeRequest MCP 初始化请求
type InitializeRequest struct {
	ProtocolVersion string                 `json:"protocolVersion"`
	Capabilities    map[string]interface{} `json:"capabilities"`
	ClientInfo      ClientInfo             `json:"clientInfo"`
}

// ClientInfo 客户端信息
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InitializeResponse MCP 初始化响应
type InitializeResponse struct {
	ProtocolVersion string                 `json:"protocolVersion"`
	Capabilities    map[string]interface{} `json:"capabilities"`
	ServerInfo      ServerInfo             `json:"serverInfo"`
	Tools           []ToolInfo             `json:"tools,omitempty"`
}

// ServerInfo 服务器信息
type ServerInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

// ToolInfo 工具信息
type ToolInfo struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// ParsedServerInfo 解析后的服务器信息
type ParsedServerInfo struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Version     string                 `json:"version"`
	URL         string                 `json:"url"`
	Type        string                 `json:"type"`
	Tools       []ToolInfo             `json:"tools"`
	Config      map[string]interface{} `json:"config"`
}

// postJSON 发送 Streamable HTTP MCP 请求
// 按 MCP Streamable HTTP 规范设置请求头，并携带 Session ID
func (c *MCPClient) postJSON(body []byte) (*http.Response, error) {
	req, err := http.NewRequest("POST", c.baseURL, bytes.NewBuffer(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// MCP Streamable HTTP 必需的请求头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	// 如果有 Session ID，带上（initialize 之后的请求需要）
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}

	// 打印请求信息（便于排查 MCP 调用）
	log.Printf("[MCPClient] Request: %s %s", req.Method, req.URL.String())
	for k, v := range req.Header {
		log.Printf("[MCPClient]   Header: %s: %s", k, strings.Join(v, ", "))
	}
	log.Printf("[MCPClient]   Body: %s", string(body))

	return c.httpClient.Do(req)
}

// ParseServerFromURL 从 URL 解析 MCP Server 信息
func (c *MCPClient) ParseServerFromURL() (*ParsedServerInfo, error) {
	// 发送初始化请求
	initReq := InitializeRequest{
		ProtocolVersion: "2024-11-05",
		Capabilities: map[string]interface{}{
			"roots": map[string]interface{}{
				"listChanged": true,
			},
			"sampling": map[string]interface{}{},
		},
		ClientInfo: ClientInfo{
			Name:    "HY-Hand",
			Version: "1.0.0",
		},
	}

	// 构建 JSON-RPC 请求
	jsonRPCReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  initReq,
	}

	reqBody, err := json.Marshal(jsonRPCReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送 HTTP 请求（Streamable HTTP）
	log.Printf("[MCPClient] Sending initialize request to: %s", c.baseURL)
	resp, err := c.postJSON(reqBody)
	if err != nil {
		log.Printf("[MCPClient] Failed to connect: %v", err)
		return nil, fmt.Errorf("failed to connect to MCP server: %w", err)
	}
	defer resp.Body.Close()

	log.Printf("[MCPClient] Initialize response: status=%d, content-type=%s", resp.StatusCode, resp.Header.Get("Content-Type"))

	// 保存 Session ID（服务端通过响应头返回）
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.sessionID = sid
		log.Printf("[MCPClient] Session ID received: %s", sid)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("[MCPClient] Non-200 response body: %s", string(body))
		return nil, fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	// 读取完整 body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	log.Printf("[MCPClient] Initialize response body: %s", string(respBody))

	// 解析响应
	var jsonRPCResp struct {
		JSONRPC string             `json:"jsonrpc"`
		ID      int                `json:"id"`
		Result  InitializeResponse `json:"result"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(respBody, &jsonRPCResp); err != nil {
		log.Printf("[MCPClient] Failed to decode response: %v", err)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if jsonRPCResp.Error != nil {
		log.Printf("[MCPClient] MCP error: %s (code: %d)", jsonRPCResp.Error.Message, jsonRPCResp.Error.Code)
		return nil, fmt.Errorf("MCP error: %s (code: %d)", jsonRPCResp.Error.Message, jsonRPCResp.Error.Code)
	}

	log.Printf("[MCPClient] Initialize success: server=%s, version=%s", jsonRPCResp.Result.ServerInfo.Name, jsonRPCResp.Result.ServerInfo.Version)

	// 发送 initialized 通知（MCP 协议要求在 initialize 成功后发送）
	c.sendInitializedNotification()

	// 获取工具列表
	tools, err := c.listTools()
	if err != nil {
		log.Printf("[MCPClient] listTools failed (non-fatal): %v", err)
		// 工具列表获取失败不影响整体解析，只记录日志
		tools = []ToolInfo{}
	} else {
		log.Printf("[MCPClient] listTools success: %d tools", len(tools))
	}

	// 构建解析结果
	parsed := &ParsedServerInfo{
		Name:        jsonRPCResp.Result.ServerInfo.Name,
		Description: jsonRPCResp.Result.ServerInfo.Description,
		Version:     jsonRPCResp.Result.ServerInfo.Version,
		URL:         c.baseURL,
		Type:        "external",
		Tools:       tools,
		Config: map[string]interface{}{
			"protocol_version": jsonRPCResp.Result.ProtocolVersion,
			"capabilities":     jsonRPCResp.Result.Capabilities,
		},
	}

	return parsed, nil
}

// sendInitializedNotification 发送 initialized 通知
// MCP 协议要求客户端在收到 initialize 响应后发送此通知
func (c *MCPClient) sendInitializedNotification() {
	notification := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}

	body, err := json.Marshal(notification)
	if err != nil {
		log.Printf("[MCPClient] Failed to marshal initialized notification: %v", err)
		return
	}

	resp, err := c.postJSON(body)
	if err != nil {
		log.Printf("[MCPClient] Failed to send initialized notification: %v", err)
		return
	}
	defer resp.Body.Close()

	// 通知不需要响应体，只要服务端接受即可（通常返回 200 或 202）
	log.Printf("[MCPClient] Initialized notification sent, status=%d", resp.StatusCode)
}

// ListTools 获取 MCP Server 的工具列表
// 如果尚未初始化，会自动执行 initialize 握手
func (c *MCPClient) ListTools() ([]ToolInfo, error) {
	if err := c.Initialize(); err != nil {
		return nil, fmt.Errorf("MCP initialize failed: %w", err)
	}
	return c.listTools()
}

// listTools 获取工具列表（内部使用，ParseServerFromURL 流程中调用）
func (c *MCPClient) listTools() ([]ToolInfo, error) {
	jsonRPCReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]interface{}{},
	}

	reqBody, err := json.Marshal(jsonRPCReq)
	if err != nil {
		return nil, err
	}

	resp, err := c.postJSON(reqBody)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	// 读取完整 body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var jsonRPCResp struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Result  struct {
			Tools []ToolInfo `json:"tools"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(respBody, &jsonRPCResp); err != nil {
		return nil, err
	}

	if jsonRPCResp.Error != nil {
		return nil, fmt.Errorf("MCP error: %s", jsonRPCResp.Error.Message)
	}

	return jsonRPCResp.Result.Tools, nil
}

// ParseServerFromURL 从 URL 解析 MCP Server 信息（包装函数）
func ParseServerFromURL(url string) (*ParsedServerInfo, error) {
	client := NewMCPClient(url)
	return client.ParseServerFromURL()
}

// ========== MCP 工具调用 ==========

// CallToolRequest tools/call 请求参数
type CallToolRequest struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

// CallToolResponse tools/call 响应结果
type CallToolResponse struct {
	Content []ToolResultContent `json:"content"`
	IsError bool                `json:"isError,omitempty"`
}

// ToolResultContent 工具调用结果中的内容项
type ToolResultContent struct {
	Type     string `json:"type"` // "text", "image", "resource"
	Text     string `json:"text,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"` // base64 encoded for image
}

// NewMCPClientWithTimeout 创建具有自定义超时的 MCP 客户端
// 用于工具调用等可能耗时较长的场景
func NewMCPClientWithTimeout(baseURL string, timeout time.Duration) *MCPClient {
	return &MCPClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// Initialize 确保客户端已完成 MCP 握手（initialize + initialized 通知）
// 多次调用是幂等的，如果已初始化则直接返回
func (c *MCPClient) Initialize() error {
	if c.sessionID != "" {
		return nil
	}
	_, err := c.ParseServerFromURL()
	return err
}

// CallTool 调用 MCP 工具
// 如果客户端尚未初始化，会自动执行初始化握手
func (c *MCPClient) CallTool(toolName string, arguments map[string]interface{}) (*CallToolResponse, error) {
	if err := c.Initialize(); err != nil {
		return nil, fmt.Errorf("MCP initialize failed: %w", err)
	}

	jsonRPCReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      100,
		"method":  "tools/call",
		"params": CallToolRequest{
			Name:      toolName,
			Arguments: arguments,
		},
	}

	reqBody, err := json.Marshal(jsonRPCReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal tool call request: %w", err)
	}

	log.Printf("[MCPClient] Calling tool '%s' on %s", toolName, c.baseURL)
	resp, err := c.postJSON(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to call tool '%s': %w", toolName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tool call returned status %d: %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read tool call response: %w", err)
	}
	log.Printf("[MCPClient] Tool '%s' response: %s", toolName, string(respBody))

	var jsonRPCResp struct {
		JSONRPC string           `json:"jsonrpc"`
		ID      int              `json:"id"`
		Result  CallToolResponse `json:"result"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(respBody, &jsonRPCResp); err != nil {
		return nil, fmt.Errorf("failed to decode tool call response: %w", err)
	}

	if jsonRPCResp.Error != nil {
		return nil, fmt.Errorf("MCP tool error: %s (code: %d)", jsonRPCResp.Error.Message, jsonRPCResp.Error.Code)
	}

	if jsonRPCResp.Result.IsError {
		// MCP 工具返回了业务级错误（非协议错误）
		errText := CallToolResultToString(&jsonRPCResp.Result)
		return &jsonRPCResp.Result, fmt.Errorf("tool returned error: %s", errText)
	}

	return &jsonRPCResp.Result, nil
}

// CallToolResultToString 将 CallToolResponse 转为字符串
// 提取所有 text 类型内容并拼接
func CallToolResultToString(result *CallToolResponse) string {
	if result == nil {
		return ""
	}
	var parts []string
	for _, c := range result.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	if len(parts) == 0 {
		return "(empty result)"
	}
	return strings.Join(parts, "\n")
}
