<script lang="ts">
import type { ToolCall } from '@/types'
import { taskStatusLabel } from '@/utils/taskStatus'

export interface CallTreeNode {
  id: string
  kind: 'agent' | 'a2a' | 'mcp' | 'callback'
  name: string
  status: string
  childStatus?: string
  delegationStatus?: string
  internalWait?: ToolCall
  duration?: number
  input?: unknown
  output?: unknown
  error?: string
  spanId?: string
  taskId?: string
  serverUrl?: string
  usageTaskIds?: string[]
  children: CallTreeNode[]
}

export const nodeStatusText = (node: CallTreeNode) => {
  if (node.kind === 'callback' && node.name === '人工审批') {
    if (['waiting_callback', 'registered'].includes(node.status)) return '待审批'
    if (typeof node.output === 'string') {
      try {
        const decision = JSON.parse(node.output)?.decision
        if (decision === 'approved') return '已同意'
        if (decision === 'rejected') return '已驳回'
      } catch { /* Older records may contain plain text. */ }
    }
  }
  if (node.kind === 'callback' && node.name !== '人工审批' && node.status === 'completed') return '已收到'
  return taskStatusLabel(node.status)
}
</script>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { Connection, FullScreen, Link, Stamp, Tools, UserFilled, ZoomIn, ZoomOut } from '@element-plus/icons-vue'

const props = defineProps<{ nodes: CallTreeNode[]; selectedId: string }>()
const emit = defineEmits<{ (event: 'select', id: string): void }>()
const width = 250
const height = 80
const columnGap = 68
const rowGap = 14
const viewport = ref<HTMLElement>()
const scale = ref(1)
const offset = ref({ x: 0, y: 0 })
const dragging = ref(false)
let userMoved = false
let detailShift = 0
let drag: { id: number; x: number; y: number; left: number; top: number; moved: boolean } | undefined
let observer: ResizeObserver | undefined

interface PositionedNode { node: CallTreeNode; x: number; y: number }
const layout = computed(() => {
  const nodes: PositionedNode[] = []
  const edges: { id: string; d: string }[] = []
  let nextRow = 0
  let maxDepth = 0
  const visit = (node: CallTreeNode, depth: number): PositionedNode => {
    maxDepth = Math.max(maxDepth, depth)
    const item = { node, x: depth * (width + columnGap), y: 0 }
    nodes.push(item)
    const children = node.children.map(child => visit(child, depth + 1))
    item.y = children.length ? (children[0].y + children[children.length - 1].y) / 2 : nextRow++ * (height + rowGap)
    for (const child of children) {
      const x = item.x + width
      const from = item.y + height / 2
      const to = child.y + height / 2
      edges.push({ id: child.node.id, d: `M ${x} ${from} C ${x + columnGap / 2} ${from}, ${child.x - columnGap / 2} ${to}, ${child.x} ${to}` })
    }
    return item
  }
  props.nodes.forEach(node => visit(node, 0))
  return { nodes, edges, width: maxDepth * (width + columnGap) + width, height: Math.max(1, nextRow) * (height + rowGap) - rowGap }
})
const clamp = (value: number) => Math.min(1.6, Math.max(0.02, value))
const revealSelected = () => {
  const el = viewport.value
  const item = layout.value.nodes.find(entry => entry.node.id === props.selectedId)
  if (!el || !item || el.clientWidth < 680) return
  const visibleRight = el.clientWidth - 466
  detailShift = Math.max(0, offset.value.x + (item.x + width) * scale.value - visibleRight)
  offset.value = { ...offset.value, x: offset.value.x - detailShift }
}
const fit = () => {
  const el = viewport.value
  if (!el || !el.clientWidth || !el.clientHeight) return
  const padding = 34
  scale.value = clamp(Math.min(1, (el.clientWidth - padding * 2) / layout.value.width, (el.clientHeight - padding * 2) / layout.value.height))
  offset.value = { x: (el.clientWidth - layout.value.width * scale.value) / 2, y: (el.clientHeight - layout.value.height * scale.value) / 2 }
  detailShift = 0
  userMoved = false
  revealSelected()
}
const zoomAt = (value: number, x?: number, y?: number) => {
  const el = viewport.value
  if (!el) return
  const cx = x ?? el.clientWidth / 2
  const cy = y ?? el.clientHeight / 2
  const next = clamp(value)
  const ratio = next / scale.value
  offset.value = { x: cx - (cx - offset.value.x) * ratio, y: cy - (cy - offset.value.y) * ratio }
  scale.value = next
  detailShift = 0
  userMoved = true
}
const wheel = (event: WheelEvent) => {
  const box = viewport.value?.getBoundingClientRect()
  if (box) zoomAt(scale.value * Math.exp(-event.deltaY * 0.0015), event.clientX - box.left, event.clientY - box.top)
}
const startPan = (event: PointerEvent) => {
  if (event.button !== 0 || (event.target as HTMLElement).closest('button')) return
  drag = { id: event.pointerId, x: event.clientX, y: event.clientY, left: offset.value.x, top: offset.value.y, moved: false }
  viewport.value?.setPointerCapture(event.pointerId)
}
const movePan = (event: PointerEvent) => {
  if (!drag || drag.id !== event.pointerId) return
  const dx = event.clientX - drag.x
  const dy = event.clientY - drag.y
  if (Math.abs(dx) + Math.abs(dy) > 4) drag.moved = true
  if (!drag.moved) return
  dragging.value = true
  userMoved = true
  detailShift = 0
  offset.value = { x: drag.left + dx, y: drag.top + dy }
}
const endPan = (event: PointerEvent) => {
  if (!drag || drag.id !== event.pointerId) return
  if (!drag.moved && event.type === 'pointerup') emit('select', '')
  drag = undefined
  dragging.value = false
}
const keyboardPan = (event: KeyboardEvent) => {
  if (event.target !== viewport.value) return
  const moves: Record<string, [number, number]> = { ArrowLeft: [60, 0], ArrowRight: [-60, 0], ArrowUp: [0, 60], ArrowDown: [0, -60] }
  const move = moves[event.key]
  if (!move) return
  event.preventDefault()
  offset.value = { x: offset.value.x + move[0], y: offset.value.y + move[1] }
  userMoved = true
  detailShift = 0
}
watch([() => layout.value.width, () => layout.value.height], () => { if (!userMoved) void nextTick(fit) })
watch(() => props.selectedId, () => {
  const el = viewport.value
  if (!el) return
  if (detailShift) {
    offset.value = { ...offset.value, x: offset.value.x + detailShift }
    detailShift = 0
  }
  revealSelected()
})
onMounted(() => {
  observer = new ResizeObserver(() => { if (!userMoved) fit() })
  if (viewport.value) observer.observe(viewport.value)
  fit()
})
onUnmounted(() => observer?.disconnect())

