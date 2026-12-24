import { http } from './request'
import type { TaskExecution, AgentCall, LLMCall, ToolCall } from '@/types'

export interface TaskListResponse {
  tasks: TaskExecution[]
  total: number
  limit: number
  offset: number
}

// Token 用量统计（用于监控是否接近/超出 max_context_tokens 触发总结）
export interface TokenStats {
  used_tokens: number
  max_context_tokens: number
  percent: number
  estimated?: boolean // true 时 used 来自 messages 估算（llm_calls 无记录）
}

// Session 会话实体（后端创建和管理）
export interface Session {
  id: string
  agent_id: string
  status: 'active' | 'closed'
  metadata: Record<string, any> | null
  messages?: any[]
  token_stats?: TokenStats
  created_at: string
  updated_at: string
  closed_at: string | null
  activity?: SessionActivity
}

export interface SessionActivity {
  status: string
  running: number
  waiting_callback: number
  pending: number
  outcome_unknown: number
}

export interface SessionSummary {
  session_id: string
  task_count: number
  total_task_count?: number
  agent_id?: string
  agent_name?: string
  last_task_id?: string
  managed?: boolean
  schedule_id?: string
  schedule_name?: string
  start_time: string
  last_time: string
  last_status: string
  last_input?: string
  last_result?: string
  used_tokens?: number
  max_context_tokens?: number
  token_percent?: number
  token_estimated?: boolean
  activity?: SessionActivity
}

export interface SessionListResponse {
  sessions: SessionSummary[]
  total: number
  limit: number
  offset: number
}

export interface SessionGraphNode {
  id: string
  label: string
  type: 'agent' | 'mcp' | 'callback'
}

export interface SessionGraphEdge {
  source: string
  target: string
  type: 'a2a' | 'mcp' | 'callback'
  count: number
}

export interface SessionGraphResponse {
  session_id: string
  tasks: TaskExecution[]
  nodes: SessionGraphNode[]
  edges: SessionGraphEdge[]
  activity?: SessionActivity
  calls_by_task?: Record<string, ToolCall[]>
  attempts?: import('./taskRuntime').TaskAttempt[]
  attempts_by_task?: Record<string, import('./taskRuntime').TaskAttempt[]>
}

// Monitoring API
export const monitoringApi = {
  // 创建会话（由后端生成 SessionID）
  createSession(data?: { agent_id?: string; metadata?: Record<string, any> }) {
    return http.post<Session>('/monitoring/sessions', data || {})
  },

  // 获取会话详情
  getSession(sessionId: string) {
    return http.get<Session>(`/monitoring/sessions/${sessionId}`)
  },

  // 更新会话 Metadata
  updateSessionMetadata(sessionId: string, metadata: Record<string, any>) {
    return http.patch<{ message: string }>(`/monitoring/sessions/${sessionId}/metadata`, { metadata })
  },

  // 关闭会话
  closeSession(sessionId: string) {
    return http.post<{ message: string }>(`/monitoring/sessions/${sessionId}/close`)
  },

  // 保存会话消息（整体覆盖）
  saveSessionMessages(sessionId: string, messages: any[]) {
    return http.put<{ message: string }>(`/monitoring/sessions/${sessionId}/messages`, { messages })
  },

  // 获取会话消息（用于还原会话）
  getSessionMessages(sessionId: string) {
    return http.get<any[]>(`/monitoring/sessions/${sessionId}/messages`)
  },

  // 获取任务列表
  listTasks(params?: { status?: string; session_id?: string; limit?: number; offset?: number; scope?: 'session_roots' }) {
    return http.get<TaskListResponse>('/monitoring/tasks', { params })
  },

  // 获取会话列表
  listSessions(params?: { limit?: number; offset?: number; scope?: 'entry'; q?: string }) {
    return http.get<SessionListResponse>('/monitoring/sessions', { params })
  },

  // 获取会话调用关系图
  getSessionGraph(sessionId: string) {
    return http.get<SessionGraphResponse>(`/monitoring/sessions/${sessionId}/graph`)
  },

  // 获取任务详情
  getTask(taskId: string) {
    return http.get<TaskExecution>(`/monitoring/tasks/${taskId}`)
  },

  getTaskGraph(taskId: string) {
    return http.get<SessionGraphResponse>(`/monitoring/tasks/${taskId}/graph`)
  },

  // 获取任务的 Agent 调用
  getAgentCalls(taskId: string) {
    return http.get<AgentCall[]>(`/monitoring/tasks/${taskId}/agent-calls`)
  },

  // 获取任务的 LLM 调用
  getLLMCalls(taskId: string) {
    return http.get<LLMCall[]>(`/monitoring/tasks/${taskId}/llm-calls`)
  },

  // 获取任务的工具调用
  getToolCalls(taskId: string) {
    return http.get<ToolCall[]>(`/monitoring/tasks/${taskId}/tool-calls`)
  },

  // 查询 Agent 调用
  queryAgentCalls(params: { task_id?: string; agent_id?: string; limit?: number }) {
    return http.get<AgentCall[]>('/monitoring/agent-calls', { params })
  },

  // 查询 LLM 调用
  queryLLMCalls(params: { task_id?: string; agent_id?: string; provider?: string; limit?: number }) {
    return http.get<LLMCall[]>('/monitoring/llm-calls', { params })
  },

  // 查询工具调用
  queryToolCalls(params: { task_id?: string; tool_type?: string; limit?: number }) {
    return http.get<ToolCall[]>('/monitoring/tool-calls', { params })
  }
}
