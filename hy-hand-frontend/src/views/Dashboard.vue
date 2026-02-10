<template>
  <div class="dashboard">
    <!-- 统计卡片 -->
    <el-row :gutter="16" class="stats-row">
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <el-icon class="stat-icon" color="#1890ff"><User /></el-icon>
            <div class="stat-info">
              <div class="stat-value">{{ stats.totalAgents }}</div>
              <div class="stat-label">Agent 总数</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <el-icon class="stat-icon" color="#52c41a"><CircleCheck /></el-icon>
            <div class="stat-info">
              <div class="stat-value">{{ stats.runningAgents }}</div>
              <div class="stat-label">运行中</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <el-icon class="stat-icon" color="#faad14"><Clock /></el-icon>
            <div class="stat-info">
              <div class="stat-value">{{ stats.tasks }}</div>
              <div class="stat-label">任务数</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="12" :sm="12" :md="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <el-icon class="stat-icon" color="#13c2c2"><Connection /></el-icon>
            <div class="stat-info">
              <div class="stat-value">{{ stats.llmCalls }}</div>
              <div class="stat-label">LLM 调用</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 图表 -->
    <el-row :gutter="16" class="chart-row">
      <el-col :xs="24" :sm="24" :md="12">
        <el-card>
          <template #header>
            <span>Agent 类型分布</span>
          </template>
          <div v-if="agentTypeData.length > 0" class="chart-container">
            <v-chart :option="agentTypeOption" autoresize />
          </div>
          <el-empty v-else description="暂无数据" />
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="24" :md="12">
        <el-card>
          <template #header>
            <span>Agent 状态分布</span>
          </template>
          <div v-if="agentStatusData.length > 0" class="chart-container">
            <v-chart :option="agentStatusOption" autoresize />
          </div>
          <el-empty v-else description="暂无数据" />
        </el-card>
      </el-col>
    </el-row>

    <!-- 最近任务 -->
    <el-card class="recent-tasks">
      <template #header>
        <div class="card-header">
          <span>最近任务</span>
          <el-button text type="primary" @click="router.push('/monitoring')">
            查看全部 <el-icon><ArrowRight /></el-icon>
          </el-button>
        </div>
      </template>
      <el-table :data="recentTasks" v-loading="tasksLoading" class="responsive-table">
        <el-table-column prop="id" label="任务 ID" min-width="160" show-overflow-tooltip />
        <el-table-column prop="name" label="任务名称" min-width="150" show-overflow-tooltip />
        <el-table-column prop="status" label="状态" min-width="100">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">{{ getStatusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="start_time" label="开始时间" min-width="160">
          <template #default="{ row }">
            {{ formatTime(row.start_time) }}
          </template>
        </el-table-column>
        <el-table-column prop="duration" label="耗时" min-width="100">
          <template #default="{ row }">
            {{ row.duration ? `${row.duration}ms` : '-' }}
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { PieChart } from 'echarts/charts'
import { TitleComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import dayjs from 'dayjs'
import { agentApi } from '@/api/agent'
import { registryApi } from '@/api/registry'
import { monitoringApi } from '@/api/monitoring'
import type { TaskExecution } from '@/types'

// 注册 ECharts 组件
use([CanvasRenderer, PieChart, TitleComponent, TooltipComponent, LegendComponent])

const router = useRouter()

// 统计数据
const stats = ref({
  totalAgents: 0,
  runningAgents: 0,
  tasks: 0,
  llmCalls: 0
})

// 最近任务
const recentTasks = ref<TaskExecution[]>([])
const tasksLoading = ref(false)

// Agent 类型数据
const agentTypeData = ref<{ name: string; value: number }[]>([])

// Agent 状态数据
const agentStatusData = ref<{ name: string; value: number }[]>([])

// Agent 类型分布图表配置
const agentTypeOption = computed(() => ({
  tooltip: {
    trigger: 'item',
    formatter: '{b}: {c} ({d}%)'
  },
  legend: {
    orient: 'vertical',
    right: 10,
    top: 'center'
  },
  series: [
    {
      name: 'Agent 类型',
      type: 'pie',
      radius: ['40%', '70%'],
      avoidLabelOverlap: false,
      label: {
        show: false
      },
      emphasis: {
        label: {
          show: true,
          fontSize: 16,
          fontWeight: 'bold'
        }
      },
      data: agentTypeData.value
    }
  ]
}))

// Agent 状态分布图表配置
const agentStatusOption = computed(() => ({
  tooltip: {
    trigger: 'item',
    formatter: '{b}: {c} ({d}%)'
  },
  legend: {
    orient: 'vertical',
    right: 10,
    top: 'center'
  },
  series: [
    {
      name: 'Agent 状态',
      type: 'pie',
      radius: ['40%', '70%'],
      data: agentStatusData.value
    }
  ]
}))

// 加载数据
const loadData = async () => {
  try {
    // 加载 Agent 列表
    const agents = await agentApi.list()
    stats.value.totalAgents = agents.length
    stats.value.runningAgents = agents.filter((a: any) => a.status === 'running').length

    // 加载 Registry 统计
    const registryStats = await registryApi.stats()
    if (registryStats.by_type) {
      agentTypeData.value = Object.entries(registryStats.by_type).map(([name, value]) => ({
        name,
        value: value as number
      }))
    }
    if (registryStats.by_status) {
      agentStatusData.value = Object.entries(registryStats.by_status).map(([name, value]) => ({
        name,
        value: value as number
      }))
    }

    // 加载最近任务
    tasksLoading.value = true
    const tasks = await monitoringApi.listTasks({ limit: 10 })
    recentTasks.value = tasks
    stats.value.tasks = tasks.length

    // 加载 LLM 调用统计
    const llmCalls = await monitoringApi.queryLLMCalls({ limit: 100 })
    stats.value.llmCalls = llmCalls.length
  } catch (error) {
    console.error('加载数据失败:', error)
  } finally {
    tasksLoading.value = false
  }
}

// 格式化时间
const formatTime = (time: string) => {
  return dayjs(time).format('YYYY-MM-DD HH:mm:ss')
}

// 获取状态类型
const getStatusType = (status: string) => {
  const types: Record<string, any> = {
    pending: 'info',
    running: 'warning',
    completed: 'success',
    failed: 'danger'
  }
  return types[status] || 'info'
}

// 获取状态文本
const getStatusText = (status: string) => {
  const texts: Record<string, string> = {
    pending: '等待中',
    running: '运行中',
    completed: '已完成',
    failed: '失败'
  }
  return texts[status] || status
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.dashboard {
  height: 100%;
}

.stats-row {
  margin-bottom: 20px;
}

.stat-card {
  cursor: pointer;
  transition: all 0.3s;
  margin-bottom: 12px;
}

.stat-card:hover {
  transform: translateY(-4px);
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
}

.stat-content {
  display: flex;
  align-items: center;
  gap: 16px;
}

.stat-icon {
  font-size: 48px;
}

.stat-info {
  flex: 1;
}

.stat-value {
  font-size: 28px;
  font-weight: bold;
  color: #000000d9;
  line-height: 1.2;
}

.stat-label {
  color: #00000073;
  font-size: 14px;
  margin-top: 4px;
}

.chart-row {
  margin-bottom: 20px;
}

.chart-container {
  height: 300px;
}

.recent-tasks {
  margin-bottom: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .stat-icon {
    font-size: 36px;
  }

  .stat-value {
    font-size: 22px;
  }

  .stat-label {
    font-size: 12px;
  }

  .stat-content {
    gap: 10px;
  }

  .chart-container {
    height: 250px;
  }

  .chart-row .el-col {
    margin-bottom: 12px;
  }
}
</style>
