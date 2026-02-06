# Cursor Rules 说明

本目录包含 Cursor IDE 的 AI 开发规则文件，使用 `.mdc` 格式（Markdown with YAML frontmatter）。

## 文件结构

```
.cursor/rules/
├── README.md                      # 本文件
├── collaboration.mdc              # 基础协作准则（始终应用）
├── development-standards.mdc      # 开发标准和规范（始终应用）⭐ 新增
└── dify-workflow-generation.mdc   # Dify 工作流生成专项规则（按文件类型应用）
```

## 规则文件说明

### collaboration.mdc

**用途**：AI 开发协作者核心准则

**应用范围**：始终应用（`alwaysApply: true`）

**内容**：
- 文档-代码原子同步
- 结构化变更日志
- 精准上下文审查
- 项目结构守护
- 价值型代码注释
- 服务启动规范 ⭐ 新增
- 错误输出详细化 ⭐ 新增

### development-standards.mdc

**用途**：HY-Hand 项目开发标准和规范

**应用范围**：始终应用（`alwaysApply: true`），所有代码文件

**内容**：
- **服务启动规范**：
  - ✅ 只允许命令行直接启动（如 `go run cmd/api/main.go`）
  - ❌ 禁止使用脚本启动（如 `start.sh`）
  - ✅ Makefile 作为便捷封装（可选）
- **错误输出详细化**：
  - ✅ 强制包含错误类型、位置、上下文、堆栈
  - ✅ 支持配置控制（环境变量、命令行参数）
  - ✅ 默认输出详细信息
- 提供 Go/TypeScript/Python 实现示例

### dify-workflow-generation.mdc

**用途**：HY-Hand 项目开发规则（Dify 工作流自动生成系统）

**应用范围**：Python/TypeScript/JavaScript 文件（`globs: ["src/**/*.py", "src/**/*.ts", "src/**/*.js"]`）

**内容**：
- 多 Agent 协作架构原则
- DSL 生成规范
- A2A 协议设计原则
- Dify API 使用规范
- 开发流程和检查清单

## 使用方式

### 自动应用

- `collaboration.mdc`：所有文件自动应用
- `development-standards.mdc`：所有文件自动应用 ⭐ 新增
- `dify-workflow-generation.mdc`：编辑匹配的文件时自动应用

### 手动引用

在 Cursor 中使用 `@collaboration`、`@development-standards` 或 `@dify-workflow-generation` 手动引用规则。

## 文件格式

每个 `.mdc` 文件包含：

1. **YAML Frontmatter**：
   ```yaml
   ---
   description: 规则描述
   globs: ["文件匹配模式"]
   alwaysApply: true/false
   ---
   ```

2. **Markdown 内容**：规则的具体说明

## 添加新规则

1. 创建新的 `.mdc` 文件（使用 kebab-case 命名）
2. 添加 YAML frontmatter
3. 编写 Markdown 内容
4. 更新本 README 说明新规则

## 参考

- [Cursor Rules 文档](https://cursor.com/docs/context/rules)
- [最佳实践](https://cursor.fan/tutorial/HowTo/best-practices-for-cursor-rules/)
