<template>
  <div class="session-monitoring">
    <el-card class="toolbar-card">
      <div class="toolbar-row">
        <el-button type="primary" @click="loadSessions">刷新会话</el-button>
        <el-button type="success" @click="goGraphPage()">打开关系图页面</el-button>
        <span class="refresh-hint">会话列表每 10 秒自动刷新，Token 用量随新 LLM 调用实时更新</span>
      </div>
    </el-card>

    <el-card class="tasks-card">
      <template #header>
        <div class="graph-header">
          <span>会话列表</span>
          <span>共 {{ totalSessions }} 条</span>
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
        <el-table-column label="Token 占用" width="200" align="center">
          <template #default="{ row }">
            <div v-if="row.used_tokens != null && row.max_context_tokens != null && row.max_context_tokens > 0" class="token-cell">
              <el-progress
                :percentage="Math.min(Math.round(row.token_percent ?? 0), 100)"
                :stroke-width="8"
                :color="(row.token_percent ?? 0) >= 100 ? '#f56c6c' : (row.token_percent ?? 0) >= 70 ? '#e6a23c' : '#67c23a'"
              />
              <span class="token-text">{{ row.used_tokens }} / {{ row.max_context_tokens }} ({{ formatPercent(row.token_percent) }})<span v-if="row.token_estimated" class="token-est">估算</span></span>
            </div>
            <span v-else class="token-na">—</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240">
          <template #default="{ row }">
            <el-button type="primary" link @click="goGraphPage(row.session_id)">查看关系图</el-button>
            <el-button type="primary" link @click="handleShowDetail(row.session_id)">会话详情</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="pagination-wrap">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :page-sizes="[20, 50, 100, 200]"
          :total="totalSessions"
          layout="total, sizes, prev, pager, next"
          @size-change="handleSizeChange"
          @current-change="handlePageChange"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="detailDrawerVisible"
      title="会话详情"
      size="600"
      destroy-on-close
    >
      <div v-loading="detailLoading" class="detail-content">
        <template v-if="detailSession">
          <section class="detail-section">
            <h4>配置</h4>
            <dl class="detail-dl">
              <dt>会话 ID</dt>
              <dd><code class="mono-text">{{ detailSession.id }}</code></dd>
              <dt>Agent ID</dt>
              <dd><code class="mono-text">{{ detailSession.agent_id }}</code></dd>
              <dt>状态</dt>
              <dd><el-tag :type="detailSession.status === 'active' ? 'success' : 'info'">{{ detailSession.status }}</el-tag></dd>
              <dt>创建时间</dt>
              <dd>{{ formatTime(detailSession.created_at) }}</dd>
              <dt>更新时间</dt>
              <dd>{{ formatTime(detailSession.updated_at) }}</dd>
              <template v-if="detailSession.closed_at">
                <dt>关闭时间</dt>
                <dd>{{ formatTime(detailSession.closed_at) }}</dd>
              </template>
              <template v-if="detailSession.metadata && Object.keys(detailSession.metadata).length">
                <dt>Metadata</dt>
                <dd class="metadata-block"><pre>{{ JSON.stringify(detailSession.metadata, null, 2) }}</pre></dd>
              </template>
              <template v-if="detailSession.token_stats">
                <dt>Token 占用</dt>
                <dd class="token-stats-block">
                  <el-progress
                    :percentage="Math.min(Math.round(detailSession.token_stats.percent), 100)"
                    :stroke-width="10"
                    :color="detailSession.token_stats.percent >= 100 ? '#f56c6c' : detailSession.token_stats.percent >= 70 ? '#e6a23c' : '#67c23a'"
                  />
                  <span class="token-detail-text">
                    {{ detailSession.token_stats.used_tokens }} / {{ detailSession.token_stats.max_context_tokens }}
                    ({{ formatPercent(detailSession.token_stats.percent) }})
                    <span v-if="detailSession.token_stats.estimated" class="token-est">· 估算值</span>
                    · 超 100% 时触发上下文总结
                  </span>
                </dd>
              </template>
            </dl>
          </section>

          <section class="detail-section">
            <h4>对话内容</h4>
            <div v-if="detailMessages.length" class="message-list">
              <div
                v-for="(msg, idx) in detailMessages"
                :key="idx"
                class="message-item"
                :class="msg.role"
              >
                <span class="msg-role">{{ msg.role }}:</span>
                <div class="msg-body">
                  <template v-if="typeof msg.content === 'string'">{{ msg.content }}</template>
                  <template v-else-if="msg.content_parts">
                    <pre>{{ formatMessageContent(msg) }}</pre>
                  </template>
                  <template v-else>
                    <pre>{{ JSON.stringify(msg, null, 2) }}</pre>
                  </template>
                </div>
              </div>
            </div>
            <div v-else class="empty-tip">暂无消息</div>
          </section>
        </template>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { onActivated, onDeactivated, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { Session, SessionSummary } from '@/api/monitoring'

const router = useRouter()
const sessionOptions = ref<SessionSummary[]>([])
const totalSessions = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const detailDrawerVisible = ref(false)
const detailSession = ref<Session | null>(null)
const detailMessages = ref<any[]>([])
const detailLoading = ref(false)

const loadSessions = async () => {
  loading.value = true
  try {
    const offset = (page.value - 1) * pageSize.value
    const res = await monitoringApi.listSessions({ limit: pageSize.value, offset })
    sessionOptions.value = res.sessions || []
    totalSessions.value = res.total ?? 0
  } catch {
    ElMessage.error('加载会话列表失败')
  } finally {
    loading.value = false
  }
}

const handlePageChange = () => {
  loadSessions()
}

const handleSizeChange = () => {
  page.value = 1
  loadSessions()
}

const goGraphPage = (sessionID?: string) => {
  router.push({
    path: '/session-graph',
    query: sessionID ? { session_id: sessionID } : {}
  })
}

const handleShowDetail = async (sessionId: string) => {
  detailLoading.value = true
  detailDrawerVisible.value = true
  detailSession.value = null
  detailMessages.value = []
  try {
    const [sessionRes, messagesRes] = await Promise.all([
      monitoringApi.getSession(sessionId),
      monitoringApi.getSessionMessages(sessionId).catch(() => [])
    ])
    detailSession.value = sessionRes
    detailMessages.value = Array.isArray(messagesRes) ? messagesRes : (sessionRes.messages ?? [])
  } catch {
    ElMessage.error('加载会话详情失败')
  } finally {
    detailLoading.value = false
  }
}

/** [做什么] 格式化消息内容 [关键逻辑] 支持 content 字符串、content_parts、tool_calls */
const formatMessageContent = (msg: any): string => {
  if (msg.content_parts) {
    return msg.content_parts
      .map((p: any) => {
        if (p.type === 'text' && p.text) return p.text
        if (p.type === 'image_url' && p.image_url) return `[图片] ${typeof p.image_url === 'string' ? p.image_url : p.image_url.url || ''}`
        return JSON.stringify(p)
      })
      .join('\n')
  }
  if (msg.tool_calls && msg.tool_calls.length) {
    return msg.tool_calls.map((tc: any) => `[Tool: ${tc.function?.name || tc.name}] ${tc.function?.arguments || ''}`).join('\n')
  }
  return typeof msg.content === 'string' ? msg.content : JSON.stringify(msg)
}

const formatTime = (time: string) => dayjs(time).format('YYYY-MM-DD HH:mm:ss')
const formatPercent = (p?: number) => (p != null ? `${Math.round(p)}%` : '—')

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
.refresh-hint { font-size: 12px; color: #909399; margin-left: 12px; }
.token-cell { min-width: 160px; }
.token-text { font-size: 11px; color: #606266; display: block; margin-top: 2px; }
.token-na { color: #c0c4cc; }
.token-est { font-size: 11px; color: #909399; margin-left: 4px; }
.token-stats-block { display: flex; flex-direction: column; gap: 8px; }
.token-detail-text { font-size: 12px; color: #606266; }
.tasks-card { margin-bottom: 12px; }
.pagination-wrap { margin-top: 16px; display: flex; justify-content: flex-end; }
.mono-text {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  background: #f5f7fa;
  padding: 2px 6px;
  border-radius: 3px;
}
.detail-content { padding: 0 8px; }
.detail-section { margin-bottom: 24px; }
.detail-section h4 { margin: 0 0 12px; font-size: 14px; color: #606266; }
.detail-dl { margin: 0; }
.detail-dl dt { font-weight: 600; color: #909399; font-size: 12px; margin-top: 8px; }
.detail-dl dt:first-child { margin-top: 0; }
.detail-dl dd { margin: 4px 0 0; font-size: 13px; }
.metadata-block pre { margin: 0; padding: 8px; background: #f5f7fa; border-radius: 4px; font-size: 12px; overflow-x: auto; }
.message-list { display: flex; flex-direction: column; gap: 12px; }
.message-item { padding: 10px 12px; border-radius: 6px; border-left: 3px solid #dcdfe6; }
.message-item.system { border-color: #909399; background: #f4f4f5; }
.message-item.user { border-color: #409eff; background: #ecf5ff; }
.message-item.assistant { border-color: #67c23a; background: #f0f9eb; }
.msg-role { font-weight: 600; font-size: 12px; margin-right: 6px; color: #606266; }
.msg-body { margin-top: 4px; font-size: 13px; white-space: pre-wrap; word-break: break-word; }
.msg-body pre { margin: 0; font-size: 12px; white-space: pre-wrap; }
.empty-tip { color: #909399; font-size: 13px; padding: 16px 0; }
</style>
