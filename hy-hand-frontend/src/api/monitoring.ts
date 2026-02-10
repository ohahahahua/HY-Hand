import { http } from './request'
import type { TaskExecution, AgentCall, LLMCall } from '@/types'

// Monitoring API
export const monitoringApi = {
  // 获取任务列表
  listTasks(params?: { status?: string; limit?: number; offset?: number }) {
    return http.get<TaskExecution[]>('/monitoring/tasks', { params })
  },

  // 获取任务详情
  getTask(taskId: string) {
    return http.get<TaskExecution>(`/monitoring/tasks/${taskId}`)
  },

  // 获取任务的 Agent 调用
  getAgentCalls(taskId: string) {
    return http.get<AgentCall[]>(`/monitoring/tasks/${taskId}/agent-calls`)
  },

  // 获取任务的 LLM 调用
  getLLMCalls(taskId: string) {
    return http.get<LLMCall[]>(`/monitoring/tasks/${taskId}/llm-calls`)
  },

  // 查询 Agent 调用
  queryAgentCalls(params: { task_id?: string; agent_id?: string; limit?: number }) {
    return http.get<AgentCall[]>('/monitoring/agent-calls', { params })
  },

  // 查询 LLM 调用
  queryLLMCalls(params: { task_id?: string; agent_id?: string; provider?: string; limit?: number }) {
    return http.get<LLMCall[]>('/monitoring/llm-calls', { params })
  }
}
