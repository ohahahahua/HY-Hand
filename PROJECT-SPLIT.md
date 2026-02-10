# HY-Hand 项目拆分指南

## 项目重命名和拆分

**原项目名**：dify-Agent  
**新项目名**：HY-Hand

## 拆分方案

### 1. 项目结构

```
HY-Hand/
├── hy-hand-backend/          # 后端项目（Go）
├── hy-hand-frontend/        # 前端项目（React/Vue/Next.js）
├── docs/                     # 共享文档
└── docker-compose.yml        # 开发环境编排
```

### 2. 拆分步骤

#### 步骤 1：创建后端项目

```bash
# 在父目录创建后端项目
cd d:\dify
mkdir hy-hand-backend
cd hy-hand-backend

# 初始化 Go 项目
go mod init github.com/hy-hand/backend

# 创建项目结构（参考 docs/project-structure.md）
```

#### 步骤 2：创建前端项目

```bash
# 在父目录创建前端项目
cd d:\dify
mkdir hy-hand-frontend
cd hy-hand-frontend

# 选择前端框架并初始化
# 方案 1: React + Vite
npm create vite@latest . -- --template react-ts

# 方案 2: Vue + Vite
npm create vite@latest . -- --template vue-ts

# 方案 3: Next.js
npx create-next-app@latest . --typescript
```

#### 步骤 3：迁移文档

```bash
# 文档保留在 docs/ 目录，作为共享文档
# 不需要迁移，直接使用
```

#### 步骤 4：更新项目名称

- 更新所有文档中的项目名称引用
- 更新 README.md
- 更新 package.json / go.mod

### 3. 项目配置

#### 后端（hy-hand-backend）

**go.mod**:
```go
module github.com/hy-hand/backend

go 1.21

require (
    github.com/a2aproject/a2a-go v0.x.x
    github.com/pontus-devoteam/agent-sdk-go v0.x.x
    // ... 其他依赖
)
```

#### 前端（hy-hand-frontend）

**package.json**:
```json
{
  "name": "@hy-hand/frontend",
  "version": "0.1.0",
  "private": true,
  // ...
}
```

### 4. 开发环境配置

**docker-compose.yml** (在 HY-Hand 根目录):
```yaml
version: '3.8'

services:
  backend:
    build: ./hy-hand-backend
    ports:
      - "8080:8080"
    environment:
      - DATABASE_URL=postgres://user:pass@postgres:5432/hyhand
      - A2A_REGISTRY_URL=http://registry:8080
    depends_on:
      - postgres
      - registry
  
  frontend:
    build: ./hy-hand-frontend
    ports:
      - "3000:3000"
    environment:
      - VITE_API_URL=http://localhost:8080
    depends_on:
      - backend
  
  registry:
    image: a2a-registry:latest
    ports:
      - "8081:8080"
  
  postgres:
    image: postgres:15
    environment:
      - POSTGRES_DB=hyhand
      - POSTGRES_USER=user
      - POSTGRES_PASSWORD=pass
    volumes:
      - postgres_data:/var/lib/postgresql/data

volumes:
  postgres_data:
```

## 下一步行动

1. ✅ 创建项目结构规划文档
2. ⏳ 创建后端项目（hy-hand-backend）
3. ⏳ 创建前端项目（hy-hand-frontend）
4. ⏳ 配置开发环境（docker-compose）
5. ⏳ 更新所有文档中的项目名称

## 注意事项

1. **文档共享**：docs/ 目录作为共享文档，两个项目都可以访问
2. **API 接口**：前后端通过 HTTP API 通信，需要定义清晰的 API 规范
3. **版本管理**：可以考虑使用 monorepo 工具（如 pnpm workspaces）或保持独立仓库
4. **CI/CD**：需要为前后端分别配置 CI/CD 流程