const kindLabel = { agent: '入口 Agent', a2a: 'A2A 委派', mcp: 'MCP 工具', callback: '外部回调' }
const icons = { agent: UserFilled, a2a: Connection, mcp: Tools, callback: Link }
const approval = (node: CallTreeNode) => node.kind === 'callback' && node.name === '人工审批'
const displayKind = (node: CallTreeNode) => node.kind === 'callback' ? node.name : kindLabel[node.kind]
const description = (node: CallTreeNode) => {
  if (node.kind === 'callback') {
    const input = node.input as { description?: string } | undefined
    if (input?.description) return input.description
  }
  return node.kind === 'a2a' ? node.name.replace(/\s+\[[a-z][a-z0-9_-]*@[\da-f]{10}\]$/i, '') : node.name
}
</script>

<template>
  <div class="canvas-shell">
    <div ref="viewport" class="diagram-viewport" :class="{ dragging }" role="region" aria-label="调用分支图" tabindex="0"
      @wheel.prevent="wheel" @pointerdown="startPan" @pointermove="movePan" @pointerup="endPan" @pointercancel="endPan" @keydown="keyboardPan">
      <div class="canvas-stage" :style="{ width: layout.width + 'px', height: layout.height + 'px', transform: 'translate(' + offset.x + 'px, ' + offset.y + 'px) scale(' + scale + ')' }">
        <svg class="connectors" :width="layout.width" :height="layout.height" aria-hidden="true">
          <path v-for="edge in layout.edges" :key="edge.id" :d="edge.d" />
        </svg>
        <button v-for="{ node, x, y } in layout.nodes" :key="node.id" type="button" class="diagram-node"
          :class="[node.kind, node.status, { approval: approval(node), selected: node.id === selectedId }]"
          :style="{ left: x + 'px', top: y + 'px', width: width + 'px', height: height + 'px' }"
          :aria-pressed="node.id === selectedId" :title="description(node)" @click="emit('select', node.id)">
          <span class="node-meta">
            <span class="node-kind"><span class="node-icon"><el-icon><component :is="approval(node) ? Stamp : icons[node.kind]" /></el-icon></span>{{ displayKind(node) }}</span>
            <span class="node-status" :class="[node.status, { rejected: nodeStatusText(node) === '已驳回' }]"><i />{{ nodeStatusText(node) }}</span>
          </span>
          <strong class="node-name">{{ description(node) }}</strong>
          <span v-if="node.internalWait && node.delegationStatus === 'accepted'" class="node-preview">上游等待 · 子任务 {{ taskStatusLabel(node.childStatus) }}</span>
          <span v-else-if="node.childStatus && node.childStatus !== node.status" class="node-preview">子任务：{{ taskStatusLabel(node.childStatus) }}</span>
        </button>
      </div>
    </div>
    <div class="canvas-tools" aria-label="画布控制">
      <button type="button" title="缩小" aria-label="缩小" @click="zoomAt(scale / 1.2)"><el-icon><ZoomOut /></el-icon></button>
      <span>{{ Math.round(scale * 100) }}%</span>
      <button type="button" title="放大" aria-label="放大" @click="zoomAt(scale * 1.2)"><el-icon><ZoomIn /></el-icon></button>
      <span class="tool-divider" />
      <button type="button" title="适应画布" aria-label="适应画布" @click="fit"><el-icon><FullScreen /></el-icon></button>
    </div>
    <span class="canvas-hint">拖动画布 · 滚轮缩放</span>
  </div>
