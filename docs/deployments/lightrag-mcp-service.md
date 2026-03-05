# LightRAG 知识库 MCP 服务：需求与方案

> 目标：在独立机器上部署基于 LightRAG 的 Go MCP 服务，供 HY-Hand Agent 调用  
> 文档范围：需求、方案、部署步骤，不包含具体代码实现

---

## 1. 需求概述

### 1.1 业务需求

- LLM 可自动调用工具**获取**知识点
- LLM 可**保存**对话中学到的知识点
- 可**修正**错误知识点（用户指出某条知识不对时）
- 可**删除**无效/垃圾知识点
- 支持以**文档形式**批量注入知识

### 1.2 非功能需求

- 使用 **Go** 实现 MCP 服务层
- 底层知识引擎采用 **LightRAG**，利用其双层图检索能力
- 通过 **MCP Streamable HTTP** 暴露，供 HY-Hand Agent 调用
- 部署在**独立机器**，与 HY-Hand 主服务解耦

---

## 2. 方案架构

### 2.1 整体架构

```
┌─────────────────────┐     MCP (Streamable HTTP)     ┌─────────────────────────┐     HTTP API      ┌──────────────────┐
│   HY-Hand           │  ◄────────────────────────►    │  lightrag-mcp (Go)       │  ─────────────►   │  LightRAG API     │
│   Agent + MCP Client │   POST /mcp + Session-Id      │  端口: 8080              │   localhost:9621   │  Python FastAPI  │
└─────────────────────┘                               └─────────────────────────┘                    └────────┬─────────┘
                                                                                                                │
                                                                                                                ▼
                                                                                                       ┌──────────────────┐
                                                                                                       │ 向量库 + 知识图谱  │
                                                                                                       │ 增量索引，支持更新  │
                                                                                                       └──────────────────┘
```

### 2.2 组件职责

| 组件 | 职责 |
|------|------|
| **LightRAG** | 知识存储、实体/关系抽取、双层图检索（实体 + 社区） |
| **lightrag-mcp（Go）** | 实现 MCP 协议、暴露工具、将工具调用转发给 LightRAG HTTP API |
| **HY-Hand** | Agent 执行、MCP Client 调用、工具编排 |

### 2.3 MCP 工具设计

| 工具名 | 功能 | 对应 LightRAG 能力 |
|--------|------|--------------------|
| `search_knowledge` | 按自然语言检索相关知识 | `query` API |
| `save_knowledge` | 保存新知识点 | `insert` API |
| `update_knowledge` | 修正错误知识点 | 需根据 LightRAG 能力扩展或自建 |
| `delete_knowledge` | 删除无效知识点 | 需根据 LightRAG 能力扩展或自建 |

> **说明**：LightRAG 主要提供 insert + query。单条 update/delete 若原生不支持，可采用「insert 修正版 + 标记废弃」或自建辅助存储实现。

---

## 3. 部署方案

### 3.1 环境要求

| 项目 | 要求 |
|------|------|
| 目标机器 | Linux / macOS，4GB+ RAM，2 核+ CPU |
| Go | 1.21+ |
| Python | 3.10+（运行 LightRAG） |
| Docker | 可选，用于容器化 |

### 3.2 部署步骤概览

1. **部署 LightRAG API**
   - 安装 `lightrag-hku[api]`
   - 配置 LLM、Embedding、工作目录
   - 启动 `lightrag-server`（默认 9621）

2. **部署 Go MCP Server**
   - 使用 MCP-Go SDK（`mark3labs/mcp-go`）
   - 实现 Streamable HTTP 传输
   - 配置 `LIGHTRAG_BASE_URL` 指向 LightRAG API
   - 暴露 `/mcp` 端点，端口 8080

3. **HY-Hand 对接**
   - 在 MCP 管理中「从 URL 导入」
   - 输入：`http://<部署机 IP>:8080/mcp`
   - 绑定到目标 Agent

### 3.3 部署形式

| 形式 | 说明 |
|------|------|
| **直接运行** | 分别启动 LightRAG 与 Go 进程，适合开发/单机 |
| **Docker Compose** | 容器化 LightRAG + lightrag-mcp，便于迁移与扩缩容 |
| **systemd** | 生产环境用 systemd 管理两个服务 |

---

## 4. 容器化方案

### 4.1 方案概览

