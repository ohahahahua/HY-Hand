package handlers

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/database/models"
	"github.com/hy-hand/backend/internal/mcp"
)

// MCPExternalHandler 外部 MCP 注册处理器
type MCPExternalHandler struct {
	mcpService *mcp.Service
}

// NewMCPExternalHandler 创建外部 MCP 处理器
func NewMCPExternalHandler(mcpService *mcp.Service) *MCPExternalHandler {
	return &MCPExternalHandler{mcpService: mcpService}
}

// RegisterRequest 注册请求
type RegisterRequest struct {
	URL           string `json:"url" binding:"required"`
	ExternalMCPID string `json:"external_mcp_id" binding:"required"`
	VersionToken  string `json:"version_token"`
}

// HeartbeatRequest 心跳请求
type HeartbeatRequest struct {
	VersionToken string `json:"version_token" binding:"required"`
}

// IssueID 签发外部 MCP 唯一身份 ID
// POST /api/external/mcp/issue-id
// Header: X-API-Key: <全局API Key>
func (h *MCPExternalHandler) IssueID(c *gin.Context) {
	externalMCPID := h.mcpService.IssueExternalMCPID()
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "issued",
		"data": gin.H{
			"external_mcp_id": externalMCPID,
		},
	})
}

// Register 外部 MCP 注册
// POST /api/external/mcp/register
// Header: X-API-Key: <全局API Key>
func (h *MCPExternalHandler) Register(c *gin.Context) {
	// 捕获整个注册流程中的 panic，防止未预期异常导致服务崩溃
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[MCP Register] PANIC recovered: %v", r)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    1099,
				"message": fmt.Sprintf("注册过程发生内部错误: %v", r),
			})
		}
	}()

	// 解析请求体
	bodyBytes, _ := io.ReadAll(c.Request.Body)
	log.Printf("[MCP Register] Raw request body: %s", string(bodyBytes))
	// 重新填充 body 供 ShouldBindJSON 使用
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[MCP Register] Failed to parse request: %v", err)
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    1002,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	log.Printf("[MCP Register] Parsed request: url=%s, external_mcp_id=%s, version_token=%s", req.URL, req.ExternalMCPID, req.VersionToken)

	// 基本 URL 校验
	if req.URL == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    1002,
			"message": "url 不能为空",
		})
		return
	}

	// 注册
	log.Printf("[MCP Register] Calling RegisterExternalMCP...")
	server, mcpToken, created, err := h.mcpService.RegisterExternalMCP(req.URL, req.ExternalMCPID, req.VersionToken)
	if err != nil {
		log.Printf("[MCP Register] RegisterExternalMCP failed: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{
			"code":    1003,
			"message": err.Error(),
		})
		return
	}
	log.Printf("[MCP Register] RegisterExternalMCP success: id=%s, name=%s, created=%v, tools=%d", server.ID, server.Name, created, server.ToolsCount)

	message := "already registered"
	if created {
		message = "registered"
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": message,
		"data": gin.H{
			"mcp_id":          server.ID,
			"external_mcp_id": server.ExternalMCPID,
			"mcp_token":       mcpToken,
			"name":            server.Name,
			"description":     server.Description,
			"tools_count":     server.ToolsCount,
			"created":         created,
		},
	})
}

// Heartbeat 心跳
// POST /api/external/mcp/heartbeat
// Header: Authorization: Bearer <mcp_token>
func (h *MCPExternalHandler) Heartbeat(c *gin.Context) {
	server, ok := getMCPServerFromContext(c)
	if !ok {
		return
	}

	var req HeartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    1002,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	previousVersion := server.VersionToken
	refreshed, toolsCount, err := h.mcpService.HandleHeartbeat(server, req.VersionToken)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"code":    2003,
			"message": err.Error(),
		})
		return
	}

	data := gin.H{
		"refreshed": refreshed,
	}
	message := "ok"

	if refreshed {
		message = "refreshed"
		data["tools_count"] = toolsCount
		data["previous_version"] = previousVersion
		data["current_version"] = req.VersionToken
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": message,
		"data":    data,
	})
}

// GetInfo 查看自身注册信息
// GET /api/external/mcp/info
// Header: Authorization: Bearer <mcp_token>
func (h *MCPExternalHandler) GetInfo(c *gin.Context) {
	server, ok := getMCPServerFromContext(c)
	if !ok {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"mcp_id":          server.ID,
			"external_mcp_id": server.ExternalMCPID,
			"name":            server.Name,
			"description":     server.Description,
			"url":             server.URL,
			"enabled":         server.Enabled,
			"version_token":   server.VersionToken,
			"tools_count":     server.ToolsCount,
			"last_heartbeat":  server.LastHeartbeat,
			"registered_at":   server.CreatedAt,
		},
	})
}

