<template>
  <div class="registry-monitor">
    <p><router-link :to="{ name: 'SessionMonitoring' }">← 返回运行记录</router-link></p>
    <!-- 统计信息 -->
    <el-row :gutter="16" class="stats-row">
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <el-statistic title="已注册 Agent" :value="stats.total_agents">
            <template #prefix>
              <el-icon><User /></el-icon>
            </template>
          </el-statistic>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <el-statistic title="Agent 类型" :value="Object.keys(stats.by_type || {}).length">
            <template #prefix>
              <el-icon><Collection /></el-icon>
            </template>
          </el-statistic>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <el-statistic title="运行中" :value="stats.by_status?.running || 0">
            <template #prefix>
              <el-icon color="#52c41a"><CircleCheck /></el-icon>
            </template>
          </el-statistic>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <el-statistic title="活跃路由" :value="routes.length">
            <template #prefix>
              <el-icon color="#1890ff"><Share /></el-icon>
            </template>
          </el-statistic>
        </el-card>
      </el-col>
    </el-row>

    <!-- Tab 切换 -->
    <el-card class="main-card">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="Agent 列表" name="agents">
          <!-- 工具栏 -->
          <div class="toolbar">
            <el-input
              v-model="searchCapability"
              placeholder="搜索能力"
              style="width: 300px; margin-right: 10px"
              @keyup.enter="handleSearch"
            >
              <template #prefix>
                <el-icon><Search /></el-icon>
              </template>
            </el-input>
            <el-button type="primary" @click="handleSearch">
              <el-icon><Search /></el-icon>
              搜索
            </el-button>
            <el-button @click="loadData">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
          </div>

          <!-- Agent 表格 -->
          <el-table :data="agents" v-loading="loading">
        <el-table-column prop="id" label="ID" width="200" />
        <el-table-column prop="name" label="名称" width="180" />
        <el-table-column prop="type" label="类型" width="150" />
        <el-table-column prop="version" label="版本" width="100" />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'running' ? 'success' : 'info'">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="endpoint" label="端点" min-width="200" show-overflow-tooltip />
        <el-table-column label="能力" width="120">
          <template #default="{ row }">
            <el-tag>{{ row.capabilities?.length || 0 }} 个</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="handleViewDetail(row)">
              <el-icon><View /></el-icon>
              查看详情
            </el-button>
            <el-button size="small" type="primary" @click="handleHeartbeat(row)">
              <el-icon><VideoPlay /></el-icon>
              心跳
            </el-button>
          </template>
        </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane label="路由表" name="routes">
          <div class="toolbar">
            <el-button @click="loadRoutes">
              <el-icon><Refresh /></el-icon>
              刷新路由
            </el-button>
            <el-tag type="info" class="traefik-status" v-if="traefikEnabled">
              <el-icon><Connection /></el-icon>
              Traefik 已启用
            </el-tag>
          </div>

          <el-table :data="routes" v-loading="routesLoading">
            <el-table-column prop="agent_id" label="Agent ID" width="200" show-overflow-tooltip />
            <el-table-column prop="path" label="路由路径" width="250">
              <template #default="{ row }">
                <el-tag type="success">{{ row.path }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="target_url" label="目标地址" min-width="250" show-overflow-tooltip />
            <el-table-column prop="description" label="描述" min-width="200" show-overflow-tooltip />
            <el-table-column prop="created_at" label="注册时间" width="180">
              <template #default="{ row }">
                {{ formatTime(row.created_at) }}
              </template>
            </el-table-column>
            <el-table-column label="操作" width="200" fixed="right">
              <template #default="{ row }">
                <el-button size="small" type="primary" @click="copyGatewayUrl(row)">
                  <el-icon><CopyDocument /></el-icon>
                  复制
                </el-button>
                <el-button size="small" @click="testRoute(row)">
                  <el-icon><VideoPlay /></el-icon>
                  测试
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="route-info">
            <el-alert title="路由访问说明" type="info" show-icon :closable="false">
              <template #default>
                <p><strong>通过 Traefik（推荐）：</strong></p>
                <ul>
                  <li><code>http://localhost/agents/:agent_id/*</code> - 直接访问 Agent（经过 Traefik 转发）</li>
                </ul>
                <p style="margin-top: 10px"><strong>通过内置网关（备用）：</strong></p>
                <ul>
                  <li><code>GET /api/gateway/:agent_id</code> - 获取 Agent 信息</li>
                  <li><code>POST /api/gateway/:agent_id</code> - 向 Agent 发送消息</li>
                  <li><code>ANY /api/gateway/:agent_id/*path</code> - 转发任意请求到 Agent</li>
                </ul>
              </template>
            </el-alert>
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- Agent 详情对话框 -->
    <el-dialog v-model="detailDialogVisible" title="Agent 详情" width="800px">
      <el-descriptions v-if="currentAgent" :column="isMobile ? 1 : 2" border>
        <el-descriptions-item label="ID">{{ currentAgent.id }}</el-descriptions-item>
        <el-descriptions-item label="名称">{{ currentAgent.name }}</el-descriptions-item>
        <el-descriptions-item label="类型">{{ currentAgent.type }}</el-descriptions-item>
        <el-descriptions-item label="版本">{{ currentAgent.version }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="currentAgent.status === 'running' ? 'success' : 'info'">
            {{ currentAgent.status }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="端点" :span="2">
          {{ currentAgent.endpoint }}
        </el-descriptions-item>
        <el-descriptions-item label="描述" :span="2">
          {{ currentAgent.description }}
        </el-descriptions-item>
      </el-descriptions>

      <el-divider content-position="left">能力列表</el-divider>
      <el-table :data="currentAgent?.capabilities || []">
        <el-table-column prop="name" label="能力名称" width="200" />
        <el-table-column prop="description" label="描述" min-width="300" show-overflow-tooltip />
      </el-table>

      <template v-if="currentAgent?.metadata">
        <el-divider content-position="left">元数据</el-divider>
        <el-descriptions :column="1" border>
          <el-descriptions-item
            v-for="(value, key) in currentAgent.metadata"
            :key="key"
            :label="key"
          >
            {{ JSON.stringify(value) }}
          </el-descriptions-item>
        </el-descriptions>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, onActivated, onDeactivated } from 'vue'
import { ElMessage } from 'element-plus'
import { registryApi } from '@/api/registry'
import { gatewayApi, traefikApi, type RouteEntry } from '@/api/gateway'
import type { AgentCard, RegistryStats } from '@/types'

// 移动端检测
const isMobile = ref(window.innerWidth <= 768)
const onResize = () => { isMobile.value = window.innerWidth <= 768 }

// 数据
const agents = ref<AgentCard[]>([])
const routes = ref<RouteEntry[]>([])
const stats = ref<RegistryStats>({ total_agents: 0, by_type: {}, by_status: {} })
const loading = ref(false)
const routesLoading = ref(false)
const searchCapability = ref('')
const detailDialogVisible = ref(false)
const currentAgent = ref<AgentCard | null>(null)
const activeTab = ref('agents')
const traefikEnabled = ref(true) // 假设 Traefik 已启用

// 加载数据
const loadData = async () => {
  loading.value = true
  try {
    const [agentList, statsData, routeList] = await Promise.all([
      registryApi.list(), 
      registryApi.stats(),
      gatewayApi.listRoutes()
    ])
    agents.value = agentList
    stats.value = statsData
    routes.value = routeList || []
  } catch (error) {
    ElMessage.error('加载数据失败')
  } finally {
    loading.value = false
  }
}

// 加载路由
const loadRoutes = async () => {
  routesLoading.value = true
  try {
    routes.value = await gatewayApi.listRoutes() || []
  } catch (error) {
    ElMessage.error('加载路由失败')
  } finally {
    routesLoading.value = false
  }
}

// 格式化时间
const formatTime = (time: string) => {
  if (!time) return '-'
  return new Date(time).toLocaleString()
}

// 复制网关 URL
const copyGatewayUrl = (route: RouteEntry) => {
  // Traefik URL（推荐）
  const traefikUrl = `http://localhost${route.path}`
  navigator.clipboard.writeText(traefikUrl)
  ElMessage.success('已复制 Traefik URL: ' + traefikUrl)
}

// 测试路由
const testRoute = async (route: RouteEntry) => {
  try {
    const info = await gatewayApi.getAgentInfo(route.agent_id)
    ElMessage.success(`Agent "${info.agent?.name || route.agent_id}" 可用`)
  } catch (error) {
    ElMessage.error('Agent 不可用')
  }
}

// 搜索能力
const handleSearch = async () => {
  if (!searchCapability.value.trim()) {
    loadData()
    return
  }

  loading.value = true
  try {
    agents.value = await registryApi.queryCapability(searchCapability.value)
    ElMessage.success(`找到 ${agents.value.length} 个 Agent`)
  } catch (error) {
    ElMessage.error('搜索失败')
  } finally {
    loading.value = false
  }
}

// 查看详情
const handleViewDetail = (agent: AgentCard) => {
  currentAgent.value = agent
  detailDialogVisible.value = true
}

// 发送心跳
const handleHeartbeat = async (agent: AgentCard) => {
  try {
    await registryApi.heartbeat(agent.id)
    ElMessage.success('心跳发送成功')
  } catch (error) {
    ElMessage.error('心跳发送失败')
  }
}

// 轮询定时器
let pollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 5000 // 5秒轮询

const startPolling = () => {
  stopPolling()
  pollTimer = setInterval(loadData, POLL_INTERVAL)
}

const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

// 页面可见性变化
const handleVisibilityChange = () => {
  if (document.visibilityState === 'visible') {
    loadData()
    startPolling()
  } else {
    stopPolling()
  }
}

onMounted(() => {
  loadData()
  startPolling()
  window.addEventListener('resize', onResize)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onActivated(() => {
  loadData()
  startPolling()
})

// keep-alive 缓存时停止轮询
onDeactivated(() => {
  stopPolling()
})

onUnmounted(() => {
  stopPolling()
  window.removeEventListener('resize', onResize)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.registry-monitor {
  height: 100%;
}

.stats-row {
  margin-bottom: 20px;
}

.stat-card {
  height: 100%;
  margin-bottom: 12px;
}

.main-card {
  height: calc(100% - 140px);
}

.toolbar {
  margin-bottom: 16px;
  display: flex;
  align-items: center;
  gap: 10px;
}

.traefik-status {
  margin-left: auto;
}

.route-info {
  margin-top: 20px;
}

.route-info code {
  background: #f5f5f5;
  padding: 2px 6px;
  border-radius: 4px;
  font-family: monospace;
  word-break: break-all;
}

.route-info ul {
  margin: 8px 0 0 20px;
  padding: 0;
}

.route-info li {
  margin: 4px 0;
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .main-card {
    height: auto;
    max-height: calc(100vh - 250px);
    overflow: auto;
  }

  .toolbar {
    flex-wrap: wrap;
  }

  .toolbar .el-input {
    width: 100% !important;
    margin-right: 0 !important;
  }
}
</style>