| 组件 | 镜像/构建 | 端口 | 说明 |
|------|-----------|------|------|
| **lightrag-api** | LightRAG 官方或自建 Dockerfile | 9621 | Python FastAPI，知识存储与检索 |
| **lightrag-mcp** | 自建 Dockerfile（多阶段构建） | 8080 | Go MCP Server，转发工具调用 |

### 4.2 目录与文件结构

```
lightrag-stack/
├── docker-compose.yml
├── .env
├── lightrag-data/          # 数据持久化目录（volume 挂载）
├── lightrag-api/
│   └── Dockerfile          # 若官方无镜像则自建
└── lightrag-mcp/
    └── Dockerfile
```

### 4.3 Docker Compose 编排

- **lightrag-api**：基于 `lightrag-hku` 或官方 Docker 镜像，暴露 9621
- **lightrag-mcp**：构建 Go 二进制，依赖 lightrag-api，暴露 8080
- **数据卷**：`lightrag-data` 挂载到 LightRAG 工作目录，持久化知识库
- **网络**：同一 bridge 网络，mcp 通过服务名 `lightrag-api:9621` 访问 API

### 4.4 环境变量（.env）

| 变量 | 用途 |
|------|------|
| `OPENAI_API_KEY` | LightRAG LLM（若用 OpenAI） |
| `LIGHTRAG_API_KEY` | LightRAG API 认证（可选） |
| `LIGHTRAG_BASE_URL` | MCP 调用 LightRAG 的地址（容器内为 `http://lightrag-api:9621`） |
| `MCP_PORT` | MCP 服务端口，默认 8080 |

### 4.5 与 HY-Hand 的对接方式

| 部署场景 | MCP URL | 说明 |
|----------|---------|------|
| **同一 docker-compose 网络** | `http://lightrag-mcp:8080/mcp` | HY-Hand 与 lightrag-stack 同属一个 compose 或共享网络 |
| **独立机器** | `http://<宿主 IP>:8080/mcp` | 需在 compose 中对外映射 8080 |
| **通过 Traefik 代理** | `http://mcp.example.com/mcp` | 将 lightrag-mcp 接入现有 Traefik，由域名访问 |

### 4.6 启动与验证

- 启动：`docker compose up -d`
- 验证 LightRAG：`curl http://localhost:9621/docs`
- 验证 MCP：`curl -X POST http://localhost:8080/mcp -H "Content-Type: application/json" -d '{"jsonrpc":"2.0","id":1,"method":"initialize",...}'`

### 4.7 LightRAG 官方 Docker（可选）

LightRAG 官方仓库提供 docker-compose 支持，可直接克隆后使用；若需与 lightrag-mcp 一起编排，可将两者合并为同一 compose 或通过外部网络互通。

---

## 5. 技术选型说明

### 5.1 为何用 LightRAG

- 双层图检索（实体 + 社区），复杂问答表现较好
- 支持增量更新，适合不断更新知识
- 文档级与小块文本均可 insert
- Token 效率高（相对 GraphRAG）

### 5.2 为何用 Go 写 MCP 层

- 与 HY-Hand 同技术栈，便于维护
- 单二进制部署，无 Python 运行时依赖
- MCP-Go 提供 Streamable HTTP，可被 HY-Hand 直接调用

### 5.3 与 Mem0 的取舍

| 维度 | LightRAG + Go MCP | Mem0 MCP |
|------|-------------------|----------|
| 检索方式 | 双层图 + 向量 | 向量为主，图可选 |
| 单条 update/delete | 需扩展或自建 | 原生支持 |
| 部署 | LightRAG + 自建 MCP | 单服务 |
| 定制性 | 高 | 受限于 Mem0 |

本方案优先满足**图检索 + 文档注入 + Go 统一栈**，单条 update/delete 通过扩展实现。

---

## 6. 验证清单

- [ ] LightRAG API 正常响应（健康检查或 /docs）
- [ ] Go MCP Server 启动成功，`/mcp` 可访问
- [ ] HY-Hand 从 URL 导入成功，能解析工具列表
- [ ] Agent 绑定后，可调用 `search_knowledge`、`save_knowledge`
- [ ] 跨机部署时，防火墙开放 8080，HY-Hand 能访问 MCP URL
- [ ] 容器化部署时，volume 挂载正确、lightrag-mcp 能访问 lightrag-api

---

## 7. 相关文档

- [MCP URL 导入](../features/mcp-url-import.md)
- [Agent 外部调用](../features/agent-external-call.md)
- [MCP 管理决策](../decisions/008-mcp-management.md)
