import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/auth/Login.vue'),
    meta: { title: '登录', public: true }
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('@/views/Dashboard.vue'),
        meta: { title: '仪表板', icon: 'DataAnalysis' }
      },
      {
        path: 'agents',
        name: 'Agents',
        component: () => import('@/views/agents/AgentList.vue'),
        meta: { title: 'Agent 管理', icon: 'User' }
      },
      {
        path: 'agents/:id/config',
        name: 'AgentConfig',
        component: () => import('@/views/agents/AgentConfig.vue'),
        meta: { title: 'Agent 配置', hidden: true }
      },
      {
        path: 'registry',
        name: 'Registry',
        component: () => import('@/views/registry/RegistryMonitor.vue'),
        meta: { title: 'Registry 监控', hidden: true, activeMenu: '/runs' }
      },
      {
        path: 'llm',
        name: 'LLM',
        component: () => import('@/views/llm/LLMConfig.vue'),
        meta: { title: 'LLM 配置', icon: 'Setting' }
      },
      {
        path: 'mcp',
        name: 'MCP',
        component: () => import('@/views/mcp/MCPManagement.vue'),
        meta: { title: 'MCP 管理', icon: 'Connection' }
      },
      {
        path: 'monitoring',
        name: 'Monitoring',
        component: () => import('@/views/monitoring/TaskMonitoring.vue'),
        meta: { title: '任务排障', hidden: true, activeMenu: '/runs' }
      },
      {
        path: 'automation',
        name: 'Automation',
        component: () => import('@/views/automation/AutomationCenter.vue'),
        meta: { title: '自动化', icon: 'Timer', adminOnly: true }
      },
      {
        path: 'runs',
        alias: '/session-monitoring',
        name: 'SessionMonitoring',
        component: () => import('@/views/monitoring/SessionMonitoring.vue'),
        meta: { title: '运行记录', icon: 'View', activeMenu: '/runs' }
      },
      {
        path: 'runs/detail',
        alias: '/session-graph',
        name: 'SessionGraph',
        component: () => import('@/views/monitoring/SessionGraph.vue'),
        beforeEnter: to => [to.query.task_id, to.query.session_id].some(id => typeof id === 'string' && id !== '')
          ? true : { name: 'SessionMonitoring' },
        meta: { title: '会话与任务链', hidden: true, activeMenu: '/runs' }
      },
      {
        path: 'research',
        name: 'DeepResearch',
        component: () => import('@/views/research/DeepResearch.vue'),
        meta: { title: 'Deep Research', icon: 'Search' }
      },
      {
        path: 'users',
        name: 'UserManagement',
        component: () => import('@/views/users/UserManagement.vue'),
        meta: { title: '用户管理', icon: 'UserFilled', adminOnly: true }
      },
      {
        path: 'docs',
        name: 'DocCenter',
        component: () => import('@/views/docs/DocCenter.vue'),
        meta: { title: '文档中心', icon: 'Document' }
      }
    ]
  }
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes
})

// 路由守卫：未登录重定向到登录页
router.beforeEach((to: any, _from: any, next: any) => {
  if (to.meta.public) {
    next()
    return
  }

  const token = localStorage.getItem('hy_access_token')
  if (!token) {
    next({ path: '/login', query: { redirect: to.fullPath } })
    return
  }

  // admin-only 路由检查
  if (to.meta.adminOnly) {
    try {
      const raw = localStorage.getItem('hy_user')
      const user = raw ? JSON.parse(raw) : null
      if (user?.role !== 'admin') {
        next('/dashboard')
        return
      }
    } catch {
      next('/dashboard')
      return
    }
  }

  next()
})

export default router
