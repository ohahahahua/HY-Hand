# 生产环境 Dockerfile - 多阶段构建
FROM golang:1.25-alpine AS builder

# 构建时代理（可选，通过 --build-arg 传入）
ARG HTTP_PROXY
ARG HTTPS_PROXY
ENV HTTP_PROXY=${HTTP_PROXY}
ENV HTTPS_PROXY=${HTTPS_PROXY}

# 安装依赖
RUN apk add --no-cache git

# 设置 Go 代理（解决国内网络问题）
ENV GOPROXY=https://goproxy.cn,https://goproxy.io,direct

WORKDIR /app

# 复制 go mod 文件
COPY go.mod go.sum ./

# 下载依赖
RUN go mod download

# 复制源代码
COPY . .

# 构建
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o hy-hand-api cmd/api/main.go

# 运行阶段（最小化镜像）
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

# 从构建阶段复制二进制文件
COPY --from=builder /app/hy-hand-api .
COPY --from=builder /app/.env.example .env

EXPOSE 8080

CMD ["./hy-hand-api"]
