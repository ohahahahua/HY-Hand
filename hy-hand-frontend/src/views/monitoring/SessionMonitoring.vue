<template>
  <div class="runs">
    <el-card>
      <template #header>
        <div class="list-header">
          <strong>会话 · {{ totalSessions }}</strong>
          <div class="actions">
            <el-button v-if="auth.isAdmin" type="primary" @click="openCreate">新建异步任务</el-button>
            <el-button v-if="auth.isAdmin" @click="openApprovals">审批中心</el-button>
            <el-button :loading="loading" @click="loadSessions()">刷新</el-button>
            <el-dropdown trigger="click" @command="openDiagnostics">
              <el-button>高级排障 <el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="Monitoring">任务与模型调用</el-dropdown-item>
                  <el-dropdown-item command="Registry">Agent 注册状态</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </div>
      </template>

      <div class="search-bar">
        <el-input v-model="searchText" clearable placeholder="搜索 Agent、任务内容、定时任务或 ID" @keyup.enter="applySearch" @clear="applySearch" />
        <el-button @click="applySearch">搜索</el-button>
      </div>
      <el-alert v-if="loadError" type="error" :closable="false" :title="loadError" />
      <el-table :data="sessions" row-key="session_id" v-loading="loading" empty-text="暂无入口会话">
        <el-table-column label="入口 Agent" min-width="185">
          <template #default="{ row }">
            <strong class="input-preview" :title="row.agent_name || row.agent_id">{{ row.agent_name || row.agent_id || '未知 Agent' }}</strong>
            <small class="session-id" :title="row.session_id">会话 {{ row.session_id.slice(0, 8) }}</small>
          </template>
        </el-table-column>
        <el-table-column label="任务信息" min-width="300">
          <template #default="{ row }">
            <div class="task-source">
              <el-tag size="small" effect="plain" :type="row.schedule_id ? 'primary' : 'info'">{{ row.schedule_id ? '定时任务' : row.managed ? '异步任务' : '普通调用' }}</el-tag>
              <strong v-if="row.schedule_name" :title="row.schedule_name" class="schedule-name">{{ row.schedule_name }}</strong>
            </div>
            <span class="input-preview" :title="row.last_input">{{ previewInput(row.last_input) }}</span>
            <small class="session-id" :title="row.last_task_id">{{ row.last_task_id ? `任务 ${row.last_task_id.slice(0, 8)} · ` : '' }}{{ row.task_count }} 轮 · {{ row.total_task_count ?? row.task_count }} 个任务</small>
          </template>
        </el-table-column>
        <el-table-column label="最近结果" min-width="200">
          <template #default="{ row }">
            <p class="result-preview">{{ row.last_result || '暂无结果' }}</p>
          </template>
        </el-table-column>
        <el-table-column label="入口任务状态" width="115">
          <template #default="{ row }">
            <el-tag size="small" :type="statusType(row.last_status)">{{ statusLabel(row.last_status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="会话任务状态" min-width="140">
          <template #default="{ row }">
            <el-tag v-if="row.activity" size="small" :type="statusType(row.activity.status)">{{ statusLabel(row.activity.status) }}</el-tag>
            <small v-if="row.activity?.waiting_callback" class="session-id">{{ row.activity.waiting_callback }} 个等待回调</small>
            <small v-if="row.activity?.running" class="session-id">{{ row.activity.running }} 个运行中</small>
            <small v-if="row.activity?.pending" class="session-id">{{ row.activity.pending }} 个待执行</small>
          </template>
        </el-table-column>
        <el-table-column label="最近触发" width="150">
          <template #default="{ row }">{{ dayjs(row.last_time).format('MM-DD HH:mm:ss') }}</template>
        </el-table-column>
        <el-table-column label="操作" width="95">
          <template #default="{ row }">
            <router-link class="action-link" :to="detailRoute(row.session_id)">查看会话</router-link>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination v-model:current-page="page" v-model:page-size="pageSize"
        :page-sizes="[20, 50, 100]" :total="totalSessions" layout="prev, pager, next, sizes"
        class="pagination" />
    </el-card>
    <el-dialog v-model="createVisible" title="新建异步任务" width="520px" :close-on-click-modal="!submitting">
      <el-form label-position="top">
        <el-form-item label="Agent">
          <el-select v-model="selectedAgentID" filterable :loading="agentLoading" style="width:100%">
            <el-option v-for="agent in agents" :key="agent.id" :label="agent.name" :value="agent.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="任务内容">
          <el-input v-model="taskMessage" type="textarea" :rows="5" maxlength="12000" placeholder="例如：等待外部系统回调，再根据返回的数据生成报告" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false" :disabled="submitting">取消</el-button>
        <el-button type="primary" :loading="submitting" :disabled="!selectedAgentID || !taskMessage.trim()" @click="submitTask">提交任务</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="approvalsVisible" title="审批中心" width="720px">
      <el-table :data="approvals" v-loading="approvalsLoading" empty-text="暂无审批请求">
        <el-table-column prop="description" label="审批内容" min-width="180" />
        <el-table-column label="状态" width="110"><template #default="{row}">{{ ({pending:'待审批',approved:'已同意',rejected:'已驳回',expired:'已超时',cancelled:'已取消'} as Record<string,string>)[row.decision] || row.decision }}</template></el-table-column>
        <el-table-column label="截止时间" width="170"><template #default="{row}">{{ dayjs(row.expires_at).format('MM-DD HH:mm:ss') }}</template></el-table-column>
        <el-table-column label="操作" width="120"><template #default="{row}"><router-link class="action-link" :to="{name:'SessionGraph',query:{task_id:row.task_id}}" @click="approvalsVisible=false">查看审批</router-link></template></el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowDown } from '@element-plus/icons-vue'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { SessionSummary } from '@/api/monitoring'
import { taskRuntimeApi, type ApprovalRequest } from '@/api/taskRuntime'
import { agentApi } from '@/api/agent'
import { useAuthStore } from '@/stores/auth'
import type { Agent } from '@/types'
import { taskStatusLabel as statusLabel, taskStatusType as statusType } from '@/utils/taskStatus'

const router = useRouter()
const auth = useAuthStore()
const approvalsVisible = ref(false)
const approvalsLoading = ref(false)
const approvals = ref<ApprovalRequest[]>([])
const openApprovals = async () => {
  approvalsVisible.value = true
  approvalsLoading.value = true
  try { approvals.value = await taskRuntimeApi.approvals() || [] } finally { approvalsLoading.value = false }
}
const createVisible = ref(false)
const agentLoading = ref(false)
const submitting = ref(false)
const agents = ref<Agent[]>([])
const selectedAgentID = ref('')
const taskMessage = ref('')
let submissionKey = ''
const openCreate = async () => {
  createVisible.value = true
  selectedAgentID.value = ''
  taskMessage.value = ''
  submissionKey = crypto.randomUUID()
  agentLoading.value = true
  try { agents.value = (await agentApi.list()).filter(agent => agent.status === 'running' && !agent.is_system) }
  finally { agentLoading.value = false }
}
const submitTask = async () => {
  if (submitting.value) return
  submitting.value = true
  try {
    const task = await taskRuntimeApi.submit(selectedAgentID.value, taskMessage.value.trim(), submissionKey)
    createVisible.value = false
    await router.push({ name: 'SessionGraph', query: { session_id: task.session_id, task_id: task.task_id } })
  } finally { submitting.value = false }
}
const sessions = ref<SessionSummary[]>([])
const totalSessions = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const loadError = ref('')
const searchText = ref('')
const keyword = ref('')
let requestId = 0
let pollTimer: ReturnType<typeof setInterval> | undefined

const detailRoute = (sessionId: string) => ({ name: 'SessionGraph', query: { session_id: sessionId } })
const openDiagnostics = (name: string) => router.push({ name })
const previewInput = (value?: string) => value?.trim().split(/\r?\n\s*\r?\n/, 1)[0] || '暂无输入'

const loadSessions = async (background = false) => {
  if (background && loading.value) return
  const id = ++requestId
  if (!background) loading.value = true
  try {
    const data = await monitoringApi.listSessions({ scope: 'entry', limit: pageSize.value, offset: (page.value - 1) * pageSize.value, q: keyword.value || undefined })
    if (id !== requestId) return
    sessions.value = data.sessions || []
    totalSessions.value = data.total ?? 0
    loadError.value = ''
  } catch {
    if (id === requestId) loadError.value = '加载运行记录失败，请刷新。'
  } finally {
    if (id === requestId) loading.value = false
  }
}

const applySearch = () => {
  keyword.value = searchText.value.trim()
  if (page.value !== 1) page.value = 1
  else void loadSessions()
}

watch(pageSize, () => { page.value = 1 }, { flush: 'sync' })
watch([page, pageSize], () => loadSessions())
const stopPolling = () => {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = undefined
}
const startPolling = () => {
  if (pollTimer) return
  void loadSessions()
  pollTimer = setInterval(() => loadSessions(true), 15000)
}

onMounted(startPolling)
onActivated(startPolling)
onDeactivated(stopPolling)
onUnmounted(stopPolling)
</script>

<style scoped>
.list-header, .actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.list-header { justify-content: space-between; }
.action-link { color: var(--el-color-primary); text-decoration: none; }
.action-link:hover { text-decoration: underline; }
.input-preview, .result-preview { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
.session-id { display: block; color: var(--el-text-color-secondary); margin-top: 4px; font-size: 12px; }
.result-preview { margin: 0; white-space: pre-line; }
.task-source { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; margin-bottom: 4px; }
.schedule-name { overflow-wrap: anywhere; }
.search-bar { display: flex; gap: 8px; max-width: 460px; margin-bottom: 14px; }
.pagination { margin-top: 16px; justify-content: flex-end; }
</style>
