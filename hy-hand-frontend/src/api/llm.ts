import { http } from './request'
import type { LLMConfig, LLMProvider } from '@/types'

// LLM API
export const llmApi = {
  // 获取 LLM 配置列表
  list() {
    return http.get<LLMConfig[]>('/llm/configs')
  },

  // 获取单个配置
  get(id: string) {
    return http.get<LLMConfig>(`/llm/configs/${id}`)
  },

  // 创建配置
  create(data: Partial<LLMConfig>) {
    return http.post<LLMConfig>('/llm/configs', data)
  },

  // 更新配置
  update(id: string, data: Partial<LLMConfig>) {
    return http.put<LLMConfig>(`/llm/configs/${id}`, data)
  },

  // 删除配置
  delete(id: string, force = false) {
    return http.delete(`/llm/configs/${id}${force ? '?force=true' : ''}`)
  },

  // 切换启用状态
  toggleEnabled(id: string, enabled: boolean, force = false) {
    return http.patch(`/llm/configs/${id}/enabled`, { enabled, force })
  },

  // 获取可用的提供商
  providers() {
    return http.get<LLMProvider[]>('/llm/providers')
  },

  // 根据 API Key 获取模型列表
  fetchModels(data: { provider: string; api_key: string; base_url?: string; proxy_url?: string }) {
    return http.post<{ models: string[] }>('/llm/fetch-models', data)
  },

  // 导出所有配置
  export() {
    return http.get('/llm/configs/export')
  },

  // 导入配置
  import(data: any) {
    return http.post<{ imported: number; skipped: number; errors: string[] }>('/llm/configs/import', data)
  },

  // 测试代理连通性
  testProxy(data: { proxy_urls: string[]; target_url?: string }) {
    return http.post<{ results: Array<{ proxy_url: string; success: boolean; latency_ms: number; error?: string }> }>('/llm/test-proxy', data)
  }
}