</template>

<style scoped>
.canvas-shell { position: relative; width: 100%; height: 100%; min-height: 0; overflow: hidden; }
.diagram-viewport { position: absolute; inset: 0; overflow: hidden; cursor: grab; touch-action: none; background-color: #f8fafc; background-image: radial-gradient(#cbd5e1 0.8px, transparent 0.8px); background-size: 18px 18px; }
.diagram-viewport.dragging { cursor: grabbing; user-select: none; }
.diagram-viewport:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: -2px; }
.canvas-stage { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
.connectors { position: absolute; inset: 0; overflow: visible; pointer-events: none; }
.connectors path { fill: none; stroke: #a4b3c7; stroke-width: 1.6; }
.diagram-node { position: absolute; appearance: none; display: flex; flex-direction: column; gap: 4px; padding: 7px 10px; border: 1px solid #d9e2ed; border-radius: 9px; background: #fff; color: #243249; text-align: left; font: inherit; cursor: pointer; box-sizing: border-box; box-shadow: 0 2px 5px #1d355712; }
.diagram-node:hover { border-color: #7eabde; box-shadow: 0 3px 10px #1d35571c; }
.diagram-node.selected { border-color: #3275d4; box-shadow: 0 0 0 2px #3275d42e, 0 3px 10px #1d355718; }
.diagram-node:focus-visible { outline: 2px solid #3275d4; outline-offset: 2px; }
.node-meta, .node-kind, .node-status { display: flex; align-items: center; }
.node-meta { justify-content: space-between; gap: 5px; width: 100%; font-size: 12px; }
.node-kind { gap: 6px; color: #526579; font-weight: 500; white-space: nowrap; }
.node-icon { display: grid; place-items: center; width: 23px; height: 23px; border-radius: 5px; color: #3876c7; background: #e7f0ff; font-size: 15px; }
.mcp .node-icon { color: #0d806c; background: #e0f5ee; }
.callback .node-icon { color: #7252ba; background: #f0e9ff; }
.approval .node-icon { color: #a56a13; background: #fff1d6; }
.callback { border-color: #dcd1f3; }
.approval { border-color: #ead9b4; }
.callback.waiting_callback, .callback.registered { border-color: #b698e9; }
.approval.waiting_callback, .approval.registered { border-color: #dda847; }
.node-status { gap: 4px; color: #64748b; white-space: nowrap; font-size: 12px; }
.node-status i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; flex: none; }
.node-status.completed { color: #15835b; }
.node-status.running { color: #2563b8; }
.node-status.failed, .node-status.timed_out, .node-status.rejected { color: #c64848; }
.node-status.waiting_callback, .node-status.outcome_unknown, .node-status.retrying, .node-status.registered { color: #a66c12; }
.node-name { font-size: 15px; line-height: 1.2; width: 100%; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.node-preview { font-size: 11px; line-height: 1.2; color: #927026; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
.diagram-node:has(.node-preview) .node-name { -webkit-line-clamp: 1; }
.canvas-tools { position: absolute; left: 16px; bottom: 14px; display: flex; align-items: center; gap: 4px; padding: 5px; border: 1px solid #dbe3ee; border-radius: 8px; background: #fff; color: #516277; box-shadow: 0 2px 8px #1d355714; font-size: 13px; font-variant-numeric: tabular-nums; }
.canvas-tools button { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 5px; background: transparent; font-size: 18px; color: #526579; cursor: pointer; }
.canvas-tools button:hover { background: #eef4fb; color: #2c6cbd; }
.canvas-tools > span:not(.tool-divider) { min-width: 43px; text-align: center; }
.tool-divider { width: 1px; height: 20px; background: #e1e7ef; }
.canvas-hint { position: absolute; bottom: 24px; right: 18px; font-size: 12px; color: #78879a; pointer-events: none; }
@media (max-width: 640px) { .canvas-hint { display: none; } }
</style>
