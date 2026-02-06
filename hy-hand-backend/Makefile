.PHONY: run build test clean migrate

# 运行 API Server
run:
	go run cmd/api/main.go

# 构建
build:
	go build -o bin/hy-hand-api cmd/api/main.go

# 测试
test:
	go test -v ./...

# 清理
clean:
	rm -rf bin/

# 安装依赖
deps:
	go mod download
	go mod tidy

# 格式化代码
fmt:
	go fmt ./...

# 检查代码
lint:
	go vet ./...

# Docker 启动 PostgreSQL
docker-db:
	docker run --name hy-hand-postgres \
		-e POSTGRES_PASSWORD=postgres \
		-e POSTGRES_DB=hy_hand \
		-p 5432:5432 \
		-d postgres:15

# 停止 PostgreSQL
docker-db-stop:
	docker stop hy-hand-postgres
	docker rm hy-hand-postgres
