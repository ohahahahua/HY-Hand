<template>
  <div class="session-graph-page">
    <el-card class="toolbar-card">
      <div class="toolbar-row">
        <el-select
          v-model="selectedSessionId"
          placeholder="选择会话"
          clearable
          style="width: 360px"
          @change="handleSessionChange"
        >
          <el-option
            v-for="item in sessionOptions"
            :key="item.session_id"
            :label="`${truncateText(item.session_id, 24)} (${item.task_count})`"
            :value="item.session_id"
          />
        </el-select>
        <el-button type="primary" @click="loadSessions">刷新会话</el-button>
        <el-button type="success" :disabled="!selectedSessionId" @click="loadSessionGraph">刷新图谱</el-button>
      </div>
    </el-card>

    <el-card class="graph-card">
      <template #header>
        <div class="graph-header">
          <span>会话调用关系图</span>
          <span v-if="selectedSessionId" class="mono-text">{{ truncateText(selectedSessionId, 40) }}</span>
        </div>
      </template>

      <div v-loading="sessionGraphLoading" class="graph-container">
        <v-chart v-if="sessionGraphOption" :option="sessionGraphOption" autoresize class="graph-chart" />
        <el-empty v-else description="请选择会话后查看图谱" />
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import VChart from 'vue-echarts'
import { monitoringApi } from '@/api/monitoring'
import type { SessionGraphResponse, SessionSummary } from '@/api/monitoring'
import '@/plugins/echarts'

const route = useRoute()
const router = useRouter()

const sessionOptions = ref<SessionSummary[]>([])
const selectedSessionId = ref('')
const sessionGraphLoading = ref(false)
const sessionGraph = ref<SessionGraphResponse | null>(null)

const sessionGraphOption = computed(() => {
  if (!sessionGraph.value || sessionGraph.value.nodes.length === 0) return null
  return {
    tooltip: {
      formatter: (params: any) => {
        if (params.dataType === 'edge') {
          return `${params.data.type.toUpperCase()}<br/>${params.data.source} -> ${params.data.target}<br/>次数: ${params.data.count}`
        }
        return `${params.data.label}<br/>类型: ${params.data.type.toUpperCase()}`
      }
    },
    series: [
      {
        type: 'graph',
        layout: 'force',
        roam: true,
        draggable: true,
        symbolSize: 52,
        edgeSymbol: ['none', 'arrow'],
        edgeSymbolSize: [4, 10],
        force: { repulsion: 380, edgeLength: 170 },
        label: { show: true, formatter: '{b}' },
        lineStyle: { width: 2, opacity: 0.8 },
        data: sessionGraph.value.nodes.map((n) => ({
          id: n.id,
          name: n.label,
          label: n.label,
          type: n.type,
          itemStyle: { color: n.type === 'agent' ? '#409EFF' : '#E6A23C' }
        })),
        links: sessionGraph.value.edges.map((e) => ({
          source: e.source,
          target: e.target,
          value: e.count,
          count: e.count,
          type: e.type,
          lineStyle: { color: e.type === 'a2a' ? '#67C23A' : '#E6A23C', width: Math.min(2 + e.count, 8) }
        }))
      }
    ]
  }
})

const loadSessions = async () => {
  try {
    const res = await monitoringApi.listSessions({ limit: 100 })
    sessionOptions.value = res.sessions || []
  } catch {
    ElMessage.error('加载会话列表失败')
  }
}

const loadSessionGraph = async () => {
  if (!selectedSessionId.value) {
    sessionGraph.value = null
    return
  }
  sessionGraphLoading.value = true
  try {
    sessionGraph.value = await monitoringApi.getSessionGraph(selectedSessionId.value)
  } catch {
    sessionGraph.value = null
    ElMessage.error('加载会话图失败')
  } finally {
    sessionGraphLoading.value = false
  }
}

const handleSessionChange = async () => {
  router.replace({ path: '/session-graph', query: selectedSessionId.value ? { session_id: selectedSessionId.value } : {} })
  await loadSessionGraph()
}

const truncateText = (text: string, maxLen: number) => {
  if (!text) return '-'
  return text.length > maxLen ? text.slice(0, maxLen) + '...' : text
}

let pollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 10000
const startPolling = () => {
  stopPolling()
  pollTimer = setInterval(() => {
    loadSessions()
    if (selectedSessionId.value) loadSessionGraph()
  }, POLL_INTERVAL)
}
const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

watch(
  () => route.query.session_id,
  async (newVal) => {
    const nextID = typeof newVal === 'string' ? newVal : ''
    if (nextID && nextID !== selectedSessionId.value) {
      selectedSessionId.value = nextID
      await loadSessionGraph()
    }
  },
  { immediate: true }
)

onMounted(async () => {
  await loadSessions()
  if (!selectedSessionId.value && typeof route.query.session_id === 'string') {
    selectedSessionId.value = route.query.session_id
  }
  if (selectedSessionId.value) await loadSessionGraph()
  startPolling()
})
onActivated(async () => {
  await loadSessions()
  startPolling()
})
onDeactivated(() => stopPolling())
onUnmounted(() => stopPolling())
</script>

<style scoped>
.session-graph-page { height: 100%; }
.toolbar-card { margin-bottom: 16px; }
.toolbar-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.graph-card { margin-bottom: 16px; }
.graph-header { display: flex; align-items: center; justify-content: space-between; }
.graph-container { height: 620px; }
.graph-chart { height: 100%; }
.mono-text {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  background: #f5f7fa;
  padding: 2px 6px;
  border-radius: 3px;
}
</style>
