// Agent 相关类型
export interface Agent {
  id: string
  name: string
  description: string
  status: 'stopped' | 'starting' | 'running' | 'stopping' | 'error'
  config: Record<string, any>
  is_system?: boolean       // 是否为系统 Agent（不可删除）
  system_type?: string      // 系统 Agent 类型
  created_at: string
  updated_at: string
}

// Registry 相关类型
export interface AgentCard {
  id: string
  name: string
  type: string
  description: string
  version: string
  capabilities: Capability[]
  status: string
  endpoint: string
  metadata?: Record<string, any>
}

export interface Capability {
  name: string
  description: string
  input_schema: Record<string, any>
  output_schema: Record<string, any>
  examples?: Example[]
}

export interface Example {
  description: string
  input: Record<string, any>
  output: Record<string, any>
}

export interface RegistryStats {
  total_agents: number
  by_type: Record<string, number>
  by_status: Record<string, number>
}

// LLM 配置相关类型
export interface LLMConfig {
  id: string
  name: string
  provider: string
  model: string
  api_key: string
  base_url?: string
  proxy_url?: string
  parameters: Record<string, any>
  is_default: boolean
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface LLMProvider {
  name: string
  models: string[]
  default_url: string
}

// MCP 相关类型
export interface MCPServer {
  id: string
  name: string
  description?: string
  url: string
  type: string
  config: Record<string, any>
  status: string
  enabled?: boolean
  created_at: string
  updated_at: string
}

export interface MCPBinding {
  agent_id: string
  mcp_server_id: string
  priority: number
  config: Record<string, any>
}

// MCP 工具信息
export interface MCPToolInfo {
  name: string
  description: string
  inputSchema: Record<string, any>
}

// 从 URL 解析的 MCP Server 信息
export interface ParsedMCPServer {
  name: string
  description: string
  version: string
  url: string
  type: string
  tools: MCPToolInfo[]
  config: Record<string, any>
}

// 监控相关类型
export type TaskStatus = 'pending' | 'running' | 'completed' | 'failed' | 'waiting_callback' | 'retrying' | 'cancelled' | 'timed_out' | 'outcome_unknown' | 'registered'

export interface TaskExecution {
  id: string
  task_id: string
  session_id?: string
  user_input: string
  status: TaskStatus
  start_time: string
  end_time?: string
  duration?: number
  root_span_id: string
  error?: string
  result?: Record<string, any>
  created_at: string
  managed?: boolean
  current_callback_id?: string
  wait_kind?: string
  deadline_at?: string
  // 兼容旧字段
  name?: string
}

export interface AgentCall {
  id: string
  task_id: string
  span_id: string
  parent_span_id?: string
  agent_id: string
  agent_name: string
  input: Record<string, any>
  output?: Record<string, any>
  start_time: string
  end_time?: string
  duration?: number
  error?: string
  created_at: string
}

export interface LLMCall {
  id: string
  task_id: string
  span_id: string
  agent_id: string
  provider: string
  model: string
  input_messages: Message[]
  output_message?: Message
  thinking_process?: string
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  start_time: string
  end_time?: string
  duration?: number
  cost: number
  error?: string
  created_at: string
}

export interface Message {
  role: 'system' | 'user' | 'assistant'
  content: string
  requested_tools?: { name: string; kind: 'a2a' | 'mcp' | 'tool' }[]
}

export interface ToolCall {
  id: string
  task_id: string
  span_id: string
  parent_span_id?: string
  tool_type: 'mcp' | 'a2a' | 'callback'
  tool_name: string
  server_url?: string
  agent_id?: string
  input?: Record<string, any>
  output?: string
  status: TaskStatus | 'accepted'
  start_time: string
  end_time?: string
  duration?: number
  error?: string
  created_at: string
}

// 用户相关类型
export interface User {
  id: string
  username: string
  email: string
  role: 'admin' | 'user'
  avatar: string
  status: 'active' | 'disabled'
  last_login_at: string | null
  created_at: string
  updated_at: string
}

export interface LoginForm {
  username: string
  password: string
}

export interface RegisterForm {
  username: string
  email?: string
  password: string
}

export interface LoginResponse {
  user: User
  access_token: string
  refresh_token: string
  expires_in: number
}

export interface ChangePasswordForm {
  old_password: string
  new_password: string
}

export interface CreateUserForm {
  username: string
  email?: string
  password: string
  role?: string
}

export interface UpdateUserForm {
  email?: string
  role?: string
  status?: string
}

// API 响应类型
export interface ApiResponse<T = any> {
  data?: T
  error?: string
  message?: string
}

export interface PaginatedResponse<T> {
  data: T[]
  total: number
  page: number
  page_size: number
}
