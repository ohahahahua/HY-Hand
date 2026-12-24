<template>
  <div class="session-runs" @keydown.esc="selectedNodeId = ''">
    <header class="page-toolbar">
      <router-link class="back-link" :to="{ name: 'SessionMonitoring' }">← 返回运行记录</router-link>
      <div class="actions">
        <el-button :disabled="!sessionId" @click="showSessionInfo = true">原始会话</el-button>
        <el-button :loading="roundsLoading || traceLoading" @click="refresh">刷新</el-button>
      </div>
    </header>
    <el-alert v-if="pageError" type="error" :closable="false" :title="pageError" />
    <div v-if="sessionId || linkedTaskId" class="session-content">
      <section v-if="sessionId" class="round-bar" aria-label="会话消息轮次" v-loading="roundsLoading">
        <div class="round-caption">
          <label for="trace-round">对话轮次</label>
          <span>{{ totalRounds }} 轮</span>
          <el-tag v-if="graph?.activity" size="small" :type="statusType(graph.activity.status)">会话：{{ statusLabel(graph.activity.status) }}</el-tag>
          <small v-if="graph?.activity?.waiting_callback">{{ graph.activity.waiting_callback }} 个任务等待回调</small>
        </div>
        <el-select id="trace-round" aria-label="对话轮次" class="round-select" :model-value="selectedTaskId"
          placeholder="选择一轮对话" @change="selectRound">
          <el-option v-if="rootTask && !rounds.some(round => round.task_id === rootTask?.task_id)"
            :value="rootTask.task_id" :label="roundLabel(rootTask)" />
          <el-option v-for="round in rounds" :key="round.task_id"
            :value="round.task_id" :label="roundLabel(round)" />
        </el-select>
        <el-pagination v-if="totalRounds > pageSize" v-model:current-page="page"
          :total="totalRounds" :page-size="pageSize" layout="prev, next" small />
      </section>
      <el-alert v-if="detailError" type="warning" :closable="false" :title="detailError" />
      <section v-if="rootTask" class="metrics-panel" aria-label="本轮任务总计">
        <header class="metrics-header">
          <h2>本轮任务总计</h2>
          <div class="actions">
            <span>{{ statusLabel(rootTask.status) }} · 含下游 Agent</span>
            <el-button v-if="modelCalls.length" text size="small" @click="showModelDetails = true">模型调用明细</el-button>
            <el-button v-if="auth.isAdmin && rootTask.managed && ['pending','waiting_callback'].includes(rootTask.status)" size="small" @click="cancelTask">取消任务</el-button>
          </div>
        </header>
        <dl class="metrics-grid">
          <div><dt>总耗时</dt><dd>{{ rootTask.duration == null ? '—' : formatDuration(rootTask.duration) }}</dd>
            <small>{{ rootTask.managed ? '逻辑任务总历时（含等待）' : '从入口触发到返回' }}</small></div>
          <div><dt>总 Token</dt><dd>{{ metricText(totals.tokens) }}</dd>
            <small>输入 {{ metricText(totals.input) }} · 输出 {{ metricText(totals.output) }}</small></div>
          <div><dt>估算模型成本</dt><dd>{{ modelCalls.length ? formatCost(totals.cost) : '—' }}</dd>
            <small>{{ modelCalls.length }} 次模型调用</small></div>
          <div><dt>调用概况</dt><dd>{{ a2aCount }} A2A · {{ mcpCount }} MCP</dd>
            <small>{{ failedCount }} 次调用失败</small></div>
        </dl>
        <p v-if="missingModelTasks.length" class="empty">部分模型记录加载失败，Token 和成本只统计已加载的记录。</p>
        <el-dialog v-model="showModelDetails" title="模型调用明细" width="min(720px, 92vw)" append-to-body>
          <p class="empty">{{ reasoningCount ? `${reasoningCount} 次有推理记录` : '未记录推理内容' }}</p>
          <div v-for="call in modelCalls" :key="call.id" class="model-call">
            <div class="model-row">
              <strong>{{ call.model || call.provider }}</strong>
              <span>{{ metricText(call.total_tokens) }} Token</span>
              <span>{{ call.duration == null ? '—' : formatDuration(call.duration) }}</span>
              <span>{{ formatCost(call.cost || 0) }}</span>
            </div>
            <div class="model-row model-meta">
              <span>输入 {{ metricText(call.prompt_tokens) }} · 输出 {{ metricText(call.completion_tokens) }}</span>
              <code :title="call.task_id">任务 {{ call.task_id.slice(0, 8) }}</code>
            </div>
            <p v-if="call.error" class="model-error">{{ call.error }}</p>
            <details v-if="call.thinking_process?.trim()">
              <summary>已记录的推理内容</summary>
              <pre>{{ call.thinking_process }}</pre>
            </details>
          </div>
        </el-dialog>
      </section>
      <div class="workspace" v-loading="traceLoading">
        <template v-if="rootTask">
          <aside class="tree-panel" aria-label="任务调用树">
            <header class="panel-heading">
              <h2>任务调用图</h2>
              <span>{{ a2aCount }} 次 Agent 委派 · {{ mcpCount }} 次 MCP 调用</span>
            </header>
            <div class="canvas-area">
              <RunCallTree :key="rootTask.task_id" :nodes="tree" :selected-id="selectedNodeId"
                @select="selectedNodeId = $event" />
              <p v-if="!rootTask.result?.trace_id" class="canvas-notice">这条旧任务缺少跨 Agent 追踪标识。</p>
              <p v-else-if="!traceLoading && !callCount && !detailError" class="canvas-notice">本轮未记录 Agent 委派或工具调用。</p>
              <p v-if="unmatchedTasks" class="canvas-notice">有 {{ unmatchedTasks }} 个任务缺少可显示的上游调用记录。</p>
            </div>
          </aside>

          <article v-if="selectedNode" class="node-card" aria-label="节点详情">
            <header class="node-heading">
              <button type="button" class="close-detail" aria-label="关闭节点详情" title="关闭节点详情" @click="selectedNodeId = ''"><el-icon><Close /></el-icon></button>
              <div class="node-path" :title="nodePath.map(node => node.name).join(' / ')">{{ nodePath.map(node => node.name).join(' / ') }}</div>
              <div class="node-title">
                <h2>{{ selectedNode.kind === 'agent' ? '本轮对话' : selectedNode.name }}</h2>
                <span v-if="selectedNode.kind !== 'callback'" class="node-kind-tag">{{ kindLabel[selectedNode.kind] }}</span>
              </div>
              <div class="node-meta">
                <span class="node-status-tag" :class="nodeStatusText(selectedNode) === '已驳回' ? 'danger' : statusType(selectedNode.status)">{{ nodeStatusText(selectedNode) }}</span>
                <el-tag v-if="selectedNode.childStatus && selectedNode.childStatus !== selectedNode.status" size="small" effect="plain" :type="statusType(selectedNode.childStatus)">子任务 {{ statusLabel(selectedNode.childStatus) }}</el-tag>
                <span v-if="selectedNode.duration != null">{{ selectedNode.duration }} ms</span>
              </div>
            </header>
            <div class="node-body">
              <el-alert v-if="selectedNode.error" :title="selectedNode.error" type="error" :closable="false" />
              <section v-if="selectedNode.kind === 'callback' || selectedNode.internalWait" class="callback-section" :class="{ approval: callbackInput.approval_id }">
                <h3>{{ selectedNode.internalWait ? '子 Agent 完成回调' : callbackInput.approval_id ? '人工审批' : '回调等待' }}</h3>
                <p class="callback-description">{{ callbackInput.description || '等待结果返回' }}</p>
                <dl><dt>截止时间</dt><dd>{{ callbackInput.deadline_at ? dayjs(String(callbackInput.deadline_at)).format('YYYY-MM-DD HH:mm:ss') : '—' }}</dd></dl>
                <details v-if="callbackInput.approval_id && callbackInput.action" class="approval-action"><summary>审批内容</summary><pre>{{ formatValue(callbackInput.action) }}</pre></details>
                <dl v-if="selectedNode.internalWait">
                  <dt>委派状态</dt><dd>{{ statusLabel(selectedNode.delegationStatus) }}</dd>
                  <dt>回调状态</dt><dd>{{ statusLabel(selectedNode.internalWait.status) }}</dd>
                  <dt>开始等待</dt><dd>{{ dayjs(selectedNode.internalWait.start_time).format('YYYY-MM-DD HH:mm:ss') }}</dd>
                  <dt>结束等待</dt><dd>{{ selectedNode.internalWait.end_time ? dayjs(selectedNode.internalWait.end_time).format('YYYY-MM-DD HH:mm:ss') : '—' }}</dd>
                </dl>
                <details v-if="selectedNode.internalWait?.output"><summary>回调结果</summary><pre>{{ formatValue(selectedNode.internalWait.output) }}</pre></details>
                <div v-if="auth.isAdmin && selectedNode.kind === 'callback' && callbackInput.kind !== 'a2a_task' && ['waiting_callback','registered'].includes(selectedNode.status)" class="actions">
                  <template v-if="callbackInput.approval_id">
                    <el-button type="success" @click="decideApproval('approved')">同意审批</el-button>
                    <el-button type="danger" plain @click="decideApproval('rejected')">驳回审批</el-button>
                  </template>
                  <template v-else>
                    <el-button type="primary" @click="openCallback">提交回调结果</el-button>
                    <el-button @click="issueToken">生成外部回调凭证</el-button>
                  </template>
                </div>
                <details class="technical callback-technical"><summary>回调追踪标识</summary><dl><dt>回调 ID</dt><dd>{{ currentCallbackID }}</dd><template v-if="selectedNode.internalWait"><dt>子任务 ID</dt><dd>{{ selectedNode.usageTaskIds?.join(', ') || '—' }}</dd></template></dl></details>
              </section>
              <section v-if="selectedAttempts.length">
                <h3>执行尝试</h3>
                <div v-for="(attempt, index) in selectedAttempts" :key="attempt.id" class="model-row">
                  <strong>第 {{ index + 1 }} 次</strong><el-tag size="small" :type="statusType(attempt.status)">{{ statusLabel(attempt.status) }}</el-tag><span>{{ dayjs(attempt.started_at).format('HH:mm:ss') }}</span><span v-if="attempt.ended_at">至 {{ dayjs(attempt.ended_at).format('HH:mm:ss') }}</span><span v-if="attempt.error">{{ attempt.error }}</span>
                </div>
              </section>
              <section v-if="selectedNode.kind !== 'callback'" class="node-usage" aria-label="节点模型用量">
                <h3>节点模型用量</h3>
                <template v-if="nodeModelCalls.length">
                  <dl class="node-usage-grid">
                    <div><dt>Token</dt><dd>{{ nodeUsage.tokens.toLocaleString() }}</dd>
                      <small>输入 {{ nodeUsage.input.toLocaleString() }} · 输出 {{ nodeUsage.output.toLocaleString() }}</small></div>
                    <div><dt>估算模型成本</dt><dd>{{ formatCost(nodeUsage.cost) }}</dd></div>
                    <div><dt>模型调用</dt><dd>{{ nodeModelCalls.length }} 次</dd></div>
                  </dl>
                </template>
                <p v-if="nodeUsageIncomplete" class="empty">该节点的部分模型用量未能加载。</p>
                <p v-else-if="!nodeModelCalls.length" class="empty">
                  {{ selectedNode.kind === 'mcp' ? '此工具调用没有单独记录模型用量。' : '此节点没有已记录的模型调用。' }}
                </p>
              </section>
              <section v-if="nodeModelSteps.length" class="model-steps" aria-label="本节点模型调用过程">
                <h3>本节点模型调用过程</h3>
                <ol class="model-step-list">
                  <li v-for="(step, index) in nodeModelSteps" :key="step.call.id" class="model-step">
                    <span class="step-number" aria-hidden="true">{{ index + 1 }}</span>
                    <div>
                      <strong>{{ step.action }}</strong>
                      <span class="step-model">{{ step.call.model || step.call.provider }}</span>
                      <div class="step-metrics">
                        <span>{{ step.call.total_tokens.toLocaleString() }} Token</span>
                        <span>输入 {{ step.call.prompt_tokens.toLocaleString() }} · 输出 {{ step.call.completion_tokens.toLocaleString() }}</span>
                        <span>{{ step.call.duration == null ? '—' : formatDuration(step.call.duration) }}</span>
                      </div>
                      <ul v-if="step.tools.length" class="step-tools">
                        <li v-for="(tool, toolIndex) in step.tools" :key="toolIndex">{{ toolLabel[tool.kind] }} · {{ tool.name }}</li>
                      </ul>
                      <small v-if="step.inferred" class="empty">旧记录按同一任务内的调用时间关联。</small>
                      <p v-if="step.call.error" class="model-error">{{ step.call.error }}</p>
                      <details v-if="step.call.output_message?.content?.trim()">
                        <summary>查看本次模型输出</summary>
                        <pre>{{ step.call.output_message.content }}</pre>
                      </details>
                    </div>
                  </li>
                </ol>
              </section>
              <section v-if="selectedNode.kind !== 'callback'">
                <h3>{{ selectedNode.kind === 'agent' ? '用户输入' : selectedNode.kind === 'a2a' ? '委派内容' : '工具入参' }}</h3>
                <pre>{{ formatValue(selectedNode.input) }}</pre>
              </section>
              <details v-else class="technical"><summary>查看原始回调参数</summary><pre>{{ formatValue(selectedNode.input) }}</pre></details>
              <section>
                <h3>{{ selectedNode.kind === 'mcp' ? '工具返回' : selectedNode.kind === 'callback' ? '回调结果' : 'Agent 回复' }}</h3>
                <pre>{{ formatValue(selectedNode.output) }}</pre>
              </section>
              <details v-if="selectedNode.taskId || selectedNode.spanId || selectedNode.serverUrl" class="technical">
                <summary>追踪信息</summary>
                <dl>
                  <template v-if="selectedNode.taskId"><dt>任务 ID</dt><dd>{{ selectedNode.taskId }}</dd></template>
                  <template v-if="selectedNode.spanId"><dt>调用 ID</dt><dd>{{ selectedNode.spanId }}</dd></template>
                  <template v-if="selectedNode.serverUrl"><dt>MCP 服务</dt><dd>{{ selectedNode.serverUrl }}</dd></template>
                </dl>
              </details>
            </div>
          </article>
        </template>
        <div v-else class="empty-workspace">
          <el-empty v-if="!traceLoading && !roundsLoading" description="选择一轮对话查看调用树" />
        </div>
      </div>
    </div>
    <SessionInspectDrawer v-model="showSessionInfo" :session-id="sessionId" />
    <el-dialog v-model="callbackVisible" title="提交回调结果" width="520px" :close-on-click-modal="!callbackSubmitting">
      <el-input v-model="callbackData" type="textarea" :rows="6" placeholder="合法 JSON 数据" />
      <template #footer><el-button @click="callbackVisible=false" :disabled="callbackSubmitting">取消</el-button><el-button type="primary" :loading="callbackSubmitting" @click="sendCallback">提交并恢复</el-button></template>
    </el-dialog>
    <el-dialog v-model="tokenVisible" title="外部回调凭证" width="580px" @closed="callbackToken=''">
      <p>回调 URL</p><el-input :model-value="callbackURL" readonly />
      <p>X-Callback-Token（仅本次显示）</p><el-input :model-value="callbackToken" readonly />
      <p>POST JSON：<code>{"event_id":"unique-id","data":{}}</code></p>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import dayjs from 'dayjs'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Close } from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/auth'
