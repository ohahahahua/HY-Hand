# Traefik 路由架构

## 概述

HY-Hand 使用 Traefik 作为边缘路由器，实现主服务和 Agent 的统一入口管理。Agent 注册时**主动同步**路由配置到 Traefik，实现实时路由更新。

## 架构图

```
                                    ┌─────────────────────────────────────┐
                                    │            Traefik                   │
                                    │         (Edge Router)                │
                                    │                                      │
    Client Request                  │  ┌─────────────────────────────┐   │
         │                          │  │     File Provider           │   │
         ▼                          │  │  (监听配置文件变化)          │   │
    ┌─────────┐                     │  └──────────────┬──────────────┘   │
    │ :80/443 │─────────────────────┼────────────────▼                   │
    └─────────┘                     │         Route Matching             │
                                    │              │                      │
                                    └──────────────┼──────────────────────┘
                                                   │
                    ┌──────────────────────────────┼──────────────────────────────┐
                    │                              │                               │
                    ▼                              ▼                               ▼
            /api/* requests              /agents/{id}/*                    /* (default)
                    │                              │                               │
                    ▼                              ▼                               ▼
            ┌───────────────┐            ┌─────────────────┐              ┌───────────────┐
            │   API Server  │            │   Agent Server  │              │   Frontend    │
            │   (主服务)     │◄──────────│   (动态注册)     │              │   (可选)      │
            │   :8080       │  心跳/注册  │   :9001-9999    │              │   :3000       │
            └───────────────┘            └─────────────────┘              └───────────────┘
                    │
                    │  Agent 注册/注销时
                    ▼
            ┌───────────────┐
            │ agents.json   │ ←── 写入配置文件
            │ (Traefik 监听)│ ←── Traefik File Provider 实时加载
            └───────────────┘
```

## 路由规则

### 1. 主 API 服务（静态路由）

```yaml
# traefik/dynamic/static-routes.yml
http:
  routers:
    api-router:
      rule: "PathPrefix(`/api`)"
      service: api-service
```

### 2. Agent 路由（动态路由）

Agent 启动时自动注册，路由格式：`/agents/{agent_id}/*`

```json
// GET /api/traefik/config 返回示例
{
  "http": {
    "routers": {
      "agent-abc123-router": {
        "rule": "PathPrefix(`/agents/abc123`)",
        "service": "agent-abc123-service",
        "entryPoints": ["web"],
        "priority": 100
      }
    },
    "services": {
      "agent-abc123-service": {
        "loadBalancer": {
          "servers": [
            { "url": "http://localhost:9001" }
          ]
        }
      }
    }
  }
}
```

## 工作流程

### Agent 上线

```
1. Agent 启动
   └── A2A Server 启动（监听端口 9001）
       └── 向主服务 Registry 注册
           └── Registry 更新路由表
               └── 写入 agents.json 配置文件
                   └── Traefik File Provider 检测文件变化
                       └── 路由立即生效，可通过 /agents/{id}/* 访问
```

### Agent 下线

```
1. Agent 停止（正常/异常）
   └── 停止发送心跳
       └── Registry 检测心跳超时（60 秒）
           └── 从路由表移除
               └── 更新 agents.json 配置文件
                   └── Traefik 自动移除路由
```

## 配置文件

### traefik.yml（静态配置）

```yaml
api:
  dashboard: true
  insecure: true

entryPoints:
  web:
    address: ":80"

providers:
  # File Provider - 监听配置文件变化，实时更新路由
  file:
    directory: "/etc/traefik/dynamic"
    watch: true  # Agent 注册/注销时自动更新
```

### agents.json（动态生成）

Agent 注册/注销时由主服务自动生成：

```json
{
  "http": {
    "routers": {
      "agent-abc123-router": {
        "rule": "PathPrefix(`/agents/abc123`)",
        "service": "agent-abc123-service",
        "entryPoints": ["web"],
        "priority": 100
      }
    },
    "services": {
      "agent-abc123-service": {
        "loadBalancer": {
          "servers": [
            { "url": "http://host.docker.internal:9001" }
          ]
        }
      }
    }
  }
}
```

### docker-compose.yml

```yaml
traefik:
  image: traefik:v3.0
  ports:
    - "80:80"      # HTTP
    - "8090:8080"  # Dashboard
  volumes:
    - ./traefik/traefik.yml:/etc/traefik/traefik.yml
    - ./traefik/dynamic:/etc/traefik/dynamic
```

## 访问方式

| 目标 | URL | 说明 |
|------|-----|------|
| API 服务 | `http://localhost/api/*` | 通过 Traefik |
| API 服务（直连） | `http://localhost:8081/api/*` | 绕过 Traefik |
| Agent | `http://localhost/agents/{id}/*` | 通过 Traefik |
| Traefik Dashboard | `http://localhost:8090` | 管理界面 |

## 优势

1. **统一入口**：所有请求通过 80 端口
2. **动态路由**：Agent 自动注册，无需重启
3. **负载均衡**：Traefik 内置支持
4. **健康检查**：配合心跳机制
5. **可观测性**：Traefik Dashboard 提供实时监控
6. **安全性**：可轻松添加 TLS、认证等
