#!/bin/bash

# 健康检查脚本

BASE_URL="http://localhost:8080"

echo "检查 HY-Hand Backend 服务状态..."
echo

# 检查服务是否运行
response=$(curl -s -w "\n%{http_code}" "$BASE_URL/health")
http_code=$(echo "$response" | tail -n1)
body=$(echo "$response" | sed '$d')

if [ "$http_code" -eq 200 ]; then
    echo "✓ 服务运行正常"
    echo "响应: $body"
    exit 0
else
    echo "✗ 服务异常"
    echo "HTTP 状态码: $http_code"
    echo "响应: $body"
    exit 1
fi
