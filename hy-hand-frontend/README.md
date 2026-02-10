# HY-Hand 前端

HY-Hand Agent 管理平台的前端应用。

## 技术栈

- **框架**: Vue 3 + TypeScript
- **构建工具**: Vite
- **UI 组件库**: Element Plus
- **状态管理**: Pinia
- **路由**: Vue Router
- **HTTP 客户端**: Axios
- **图表**: ECharts + vue-echarts

## 功能特性

- 🤖 **Agent 管理** - 创建、启动、停止、删除 Agent
- 📋 **Registry 监控** - 实时查看已注册的 Agent
- 🔧 **LLM 配置** - 管理 LLM 提供商配置
- 🔌 **MCP 管理** - 管理 MCP Server 和绑定
- 📊 **任务监控** - 查看任务执行、调用链、LLM 调用
- 📈 **统计分析** - Agent 统计、性能分析

## 开发

### 安装依赖

```bash
npm install
```

### 启动开发服务器

```bash
npm run dev
```

应用将在 http://localhost:3000 启动。

### 构建生产版本

```bash
npm run build
```

### 预览生产构建

```bash
npm run preview
```

## 项目结构

```
hy-hand-frontend/
├── src/
│   ├── api/              # API 请求
│   ├── assets/           # 静态资源
│   ├── components/       # 公共组件
│   ├── layouts/          # 布局组件
│   ├── router/           # 路由配置
│   ├── stores/           # Pinia 状态管理
│   ├── types/            # TypeScript 类型定义
│   ├── utils/            # 工具函数
│   ├── views/            # 页面组件
│   ├── App.vue           # 根组件
│   └── main.ts           # 入口文件
├── public/               # 公共文件
├── index.html            # HTML 模板
├── package.json          # 依赖配置
├── tsconfig.json         # TypeScript 配置
└── vite.config.ts        # Vite 配置
```

## API 代理

开发环境下，`/api` 路径会被代理到后端服务器 `http://localhost:8080`。

## 环境变量

创建 `.env.local` 文件来配置环境变量：

```env
VITE_API_BASE_URL=http://localhost:8080
```

## 浏览器支持

- Chrome >= 87
- Firefox >= 78
- Safari >= 14
- Edge >= 88
