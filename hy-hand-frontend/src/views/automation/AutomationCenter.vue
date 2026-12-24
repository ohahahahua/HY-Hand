<template>
  <div class="automation">
    <el-tabs v-model="tab">
      <el-tab-pane label="定时调度" name="schedules">
        <el-card>
          <template #header>
            <div class="section-heading">
              <div><h2>定时任务</h2><p>按指定时区向 Agent 发起任务，每次运行有独立会话。</p></div>
              <div class="actions">
                <el-button :loading="loading" @click="load">刷新</el-button>
                <el-button type="primary" @click="edit()">新建任务</el-button>
              </div>
            </div>
          </template>
          <el-table :data="rows" row-key="id" v-loading="loading" empty-text="暂无定时任务">
            <el-table-column label="名称" min-width="180">
              <template #default="{ row }">
                <strong>{{ row.name }}</strong>
                <small class="secondary">{{ agentName(row.agent_id) }} · {{ row.async ? '异步' : '同步' }}</small>
              </template>
            </el-table-column>
            <el-table-column label="频率" min-width="135">
              <template #default="{ row }"><code>{{ row.cron }}</code><small class="secondary">{{ row.timezone }}</small></template>
            </el-table-column>
            <el-table-column label="下次运行" min-width="160">
              <template #default="{ row }">{{ row.enabled ? formatTime(row.next_run_at, row.timezone) : '—' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="90">
              <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '已启用' : '已暂停' }}</el-tag></template>
            </el-table-column>
            <el-table-column label="操作" width="205">
              <template #default="{ row }">
                <el-button link type="primary" @click="edit(row)">编辑</el-button>
                <el-button link type="primary" @click="showRuns(row)">运行历史</el-button>
                <el-button link @click="toggle(row)">{{ row.enabled ? '暂停' : '启用' }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>
      <el-tab-pane label="Skill 接入" name="skill">
        <el-card>
          <template #header><div class="section-heading">
            <div><h2>HY-Hand Builder</h2><p>让支持 Skill 或 MCP 的客户端配置 Agent、部署工作流和管理定时任务。</p></div>
            <el-button type="primary" tag="a" :href="skillZip" download>下载 Skill</el-button>
          </div></template>
          <div class="setup">
            <h3>交给 Codex 或其他客户端</h3>
            <p>将下面的提示发给客户端。支持 Agent Skills 的客户端可以安装 ZIP。已接入 HY-Hand 管理 MCP 的客户端可以直接读取 Skill。</p>
            <pre>{{ prompt }}</pre>
            <el-button @click="copyPrompt">复制接入提示</el-button>
            <el-button link type="primary" tag="a" :href="skillGuide" target="_blank" rel="noreferrer">查看接入说明</el-button>
          </div>
        </el-card>
      </el-tab-pane>
    </el-tabs>

    <el-dialog v-model="editing" :title="selectedId ? '编辑定时任务' : '新建定时任务'" width="min(620px, 92vw)">
      <el-form label-position="top" @submit.prevent="save">
        <el-form-item label="任务名称" required><el-input v-model="form.name" maxlength="120" /></el-form-item>
        <el-form-item label="入口 Agent" required>
          <el-select v-model="form.agent_id" filterable :disabled="!!form.workflow" placeholder="选择入口 Agent" class="full">
            <el-option v-for="agent in agents" :key="agent.id" :label="agent.name" :value="agent.id" />
          </el-select>
        </el-form-item>
        <div class="form-row">
          <el-form-item label="Cron 表达式" required><el-input v-model="form.cron" placeholder="0 9 * * 1-5" /></el-form-item>
          <el-form-item label="时区" required><el-input v-model="form.timezone" placeholder="Asia/Shanghai" /></el-form-item>
        </div>
        <p class="field-hint">五段分别是分钟、小时、日、月、星期。示例每天 09:00 用 <code>0 9 * * *</code>，工作日用 <code>0 9 * * 1-5</code>。</p>
        <el-form-item label="每次发送给 Agent 的任务" required>
          <el-input v-model="form.message" type="textarea" :rows="4" maxlength="12000" />
        </el-form-item>
        <el-form-item label="本轮必须调用的 MCP 工具">
          <el-select v-model="form.required_tools" multiple filterable allow-create default-first-option
            class="full" placeholder="输入工具名后按 Enter，例如 order_due" />
        </el-form-item>
        <el-form-item label="异步执行"><el-switch v-model="form.async" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
        <p class="field-hint">暂停只影响未来触发。异步运行允许挂起与回调，上一轮未结束时不会启动下一轮。</p>
      </el-form>
      <template #footer><el-button @click="editing = false">取消</el-button><el-button type="primary" :loading="saving" @click="save">保存</el-button></template>
    </el-dialog>
    <el-drawer v-model="historyOpen" :title="historyTitle" size="min(720px, 96vw)">
      <el-table :data="runs" v-loading="runsLoading" empty-text="尚未触发">
        <el-table-column label="计划时间" min-width="145"><template #default="{ row }">{{ formatTime(row.scheduled_at, historyZone) }}</template></el-table-column>
        <el-table-column label="状态" width="105"><template #default="{ row }">{{ runLabel(row.status) }}</template></el-table-column>
        <el-table-column label="说明" min-width="155" prop="error" />
        <el-table-column label="会话" width="100">
          <template #default="{ row }"><router-link v-if="row.session_id" :to="{ name: 'SessionGraph', query: { session_id: row.session_id, task_id: row.task_id } }">查看</router-link><span v-else>—</span></template>
        </el-table-column>
      </el-table>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { http } from '@/api/request'
import { taskStatusLabel } from '@/utils/taskStatus'

interface AgentOption { id: string; name: string; is_system: boolean }
interface ScheduleConfig { name: string; agent_id: string; cron: string; timezone: string; message: string; enabled: boolean; async: boolean; required_tools: string[]; workflow?: string; revision?: string }
interface Schedule extends ScheduleConfig { id: string; next_run_at: string }
interface Run { id: string; scheduled_at: string; status: string; session_id?: string; task_id?: string; error?: string }

const tab = ref(new URLSearchParams(window.location.search).get('tab') === 'skill' ? 'skill' : 'schedules')
const rows = ref<Schedule[]>([])
const agents = ref<AgentOption[]>([])
const loading = ref(false)
const saving = ref(false)
const editing = ref(false)
const selectedId = ref('')
const empty = (): ScheduleConfig => ({
  name: '', agent_id: '', cron: '0 9 * * *',
  timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', message: '', enabled: false, async: false, required_tools: []
})
const form = ref(empty())
const historyOpen = ref(false)
const historyTitle = ref('')
const historyZone = ref('UTC')
const runs = ref<Run[]>([])
const runsLoading = ref(false)
let historyRequest = 0

const skillRoot = new URL('/skills/', window.location.origin)
const skillZip = new URL('hy-hand-builder.zip', skillRoot).href
const skillGuide = new URL('hy-hand-builder/INSTALL.txt', skillRoot).href
const prompt = `请安装并使用 HY-Hand Builder Skill。
安装包 ${skillZip}
接入说明 ${skillGuide}
如果已连接 hy_hand 管理 MCP，调用 get_builder_skill 读取最新规范，再用 list_schedules 查看现有定时任务。
如果支持 Agent Skills，按当前客户端的安装方式将 ZIP 中的 hy-hand-builder 目录安装到该客户端的 Skill 目录。
后续我给出执行对象、时间和任务内容后，请先核对 IANA 时区、Cron、入口 Agent 和工具授权，再用 configure_schedule 配置。请返回任务 ID 和下次执行时间。`

const copyPrompt = async () => {
  try {
    await navigator.clipboard.writeText(prompt)
    ElMessage.success('接入提示已复制')
  } catch {
    ElMessage.warning('无法访问剪贴板，可直接选中提示文本复制。')
  }
}
const agentName = (id: string) => agents.value.find(a => a.id === id)?.name || id
const runLabel = (status: string) => status === 'interrupted' ? '已中断' : taskStatusLabel(status)
const formatTime = (time: string, zone: string) => {
  try {
    return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'medium', timeZone: zone }).format(new Date(time))
  } catch { return '—' }
}
const load = async () => {
  loading.value = true
  try {
    const [schedules, allAgents] = await Promise.all([http.get<Schedule[]>('/schedules'), http.get<AgentOption[]>('/agents')])
    rows.value = schedules
    agents.value = allAgents.filter(a => !a.is_system)
  } catch {
    ElMessage.error('无法加载定时调度')
  } finally { loading.value = false }
}
const edit = (row?: Schedule) => {
  selectedId.value = row?.id || ''
  form.value = row ? {
    name: row.name, agent_id: row.agent_id, cron: row.cron, timezone: row.timezone, message: row.message,
    enabled: row.enabled, async: !!row.async, workflow: row.workflow, revision: row.revision, required_tools: row.required_tools || []
  } : empty()
  editing.value = true
}
const save = async () => {
  saving.value = true
  try {
    if (selectedId.value) await http.put(`/schedules/${selectedId.value}`, form.value)
    else await http.post('/schedules', form.value)
    editing.value = false
    await load()
  } finally { saving.value = false }
}
const toggle = async (row: Schedule) => {
  await http.patch(`/schedules/${row.id}`, { enabled: !row.enabled })
  await load()
}
const showRuns = async (row: Schedule) => {
  const id = ++historyRequest
  historyTitle.value = row.name + ' · 运行历史'
  historyZone.value = row.timezone
  historyOpen.value = true
  runs.value = []
  runsLoading.value = true
  try {
    const result = await http.get<Run[]>(`/schedules/${row.id}/runs`)
    if (id === historyRequest) runs.value = result
  } finally { if (id === historyRequest) runsLoading.value = false }
}
onMounted(load)
</script>

<style scoped>
.automation { max-width: 1250px; margin-inline: auto; }
.section-heading, .actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.section-heading { justify-content: space-between; }
h2 { font-size: 17px; margin: 0; }
h3 { font-size: 14px; margin: 0 0 8px; }
p { font-size: 13px; color: var(--el-text-color-secondary); margin: 5px 0 0; line-height: 1.6; }
.secondary { display: block; color: var(--el-text-color-secondary); overflow-wrap: anywhere; }
.form-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.full { width: 100%; }
.field-hint { margin: -8px 0 10px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; padding: 12px; background: var(--el-fill-color-light); border-radius: 6px; line-height: 1.7; }
</style>
