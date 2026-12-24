<template>
  <el-dialog :model-value="modelValue" title="安装 HY-Hand Builder Skill" class="skill-credentials-dialog" width="min(680px, 94vw)" top="min(12vh, 96px)"
    @update:model-value="emit('update:modelValue', $event)" @close="clearSecret">
    <div class="skill-setup">
      <section class="setup-card">
        <div class="card-heading">
          <div>
            <h3>安装包</h3>
            <p>复制安装提示给 Codex 或其他支持 Skill 的客户端。</p>
          </div>
          <el-button type="primary" @click="copyWithFallback(installPrompt, $event)">复制安装提示</el-button>
        </div>
        <div class="resource-links">
          <el-link :underline="false" href="/skills/hy-hand-builder.zip" download><el-icon><Download /></el-icon> Skill 安装包</el-link>
          <el-link :underline="false" href="/skills/hy-hand-builder-client.zip" download><el-icon><Download /></el-icon> MCP 客户端</el-link>
          <el-link :underline="false" href="/skills/hy-hand-builder/INSTALL.txt" target="_blank" rel="noreferrer">接入说明</el-link>
        </div>
        <el-input v-if="showInstallPrompt" class="clipboard-preview" :model-value="installPrompt" type="textarea" :rows="6" readonly aria-label="LLM 安装提示" />
      </section>

      <section v-if="isAdmin" class="setup-card">
        <div class="card-heading">
          <div>
            <h3>客户端凭证</h3>
            <p>为需要运行工作流或配置定时任务的客户端生成 Token。</p>
          </div>
        </div>
        <el-alert v-if="!secure" class="transport-note" title="请从本机或 HTTPS 地址生成 Token，连接管理 MCP。" type="info" :closable="false" show-icon />
        <el-form v-else class="credential-form" label-position="top" @submit.prevent="issue">
          <el-form-item label="客户端">
            <el-input v-model="name" placeholder="例如 Codex · 工作电脑" maxlength="80" />
          </el-form-item>
          <el-form-item label="有效期">
            <el-select v-model="days">
              <el-option v-for="day in [1, 7, 30, 90]" :key="day" :label="`${day} 天`" :value="day" />
            </el-select>
          </el-form-item>
          <el-button type="primary" native-type="submit" :disabled="!name.trim()" :loading="issuing">生成 Token</el-button>
        </el-form>

        <section v-if="issued" class="issued">
          <h4>Token 已生成</h4>
          <p>完整 Token 只显示一次。请将安装信息交给你授权的客户端。</p>
          <div class="actions">
            <el-button type="primary" @click="copyWithFallback(authorizedPrompt, $event, true)">复制给 LLM（含 Token）</el-button>
            <el-button @click="copyWithFallback(command, $event, true)">复制 PowerShell 命令</el-button>
            <el-button link @click="showAuthorizedPrompt = !showAuthorizedPrompt">{{ showAuthorizedPrompt ? '收起' : '查看内容' }}</el-button>
          </div>
          <el-input v-if="showAuthorizedPrompt" class="clipboard-preview" :model-value="authorizedPrompt" type="textarea" :rows="7" readonly aria-label="带 Token 的 LLM 安装信息" />
        </section>

        <div class="credential-list" v-loading="loading">
          <div class="list-heading">
            <h4>{{ showHistory ? '历史凭证' : '有效凭证' }}</h4>
            <el-button v-if="inactiveRows.length" link type="primary" @click="showHistory = !showHistory">
              {{ showHistory ? '返回有效凭证' : `历史凭证（${inactiveRows.length}）` }}
            </el-button>
          </div>
          <p v-if="!visibleRows.length" class="empty-message">{{ showHistory ? '暂无历史凭证' : '暂无有效凭证' }}</p>
          <ul v-else class="credential-rows">
            <li v-for="row in visibleRows" :key="row.id">
              <div class="credential-info">
                <strong>{{ row.name }}</strong>
                <span>{{ new Date(row.expires_at).toLocaleString() }} 到期</span>
              </div>
              <template v-if="status(row) === '有效'">
                <el-button link type="danger" @click="revoke(row)">撤销</el-button>
              </template>
              <span v-else class="credential-status">{{ status(row) }}</span>
            </li>
          </ul>
        </div>
      </section>
      <p v-else class="permission-note">如需从客户端部署工作流，请联系管理员配置访问凭证。</p>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download } from '@element-plus/icons-vue'
import { http } from '@/api/request'

interface Credential {
  id: string
  name: string
  expires_at: string
  revoked_at: string | null
}
interface IssuedCredential { credential: Credential; token: string }

