# 2026-03-03 Registry 心跳超时调整

## 变更概述

将 Registry 的心跳超时从 60 秒调整为 120 秒，并支持通过环境变量 `REGISTRY_HEARTBEAT_TIMEOUT` 自定义，缓解 Agent 上线后频繁被误判下线的问题。

## 影响范围

- 修改文件：`hy-hand-backend/internal/registry/service.go`

## 详细说明

### 问题

Agent 每 15 秒发送一次心跳。原先 60 秒超时意味着约 4 次心跳未到即被移除。在网络抖动、容器冷启动或负载偏高时，容易在短时间内被判定为过期并下线。

### 调整

- **默认超时**：60 秒 → 120 秒（约允许 8 次心跳缺失）
- **环境变量**：`REGISTRY_HEARTBEAT_TIMEOUT`（单位：秒）
- **启动日志**：会输出当前配置的 `heartbeat_timeout`

## 使用方式

```bash
# 默认 120 秒
# 自定义 180 秒（3 分钟）
REGISTRY_HEARTBEAT_TIMEOUT=180
```

## 验证步骤

1. 重启 API 服务
2. 观察日志：`Starting Registry service (heartbeat_timeout=2m0s)`
3. 启动 Agent，观察是否仍会在短时间内被判定为下线
