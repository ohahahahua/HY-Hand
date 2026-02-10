<template>
  <div class="task-monitoring">
    <el-card class="toolbar-card">
      <el-select
        v-model="filterStatus"
        placeholder="筛选状态"
        clearable
        style="width: 200px; margin-right: 10px"
        @change="loadTasks"
      >
        <el-option label="全部" value="" />
        <el-option label="等待中" value="pending" />
        <el-option label="运行中" value="running" />
        <el-option label="已完成" value="completed" />
        <el-option label="失败" value="failed" />
      </el-select>
      <el-button type="primary" @click="loadTasks">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
    </el-card>

    <el-card class="table-card">
      <el-table :data="tasks" v-loading="loading" @row-click="handleRowClick">
        <el-table-column prop="id" label="任务 ID" width="220" />
        <el-table-column prop="name" label="任务名称" min-width="200" />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">{{ getStatusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="start_time" label="开始时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.start_time) }}
          </template>
        </el-table-column>
        <el-table-column prop="duration" label="耗时" width="120">
          <template #default="{ row }">
            {{ row.duration ? `${row.duration}ms` : '-' }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" @click="handleViewDetail(row)">
              <el-icon><View /></el-icon>
              详情
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 任务详情对话框 -->
    <el-dialog v-model="detailDialogVisible" title="任务详情" width="1000px" :fullscreen="true">
      <el-tabs v-model="activeTab">
        <!-- 基本信息 -->
        <el-tab-pane label="基本信息" name="basic">
          <el-descriptions v-if="currentTask" :column="isMobile ? 1 : 2" border>
            <el-descriptions-item label="任务 ID">{{ currentTask.id }}</el-descriptions-item>
            <el-descriptions-item label="任务名称">{{ currentTask.name }}</el-descriptions-item>
            <el-descriptions-item label="状态">
              <el-tag :type="getStatusType(currentTask.status)">
                {{ getStatusText(currentTask.status) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="开始时间">
              {{ formatTime(currentTask.start_time) }}
            </el-descriptions-item>
            <el-descriptions-item label="结束时间">
              {{ currentTask.end_time ? formatTime(currentTask.end_time) : '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="耗时">
              {{ currentTask.duration ? `${currentTask.duration}ms` : '-' }}
            </el-descriptions-item>
            <el-descriptions-item v-if="currentTask.error" label="错误信息" :span="2">
              <el-alert :title="currentTask.error" type="error" :closable="false" />
            </el-descriptions-item>
          </el-descriptions>
        </el-tab-pane>

        <!-- Agent 调用 -->
        <el-tab-pane label="Agent 调用" name="agent">
          <el-table :data="agentCalls" v-loading="agentCallsLoading">
            <el-table-column prop="agent_name" label="Agent" width="180" />
            <el-table-column prop="span_id" label="Span ID" width="200" />
            <el-table-column prop="start_time" label="开始时间" width="180">
              <template #default="{ row }">
                {{ formatTime(row.start_time) }}
              </template>
            </el-table-column>
            <el-table-column prop="duration" label="耗时" width="120">
              <template #default="{ row }">
                {{ row.duration ? `${row.duration}ms` : '-' }}
              </template>
            </el-table-column>
            <el-table-column label="输入/输出" min-width="200">
              <template #default="{ row }">
                <el-button size="small" @click="viewJson('Agent 调用输入', row.input)">
                  查看输入
                </el-button>
                <el-button v-if="row.output" size="small" @click="viewJson('Agent 调用输出', row.output)">
                  查看输出
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- LLM 调用 -->
        <el-tab-pane label="LLM 调用" name="llm">
          <el-table :data="llmCalls" v-loading="llmCallsLoading">
            <el-table-column prop="provider" label="提供商" width="120" />
            <el-table-column prop="model" label="模型" width="150" />
            <el-table-column prop="total_tokens" label="Token" width="100" />
            <el-table-column prop="cost" label="成本" width="100">
              <template #default="{ row }">
                ${{ row.cost.toFixed(4) }}
              </template>
            </el-table-column>
            <el-table-column prop="duration" label="耗时" width="100">
              <template #default="{ row }">
                {{ row.duration ? `${row.duration}ms` : '-' }}
              </template>
            </el-table-column>
            <el-table-column label="操作" min-width="300">
              <template #default="{ row }">
                <el-button size="small" @click="viewMessages('输入消息', row.input_messages)">
                  输入
                </el-button>
                <el-button v-if="row.output_message" size="small" @click="viewMessage('输出消息', row.output_message)">
                  输出
                </el-button>
                <el-button v-if="row.thinking_process" size="small" type="primary" @click="viewThinking(row.thinking_process)">
                  思考过程
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-dialog>

    <!-- JSON 查看对话框 -->
    <el-dialog v-model="jsonDialogVisible" :title="jsonDialogTitle" width="800px">
      <pre style="max-height: 500px; overflow: auto">{{ jsonContent }}</pre>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, onActivated, onDeactivated } from 'vue'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { TaskExecution, AgentCall, LLMCall } from '@/types'

// 移动端检测
const isMobile = ref(window.innerWidth <= 768)
const onResize = () => { isMobile.value = window.innerWidth <= 768 }

// 数据
const tasks = ref<TaskExecution[]>([])
const agentCalls = ref<AgentCall[]>([])
const llmCalls = ref<LLMCall[]>([])
const loading = ref(false)
const agentCallsLoading = ref(false)
const llmCallsLoading = ref(false)
const filterStatus = ref('')
const detailDialogVisible = ref(false)
const jsonDialogVisible = ref(false)
const jsonDialogTitle = ref('')
const jsonContent = ref('')
const activeTab = ref('basic')
const currentTask = ref<TaskExecution | null>(null)

// 加载任务列表
const loadTasks = async () => {
  loading.value = true
  try {
    const params: any = { limit: 100 }
    if (filterStatus.value) {
      params.status = filterStatus.value
    }
    tasks.value = await monitoringApi.listTasks(params)
  } catch (error) {
    ElMessage.error('加载任务列表失败')
  } finally {
    loading.value = false
  }
}

// 查看任务详情
const handleViewDetail = async (task: TaskExecution) => {
  currentTask.value = task
  activeTab.value = 'basic'
  detailDialogVisible.value = true

  // 加载 Agent 调用
  agentCallsLoading.value = true
  try {
    agentCalls.value = await monitoringApi.getAgentCalls(task.id)
  } catch (error) {
    ElMessage.error('加载 Agent 调用失败')
  } finally {
    agentCallsLoading.value = false
  }

  // 加载 LLM 调用
  llmCallsLoading.value = true
  try {
    llmCalls.value = await monitoringApi.getLLMCalls(task.id)
  } catch (error) {
    ElMessage.error('加载 LLM 调用失败')
  } finally {
    llmCallsLoading.value = false
  }
}

// 行点击
const handleRowClick = (row: TaskExecution) => {
  handleViewDetail(row)
}

// 查看 JSON
const viewJson = (title: string, data: any) => {
  jsonDialogTitle.value = title
  jsonContent.value = JSON.stringify(data, null, 2)
  jsonDialogVisible.value = true
}

// 查看消息列表
const viewMessages = (title: string, messages: any[]) => {
  jsonDialogTitle.value = title
  jsonContent.value = messages.map((m, i) => `[${i + 1}] ${m.role}:\n${m.content}`).join('\n\n---\n\n')
  jsonDialogVisible.value = true
}

// 查看单个消息
const viewMessage = (title: string, message: any) => {
  jsonDialogTitle.value = title
  jsonContent.value = `${message.role}:\n${message.content}`
  jsonDialogVisible.value = true
}

// 查看思考过程
const viewThinking = (thinking: string) => {
  jsonDialogTitle.value = '思考过程'
  jsonContent.value = thinking
  jsonDialogVisible.value = true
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

// 轮询定时器
let pollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 5000 // 5秒轮询

const startPolling = () => {
  stopPolling()
  pollTimer = setInterval(loadTasks, POLL_INTERVAL)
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
    loadTasks()
    startPolling()
  } else {
    stopPolling()
  }
}

onMounted(() => {
  loadTasks()
  startPolling()
  window.addEventListener('resize', onResize)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onActivated(() => {
  loadTasks()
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
.task-monitoring {
  height: 100%;
}

.toolbar-card {
  margin-bottom: 20px;
}

.table-card {
  height: calc(100% - 100px);
}

pre {
  background-color: #f5f5f5;
  padding: 16px;
  border-radius: 4px;
  font-family: 'Courier New', Courier, monospace;
  line-height: 1.5;
  word-break: break-word;
  white-space: pre-wrap;
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .toolbar-card :deep(.el-card__body) {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .toolbar-card :deep(.el-select) {
    width: 100% !important;
    margin-right: 0 !important;
  }

  .table-card {
    height: auto;
    max-height: calc(100vh - 200px);
    overflow: auto;
  }
}
</style>