const props = defineProps<{ modelValue: boolean; isAdmin: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()
const secure = window.isSecureContext
const endpoint = '/auth/skill-tokens'
const name = ref('')
const days = ref(7)
const rows = ref<Credential[]>([])
const issued = ref<IssuedCredential>()
const loading = ref(false)
const issuing = ref(false)
const showHistory = ref(false)
const showInstallPrompt = ref(false)
const showAuthorizedPrompt = ref(false)
let generation = 0

const platform = window.location.origin
const asset = (path: string) => new URL(`/skills/${path}`, platform).href
const packageLinks = [
  `Skill 包：${asset('hy-hand-builder.zip')}`,
  `MCP 客户端包：${asset('hy-hand-builder-client.zip')}`,
  `接入说明：${asset('hy-hand-builder/INSTALL.txt')}`,
].join('\n')
const installPrompt = [
  '请在当前客户端安装 HY-Hand Builder Skill。先下载并解压 Skill ZIP，把 hy-hand-builder 整个目录导入当前客户端的 Skill 目录，确认里面包含 SKILL.md 和 example.json，并返回安装位置。',
  packageLinks,
  '如果已授权连接 HY-Hand 管理 MCP，请用 get_builder_skill、list_resources 验证。否则先完成 Skill 安装，再提示我通过安全凭证配置完成 MCP 接入。',
].join('\n\n')

const psQuote = (value: string) => `'${value.replace(/'/g, "''")}'`
const command = computed(() => {
  if (!issued.value) return ''
  const script = asset('hy-hand-builder/install.ps1')
  return [
    "$hyInstall = Join-Path $env:TEMP 'hy-hand-builder-install.ps1'",
    `Invoke-WebRequest -UseBasicParsing -Uri ${psQuote(script)} -OutFile $hyInstall -MaximumRedirection 0 -ErrorAction Stop`,
    `& $hyInstall -Platform ${psQuote(platform)} -Token ${psQuote(issued.value.token)}`,
  ].join('\n')
})
const authorizedPrompt = computed(() => {
  if (!issued.value) return ''
  return [
    '请在当前运行环境下载安装 HY-Hand Builder Skill，并配置 stdio 管理 MCP。请执行安装和连通性验证，保护凭证，避免在回复、日志、仓库或普通配置文件中回显 Token。',
    packageLinks,
    `平台地址：${platform}\nSkill Token：${issued.value.token}`,
    'Windows 可执行以下 PowerShell 命令。其他系统请解压 MCP 客户端，按接入说明设置 command 和 args，并使用客户端的安全凭证配置注入 HY_HAND_ACCESS_TOKEN。',
    '```powershell\n' + command.value + '\n```',
    '完成后调用 get_builder_skill 和 list_resources，汇报是否连接成功。如果当前环境无法访问平台地址或执行安装，请说明缺少的条件。',
  ].join('\n\n')
})
const inactiveRows = computed(() => rows.value.filter(row => status(row) !== '有效'))
const visibleRows = computed(() => showHistory.value ? inactiveRows.value : rows.value.filter(row => status(row) === '有效'))

function clearSecret() {
  generation++
  issued.value = undefined
  showAuthorizedPrompt.value = false
}

function status(row: Credential) {
  if (row.revoked_at) return '已撤销'
  return Date.parse(row.expires_at) <= Date.now() ? '已过期' : '有效'
}

async function load() {
  loading.value = true
  try {
    rows.value = await http.get<Credential[]>(endpoint)
  } finally {
    loading.value = false
  }
}

watch(() => props.modelValue, open => {
  if (open && props.isAdmin) void load().catch(() => undefined)
  if (!open) {
    clearSecret()
    showHistory.value = false
    showInstallPrompt.value = false
  }
})

async function issue() {
  if (issuing.value || !name.value.trim()) return
  const requestGeneration = ++generation
  issuing.value = true
  issued.value = undefined
  showAuthorizedPrompt.value = false
  try {
    const result = await http.post<IssuedCredential>(endpoint, { name: name.value.trim(), days: days.value })
    if (props.modelValue && requestGeneration === generation) {
      issued.value = result
      showHistory.value = false
    }
    rows.value = [result.credential, ...rows.value]
    name.value = ''
  } catch {
    // The API client shows the failure.
  } finally {
    issuing.value = false
  }
}

async function revoke(row: Credential) {
  try {
    await ElMessageBox.confirm(`撤销「${row.name}」后，该客户端将无法继续使用此 Token。`, '撤销 Skill Token', { type: 'warning' })
    await http.delete(endpoint + '/' + row.id)
    if (issued.value?.credential.id === row.id) clearSecret()
    await load()
  } catch {
    // Dismissal requires no action, and API errors are shown by the client.
  }
}

async function copyWithFallback(text: string, event: MouseEvent, containsToken = false) {
  const button = event.currentTarget as HTMLElement
  const dialog = button.closest('.el-dialog') ?? document.body
  try {
    if (!navigator.clipboard) throw new Error()
    await navigator.clipboard.writeText(text)
  } catch {
    // Public demo runs on HTTP, where the async clipboard API is unavailable.
    if (!containsToken) {
      const selection = document.createElement('textarea')
      selection.value = text
      selection.readOnly = true
      selection.style.cssText = 'position: fixed; opacity: 0; inset: 0 auto auto 0;'
      dialog.append(selection)
      try {
        selection.select()
        if (document.execCommand('copy')) {
          ElMessage.success('已复制')
          return
        }
      } catch {
        // Leave a selectable version if the browser also blocks legacy copy.
      } finally {
        selection.remove()
        button.focus()
      }
      showInstallPrompt.value = true
    } else {
      showAuthorizedPrompt.value = true
    }
    ElMessage.warning('浏览器未允许复制，可选中显示的内容手动复制。')
    return
  }
  ElMessage.success('已复制')
}
</script>

<style scoped>
:global(.skill-credentials-dialog) {
  --el-dialog-padding-primary: 24px;
  border-radius: 14px;
}

:global(.skill-credentials-dialog .el-dialog__header) {
  margin-bottom: 4px;
}

:global(.skill-credentials-dialog .el-dialog__title) {
  font-size: 20px;
  font-weight: 650;
  line-height: 1.4;
}

:global(.skill-credentials-dialog .el-dialog__body) {
  max-height: 72vh;
  overflow-y: auto;
}

.skill-setup { display: grid; gap: 14px; }

.setup-card {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--el-border-color-light);
  border-radius: 10px;
}