import { taskRuntimeApi } from '@/api/taskRuntime'
import { taskStatusLabel as statusLabel, taskStatusType as statusType, isActiveTask } from '@/utils/taskStatus'
import { monitoringApi } from '@/api/monitoring'
import type { SessionGraphResponse } from '@/api/monitoring'
import type { LLMCall, TaskExecution, ToolCall } from '@/types'
import RunCallTree, { nodeStatusText } from './RunCallTree.vue'
import type { CallTreeNode } from './RunCallTree.vue'
import SessionInspectDrawer from './SessionInspectDrawer.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const callbackVisible = ref(false)
const callbackData = ref('{}')
const callbackSubmitting = ref(false)
const tokenVisible = ref(false)
const callbackToken = ref('')
const callbackURL = ref('')
let callbackEventID = ''
let callbackTarget = ''
const queryId = (value: unknown) => typeof value === 'string' ? value : ''
const sessionId = computed(() => queryId(route.query.session_id))
const linkedTaskId = computed(() => queryId(route.query.task_id))
const selectedTaskId = ref('')
const selectedNodeId = ref('')
const rounds = ref<TaskExecution[]>([])
const totalRounds = ref(0)
const page = ref(1)
const pageSize = 20
const roundsLoading = ref(false)
const traceLoading = ref(false)
const pageError = ref('')
const detailError = ref('')
const showSessionInfo = ref(false)
const showModelDetails = ref(false)
const graph = ref<SessionGraphResponse | null>(null)
const callsByTask = ref<Record<string, ToolCall[]>>({})
const modelCalls = ref<LLMCall[]>([])
const missingModelTasks = ref<string[]>([])
const rootTask = computed(() => graph.value?.tasks[0])
const allCalls = computed(() => Object.values(callsByTask.value).flat())
const callCount = computed(() => allCalls.value.length)
const a2aCount = computed(() => allCalls.value.filter(call => call.tool_type === 'a2a').length)
const mcpCount = computed(() => allCalls.value.filter(call => call.tool_type === 'mcp').length)
const failedCount = computed(() => allCalls.value.filter(call => call.status === 'failed').length
  + modelCalls.value.filter(call => !!call.error).length)
