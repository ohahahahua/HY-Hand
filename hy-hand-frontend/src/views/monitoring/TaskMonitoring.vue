<template>
  <div class="task-monitoring">
    <el-card class="toolbar-card">
      <div class="toolbar-row">
        <router-link :to="{ name: 'SessionMonitoring' }">← 返回运行记录</router-link>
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
      </div>
    </el-card>

    <el-card class="table-card">
      <el-table :data="tasks" v-loading="loading" @row-click="handleRowClick" style="cursor: pointer">
        <el-table-column prop="task_id" label="任务 ID" width="220">
          <template #default="{ row }">
            <span class="task-id-cell">{{ row.task_id || row.id }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="user_input" label="用户输入" min-width="200">
          <template #default="{ row }">
            <span class="user-input-cell">{{ truncateText(row.user_input || row.name || '-', 80) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)" size="small">{{ getStatusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="start_time" label="开始时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.start_time) }}
          </template>
        </el-table-column>
        <el-table-column prop="duration" label="耗时" width="120">
          <template #default="{ row }">
            {{ formatDuration(row.duration) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" @click.stop="handleViewDetail(row)">
              <el-icon><View /></el-icon>
              详情
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 任务详情对话框 -->
    <el-dialog
      v-model="detailDialogVisible"
      :title="`任务详情 - ${currentTask?.task_id || currentTask?.id || ''}`"
      width="1000px"
      :fullscreen="isMobile"
      destroy-on-close
    >
      <el-tabs v-model="activeTab">
        <!-- 基本信息 -->
        <el-tab-pane label="基本信息" name="basic">
          <el-descriptions v-if="currentTask" :column="isMobile ? 1 : 2" border>
            <el-descriptions-item label="任务 ID">{{ currentTask.task_id || currentTask.id }}</el-descriptions-item>
            <el-descriptions-item label="状态">
              <el-tag :type="getStatusType(currentTask.status)">
                {{ getStatusText(currentTask.status) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="用户输入" :span="2">
              {{ currentTask.user_input || currentTask.name || '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="Root Span ID">
              <code class="mono-text">{{ currentTask.root_span_id || '-' }}</code>
            </el-descriptions-item>
            <el-descriptions-item label="耗时">
              {{ formatDuration(currentTask.duration) }}
            </el-descriptions-item>
            <el-descriptions-item label="开始时间">
              {{ formatTime(currentTask.start_time) }}
            </el-descriptions-item>
            <el-descriptions-item label="结束时间">
              {{ currentTask.end_time ? formatTime(currentTask.end_time) : '-' }}
            </el-descriptions-item>
            <el-descriptions-item v-if="currentTask.error" label="错误信息" :span="2">
              <el-alert :title="currentTask.error" type="error" :closable="false" />
            </el-descriptions-item>
          </el-descriptions>
        </el-tab-pane>

        <!-- 调用链 -->
        <el-tab-pane label="调用链" name="trace">
          <div v-loading="traceLoading" class="trace-container">
            <!-- 统计摘要 -->
            <div class="trace-summary" v-if="traceNodes.length > 0">
              <div class="trace-summary-item" v-if="traceSummary.llmCount > 0">
                <span class="summary-dot summary-dot-llm"></span>
                LLM {{ traceSummary.llmCount }}
              </div>
              <div class="trace-summary-item" v-if="traceSummary.mcpCount > 0">
                <span class="summary-dot summary-dot-mcp"></span>
                MCP {{ traceSummary.mcpCount }}
              </div>
              <div class="trace-summary-item" v-if="traceSummary.a2aCount > 0">
                <span class="summary-dot summary-dot-a2a"></span>
                A2A {{ traceSummary.a2aCount }}
              </div>
              <div class="trace-summary-divider" v-if="traceSummary.totalTokens > 0 || traceSummary.totalCost > 0"></div>
              <div class="trace-summary-item trace-summary-metric" v-if="traceSummary.totalTokens > 0">
                {{ traceSummary.totalTokens.toLocaleString() }} tokens
              </div>
              <div class="trace-summary-item trace-summary-metric" v-if="traceSummary.totalCost > 0">
                ${{ traceSummary.totalCost.toFixed(4) }}
              </div>
              <div class="trace-summary-item trace-summary-metric" v-if="currentTask?.duration">
                {{ formatDuration(currentTask.duration) }}
              </div>
            </div>

            <!-- 调用树 -->
            <div class="trace-tree" v-if="traceTree.length > 0">
              <trace-node-component
                v-for="(node, idx) in traceTree"
                :key="node.id"
                :node="node"
                :depth="0"
                :is-last="idx === traceTree.length - 1"
                :task-start-time="currentTask?.start_time"
                :task-total-duration="currentTask?.duration || 0"
                @view-detail="handleTraceNodeDetail"
              />
            </div>

            <el-empty v-else-if="!traceLoading" description="暂无调用记录" />
          </div>
        </el-tab-pane>

        <!-- Agent 调用 -->
        <el-tab-pane label="Agent 调用" name="agent">
          <el-table :data="agentCalls" v-loading="agentCallsLoading">
            <el-table-column prop="agent_name" label="Agent" width="180" />
            <el-table-column prop="span_id" label="Span ID" width="200">
              <template #default="{ row }">
                <code class="mono-text">{{ truncateId(row.span_id) }}</code>
              </template>
            </el-table-column>
            <el-table-column prop="start_time" label="开始时间" width="180">
              <template #default="{ row }">
                {{ formatTime(row.start_time) }}
              </template>
            </el-table-column>
            <el-table-column prop="duration" label="耗时" width="120">
              <template #default="{ row }">
                {{ formatDuration(row.duration) }}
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
                ${{ row.cost?.toFixed(4) || '0.0000' }}
              </template>
            </el-table-column>
            <el-table-column prop="duration" label="耗时" width="100">
              <template #default="{ row }">
                {{ formatDuration(row.duration) }}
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

        <!-- 工具调用 -->
        <el-tab-pane label="工具调用" name="tool">
          <el-table :data="toolCalls" v-loading="toolCallsLoading">
            <el-table-column prop="tool_type" label="类型" width="100">
              <template #default="{ row }">
                <el-tag :type="row.tool_type === 'mcp' ? 'warning' : 'success'" size="small">
                  {{ row.tool_type === 'mcp' ? 'MCP' : 'A2A' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="tool_name" label="工具名" min-width="180" />
            <el-table-column prop="status" label="状态" width="100">
              <template #default="{ row }">
                <el-tag :type="getStatusType(row.status)" size="small">
                  {{ getStatusText(row.status) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="duration" label="耗时" width="100">
              <template #default="{ row }">
                {{ formatDuration(row.duration) }}
              </template>
            </el-table-column>
            <el-table-column label="操作" min-width="200">
              <template #default="{ row }">
                <el-button size="small" @click="viewJson('工具调用输入', row.input)">输入</el-button>
                <el-button v-if="row.output" size="small" @click="viewText('工具调用输出', row.output)">输出</el-button>
                <el-button v-if="row.error" size="small" type="danger" @click="viewText('错误信息', row.error)">错误</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-dialog>

    <!-- JSON / 文本查看对话框 -->
    <el-dialog v-model="jsonDialogVisible" :title="jsonDialogTitle" width="800px">
      <pre class="detail-pre">{{ jsonContent }}</pre>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, onActivated, onDeactivated, h, defineComponent, resolveComponent } from 'vue'
import type { PropType, VNode } from 'vue'
import { ElMessage, ElTag, ElButton, ElTooltip } from 'element-plus'
import { Refresh, View } from '@element-plus/icons-vue'
import dayjs from 'dayjs'
import { monitoringApi } from '@/api/monitoring'
import type { TaskExecution, AgentCall, LLMCall, ToolCall } from '@/types'

// ==================== 追踪节点类型 ====================

/**
 * [做什么] 统一的追踪节点类型，用于构建调用树
 * [关键逻辑] 将 LLMCall / ToolCall / AgentCall 统一为 TraceNode，支持 SpanID/ParentSpanID 树构建
 * [陷阱提示] LLMCall 没有 parent_span_id，需要按 task 级别作为根节点的直接子节点
 */
interface TraceNode {
  id: string
  spanId: string
  parentSpanId?: string
  type: 'llm' | 'mcp' | 'a2a' | 'agent' | 'callback'
  name: string
  subtitle?: string
  status: string
  startTime: string
  endTime?: string
  duration?: number
  error?: string
  children: TraceNode[]
  // LLM 专有
  provider?: string
  model?: string
  totalTokens?: number
  cost?: number
  inputMessages?: any[]
  outputMessage?: any
  thinkingProcess?: string
  // Tool 专有
  toolName?: string
  toolType?: string
  input?: any
  output?: string
  serverUrl?: string
  agentId?: string
  // Agent 专有
  agentName?: string
}

// ==================== 颜色与配置常量 ====================

const TYPE_COLORS: Record<string, string> = {
  llm: '#409EFF',
  mcp: '#E6A23C',
  a2a: '#67C23A',
  callback: '#E6A23C',
  agent: '#909399'
}

const TYPE_BG_COLORS: Record<string, string> = {
  llm: '#ecf5ff',
  mcp: '#fdf6ec',
  a2a: '#f0f9eb',
  callback: '#fdf6ec',
  agent: '#f4f4f5'
}

const TYPE_LABELS: Record<string, string> = {
  llm: 'LLM',
  mcp: 'MCP',
  a2a: 'A2A',
  callback: '回调',
  agent: 'Agent'
}

const TYPE_ICONS: Record<string, string> = {
  llm: '🧠',
  mcp: '🔌',
  a2a: '🔗',
  callback: '⏳',
  agent: '🤖'
}

const STATUS_CONFIG: Record<string, { type: string; text: string }> = {
  running: { type: 'warning', text: '运行中' },
  completed: { type: 'success', text: '完成' },
  failed: { type: 'danger', text: '失败' },
  pending: { type: 'info', text: '待执行' },
  waiting_callback: { type: 'warning', text: '等待回调' },
  accepted: { type: 'info', text: '已受理' },
  registered: { type: 'info', text: '已注册' },
  timed_out: { type: 'danger', text: '已超时' },
  cancelled: { type: 'info', text: '已取消' },
  outcome_unknown: { type: 'warning', text: '待核实' }
}

// ==================== 递归追踪节点组件 ====================

/**
 * [做什么] 递归渲染追踪树节点，支持 L 型连线和双行卡片布局
 * [关键逻辑] 通过 isLast prop 控制连线样式（├── vs └──），depth 控制缩进
 * [陷阱提示] 需要通过 props 传递 taskTotalDuration，避免 DOM 查询
 */
const TraceNodeComponent = defineComponent({
  name: 'TraceNodeComponent',
  props: {
    node: { type: Object as PropType<TraceNode>, required: true },
    depth: { type: Number, default: 0 },
    isLast: { type: Boolean, default: false },
    taskStartTime: { type: String, default: '' },
    taskTotalDuration: { type: Number, default: 0 }
  },
  emits: ['viewDetail'],
  setup(props, { emit }) {
    const expanded = ref(true)
    const childComponent = resolveComponent('TraceNodeComponent')

    const getOffsetMs = () => {
      if (!props.taskStartTime || !props.node.startTime) return null
      const offset = new Date(props.node.startTime).getTime() - new Date(props.taskStartTime).getTime()
      return offset >= 0 ? offset : null
    }

    return () => {
      const node = props.node
      const color = TYPE_COLORS[node.type] || TYPE_COLORS.agent
      const bgColor = TYPE_BG_COLORS[node.type] || TYPE_BG_COLORS.agent
      const stCfg = STATUS_CONFIG[node.status] || STATUS_CONFIG.pending
      const hasChildren = node.children && node.children.length > 0
      const offsetMs = getOffsetMs()

      // === 第一行：类型 + 名称 + 状态 ===
      const row1Parts = [
        // 展开/折叠
        hasChildren
          ? h('span', {
              class: 'tn-toggle',
              onClick: (e: Event) => { e.stopPropagation(); expanded.value = !expanded.value }
            }, expanded.value ? '▾' : '▸')
          : h('span', { class: 'tn-toggle tn-toggle-leaf' }),

        // 类型标记（彩色小圆点 + 标签）
        h('span', {
          class: 'tn-type-badge',
          style: { background: bgColor, color, borderColor: color }
        }, [
          h('span', { class: 'tn-type-icon' }, TYPE_ICONS[node.type] || ''),
          h('span', { class: 'tn-type-label' }, TYPE_LABELS[node.type] || '')
        ]),

        // 名称
        h('span', { class: 'tn-name' }, node.name),

        // 状态
        h(ElTag, {
          type: stCfg.type as any,
          size: 'small',
          class: 'tn-status'
        }, () => stCfg.text),

        // 耗时（高亮显示）
        node.duration != null
          ? h('span', {
              class: 'tn-duration',
              style: { background: bgColor, color }
            }, formatDurationFn(node.duration))
          : null,

        // 详情按钮
        h(ElButton, {
          size: 'small',
          text: true,
          type: 'primary',
          class: 'tn-detail-btn',
          onClick: (e: Event) => { e.stopPropagation(); emit('viewDetail', node) }
        }, () => '详情')
      ]

      // === 第二行：元数据 ===
      const row2Parts = []

      // Span ID
      row2Parts.push(
        h(ElTooltip, { content: `Span: ${node.spanId}`, placement: 'top' }, () =>
          h('code', { class: 'tn-meta-code' }, node.spanId.substring(0, 8))
        )
      )

      // 时间偏移
      if (offsetMs != null) {
        row2Parts.push(h('span', { class: 'tn-meta-offset' }, `+${formatDurationFn(offsetMs)}`))
      }

      // 副标题（server URL / agent ID）
      if (node.subtitle) {
        row2Parts.push(
          h(ElTooltip, { content: node.subtitle, placement: 'top' }, () =>
            h('span', { class: 'tn-meta-sub' }, truncateTextFn(node.subtitle!, 40))
          )
        )
      }

      // LLM 专有：tokens + cost
      if (node.type === 'llm') {
        if (node.totalTokens) {
          row2Parts.push(h('span', { class: 'tn-meta-tokens' }, `${node.totalTokens.toLocaleString()} tokens`))
        }
        if (node.cost && node.cost > 0) {
          row2Parts.push(h('span', { class: 'tn-meta-cost' }, `$${node.cost.toFixed(4)}`))
        }
      }

      // === 甘特条：相对时间轴 ===
      let ganttBar = null
      if (props.taskTotalDuration > 0 && offsetMs != null && node.duration != null) {
        const leftPct = Math.min((offsetMs / props.taskTotalDuration) * 100, 100)
        const widthPct = Math.max(Math.min((node.duration / props.taskTotalDuration) * 100, 100 - leftPct), 0.5)
        ganttBar = h('div', { class: 'tn-gantt-track' }, [
          h('div', {
            class: 'tn-gantt-bar',
            style: {
              left: `${leftPct}%`,
              width: `${widthPct}%`,
              background: node.status === 'failed' ? '#f56c6c' : color
            }
          })
        ])
      }

      // === 错误信息 ===
      const errorBlock = node.error
        ? h('div', { class: 'tn-error' }, [
            h('span', null, '⚠ '),
            h('span', null, node.error)
          ])
        : null

      // === 子节点 ===
      const childrenBlock: VNode | null = hasChildren && expanded.value
        ? h('div', { class: 'tn-children' },
            node.children.map((child, idx) =>
              h(childComponent, {
                key: child.id,
                node: child,
                depth: props.depth + 1,
                isLast: idx === node.children.length - 1,
                taskStartTime: props.taskStartTime,
                taskTotalDuration: props.taskTotalDuration,
                onViewDetail: (n: TraceNode) => emit('viewDetail', n)
              })
            )
          )
        : null

      // === 组装：连线 + 节点卡片 ===
      const connector = props.depth > 0
        ? h('div', { class: ['tn-connector', props.isLast ? 'tn-connector-last' : 'tn-connector-mid'] }, [
            h('div', { class: 'tn-connector-vert' }),
            h('div', { class: 'tn-connector-horiz' })
          ])
        : null

      const card = h('div', {
        class: 'tn-card',
        style: { borderLeftColor: color }
      }, [
        h('div', { class: 'tn-row1' }, row1Parts.filter(Boolean)),
        row2Parts.length > 0
          ? h('div', { class: 'tn-row2' }, row2Parts)
          : null,
        ganttBar,
        errorBlock
      ])

      return h('div', {
        class: ['tn-wrap', props.isLast ? 'tn-wrap-last' : '']
      }, [
        h('div', { class: 'tn-line-and-card' }, [connector, card].filter(Boolean)),
        childrenBlock
      ])
    }
  }
})

// ==================== 辅助函数 ====================

function formatDurationFn(ms?: number): string {
  if (ms == null) return '-'
  if (ms < 1000) return `${ms}ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(1)}s`
  const min = Math.floor(ms / 60000)
  const sec = ((ms % 60000) / 1000).toFixed(0)
  return `${min}m${sec}s`
}

function truncateTextFn(text: string, maxLen: number): string {
  if (!text) return '-'
  return text.length > maxLen ? text.substring(0, maxLen) + '...' : text
}

// ==================== 主组件逻辑 ====================

const isMobile = ref(window.innerWidth <= 768)
const onResize = () => { isMobile.value = window.innerWidth <= 768 }

const tasks = ref<TaskExecution[]>([])
const agentCalls = ref<AgentCall[]>([])
const llmCalls = ref<LLMCall[]>([])
const toolCalls = ref<ToolCall[]>([])
const loading = ref(false)
const agentCallsLoading = ref(false)
const llmCallsLoading = ref(false)
const toolCallsLoading = ref(false)
const traceLoading = ref(false)
const filterStatus = ref('')
const detailDialogVisible = ref(false)
const jsonDialogVisible = ref(false)
const jsonDialogTitle = ref('')
const jsonContent = ref('')
const activeTab = ref('trace')
const currentTask = ref<TaskExecution | null>(null)
const traceNodes = ref<TraceNode[]>([])

// 追踪统计
const traceSummary = computed(() => {
  let llmCount = 0, mcpCount = 0, a2aCount = 0, totalTokens = 0, totalCost = 0
  const walk = (nodes: TraceNode[]) => {
    for (const n of nodes) {
      if (n.type === 'llm') { llmCount++; totalTokens += n.totalTokens || 0; totalCost += n.cost || 0 }
      else if (n.type === 'mcp') mcpCount++
      else if (n.type === 'a2a') a2aCount++
      if (n.children) walk(n.children)
    }
  }
  walk(traceTree.value)
  return { llmCount, mcpCount, a2aCount, totalTokens, totalCost }
})

/**
 * [做什么] 将 LLMCall / ToolCall / AgentCall 转换为统一的 TraceNode
 * [关键逻辑] 根据 SpanID / ParentSpanID 构建父子关系树
 * [陷阱提示] LLMCall 无 parent_span_id 字段，默认挂在根节点下；需要按 start_time 排序保证时间顺序
 */
function buildTraceTree(
  llms: LLMCall[],
  tools: ToolCall[],
  agents: AgentCall[],
  _rootSpanId?: string
): TraceNode[] {
  const allNodes: TraceNode[] = []

  for (const l of llms) {
    allNodes.push({
      id: l.id, spanId: l.span_id, parentSpanId: undefined,
      type: 'llm', name: `${l.provider}/${l.model}`,
      status: l.error ? 'failed' : (l.end_time ? 'completed' : 'running'),
      startTime: l.start_time, endTime: l.end_time, duration: l.duration,
      error: l.error, children: [],
      provider: l.provider, model: l.model,
      totalTokens: l.total_tokens, cost: l.cost,
      inputMessages: l.input_messages, outputMessage: l.output_message,
      thinkingProcess: l.thinking_process
    })
  }

  for (const t of tools) {
    allNodes.push({
      id: t.id, spanId: t.span_id, parentSpanId: t.parent_span_id,
      type: t.tool_type,
      name: t.tool_name,
      subtitle: t.tool_type === 'mcp' ? t.server_url : t.agent_id,
      status: t.status,
      startTime: t.start_time, endTime: t.end_time, duration: t.duration,
      error: t.error, children: [],
      toolName: t.tool_name, toolType: t.tool_type,
      input: t.input, output: t.output,
      serverUrl: t.server_url, agentId: t.agent_id
    })
  }

  for (const a of agents) {
    allNodes.push({
      id: a.id, spanId: a.span_id, parentSpanId: a.parent_span_id,
      type: 'agent', name: a.agent_name, subtitle: a.agent_id,
      status: a.error ? 'failed' : (a.end_time ? 'completed' : 'running'),
      startTime: a.start_time, endTime: a.end_time, duration: a.duration,
      error: a.error, children: [],
      agentName: a.agent_name, agentId: a.agent_id,
      input: a.input, output: a.output as any
    })
  }

  const spanMap = new Map<string, TraceNode>()
  for (const node of allNodes) spanMap.set(node.spanId, node)

  const roots: TraceNode[] = []
  for (const node of allNodes) {
    if (node.parentSpanId && spanMap.has(node.parentSpanId)) {
      spanMap.get(node.parentSpanId)!.children.push(node)
    } else {
      roots.push(node)
    }
  }

  const sortByTime = (nodes: TraceNode[]) => {
    nodes.sort((a, b) => new Date(a.startTime).getTime() - new Date(b.startTime).getTime())
    for (const n of nodes) { if (n.children.length > 0) sortByTime(n.children) }
  }
  sortByTime(roots)
  return roots
}

const traceTree = computed(() => {
  return buildTraceTree(llmCalls.value, toolCalls.value, agentCalls.value, currentTask.value?.root_span_id)
})

// ==================== 数据加载 ====================

const loadTasks = async () => {
  loading.value = true
  try {
    const params: any = { limit: 100 }
    if (filterStatus.value) params.status = filterStatus.value
    const res = await monitoringApi.listTasks(params)
    tasks.value = res.tasks || []
  } catch { ElMessage.error('加载任务列表失败') }
  finally { loading.value = false }
}

const handleViewDetail = async (task: TaskExecution) => {
  currentTask.value = task
  activeTab.value = 'trace'
  detailDialogVisible.value = true

  traceLoading.value = true
  agentCallsLoading.value = true
  llmCallsLoading.value = true
  toolCallsLoading.value = true

  const taskId = task.task_id || task.id

  const [agentRes, llmRes, toolRes] = await Promise.allSettled([
    monitoringApi.getAgentCalls(taskId),
    monitoringApi.getLLMCalls(taskId),
    monitoringApi.getToolCalls(taskId)
  ])

  agentCalls.value = agentRes.status === 'fulfilled' ? agentRes.value : []
  if (agentRes.status === 'rejected') ElMessage.error('加载 Agent 调用失败')
  agentCallsLoading.value = false

  llmCalls.value = llmRes.status === 'fulfilled' ? llmRes.value : []
  if (llmRes.status === 'rejected') ElMessage.error('加载 LLM 调用失败')
  llmCallsLoading.value = false

  toolCalls.value = toolRes.status === 'fulfilled' ? toolRes.value : []
  if (toolRes.status === 'rejected') ElMessage.error('加载工具调用失败')
  toolCallsLoading.value = false

  traceNodes.value = [
    ...llmCalls.value.map(l => ({ id: l.id } as TraceNode)),
    ...toolCalls.value.map(t => ({ id: t.id } as TraceNode)),
    ...agentCalls.value.map(a => ({ id: a.id } as TraceNode))
  ]
  traceLoading.value = false
}

const handleRowClick = (row: TaskExecution) => { handleViewDetail(row) }

// ==================== 追踪节点详情 ====================

const handleTraceNodeDetail = (node: TraceNode) => {
  const parts: string[] = []

  if (node.type === 'llm') {
    parts.push(`=== LLM 调用详情 ===`)
    parts.push(`Provider: ${node.provider}`)
    parts.push(`Model: ${node.model}`)
    parts.push(`Tokens: ${node.totalTokens?.toLocaleString() || '-'}`)
    parts.push(`Cost: $${node.cost?.toFixed(4) || '0.0000'}`)
    parts.push(`Duration: ${formatDurationFn(node.duration)}`)
    parts.push(`Span ID: ${node.spanId}`)
    parts.push('')
    if (node.inputMessages?.length) {
      parts.push(`--- 输入消息 (${node.inputMessages.length}) ---`)
      for (const [i, msg] of node.inputMessages.entries()) {
        parts.push(`[${i + 1}] ${msg.role}:`)
        parts.push(msg.content)
        parts.push('')
      }
    }
    if (node.outputMessage) {
      parts.push(`--- 输出消息 ---`)
      parts.push(`${node.outputMessage.role}: ${node.outputMessage.content}`)
      parts.push('')
    }
    if (node.thinkingProcess) { parts.push(`--- 思考过程 ---`); parts.push(node.thinkingProcess) }
    jsonDialogTitle.value = `LLM 调用 - ${node.name}`
  } else if (node.type === 'mcp' || node.type === 'a2a' || node.type === 'callback') {
    parts.push(`=== ${node.type === 'mcp' ? 'MCP 工具' : 'A2A Agent'} 调用详情 ===`)
    parts.push(`Name: ${node.name}`)
    if (node.serverUrl) parts.push(`Server URL: ${node.serverUrl}`)
    if (node.agentId) parts.push(`Agent ID: ${node.agentId}`)
    parts.push(`Status: ${node.status}`)
    parts.push(`Duration: ${formatDurationFn(node.duration)}`)
    parts.push(`Span ID: ${node.spanId}`)
    if (node.parentSpanId) parts.push(`Parent Span ID: ${node.parentSpanId}`)
    parts.push('')
    if (node.input) { parts.push(`--- 输入 ---`); parts.push(JSON.stringify(node.input, null, 2)); parts.push('') }
    if (node.output) { parts.push(`--- 输出 ---`); parts.push(node.output) }
    jsonDialogTitle.value = `${node.type === 'mcp' ? 'MCP 工具' : 'A2A 调用'} - ${node.name}`
  } else {
    parts.push(`=== Agent 调用详情 ===`)
    parts.push(`Agent: ${node.agentName || node.name}`)
    if (node.agentId) parts.push(`Agent ID: ${node.agentId}`)
    parts.push(`Status: ${node.status}`)
    parts.push(`Duration: ${formatDurationFn(node.duration)}`)
    parts.push(`Span ID: ${node.spanId}`)
    if (node.parentSpanId) parts.push(`Parent Span ID: ${node.parentSpanId}`)
    parts.push('')
    if (node.input) { parts.push(`--- 输入 ---`); parts.push(JSON.stringify(node.input, null, 2)); parts.push('') }
    if (node.output) { parts.push(`--- 输出 ---`); parts.push(typeof node.output === 'string' ? node.output : JSON.stringify(node.output, null, 2)) }
    jsonDialogTitle.value = `Agent 调用 - ${node.name}`
  }

  if (node.error) { parts.push(''); parts.push(`--- 错误 ---`); parts.push(node.error) }
  jsonContent.value = parts.join('\n')
  jsonDialogVisible.value = true
}

// ==================== 通用方法 ====================

const viewJson = (title: string, data: any) => {
  jsonDialogTitle.value = title
  jsonContent.value = JSON.stringify(data, null, 2)
  jsonDialogVisible.value = true
}

const viewText = (title: string, text: string) => {
  jsonDialogTitle.value = title
  jsonContent.value = text
  jsonDialogVisible.value = true
}

const viewMessages = (title: string, messages: any[]) => {
  jsonDialogTitle.value = title
  jsonContent.value = messages.map((m, i) => `[${i + 1}] ${m.role}:\n${m.content}`).join('\n\n---\n\n')
  jsonDialogVisible.value = true
}

const viewMessage = (title: string, message: any) => {
  jsonDialogTitle.value = title
  jsonContent.value = `${message.role}:\n${message.content}`
  jsonDialogVisible.value = true
}

const viewThinking = (thinking: string) => {
  jsonDialogTitle.value = '思考过程'
  jsonContent.value = thinking
  jsonDialogVisible.value = true
}

const formatTime = (time: string) => dayjs(time).format('YYYY-MM-DD HH:mm:ss')
const formatDuration = formatDurationFn
const truncateText = (text: string, maxLen: number) => truncateTextFn(text, maxLen)
const truncateId = (id: string) => !id ? '-' : (id.length > 12 ? id.substring(0, 12) + '...' : id)

const getStatusType = (status: string) => {
  const m: Record<string, any> = { pending: 'info', running: 'warning', completed: 'success', failed: 'danger' }
  return m[status] || 'info'
}

const getStatusText = (status: string) => {
  const m: Record<string, string> = { pending: '等待中', running: '运行中', completed: '已完成', failed: '失败' }
  return m[status] || status
}

// ==================== 轮询 ====================

let pollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 5000

const startPolling = () => { stopPolling(); pollTimer = setInterval(loadTasks, POLL_INTERVAL) }
const stopPolling = () => { if (pollTimer) { clearInterval(pollTimer); pollTimer = null } }

const handleVisibilityChange = () => {
  if (document.visibilityState === 'visible') { loadTasks(); startPolling() }
  else { stopPolling() }
}

onMounted(() => {
  loadTasks(); startPolling()
  window.addEventListener('resize', onResize)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})
onActivated(() => { loadTasks(); startPolling() })
onDeactivated(() => { stopPolling() })
onUnmounted(() => {
  stopPolling()
  window.removeEventListener('resize', onResize)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.task-monitoring { height: 100%; }
.toolbar-card { margin-bottom: 20px; }
.toolbar-row { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.table-card { height: calc(100% - 100px); }

.task-id-cell {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  color: #606266;
}

.user-input-cell { color: #303133; }

.mono-text {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  background: #f5f7fa;
  padding: 2px 6px;
  border-radius: 3px;
}

.detail-pre {
  background-color: #1e1e2e;
  color: #cdd6f4;
  padding: 16px;
  border-radius: 8px;
  font-family: 'SFMono-Regular', Consolas, 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
  word-break: break-word;
  white-space: pre-wrap;
  max-height: 600px;
  overflow: auto;
}

/* ==================== 统计摘要 ==================== */

.trace-container { min-height: 200px; }

.trace-summary {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  padding: 10px 16px;
  background: linear-gradient(135deg, #f5f7fa 0%, #fff 100%);
  border: 1px solid #ebeef5;
  border-radius: 8px;
}

.trace-summary-item {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: #606266;
  font-weight: 500;
}

.trace-summary-metric {
  font-family: 'SFMono-Regular', Consolas, monospace;
  color: #909399;
  font-weight: 400;
}

.trace-summary-divider {
  width: 1px;
  height: 16px;
  background: #dcdfe6;
}

.summary-dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.summary-dot-llm { background: #409EFF; }
.summary-dot-mcp { background: #E6A23C; }
.summary-dot-a2a { background: #67C23A; }

/* ==================== 调用树 ==================== */

.trace-tree {
  border: 1px solid #ebeef5;
  border-radius: 8px;
  padding: 16px;
  background: #fafbfc;
}

/* ==================== 树节点（render 函数内） ==================== */

/* 节点外层包裹 */
:deep(.tn-wrap) {
  position: relative;
  padding-left: 20px;
}

:deep(.tn-wrap:first-child) {
  padding-left: 0;
}

/* 非第一层需要缩进空间 */
:deep(.tn-children) {
  padding-left: 24px;
  position: relative;
}

/* 子节点容器的竖线（贯穿所有非最后子节点） */
:deep(.tn-children::before) {
  content: '';
  position: absolute;
  left: 11px;
  top: 0;
  bottom: 0;
  width: 1.5px;
  background: #dcdfe6;
}

/* 最后一个子节点之后不需要竖线延伸 */
:deep(.tn-wrap-last > .tn-children::before) {
  display: none;
}

/* 连线+卡片水平排列 */
:deep(.tn-line-and-card) {
  display: flex;
  align-items: flex-start;
  margin-bottom: 6px;
  position: relative;
}

/* L 型连接器 */
:deep(.tn-connector) {
  position: relative;
  width: 20px;
  min-height: 36px;
  flex-shrink: 0;
}

/* 竖线部分 */
:deep(.tn-connector-vert) {
  position: absolute;
  left: -13px;
  top: -6px;
  width: 1.5px;
  background: #dcdfe6;
}

/* 中间节点：竖线贯穿 */
:deep(.tn-connector-mid .tn-connector-vert) {
  height: calc(100% + 12px);
}

/* 最后节点：竖线只到水平线 */
:deep(.tn-connector-last .tn-connector-vert) {
  height: 24px;
}

/* 水平线部分 */
:deep(.tn-connector-horiz) {
  position: absolute;
  left: -13px;
  top: 18px;
  width: 13px;
  height: 1.5px;
  background: #dcdfe6;
}

/* 节点卡片 */
:deep(.tn-card) {
  flex: 1;
  min-width: 0;
  border-radius: 8px;
  background: #fff;
  border: 1px solid #e4e7ed;
  border-left: 3px solid #909399;
  padding: 8px 12px;
  transition: all 0.15s ease;
}

:deep(.tn-card:hover) {
  border-color: #c0c4cc;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}

/* 第一行 */
:deep(.tn-row1) {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: nowrap;
}

/* 第二行 */
:deep(.tn-row2) {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  flex-wrap: wrap;
}

/* 折叠按钮 */
:deep(.tn-toggle) {
  cursor: pointer;
  width: 14px;
  font-size: 12px;
  color: #909399;
  user-select: none;
  flex-shrink: 0;
  text-align: center;
  line-height: 1;
}

:deep(.tn-toggle:hover) { color: #409eff; }
:deep(.tn-toggle-leaf) { visibility: hidden; }

/* 类型标签 */
:deep(.tn-type-badge) {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 8px;
  border-radius: 10px;
  border: 1px solid;
  font-size: 11px;
  font-weight: 600;
  flex-shrink: 0;
  line-height: 1.4;
}

:deep(.tn-type-icon) { font-size: 12px; }
:deep(.tn-type-label) { white-space: nowrap; }

/* 名称 */
:deep(.tn-name) {
  font-weight: 500;
  font-size: 13px;
  color: #303133;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

/* 状态标签 */
:deep(.tn-status) { flex-shrink: 0; }

/* 耗时 */
:deep(.tn-duration) {
  font-size: 12px;
  font-weight: 600;
  padding: 1px 8px;
  border-radius: 10px;
  flex-shrink: 0;
  white-space: nowrap;
}

/* 详情按钮 */
:deep(.tn-detail-btn) {
  margin-left: auto;
  flex-shrink: 0;
}

/* 第二行元数据 */
:deep(.tn-meta-code) {
  font-family: 'SFMono-Regular', Consolas, monospace;
  font-size: 10px;
  color: #a8abb2;
  background: #f5f7fa;
  padding: 1px 5px;
  border-radius: 3px;
  cursor: pointer;
}

:deep(.tn-meta-offset) {
  font-size: 10px;
  color: #a8abb2;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

:deep(.tn-meta-sub) {
  font-size: 11px;
  color: #909399;
  cursor: pointer;
}

:deep(.tn-meta-sub:hover) {
  color: #606266;
}

:deep(.tn-meta-tokens) {
  font-size: 11px;
  color: #409eff;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

:deep(.tn-meta-cost) {
  font-size: 11px;
  color: #e6a23c;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

/* 甘特条 */
:deep(.tn-gantt-track) {
  height: 4px;
  background: #f0f2f5;
  border-radius: 2px;
  margin-top: 6px;
  position: relative;
  overflow: hidden;
}

:deep(.tn-gantt-bar) {
  position: absolute;
  top: 0;
  height: 100%;
  border-radius: 2px;
  min-width: 2px;
  opacity: 0.8;
  transition: all 0.3s ease;
}

/* 错误信息 */
:deep(.tn-error) {
  margin-top: 6px;
  padding: 4px 8px;
  background: #fef0f0;
  border: 1px solid #fde2e2;
  border-radius: 4px;
  font-size: 12px;
  color: #f56c6c;
  line-height: 1.4;
  word-break: break-word;
}

/* ==================== 根节点无缩进 ==================== */

/* 根节点不要左偏移 */
:deep(.trace-tree > .tn-wrap) {
  padding-left: 0;
}

/* 根节点之间的间距 */
:deep(.trace-tree > .tn-wrap + .tn-wrap) {
  margin-top: 4px;
}

/* ==================== 移动端适配 ==================== */

@media screen and (max-width: 768px) {
  .toolbar-row { flex-direction: column; }
  .toolbar-row .el-select { width: 100% !important; margin-right: 0 !important; }

  .table-card {
    height: auto;
    max-height: calc(100vh - 200px);
    overflow: auto;
  }

  .trace-summary { flex-wrap: wrap; gap: 8px; padding: 8px 12px; }

  :deep(.tn-children) { padding-left: 16px; }
  :deep(.tn-card) { padding: 6px 8px; }
  :deep(.tn-row1) { gap: 4px; flex-wrap: wrap; }
  :deep(.tn-name) { font-size: 12px; }
  :deep(.tn-row2) { display: none; }
  :deep(.tn-gantt-track) { display: none; }
}
</style>