.setup-card:first-child { background: var(--el-fill-color-light); }
.card-heading, .list-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.card-heading h3, .issued h4, .list-heading h4 { margin: 0; font-weight: 600; color: var(--el-text-color-primary); }
.card-heading h3 { font-size: 15px; }
.issued h4, .list-heading h4 { font-size: 14px; }
.card-heading p, .issued p, .permission-note { margin: 5px 0 0; color: var(--el-text-color-secondary); line-height: 1.6; }

.resource-links { display: flex; flex-wrap: wrap; gap: 9px 18px; margin-top: 13px; }
.resource-links :deep(.el-icon) { margin-right: 5px; }

.credential-form { display: grid; grid-template-columns: minmax(0, 1fr) 110px auto; align-items: end; gap: 12px; margin-top: 16px; }
.credential-form :deep(.el-form-item) { margin-bottom: 0; }
.credential-form :deep(.el-select) { width: 100%; }
.credential-form :deep(.el-form-item__label) { margin-bottom: 5px; line-height: 1.5; }
.transport-note { margin-top: 12px; }

.issued { background: var(--el-color-primary-light-9); border: 1px solid var(--el-color-primary-light-7); border-radius: 8px; padding: 13px; margin-top: 14px; }
.issued .actions { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 10px; }
.issued .actions :deep(.el-button + .el-button) { margin-left: 0; }
.clipboard-preview { margin-top: 10px; }

.credential-list { border-top: 1px solid var(--el-border-color-lighter); padding-top: 10px; margin-top: 16px; }
.list-heading { min-height: 24px; }
.empty-message { margin: 4px 0 0; color: var(--el-text-color-secondary); }
.credential-rows { list-style: none; margin: 4px 0 0; padding: 0; }
.credential-rows li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 9px 0; }
.credential-rows li + li { border-top: 1px solid var(--el-border-color-lighter); }
.credential-info { display: flex; align-items: baseline; gap: 4px 12px; flex-wrap: wrap; min-width: 0; }
.credential-info strong { color: var(--el-text-color-primary); overflow-wrap: anywhere; }
.credential-info span, .credential-status { color: var(--el-text-color-secondary); font-size: 13px; }
.credential-status { flex-shrink: 0; }

@media (max-width: 540px) {
  :global(.skill-credentials-dialog) { --el-dialog-padding-primary: 16px; }
  .setup-card { padding: 13px; }
  .card-heading { align-items: flex-start; flex-direction: column; gap: 10px; }
  .credential-form { grid-template-columns: minmax(0, 1fr) 88px; gap: 10px; }
  .credential-form > button { justify-self: start; }
}
</style>
