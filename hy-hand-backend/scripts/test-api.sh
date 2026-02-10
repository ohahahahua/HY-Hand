#!/bin/bash

# API 测试脚本
# 用于测试所有 API 端点

BASE_URL="http://localhost:8080"
API_URL="$BASE_URL/api"

# 颜色输出
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 测试计数器
TOTAL=0
PASSED=0
FAILED=0

# 测试函数
test_endpoint() {
    local method=$1
    local endpoint=$2
    local expected_code=$3
    local data=$4
    local description=$5
    
    TOTAL=$((TOTAL + 1))
    
    echo -e "${YELLOW}测试 [$TOTAL]:${NC} $description"
    echo -e "  ${method} ${endpoint}"
    
    if [ -z "$data" ]; then
        response=$(curl -s -w "\n%{http_code}" -X "$method" "$endpoint")
    else
        response=$(curl -s -w "\n%{http_code}" -X "$method" \
            -H "Content-Type: application/json" \
            -d "$data" \
            "$endpoint")
    fi
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | sed '$d')
    
    if [ "$http_code" -eq "$expected_code" ]; then
        echo -e "  ${GREEN}✓ PASSED${NC} (HTTP $http_code)"
        PASSED=$((PASSED + 1))
    else
        echo -e "  ${RED}✗ FAILED${NC} (Expected: $expected_code, Got: $http_code)"
        echo "  Response: $body"
        FAILED=$((FAILED + 1))
    fi
    echo
}

echo "============================================"
echo "  HY-Hand Backend API 测试"
echo "  Base URL: $BASE_URL"
echo "============================================"
echo

# 1. 系统端点测试
echo -e "${YELLOW}▶ 系统端点${NC}"
test_endpoint "GET" "$BASE_URL/health" 200 "" "健康检查"
test_endpoint "GET" "$BASE_URL/info" 200 "" "系统信息"

# 2. LLM 配置测试
echo -e "${YELLOW}▶ LLM 配置端点${NC}"
test_endpoint "GET" "$API_URL/llm/providers" 200 "" "获取 LLM 提供商列表"
test_endpoint "GET" "$API_URL/llm/configs" 200 "" "获取 LLM 配置列表"

# 创建 LLM 配置
llm_config='{
  "name": "Test OpenAI",
  "provider": "openai",
  "model": "gpt-3.5-turbo",
  "api_key": "test-key",
  "is_default": false
}'
test_endpoint "POST" "$API_URL/llm/configs" 200 "$llm_config" "创建 LLM 配置"

# 3. Agent 测试
echo -e "${YELLOW}▶ Agent 端点${NC}"
test_endpoint "GET" "$API_URL/agents" 200 "" "获取 Agent 列表"

# 创建 Agent
agent_data='{
  "name": "Test Agent",
  "type": "test",
  "description": "测试 Agent"
}'
test_endpoint "POST" "$API_URL/agents" 200 "$agent_data" "创建 Agent"

# 4. Registry 测试
echo -e "${YELLOW}▶ Registry 端点${NC}"
test_endpoint "GET" "$API_URL/registry/agents" 200 "" "获取已注册 Agent 列表"
test_endpoint "GET" "$API_URL/registry/stats" 200 "" "获取 Registry 统计"

# 5. MCP 测试
echo -e "${YELLOW}▶ MCP 端点${NC}"
test_endpoint "GET" "$API_URL/mcp/servers" 200 "" "获取 MCP Server 列表"

# 6. 监控测试
echo -e "${YELLOW}▶ 监控端点${NC}"
test_endpoint "GET" "$API_URL/monitoring/tasks" 200 "" "获取任务列表"

# 测试结果汇总
echo "============================================"
echo "  测试结果汇总"
echo "============================================"
echo -e "总计: $TOTAL"
echo -e "${GREEN}通过: $PASSED${NC}"
echo -e "${RED}失败: $FAILED${NC}"
echo
if [ $FAILED -eq 0 ]; then
    echo -e "${GREEN}✓ 所有测试通过！${NC}"
    exit 0
else
    echo -e "${RED}✗ 有测试失败！${NC}"
    exit 1
fi
