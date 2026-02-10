# 变更记录：新增开发标准和规范

**日期**：2026年2月4日  
**类型**：✨ 新增规范

## 变更概述

为 HY-Hand 项目新增两条核心开发规范：
1. **服务启动规范**：只允许命令行启动，禁止脚本启动
2. **错误输出详细化**：强制输出详细异常信息

## 影响范围

### 修改文件
- `docs/base_prompt.md` - 添加第 6、7 条行动准则
- `.cursor/rules/dify-workflow-generation.mdc` - 更新必须事项
- `.cursor/rules/development-standards.mdc` - 新建规范文件（⭐）
- `.cursor/rules/README.md` - 更新规则说明

### 关联文档
- [开发标准规范](.cursor/rules/development-standards.mdc)
- [基础协作提示词](docs/base_prompt.md)

## 详细说明

### 1. 服务启动规范

**目的**：确保服务启动过程透明、可控、便于调试

**核心原则**：
- ✅ **允许**：直接使用命令行启动（`go run`, `npm run`, `python`）
- ✅ **允许**：使用 Makefile 作为便捷封装
- ✅ **允许**：使用 Docker/Docker Compose
- ❌ **禁止**：使用 Shell 脚本启动（`start.sh`, `startup.bat`）

**设计理由**：
1. 透明性：启动过程清晰可见
2. 可控性：避免脚本中的隐藏逻辑
3. 容器化友好：直接命令更适合容器化
4. 跨平台兼容性：减少平台特定问题
5. 调试便利：可直接添加调试参数

**示例对比**：

❌ **错误方式**：
```bash
#!/bin/bash
# start.sh
export DB_HOST=localhost
export DB_PORT=5432
go run cmd/api/main.go
```

✅ **正确方式**：
```bash
# 直接运行
go run cmd/api/main.go

# 或通过 Makefile
make run
```

### 2. 错误输出详细化规范

**目的**：快速定位问题，提供完整的调试信息

**强制要求**：所有错误必须包含
1. 错误类型和错误码
2. 错误发生的具体位置（文件、函数、行号）
3. 错误上下文（输入参数、当前状态）
4. 错误堆栈信息

**配置控制**：
- 环境变量：`DEBUG_MODE=true/false`
- 命令行参数：`--verbose`, `--debug`, `--quiet`
- 默认行为：输出详细信息

**示例实现（Go）**：

```go
func Connect(cfg *DatabaseConfig) error {
    db, err := sql.Open("postgres", cfg.DSN())
    if err != nil {
        // ✅ 详细错误输出
        log.Error("Failed to connect database: %v", err)
        log.Error("Connection details: host=%s, port=%s, db=%s", 
            cfg.Host, cfg.Port, cfg.DBName)
        log.Error("Stack trace: %+v", errors.WithStack(err))
        return err
    }
    return nil
}
```

**输出示例**（verbose=true）：
```
[ERROR] Failed to connect database
  Error: pq: password authentication failed for user "postgres"
  Location: internal/database/database.go:42
  Context:
    host: localhost
    port: 5432
    database: hy_hand
    user: postgres
  Stack trace:
    main.Connect
        /app/internal/database/database.go:42
    main.main
        /app/cmd/api/main.go:25
```

## 技术决策

### 为什么禁止脚本启动？

1. **隐藏逻辑问题**：脚本可能包含环境设置、条件判断、复杂逻辑
2. **跨平台兼容性**：Shell 脚本在不同系统有差异
3. **调试困难**：脚本错误难以追踪
4. **容器化不友好**：Docker 推荐直接命令
5. **维护成本高**：脚本需要额外维护和测试

### 为什么默认输出详细错误？

1. **开发效率**：快速定位问题
2. **生产调试**：生产环境也需要详细日志（可选关闭）
3. **用户体验**：清晰的错误信息减少支持成本
4. **安全性**：可通过配置在生产环境隐藏敏感信息

## 验证步骤

### 服务启动规范检查

1. 检查项目中是否有 `start.sh` 类似的启动脚本
2. 确认 Dockerfile CMD 是否直接执行命令
3. 确认 Makefile 只是命令的简单封装

### 错误输出检查

1. 运行服务并触发错误
2. 确认错误输出包含所有必需信息
3. 测试 `--verbose` 和 `--quiet` 参数
4. 测试环境变量 `DEBUG_MODE` 控制

## 后续行动

1. **代码审查**：
   - [ ] 检查现有代码是否符合规范
   - [ ] 修改不符合规范的启动方式
   - [ ] 优化错误输出

2. **文档更新**：
   - [x] 更新基础协作提示词
   - [x] 创建开发标准规范文档
   - [x] 更新 Cursor 规则说明

3. **工具支持**：
   - [ ] 添加 linter 检查启动规范
   - [ ] 添加错误输出格式检查

4. **团队培训**：
   - [ ] 通知团队新规范
   - [ ] 提供示例代码
   - [ ] 回答疑问

## 注意事项

1. **现有代码兼容**：
   - 如有现有启动脚本，可保留但标记为 deprecated
   - 逐步迁移到规范方式

2. **生产环境配置**：
   - 生产环境可通过 `DEBUG_MODE=false` 关闭详细输出
   - 但建议保留到日志文件中

3. **性能考虑**：
   - 详细错误输出对性能影响极小
   - 堆栈信息只在错误发生时生成

## 参考资料

- [12-Factor App: Admin Processes](https://12factor.net/admin-processes)
- [Go Error Handling Best Practices](https://go.dev/blog/error-handling-and-go)
- [Docker Best Practices: CMD](https://docs.docker.com/develop/develop-images/dockerfile_best-practices/#cmd)
- [Error Handling in TypeScript](https://www.typescriptlang.org/docs/handbook/2/narrowing.html#using-type-predicates)

---

**变更影响评估**：  
📊 影响范围：中等  
⚠️ 破坏性变更：无  
✅ 向后兼容：是  
🔧 需要配置变更：可选（环境变量）
