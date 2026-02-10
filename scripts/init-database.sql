-- HY-Hand 数据库初始化脚本
-- 在现有的 PostgreSQL 中创建表
-- 
-- 使用方法：
-- 1. 先手动创建数据库：CREATE DATABASE hy_hand;
-- 2. 连接到数据库：\c hy_hand 或在工具中选择 hy_hand 数据库
-- 3. 执行本脚本：psql -U postgres -d hy_hand -f init-database.sql
-- 
-- 注意：本脚本假设已经连接到 hy_hand 数据库

-- 创建 LLM 配置表
CREATE TABLE IF NOT EXISTS llm_configs (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    provider VARCHAR(50) NOT NULL,
    model VARCHAR(100) NOT NULL,
    api_key TEXT NOT NULL,
    base_url VARCHAR(500),
    config JSONB,
    is_default BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建 MCP Server 表
CREATE TABLE IF NOT EXISTS mcp_servers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(50) NOT NULL,
    url VARCHAR(500) NOT NULL,
    config JSONB,
    status VARCHAR(20) DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建 Agent 配置表
CREATE TABLE IF NOT EXISTS agent_configs (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(50) NOT NULL,
    description TEXT,
    llm_config_id INTEGER REFERENCES llm_configs(id),
    capabilities JSONB,
    config JSONB,
    status VARCHAR(20) DEFAULT 'stopped',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建 MCP Agent 绑定表
CREATE TABLE IF NOT EXISTS mcp_agent_bindings (
    id SERIAL PRIMARY KEY,
    mcp_server_id INTEGER REFERENCES mcp_servers(id) ON DELETE CASCADE,
    agent_id INTEGER REFERENCES agent_configs(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(mcp_server_id, agent_id)
);

-- 创建任务执行表
CREATE TABLE IF NOT EXISTS task_executions (
    id SERIAL PRIMARY KEY,
    task_id VARCHAR(100) UNIQUE NOT NULL,
    agent_id INTEGER REFERENCES agent_configs(id),
    input JSONB,
    output JSONB,
    status VARCHAR(20) DEFAULT 'pending',
    error TEXT,
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建 Agent 调用记录表
CREATE TABLE IF NOT EXISTS agent_calls (
    id SERIAL PRIMARY KEY,
    task_id VARCHAR(100) NOT NULL,
    agent_id INTEGER REFERENCES agent_configs(id),
    agent_name VARCHAR(255),
    input JSONB,
    output JSONB,
    thinking_process TEXT,
    duration_ms INTEGER,
    status VARCHAR(20),
    error TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建 LLM 调用记录表
CREATE TABLE IF NOT EXISTS llm_calls (
    id SERIAL PRIMARY KEY,
    task_id VARCHAR(100) NOT NULL,
    agent_id INTEGER REFERENCES agent_configs(id),
    llm_config_id INTEGER REFERENCES llm_configs(id),
    provider VARCHAR(50),
    model VARCHAR(100),
    input_messages JSONB,
    output_message JSONB,
    thinking_process TEXT,
    prompt_tokens INTEGER,
    completion_tokens INTEGER,
    total_tokens INTEGER,
    cost DECIMAL(10, 6),
    duration_ms INTEGER,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 创建索引
CREATE INDEX IF NOT EXISTS idx_task_executions_task_id ON task_executions(task_id);
CREATE INDEX IF NOT EXISTS idx_task_executions_agent_id ON task_executions(agent_id);
CREATE INDEX IF NOT EXISTS idx_task_executions_status ON task_executions(status);
CREATE INDEX IF NOT EXISTS idx_agent_calls_task_id ON agent_calls(task_id);
CREATE INDEX IF NOT EXISTS idx_llm_calls_task_id ON llm_calls(task_id);
CREATE INDEX IF NOT EXISTS idx_llm_configs_provider ON llm_configs(provider);
CREATE INDEX IF NOT EXISTS idx_agent_configs_status ON agent_configs(status);

-- 插入示例 LLM 配置（可选）
INSERT INTO llm_configs (name, provider, model, api_key, is_default)
VALUES 
    ('OpenAI GPT-4', 'openai', 'gpt-4', 'your-openai-api-key', true),
    ('OpenAI GPT-3.5', 'openai', 'gpt-3.5-turbo', 'your-openai-api-key', false)
ON CONFLICT DO NOTHING;

-- 验证表创建
SELECT 
    table_name,
    (SELECT COUNT(*) FROM information_schema.columns WHERE table_name = t.table_name) as column_count
FROM information_schema.tables t
WHERE table_schema = 'public' 
    AND table_type = 'BASE TABLE'
ORDER BY table_name;
