import { http } from './request'
import type { AgentCard, RegistryStats } from '@/types'

// Registry API
export const registryApi = {
  // 获取已注册的 Agent 列表
  list() {
    return http.get<AgentCard[]>('/registry/agents')
  },

  // 获取单个 Agent 信息
  get(id: string) {
    return http.get<AgentCard>(`/registry/agents/${id}`)
  },

  // 注册 Agent
  register(data: AgentCard) {
    return http.post('/registry/agents', data)
  },

  // 更新 Agent 信息
  update(id: string, data: Partial<AgentCard>) {
    return http.put(`/registry/agents/${id}`, data)
  },

  // 注销 Agent
  unregister(id: string) {
    return http.delete(`/registry/agents/${id}`)
  },

  // 发送心跳
  heartbeat(id: string) {
    return http.post(`/registry/agents/${id}/heartbeat`)
  },

  // 查询能力
  queryCapability(capability: string) {
    return http.get<AgentCard[]>(`/registry/capabilities/${capability}`)
  },

  // 获取统计信息
  stats() {
    return http.get<RegistryStats>('/registry/stats')
  }
}