const reasoningCount = computed(() => modelCalls.value.filter(call => !!call.thinking_process?.trim()).length)
const summarizeUsage = (calls: LLMCall[]) => calls.reduce((sum, call) => ({
  tokens: sum.tokens + (call.total_tokens || 0),
  input: sum.input + (call.prompt_tokens || 0),
  output: sum.output + (call.completion_tokens || 0),
  cost: sum.cost + (call.cost || 0)
}), { tokens: 0, input: 0, output: 0, cost: 0 })
const totals = computed(() => summarizeUsage(modelCalls.value))
const metricText = (value: number) => modelCalls.value.length ? value.toLocaleString() : '—'
const formatDuration = (value: number) => value >= 1000 ? `${(value / 1000).toFixed(2)} s` : `${value} ms`
const formatCost = (value: number) => `$${value.toFixed(6)}`
const kindLabel = { agent: '入口 Agent', a2a: 'A2A 委派', mcp: 'MCP 工具', callback: '回调等待' }
const previewInput = (value: string) => value?.trim().split(/\r?\n\s*\r?\n/, 1)[0] || '未保存输入'
const roundLabel = (round: TaskExecution) =>
  `${dayjs(round.start_time).format('MM-DD HH:mm:ss')}  ·  ${statusLabel(round.status)}  ·  ${previewInput(round.user_input).slice(0, 80)}`
