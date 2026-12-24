import { http } from './request'
import type { Agent } from '@/types'

// Agent API
export const agentApi = {
  knowledge(revision: string) {
    return http.get<{ workflow: string; revision: string; sections: { title: string; source: string; text: string }[] }>(
      `/builder/knowledge/${encodeURIComponent(revision)}`
    )
  },
  // 获取 Agent 列表
  list() {
    return http.get<Agent[]>('/agents')
  },

  // 获取单个 Agent
  get(id: string) {
    return http.get<Agent>(`/agents/${id}`)
  },

  // 创建 Agent
  create(data: Partial<Agent>) {
    return http.post<Agent>('/agents', data)
  },

  // 更新 Agent
  update(id: string, data: Partial<Agent>) {
    return http.put<Agent>(`/agents/${id}`, data)
  },

  // 删除 Agent
  delete(id: string) {
    return http.delete(`/agents/${id}`)
  },

  // 启动 Agent
  start(id: string) {
    return http.post(`/agents/${id}/start`)
  },

  // 停止 Agent
  stop(id: string) {
    return http.post(`/agents/${id}/stop`)
  },

  // 执行任务
  execute(id: string, data: { type: string; data: Record<string, any> }) {
    return http.post(`/agents/${id}/execute`, data)
  },

  // 测试对话（非流式，保留兼容）
  test(id: string, data: { 
    message: string; 
    llm_config_id: string; 
    session_id?: string;
    system_prompt?: string;
    history?: Array<{ role: string; content: string }>;
    callable_agents?: Array<{ id: string; name: string; description: string; block?: boolean; poll?: boolean }>;
    prompt_params?: Array<Record<string, any>>;
    enable_thinking?: boolean;
  }) {
    return http.post(`/agents/${id}/test`, { ...data, stream: false })
  },

  // 测试对话（SSE 流式）
  testStream(
    id: string,
    data: {
      message: string
      llm_config_id: string
      session_id?: string
      system_prompt?: string
      history?: Array<{ role: string; content?: string; content_parts?: any[]; tool_calls?: any[]; tool_call_id?: string; name?: string }>
      callable_agents?: Array<{ id: string; name: string; description: string }>
      prompt_params?: Array<Record<string, any>>
      enable_thinking?: boolean  // 是否开启深度思考（仅模型支持时有效）
      use_vision?: boolean      // 是否使用视觉能力（需模型支持）
      attachments?: Array<{ data: string; mime_type: string }>  // 图片/视频附件 base64
      stream_llm?: boolean     // 是否流式调用 LLM，默认 true；false 时一次性返回，可避免 tool_call arguments 流式过慢
    },
    onEvent: (event: { type: string; data: any }) => void,
    onError?: (error: Error) => void,
    onDone?: (ctrl: AbortController) => void
  ): AbortController {
    const controller = new AbortController()
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api'
    const url = `${baseURL}/agents/${id}/test`

    fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...data, stream: true }),
      signal: controller.signal,
    })
      .then(async (response) => {
        if (!response.ok) {
          const text = await response.text()
          throw new Error(text || `HTTP ${response.status}`)
        }

        const reader = response.body!.getReader()
        const decoder = new TextDecoder()
        let buffer = ''
        let currentEvent = ''
        let doneEmitted = false

        while (true) {
          const { done, value } = await reader.read()
          if (done) break

          buffer += decoder.decode(value, { stream: true })
          const lines = buffer.split('\n')
          buffer = lines.pop() || ''

          for (const line of lines) {
            if (line.startsWith('event: ')) {
              currentEvent = line.slice(7).trim()
            } else if (line.startsWith('data: ')) {
              const dataStr = line.slice(6)
              try {
                const data = JSON.parse(dataStr)
                if (currentEvent === 'done') {
                  if (!doneEmitted) {
                    doneEmitted = true
                    onDone?.(controller)
                  }
                } else if (currentEvent) {
                  onEvent({ type: currentEvent, data })
                }
              } catch {
                // 忽略 JSON 解析失败
              }
              currentEvent = ''
            }
          }
        }

        // 流结束兜底：确保 onDone 至少被调用一次
        if (!doneEmitted) {
          onDone?.(controller)
        }
      })
      .catch((err) => {
        if (err.name === 'AbortError') {
          onDone?.(controller)
        } else {
          onError?.(err)
        }
      })

    return controller
  },

  // 导出所有 Agent
  export() {
    return http.get('/agents/export')
  },

  // 导入 Agent
  import(data: any) {
    return http.post<{ imported: number; skipped: number; errors: string[] }>('/agents/import', data)
  },

  // 获取系统 Agent 状态
  getSystemAgentStatus(type?: string) {
    return http.get<{
      id: string;
      name: string;
      description: string;
      status: string;
      llm_config_id: string;
      ready: boolean;
      message: string;
      is_system: boolean;
      system_type: string;
    }>('/agents/system-agent/status', { params: { type } })
  },

  // 从系统提示词中提取能力（使用系统 Agent）
  extractCapabilities(data: { system_prompt: string }) {
    return http.post<{ 
      capabilities: Array<{ name: string; description: string }>;
      warning?: string;
      raw_response?: string;
      error?: string;
      code?: string;
      message?: string;
      agent_id?: string;
    }>('/agents/extract-capabilities', data)
  },

  // 获取模型预定义能力（不需要调用 LLM）
  getModelCapabilities(llmConfigId: string) {
    return http.get<{
      capabilities: Array<{ name: string; description: string }>;
      description: string;
      source: string;
      provider: string;
      model: string;
      detailed_capabilities: any[];
    }>('/agents/model-capabilities', { params: { llm_config_id: llmConfigId } })
  },

  // 综合获取能力
  getCapabilitiesCombined(data: {
    llm_config_id?: string;
    system_prompt?: string;
    extract_llm_id?: string;
    include_predefined?: boolean;
    include_custom?: boolean;
  }) {
    return http.post<{
      predefined_capabilities?: Array<{ name: string; description: string }>;
      predefined_description?: string;
      custom_capabilities?: Array<{ name: string; description: string }>;
      all_capabilities: Array<{ name: string; description: string }>;
    }>('/agents/capabilities-combined', data)
  },

  // 恢复系统 Agent 默认配置
  resetSystemAgentConfig(systemType: string) {
    return http.post<{
      message: string;
      agent: Agent;
    }>('/agents/system-agent/reset', { system_type: systemType })
  }
}
