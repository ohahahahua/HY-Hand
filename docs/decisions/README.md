# 架构决策记录 (ADR)

本目录记录项目的关键架构决策。

## 决策列表

- [ADR 001: Agent 协作模式](./001-agent-collaboration-mode.md) - 选择完全自主模式
- [ADR 002: A2A 协议选择](./002-a2a-protocol-selection.md) - 选择 A2A Protocol + AutoGen Handoff
- [ADR 003: Agent 注册和发现策略](./003-agent-registration-strategy.md) - 选择完全动态架构
- [ADR 004: Go 语言实现可行性分析](./004-go-language-implementation.md) - 分析 Go 实现的可行性
- [ADR 005: Go 语言 Handoff 框架选择](./005-go-handoff-frameworks.md) - Agent SDK Go vs AgenticGoKit
- [ADR 006: 技术栈选择](./006-technology-stack-selection.md) - 选择 Go 方案（底座）+ 前端自己实现
- [ADR 007: MCP 协议集成](./007-mcp-protocol-integration.md) - API 封装为 MCP + LLM 配置管理
- [ADR 008: MCP 管理工具和多对多绑定](./008-mcp-management.md) - MCP Server 管理和 Agent 绑定
- [ADR 009: 任务监控和可观测性](./009-task-monitoring.md) - 监控数据收集、调用链追踪、性能分析
- [ADR 010: 统一 Agent 测试与上线调用逻辑](./010-unified-agent-chat-logic.md) - 测试与上线共用核心执行函数、统一 A2A 调用、统一 Steps
- [ADR 011: 异步任务执行与持久化回调机制](./011-async-task-callback-runtime.md) - 任务队列、挂起恢复、审批及调用图状态设计（设计草案）

## ADR 格式

每个 ADR 文档包含：

1. **决策时间**：决策的日期
2. **决策背景**：为什么需要做这个决策
3. **问题**：需要解决的问题
4. **决策**：做出的决策
5. **决策理由**：为什么选择这个方案
6. **影响**：决策的影响和后果
7. **后续行动**：需要采取的行动

## 决策原则

- 每个重要决策都应该记录
- 决策应该包含理由，不仅仅是结果
- 决策可以后续修改，但需要记录修改原因
- 决策应该考虑长期影响，不仅仅是短期便利