const formatValue = (value: unknown) =>
  value == null || value === '' ? '暂无记录' : typeof value === 'string' ? value : JSON.stringify(value, null, 2)

const treeData = computed(() => {
  const root = rootTask.value
  if (!root) return { nodes: [], unmatched: 0 }
  const childrenBySpan = new Map<string, TaskExecution[]>()
  const tasks = graph.value?.tasks || []
  for (const task of tasks.slice(1)) {
    const span = task.result?.parent_span_id
    if (span) childrenBySpan.set(span, [...(childrenBySpan.get(span) || []), task])
  }
  const seenTasks = new Set<string>()
  const buildChildren = (task: TaskExecution): CallTreeNode[] => {
    if (seenTasks.has(task.task_id)) return []
    seenTasks.add(task.task_id)
    const calls = callsByTask.value[task.task_id] || []
    const waits = new Map<string, ToolCall>()
    for (const call of calls) {
      if (call.tool_type === 'callback' && call.input?.kind === 'a2a_task' && typeof call.input.callback_id === 'string' && call.input.callback_id) {
        waits.set(call.input.callback_id, call)
      }
    }
    const mergedWaitIds = new Set(calls.filter(call => call.tool_type === 'a2a' && waits.has(call.input?.callback_id)).map(call => waits.get(call.input?.callback_id)?.id))
    return calls.filter(call => !mergedWaitIds.has(call.id)).map(call => {
      const children = call.tool_type === 'a2a' ? childrenBySpan.get(call.span_id) || [] : []
      const childStatus = children[0]?.status
      const internalWait = call.tool_type === 'a2a' ? waits.get(call.input?.callback_id) : undefined
      return {
      id: call.id,
      kind: call.tool_type,
      name: call.tool_type === 'callback' ? call.input?.kind === 'a2a_task' ? '等待子 Agent 完成' : call.input?.approval_id ? '人工审批' : '外部回调' : call.tool_name,
      status: internalWait && call.status === 'accepted' ? childStatus || internalWait.status : call.status,
      childStatus,
      delegationStatus: internalWait ? call.status : undefined,
      internalWait,
      duration: call.duration,
      input: call.tool_type === 'a2a' && typeof call.input?.message === 'string' ? call.input.message : call.input,
      output: call.output,
      error: call.error,
      spanId: call.span_id,
      taskId: task.task_id,
      serverUrl: call.server_url,
      usageTaskIds: children.map(child => child.task_id),
      children: children.flatMap(buildChildren)
      }
    })
  }
  const agentId = root.result?.agent_id
  const label = graph.value?.nodes.find(node => node.id === `agent:${agentId}`)?.label
  const node: CallTreeNode = {
    id: root.task_id, kind: 'agent', name: label && label !== agentId ? label : '入口 Agent',
    status: root.status, duration: root.duration, input: root.user_input, output: root.result?.response,
    error: root.error, taskId: root.task_id, spanId: root.root_span_id,
    usageTaskIds: [root.task_id], children: buildChildren(root)
  }
  return { nodes: [node], unmatched: tasks.length - seenTasks.size }
})
const tree = computed(() => treeData.value.nodes)
const unmatchedTasks = computed(() => treeData.value.unmatched)
const findPath = (nodes: CallTreeNode[], id: string): CallTreeNode[] => {
  for (const node of nodes) {
    if (node.id === id) return [node]
    const childPath = findPath(node.children, id)
    if (childPath.length) return [node, ...childPath]
  }
  return []
}
const nodePath = computed(() => selectedNodeId.value ? findPath(tree.value, selectedNodeId.value) : [])
const selectedNode = computed(() => nodePath.value[nodePath.value.length - 1])
const callbackInput = computed(() => (selectedNode.value?.internalWait?.input || selectedNode.value?.input || {}) as Record<string, unknown>)
const selectedAttempts = computed(() => {
  const node = selectedNode.value
  if (!node || !graph.value) return []
  if (graph.value.attempts_by_task) return (node.usageTaskIds || []).flatMap(id => graph.value?.attempts_by_task?.[id] || [])
  return node.kind === 'agent' ? graph.value.attempts || [] : []
})
const currentCallbackID = computed(() => String(callbackInput.value.callback_id || ''))
const openCallback = () => {
  callbackTarget = currentCallbackID.value
  callbackEventID = crypto.randomUUID()
  callbackData.value = '{}'
  callbackVisible.value = true
}
const sendCallback = async () => {
  let data: unknown
  try { data = JSON.parse(callbackData.value) } catch { ElMessage.warning('请输入合法 JSON'); return }
  if (callbackSubmitting.value) return
  callbackSubmitting.value = true
  try {
    await taskRuntimeApi.callback(callbackTarget, callbackEventID, data)
    callbackVisible.value = false
    ElMessage.success('回调已受理')
    await refresh()
  } finally { callbackSubmitting.value = false }
}
const issueToken = async () => {
  const id = currentCallbackID.value
  const result = await taskRuntimeApi.issueToken(id)
  callbackURL.value = `${window.location.origin}/api/callbacks/${id}/events`
  callbackToken.value = result.token
  tokenVisible.value = true
}
const decideApproval = async (decision: 'approved'|'rejected') => {
  const id = String(callbackInput.value.approval_id || '')
  const digest = String(callbackInput.value.action_digest || '')
  if (!id || !digest) return
  let note = ''
  try {
    const result = await ElMessageBox.prompt(decision === 'approved' ? '确认批准当前所示动作？' : '驳回当前申请？', '人工审批', {
      inputPlaceholder: '可填写审批意见',
      inputValue: '',
    })
    if (typeof result !== 'object') return
    note = result.value || ''
  } catch { return }
  await taskRuntimeApi.decide(id, decision, digest, note)
  ElMessage.success('审批决定已提交')
  await refresh()
}
const cancelTask = async () => {
  const id = rootTask.value?.task_id
  if (!id) return
  try { await ElMessageBox.confirm('取消这个异步任务后，回调不会再恢复执行。', '取消任务', { type: 'warning' }) } catch { return }
  await taskRuntimeApi.cancel(id)
  await refresh()
}
const usageTaskIds = computed(() => new Set(selectedNode.value?.usageTaskIds || []))
const nodeModelCalls = computed(() => modelCalls.value.filter(call => usageTaskIds.value.has(call.task_id)))
const nodeUsage = computed(() => summarizeUsage(nodeModelCalls.value))
const nodeUsageIncomplete = computed(() => missingModelTasks.value.some(id => usageTaskIds.value.has(id)))
const toolLabel = { a2a: 'Agent 委派', mcp: 'MCP 工具', tool: '工具', callback: '回调等待' }
const nodeModelSteps = computed(() => nodeModelCalls.value.map((call, index, calls) => {
  const next = calls.slice(index + 1).find(row => row.task_id === call.task_id)
  const recorded = call.output_message?.requested_tools || []
  // Old rows stored output text only. Use the completed call window within the same Agent task.
  const timeMatched = recorded.length || !call.end_time || call.error ? [] :
    (callsByTask.value[call.task_id] || []).filter(tool => {
      const start = Date.parse(tool.start_time)
      return start >= Date.parse(call.end_time!) && (!next || start < Date.parse(next.start_time))
    }).map(tool => ({ kind: tool.tool_type, name: tool.tool_name }))
  const tools = recorded.length ? recorded : timeMatched
  const hasText = !!call.output_message?.content?.trim()
  const actions = [
    tools.some(tool => tool.kind === 'a2a') ? '发起 Agent 委派' : '',
    tools.some(tool => tool.kind !== 'a2a') ? '请求工具调用' : '',
    hasText ? (next || tools.length ? '生成文本' : '生成回复') : ''
  ].filter(Boolean)
  return { call, tools, inferred: timeMatched.length > 0,
    action: call.error ? '模型调用失败' : actions.join('、') || (call.end_time ? '未记录输出动作' : '模型调用中') }
}))

