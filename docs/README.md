# HY-Hand 项目文档

## 项目概述

**项目名称**：HY-Hand  
**项目描述**：基于多 Agent 协作的智能体应用平台

## 项目结构

```
HY-Hand/
├── hy-hand-backend/          # 后端项目（Go）
├── hy-hand-frontend/        # 前端项目（React/Vue/Next.js）
└── docs/                     # 共享文档（当前目录）
```

## 文档索引

### 需求与设计

- [需求文档](./requirements.md) - 项目需求和讨论要点
- [项目结构规划](./project-structure.md) - 前后端项目结构规划
- [异步任务执行与持久化回调机制设计](./decisions/011-async-task-callback-runtime.md) - Agent 挂起、回调恢复、任务状态、回溯图及审批机制
- [异步任务与回调机制开发计划](./features/async-task-callback-development-plan.md) - 分阶段开发、代码改造位置和验收标准
- [异步任务与回调机制测试方案](./features/async-task-callback-test-plan.md) - 测试数据、详细用例、故障注入、自动化及发布门槛

### 架构决策

- [ADR 001: Agent 协作模式](./decisions/001-agent-collaboration-mode.md) - 完全自主模式
- [ADR 002: A2A 协议选择](./decisions/002-a2a-protocol-selection.md) - A2A Protocol + Handoff
- [ADR 003: Agent 注册和发现策略](./decisions/003-agent-registration-strategy.md) - 完全动态架构
- [ADR 004: Go 语言实现可行性分析](./decisions/004-go-language-implementation.md)
- [ADR 005: Go 语言 Handoff 框架选择](./decisions/005-go-handoff-frameworks.md)
- [ADR 006: 技术栈选择](./decisions/006-technology-stack-selection.md) - Go 方案 + 前端自己实现

### 概念说明

- [Handoff 模式详解](./concepts/handoff-pattern.md) - Handoff 模式的概念和实现
- [Skill 和 MCP 的关系](./concepts/skill-and-mcp-relationship.md) - Skill（A2A）和 MCP Tools 的关系和区别

### 调研文档

- [框架调研](./framework-research.md) - 多 Agent 协作框架调研
- [A2A 可视化 Agent 构建平台调研](./research/a2a-visual-agent-builder.md)
- [Agent 管理前端调研](./research/agent-management-frontend.md)（待创建）

## 技术栈

### 后端（hy-hand-backend）

- **语言**：Go 1.21+
- **A2A Protocol**：`a2aproject/a2a-go`
- **Handoff**：Agent SDK Go 或自己实现
- **Web 框架**：Gin/Echo/Fiber（待选择）
- **数据库**：PostgreSQL/MySQL（待选择）

### 前端（hy-hand-frontend）

- **框架**：React/Vue/Next.js（待选择）
- **语言**：TypeScript
- **构建工具**：Vite/Next.js

## 快速开始

### 开发环境

```bash
# 启动开发环境
docker-compose up -d

# 后端开发
cd hy-hand-backend
go run cmd/api/main.go

# 前端开发
cd hy-hand-frontend
npm run dev
```

## 相关链接

- [A2A Protocol 官方文档](https://a2a-protocol.org/)
- [Agent SDK Go](https://github.com/pontus-devoteam/agent-sdk-go)
