# MCP Server URL 自动导入功能

## 功能概述

该功能允许用户通过提供 MCP Server 的 URL，系统自动连接并解析 Server 的元数据信息，包括：
- Server 名称
- Server 描述
- Server 版本
- 提供的工具列表
- 协议能力

用户无需手动填写这些信息，大大简化了 MCP Server 的配置流程。

## 使用方法

### 前端操作

1. 进入 **MCP 管理** 页面
2. 点击 **"从 URL 导入"** 按钮
3. 在弹出的对话框中输入 MCP Server 的 URL
   - 例如：`http://localhost:3000/mcp`
   - 例如：`https://api.example.com/mcp`
4. 点击 **"解析"** 按钮
5. 系统会自动连接到该 URL 并获取 Server 信息
6. 预览解析结果，可以修改名称和描述
7. 点击 **"导入"** 完成添加

### API 接口

**POST** `/api/mcp/servers/parse-url`

**请求体：**
```json
{
  "url": "http://localhost:3000/mcp"
}
```

**响应：**
```json
{
  "name": "Example MCP Server",
  "description": "A sample MCP server",
  "version": "1.0.0",
  "url": "http://localhost:3000/mcp",
  "type": "external",
  "tools": [
    {
      "name": "search",
      "description": "Search the web",
      "inputSchema": {
        "type": "object",
        "properties": {
          "query": {
            "type": "string"
          }
        }
      }
    }
  ],
  "config": {
    "protocol_version": "2024-11-05",
    "capabilities": {}
  }
}
```

## 技术实现

### 后端实现

1. **MCP 客户端** (`internal/mcp/client.go`)
   - 实现 MCP 协议的 `initialize` 请求
   - 实现 `tools/list` 请求获取工具列表
   - 使用 JSON-RPC 2.0 协议通信

2. **API Handler** (`internal/api/handlers/mcp_handler.go`)
   - 新增 `ParseServerFromURL` 方法
   - 调用 MCP 客户端解析 URL
   - 返回解析后的 Server 信息

3. **路由配置** (`internal/api/routes.go`)
   - 添加 `POST /api/mcp/servers/parse-url` 路由

### 前端实现

1. **UI 组件** (`src/views/mcp/MCPManagement.vue`)
   - 添加 "从 URL 导入" 按钮
   - 实现导入对话框
   - 显示解析结果预览
   - 支持编辑解析后的信息

2. **类型定义** (`src/types/index.ts`)
   - 添加 `MCPToolInfo` 接口
   - 添加 `ParsedMCPServer` 接口

## MCP 协议说明

该功能遵循 MCP (Model Context Protocol) 规范：

1. **初始化握手**
   ```json
   {
     "jsonrpc": "2.0",
     "id": 1,
     "method": "initialize",
     "params": {
       "protocolVersion": "2024-11-05",
       "capabilities": {},
       "clientInfo": {
         "name": "HY-Hand",
         "version": "1.0.0"
       }
     }
   }
   ```

2. **获取工具列表**
   ```json
   {
     "jsonrpc": "2.0",
     "id": 2,
     "method": "tools/list",
     "params": {}
   }
   ```

## 错误处理

系统会处理以下错误情况：

1. **URL 无法访问**
   - 显示：无法连接到 MCP server

2. **非 MCP 协议端点**
   - 显示：服务器返回错误响应

3. **协议版本不兼容**
   - 显示：MCP 协议版本不兼容

4. **网络超时**
   - 默认超时时间：10 秒
   - 显示：连接超时

## 安全考虑

1. **URL 验证**
   - 前端验证 URL 格式
   - 后端验证 URL 可访问性

2. **超时控制**
   - HTTP 请求设置 10 秒超时
   - 防止长时间阻塞

3. **错误信息脱敏**
   - 不暴露内部错误详情
   - 只返回用户友好的错误提示

## 未来改进

1. **支持认证**
   - 支持 API Key 认证
   - 支持 OAuth 认证

2. **批量导入**
   - 支持从配置文件批量导入
   - 支持从 MCP Registry 导入

3. **健康检查**
   - 定期检查 Server 可用性
   - 自动更新 Server 状态

4. **版本管理**
   - 支持 Server 版本升级提醒
   - 支持多版本共存
