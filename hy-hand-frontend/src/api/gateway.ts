import { http } from './request'

export interface RouteEntry {
  agent_id: string
  path: string
  target_url: string
  description: string
  created_at: string
}

export interface GatewayAgentInfo {
  agent: any
  route: RouteEntry
  status: string
}

export interface TraefikRoute {
  agent_id: string
  path: string
  target_url: string
  description: string
  created_at: string
}

export const gatewayApi = {
  // 列出所有路由（内置网关）
  listRoutes() {
    return http.get<RouteEntry[]>('/gateway/routes')
  },

  // 获取 Agent 网关信息
  getAgentInfo(agentId: string) {
    return http.get<GatewayAgentInfo>(`/gateway/${agentId}`)
  },

  // 通过网关发送消息到 Agent
  sendMessage(agentId: string, message: any) {
    return http.post(`/gateway/${agentId}`, message)
  }
}

export const traefikApi = {
  // 列出 Traefik 路由
  listRoutes() {
    return http.get<TraefikRoute[]>('/traefik/routes')
  },

  // 获取 Traefik 动态配置（调试用）
  getConfig() {
    return http.get('/traefik/config')
  }
}
