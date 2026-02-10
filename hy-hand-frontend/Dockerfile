# 生产环境 Dockerfile - 多阶段构建
FROM node:20-alpine AS builder

# 构建时代理（可选）
ARG HTTP_PROXY
ARG HTTPS_PROXY

# 设置 npm 镜像
RUN npm config set registry https://registry.npmmirror.com

WORKDIR /app

# 复制依赖文件并安装
COPY package*.json ./
RUN npm ci

# 复制源代码并构建
COPY . .
RUN npm run build

# 生产镜像 - 使用 nginx 提供静态文件
FROM nginx:alpine

# 复制构建产物
COPY --from=builder /app/dist /usr/share/nginx/html

# 复制 nginx 配置
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