let roundsRequest = 0
let traceRequest = 0
const loadRounds = async (selectLatest = false) => {
  const requestId = ++roundsRequest
  roundsLoading.value = true
  pageError.value = ''
  try {
    if (!sessionId.value && linkedTaskId.value) {
      const task = await monitoringApi.getTask(linkedTaskId.value)
      if (requestId !== roundsRequest) return
      if (!task.session_id) {
        selectedTaskId.value = task.task_id
        return
      }
      await router.replace({ name: 'SessionGraph', query: { session_id: task.session_id, task_id: task.task_id } })
      return
    }
    if (!sessionId.value) return
    const data = await monitoringApi.listTasks({
      scope: 'session_roots', session_id: sessionId.value, limit: pageSize, offset: (page.value - 1) * pageSize
    })
    if (requestId !== roundsRequest) return
    rounds.value = data.tasks || []
    totalRounds.value = data.total
    if (selectLatest || !selectedTaskId.value) selectedTaskId.value = rounds.value[0]?.task_id || ''
  } catch {
    if (requestId === roundsRequest) pageError.value = '无法加载入口会话，请刷新。'
  } finally {
    if (requestId === roundsRequest) roundsLoading.value = false
  }
}

const loadTrace = async () => {
  const requestId = ++traceRequest
  const id = selectedTaskId.value
  traceLoading.value = !!id
  detailError.value = ''
  if (!id) return
  try {
    const data = await monitoringApi.getTaskGraph(id)
    if (requestId !== traceRequest) return
    if (!data.tasks?.length || (sessionId.value && data.session_id !== sessionId.value)) {
      detailError.value = '此任务不属于当前会话。'
      return
    }
    const [detail, usage] = await Promise.all([
      data.calls_by_task ? Promise.resolve([]) : Promise.allSettled(data.tasks.map(task => monitoringApi.getToolCalls(task.task_id))),
      Promise.allSettled(data.tasks.map(task => monitoringApi.getLLMCalls(task.task_id)))
    ])
    if (requestId !== traceRequest) return
    callsByTask.value = data.calls_by_task ?? Object.fromEntries(data.tasks.map((task, index) => {
      const row = detail[index]
      return [task.task_id, row.status === 'fulfilled' ? row.value || [] : []]
    }))
    modelCalls.value = usage.flatMap(row => row.status === 'fulfilled' ? row.value || [] : [])
      .sort((a, b) => Date.parse(a.start_time) - Date.parse(b.start_time))
    missingModelTasks.value = usage.flatMap((row, index) => row.status === 'rejected' ? [data.tasks[index].task_id] : [])
    graph.value = data
    if (detail.some(row => row.status === 'rejected')) detailError.value = '部分调用记录加载失败，请刷新。'
  } catch {
    if (requestId === traceRequest) detailError.value = '无法加载任务链，请刷新。'
  } finally {
    if (requestId === traceRequest) traceLoading.value = false
  }
}

