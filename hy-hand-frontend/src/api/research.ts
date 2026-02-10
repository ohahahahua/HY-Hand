import { http } from './request'

export interface ResearchTask {
  id: string
  llm_config_id: string
  query: string
  status: 'pending' | 'in_progress' | 'completed' | 'failed' | 'cancelled'
  interaction_id?: string
  progress?: {
    current_step: string
    steps_completed: number
    total_steps_estimate: number
    percentage: number
  }
  thinking_summaries?: Array<{
    timestamp: string
    content: string
  }>
  report?: string
  citations?: Array<{
    index: number
    url: string
    title: string
    snippet: string
  }>
  usage?: {
    input_tokens: number
    output_tokens: number
    cached_input_tokens: number
    search_queries: number
    urls_read: number
  }
  error?: string
  created_at: string
  completed_at?: string
  duration_seconds?: number
}

export interface StartResearchRequest {
  llm_config_id: string
  query: string
  file_stores?: string[]
}

export const researchApi = {
  // 启动研究任务
  start(data: StartResearchRequest) {
    return http.post<{ task_id: string; status: string; message: string }>('/research/start', data)
  },

  // 获取任务状态
  getStatus(taskId: string) {
    return http.get<ResearchTask>(`/research/tasks/${taskId}`)
  },

  // 列出所有任务
  listTasks() {
    return http.get<{ tasks: ResearchTask[] }>('/research/tasks')
  },

  // 取消任务
  cancel(taskId: string) {
    return http.post<{ message: string }>(`/research/tasks/${taskId}/cancel`)
  },

  // 删除任务
  delete(taskId: string) {
    return http.delete<{ message: string }>(`/research/tasks/${taskId}`)
  },

  // 流式研究（返回 EventSource）
  streamResearch(data: StartResearchRequest): EventSource {
    const url = `/api/research/stream`
    // SSE 需要特殊处理，使用 fetch + ReadableStream
    // 这里返回一个简化的处理方式
    const eventSource = new EventSource(url)
    return eventSource
  }
}
