<template>
    <el-drawer
      v-model="visible"
      title="会话信息与原始消息"
      size="min(600px, 100vw)"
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
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { Session } from '@/api/monitoring'

const props = defineProps<{ modelValue: boolean; sessionId: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
const visible = computed({ get: () => props.modelValue, set: value => emit('update:modelValue', value) })
const detailSession = ref<Session | null>(null)
const detailMessages = ref<any[]>([])
const detailLoading = ref(false)

const handleShowDetail = async (sessionId: string) => {
  detailLoading.value = true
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

watch(() => [props.modelValue, props.sessionId] as const, ([open, id]) => {
  if (open && id) handleShowDetail(id)
}, { immediate: true })
</script>

<style scoped>

.mono-text { overflow-wrap: anywhere; font-family: Consolas, monospace; }
.token-stats-block { display: flex; flex-direction: column; gap: 8px; }
.token-detail-text { font-size: 12px; color: #606266; }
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
