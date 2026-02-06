-- 初始化数据库脚本

-- 创建数据库（如果需要）
-- CREATE DATABASE hy_hand;

-- 切换到数据库
\c hy_hand;

-- 创建扩展
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 数据库表会由 GORM AutoMigrate 自动创建
-- 这个脚本仅用于初始化数据

-- 插入示例 LLM 配置（可选）
-- INSERT INTO llm_configs (id, name, provider, api_key, model, enabled, is_default, created_at, updated_at)
-- VALUES (
--     uuid_generate_v4(),
--     'OpenAI GPT-4',
--     'openai',
--     'your-api-key',
--     'gpt-4',
--     true,
--     true,
--     NOW(),
--     NOW()
-- );
