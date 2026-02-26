<template>
  <div class="session-monitoring">
    <el-card class="toolbar-card">
      <div class="toolbar-row">
        <el-button type="primary" @click="loadSessions">刷新会话</el-button>
        <el-button type="success" @click="goGraphPage()">打开关系图页面</el-button>
      </div>
    </el-card>

    <el-card class="tasks-card">
      <template #header>
        <div class="graph-header">
          <span>会话列表</span>
          <span>{{ sessionOptions.length }} 条</span>
        </div>
      </template>
      <el-table :data="sessionOptions" v-loading="loading">
        <el-table-column prop="session_id" label="会话 ID" min-width="300">
          <template #default="{ row }">
            <code class="mono-text">{{ row.session_id }}</code>
          </template>
        </el-table-column>
        <el-table-column prop="task_count" label="任务数" width="100" />
        <el-table-column prop="last_status" label="最近状态" width="120" />
        <el-table-column prop="start_time" label="开始时间" width="180">
          <template #default="{ row }">{{ formatTime(row.start_time) }}</template>
        </el-table-column>
        <el-table-column prop="last_time" label="最近时间" width="180">
          <template #default="{ row }">{{ formatTime(row.last_time) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="160">
          <template #default="{ row }">
            <el-button type="primary" link @click="goGraphPage(row.session_id)">查看关系图</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onActivated, onDeactivated, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { SessionSummary } from '@/api/monitoring'

const router = useRouter()
const sessionOptions = ref<SessionSummary[]>([])
const loading = ref(false)

const loadSessions = async () => {
  loading.value = true
  try {
    const res = await monitoringApi.listSessions({ limit: 100 })
    sessionOptions.value = res.sessions || []
  } catch {
    ElMessage.error('加载会话列表失败')
  } finally {
    loading.value = false
  }
}

const goGraphPage = (sessionID?: string) => {
  router.push({
    path: '/session-graph',
    query: sessionID ? { session_id: sessionID } : {}
  })
}

const formatTime = (time: string) => dayjs(time).format('YYYY-MM-DD HH:mm:ss')

let pollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 10000
const startPolling = () => {
  stopPolling()
  pollTimer = setInterval(loadSessions, POLL_INTERVAL)
}
const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

onMounted(() => {
  loadSessions()
  startPolling()
})
onActivated(() => {
  loadSessions()
  startPolling()
})
onDeactivated(() => stopPolling())
onUnmounted(() => stopPolling())
</script>

<style scoped>
.session-monitoring { height: 100%; }
.toolbar-card { margin-bottom: 16px; }
.toolbar-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.graph-header { display: flex; align-items: center; justify-content: space-between; }
.tasks-card { margin-bottom: 12px; }
.mono-text {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  background: #f5f7fa;
  padding: 2px 6px;
  border-radius: 3px;
}
</style>