// Unregister 注销
// DELETE /api/external/mcp/unregister
// Header: Authorization: Bearer <mcp_token>
func (h *MCPExternalHandler) Unregister(c *gin.Context) {
	server, ok := getMCPServerFromContext(c)
	if !ok {
		return
	}

	if err := h.mcpService.UnregisterExternalMCP(server.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    1099,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "unregistered",
	})
}

// APIDocs 返回外部 MCP 注册 API 文档
// GET /api/external/mcp/docs
func (h *MCPExternalHandler) APIDocs(c *gin.Context) {
	docs := gin.H{
		"title":            "HY-Hand MCP 外部注册 API",
		"version":          "1.0",
		"protocol_version": "1.0",
		"description":      "外部 MCP Server 通过此 API 主动注册到 HY-Hand 平台。平台先签发 external_mcp_id，MCP 后续携带该稳定身份注册。注册后平台会调用 MCP URL 通过标准 MCP 协议（initialize + tools/list）拉取信息。",
		"base_url":         "/api/external/mcp",
		"authentication": gin.H{
			"register": gin.H{
				"type":        "API Key",
				"header":      "X-API-Key",
				"description": "注册时需要在请求头中携带全局 API Key",
			},
			"other_endpoints": gin.H{
				"type":        "Bearer Token",
				"header":      "Authorization",
				"format":      "Bearer <mcp_token>",
				"description": "注册成功后返回的 mcp_token，用于后续心跳、查询、注销操作",
			},
		},
		"endpoints": []gin.H{
			{
				"method":      "POST",
				"path":        "/api/external/mcp/issue-id",
				"summary":     "签发 external_mcp_id",
				"description": "由平台签发外部 MCP 的稳定身份 ID。MCP 端需持久化保存，并在后续 register 请求中携带。",
				"auth":        "X-API-Key",
				"responses": []gin.H{
					{
						"status":      200,
						"description": "签发成功",
						"example": gin.H{
							"code":    0,
							"message": "issued",
							"data": gin.H{
								"external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
							},
						},
					},
					{
						"status":      401,
						"description": "API Key 无效",
						"example":     gin.H{"code": 1001, "message": "API Key 无效"},
					},
				},
			},
			{
				"method":      "POST",
				"path":        "/api/external/mcp/register",
				"summary":     "注册 MCP Server",
				"description": "外部 MCP 提交 external_mcp_id 和 URL，HY-Hand 通过标准 MCP 协议从该 URL 拉取信息并注册。同一 external_mcp_id 重复注册为幂等操作（URL 变化时自动更新）。",
				"auth":        "X-API-Key",
				"request_body": gin.H{
					"content_type": "application/json",
					"fields": []gin.H{
						{"name": "external_mcp_id", "type": "string", "required": true, "description": "平台签发的外部 MCP 稳定身份 ID"},
						{"name": "url", "type": "string", "required": true, "description": "MCP Server 的可访问 URL（允许变更）"},
						{"name": "version_token", "type": "string", "required": false, "description": "当前版本标识，用于后续变更检测"},
					},
					"example": gin.H{
						"external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
						"url":             "https://my-mcp-server.example.com/mcp",
						"version_token":   "v1-abc123def",
					},
				},
				"responses": []gin.H{
					{
						"status":      200,
						"description": "注册成功",
						"example": gin.H{
							"code":    0,
							"message": "registered",
							"data": gin.H{
								"mcp_id":          "mcp-xxxx-xxxx",
								"external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
								"mcp_token":       "64位十六进制字符串",
								"name":            "My MCP Server",
								"description":     "A powerful tool server",
								"tools_count":     5,
								"created":         true,
							},
						},
					},
					{
						"status":      401,
						"description": "API Key 无效",
						"example":     gin.H{"code": 1001, "message": "API Key 无效"},
					},
					{
						"status":      502,
						"description": "无法连接到 MCP URL",
						"example":     gin.H{"code": 1003, "message": "无法从 MCP URL 获取信息: ..."},
					},
				},
			},
			{
				"method":      "POST",
				"path":        "/api/external/mcp/heartbeat",
				"summary":     "发送心跳",
				"description": "定期发送心跳保持在线状态。携带 version_token，若与平台存储的不同则自动重新拉取 MCP 信息。建议间隔 60 秒。",
				"auth":        "Bearer <mcp_token>",
				"request_body": gin.H{
					"content_type": "application/json",
					"fields": []gin.H{
						{"name": "version_token", "type": "string", "required": true, "description": "当前版本标识（内容变化时此值应变化）"},
					},
					"example": gin.H{
						"version_token": "v1-abc123def",
					},
				},
				"responses": []gin.H{
					{
						"status":      200,
						"description": "心跳成功（无变更）",
						"example": gin.H{
							"code":    0,
							"message": "ok",
							"data":    gin.H{"refreshed": false},
						},
					},
					{
						"status":      200,
						"description": "心跳成功（检测到变更，已重新拉取）",
						"example": gin.H{
							"code":    0,
							"message": "refreshed",
							"data": gin.H{
								"refreshed":        true,
								"tools_count":      7,
								"previous_version": "v1-abc123def",
								"current_version":  "v2-xyz789ghi",
							},
						},
					},
				},
			},
			{
				"method":      "GET",
				"path":        "/api/external/mcp/info",
				"summary":     "查看自身注册信息",
				"description": "查看当前 MCP Server 在平台中的注册状态和详细信息。",
				"auth":        "Bearer <mcp_token>",
				"responses": []gin.H{
					{
						"status":      200,
						"description": "成功",
						"example": gin.H{
							"code": 0,
							"data": gin.H{
								"mcp_id":          "mcp-xxxx-xxxx",
								"external_mcp_id": "550e8400-e29b-41d4-a716-446655440000",
								"name":            "My MCP Server",
								"description":     "A powerful tool server",
								"url":             "https://my-mcp-server.example.com/mcp",
								"enabled":         true,
								"version_token":   "v1-abc123def",
								"tools_count":     5,
								"last_heartbeat":  "2026-02-10T12:00:00Z",
								"registered_at":   "2026-02-10T10:00:00Z",
							},
						},
					},
				},
			},
			{
				"method":      "DELETE",
				"path":        "/api/external/mcp/unregister",
				"summary":     "注销 MCP Server",
				"description": "MCP Server 优雅下线时调用，会删除注册记录和所有 Agent 绑定关系。",
				"auth":        "Bearer <mcp_token>",
				"responses": []gin.H{
					{
						"status":      200,
						"description": "注销成功",
						"example":     gin.H{"code": 0, "message": "unregistered"},
					},
				},
			},
			{
				"method":      "GET",
				"path":        "/api/external/mcp/docs",
				"summary":     "查看本文档",
				"description": "返回外部 MCP 注册 API 的完整文档（即本接口），无需认证。",
				"auth":        "无",
			},
		},
		"version_token_spec": gin.H{
			"description": "version_token 由 MCP 方负责生成，HY-Hand 只做字符串比对。内容不变则 token 不变，内容变了 token 必须变。",
			"max_length":  255,
			"recommended_generation": gin.H{
				"method":  "对工具配置内容取 SHA256 hash",
				"example": "v1-a1b2c3d4e5f67890",
			},
		},
		"heartbeat_spec": gin.H{
			"recommended_interval": "60 秒",
			"timeout_threshold":    "180 秒（3 次心跳未到则标记离线）",
			"timeout_behavior":     "标记 Enabled=false，不删除记录",
			"recovery":             "重新发送心跳后自动恢复 Enabled=true",
		},
		"error_codes": []gin.H{
			{"code": 1001, "description": "API Key 无效或缺失"},
			{"code": 1002, "description": "请求参数错误"},
			{"code": 1003, "description": "无法连接到 MCP URL"},
			{"code": 1004, "description": "MCP URL 返回非标准协议响应"},
			{"code": 1005, "description": "请求过于频繁"},
			{"code": 1099, "description": "内部错误"},
			{"code": 2001, "description": "MCP Token 无效或缺失"},
			{"code": 2002, "description": "MCP 记录不存在"},
			{"code": 2003, "description": "版本变更时重新拉取失败"},
		},
		"quick_start": gin.H{
			"step_1": gin.H{
				"description": "获取 external_mcp_id（首次部署获取一次并持久化）",
				"curl": `curl -X POST {base_url}/api/external/mcp/issue-id \
  -H "X-API-Key: your-api-key"`,
			},
			"step_2": gin.H{
				"description": "注册 MCP Server",
				"curl": `curl -X POST {base_url}/api/external/mcp/register \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"external_mcp_id": "your-issued-id", "url": "https://your-mcp.com/mcp", "version_token": "v1-init"}'`,
			},
			"step_3": gin.H{
				"description": "定期发送心跳（每60秒）",
				"curl": `curl -X POST {base_url}/api/external/mcp/heartbeat \
  -H "Authorization: Bearer <mcp_token>" \
  -H "Content-Type: application/json" \
  -d '{"version_token": "v1-abc123"}'`,
			},
			"step_4": gin.H{
				"description": "查看注册信息",
				"curl": `curl {base_url}/api/external/mcp/info \
  -H "Authorization: Bearer <mcp_token>"`,
			},
			"step_5": gin.H{
				"description": "下线时注销",
				"curl": `curl -X DELETE {base_url}/api/external/mcp/unregister \
  -H "Authorization: Bearer <mcp_token>"`,
			},
		},
	}

	c.JSON(http.StatusOK, docs)
}

// getMCPServerFromContext 从 Gin Context 中获取 MCP Server（由 MCPTokenAuth 中间件注入）
func getMCPServerFromContext(c *gin.Context) (*models.MCPServer, bool) {
	serverI, exists := c.Get("mcp_server")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    2001,
			"message": "MCP Token 认证失败",
		})
		return nil, false
	}

	server, ok := serverI.(*models.MCPServer)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    1099,
			"message": "内部错误",
		})
		return nil, false
	}

	return server, true
}