const selectRound = (id: string) =>
  router.replace({ name: 'SessionGraph', query: { session_id: sessionId.value, task_id: id } })
const refresh = async () => {
  await loadRounds()
  await loadTrace()
}
watch(sessionId, () => {
  rounds.value = []
  totalRounds.value = 0
  showSessionInfo.value = false
  if (page.value !== 1) page.value = 1
}, { flush: 'sync' })
watch([sessionId, linkedTaskId], () => {
  selectedTaskId.value = linkedTaskId.value
  void loadRounds()
}, { immediate: true })
watch(page, () => loadRounds(true))
watch([selectedTaskId, sessionId], () => {
  graph.value = null
  callsByTask.value = {}
  modelCalls.value = []
  missingModelTasks.value = []
  selectedNodeId.value = ''
  showModelDetails.value = false
  void loadTrace()
}, { immediate: true })

let timer: ReturnType<typeof setInterval> | undefined
const startPolling = () => {
  if (timer) return
  timer = setInterval(() => {
    if (!roundsLoading.value && sessionId.value) void loadRounds()
    if (!traceLoading.value && graph.value?.tasks.some(task => isActiveTask(task.status))) void loadTrace()
  }, 15000)
}
const stopPolling = () => { if (timer) clearInterval(timer); timer = undefined }
onMounted(startPolling)
onActivated(startPolling)
onDeactivated(stopPolling)
onUnmounted(stopPolling)
</script>

<style scoped>
.session-runs { height: 100%; min-width: 0; display: flex; flex-direction: column; }
.session-content { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.page-toolbar, .actions, .round-bar, .node-title, .node-meta {
  display: flex; align-items: center; gap: 10px;
}
.page-toolbar { justify-content: space-between; margin-bottom: 9px; flex-wrap: wrap; }
.back-link { color: var(--el-color-primary); text-decoration: none; font-size: 14px; }
.back-link:hover { text-decoration: underline; }
.round-bar { padding: 8px 12px; flex-wrap: wrap; margin-bottom: 9px; flex-shrink: 0; }
.round-caption { display: flex; gap: 8px; align-items: baseline; }
.round-caption label { font-size: 14px; font-weight: 600; }
.round-caption span, .panel-heading span, .empty, .node-meta, .technical {
  color: var(--el-text-color-secondary); font-size: 12px;
}
.round-select { width: min(520px, 100%); }
.round-bar, .tree-panel, .node-card, .metrics-panel {
  min-width: 0; background: var(--el-bg-color); border: 1px solid var(--el-border-color-light); border-radius: 9px;
}
.metrics-panel { margin-bottom: 9px; padding: 9px 12px; flex-shrink: 0; }
.metrics-header { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.metrics-header h2 { font-size: 15px; margin: 0; }
.metrics-header span, .metrics-grid dt, .metrics-grid small, .model-meta, .model-details summary span { font-size: 12px; color: var(--el-text-color-secondary); }
.metrics-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; margin: 7px 0 0; }
.metrics-grid > div { min-width: 0; padding: 5px 9px; border-radius: 5px; background: var(--el-fill-color-light); }
.metrics-grid dd { margin: 3px 0; font-size: 17px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.model-call { border-top: 1px solid var(--el-border-color-lighter); padding: 8px 0; margin-top: 5px; }
.model-row { display: flex; flex-wrap: wrap; gap: 4px 12px; align-items: baseline; margin-top: 4px; }
.model-error { color: var(--el-color-danger); }
.model-call pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 16rem; overflow: auto; }
@media (max-width: 700px) { .metrics-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
.workspace { flex: 1; position: relative; min-height: 360px; display: flex; }
.empty-workspace { flex: 1; min-height: 180px; }
.tree-panel { flex: 1; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
.panel-heading { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 11px 14px; border-bottom: 1px solid var(--el-border-color-lighter); }
.panel-heading h2, .node-title h2 { margin: 0; font-size: 16px; line-height: 1.4; overflow-wrap: anywhere; }
.canvas-area { flex: 1; min-height: 0; position: relative; }
.canvas-notice { position: absolute; top: 8px; left: 12px; font-size: 12px; color: var(--el-text-color-secondary); background: #fff; border-radius: 5px; padding: 6px 9px; margin: 0; }
.empty { margin: 10px 4px 2px; }
.node-card { position: absolute; z-index: 2; right: 10px; top: 8px; bottom: 10px; width: min(440px, calc(100% - 20px)); display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 8px 32px #20395724; }
.node-heading { position: relative; padding: 14px 38px 12px 16px; border-bottom: 1px solid var(--el-border-color-lighter); flex-shrink: 0; }
.close-detail { position: absolute; top: 10px; right: 10px; width: 28px; height: 28px; display: grid; place-items: center; font-size: 17px; color: var(--el-text-color-secondary); border: 0; border-radius: 6px; background: transparent; cursor: pointer; }
.close-detail:hover { color: var(--el-text-color-primary); background: var(--el-fill-color); }
.node-path { font-size: 12px; color: var(--el-text-color-secondary); margin-bottom: 6px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.node-title { flex-wrap: wrap; margin-bottom: 8px; }
.node-title h2 { font-size: 17px; }
.node-kind-tag, .node-status-tag { display: inline-flex; padding: 3px 7px; border-radius: 5px; font-size: 12px; font-weight: 500; background: #edf2f7; color: #526579; }
.node-status-tag.success { color: #15835b; background: #e7f5ee; }
.node-status-tag.primary { color: #2563b8; background: #e7f0ff; }
.node-status-tag.warning { color: #a66c12; background: #fff0d0; }
.node-status-tag.danger { color: #c64848; background: #fdecec; }
.node-body { display: grid; align-content: start; gap: 14px; padding: 14px 16px 18px; min-height: 0; overflow: auto; }
.node-body h3 { font-size: 13px; margin: 0 0 6px; }
.callback-section { padding: 12px; background: #f6f3fc; border: 1px solid #e4dbf3; border-radius: 8px; min-width: 0; }
.callback-section.approval { background: #fffbf1; border-color: #f0e1bc; }
.callback-description { font-size: 15px; font-weight: 600; color: var(--el-text-color-primary); margin: 7px 0 10px; overflow-wrap: anywhere; }
.callback-section > dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 6px 12px; margin: 9px 0; font-size: 12px; }
.callback-section > dl dt { color: var(--el-text-color-secondary); }
.callback-section > dl dd { margin: 0; overflow-wrap: anywhere; }
.callback-section .actions { flex-wrap: wrap; margin-top: 12px; gap: 6px; }
.callback-section .actions :deep(.el-button) { margin-left: 0; }
.callback-section summary { cursor: pointer; font-size: 12px; }
.approval-action { margin: 8px 0; }
.approval-action pre { margin-top: 6px; }
.callback-technical { margin-top: 10px; }
.node-usage-grid { display: flex; flex-wrap: wrap; gap: 7px; margin: 0; }
.node-usage-grid > div { flex: 1 1 auto; border-radius: 5px; background: var(--el-fill-color-light); padding: 6px 9px; }
.node-usage-grid dt, .node-usage-grid small { color: var(--el-text-color-secondary); font-size: 11px; }
.node-usage-grid dd { margin: 2px 0; color: var(--el-text-color-primary); font-weight: 600; font-variant-numeric: tabular-nums; }
.model-step-list, .step-tools { margin: 0; padding: 0; list-style: none; }
.model-step { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 8px; padding: 9px 0; border-bottom: 1px solid var(--el-border-color-lighter); }
.step-number { display: grid; place-items: center; width: 21px; height: 21px; border-radius: 50%; color: var(--el-color-primary-dark-2); background: var(--el-color-primary-light-9); font-size: 12px; }
.step-model, .step-metrics, .step-tools { color: var(--el-text-color-secondary); font-size: 12px; }
.step-model { margin-left: 7px; }
.step-metrics { display: flex; flex-wrap: wrap; gap: 5px 12px; margin: 4px 0; }
.model-step details { margin-top: 6px; font-size: 12px; }
.model-step summary { cursor: pointer; }
.node-body pre {
  margin: 0; padding: 11px 12px; background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter); border-radius: 6px; font-size: 13px;
  line-height: 1.6; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 20rem; overflow: auto;
}
.technical summary { cursor: pointer; width: fit-content; }
.technical dl { margin-bottom: 0; }
.technical dt { font-weight: 600; }
.technical dd { margin: 3px 0 7px; font-family: Consolas, monospace; overflow-wrap: anywhere; }
@media (max-width: 850px) { .workspace { min-height: 480px; } }
</style>
