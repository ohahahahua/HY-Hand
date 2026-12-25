<template>
  <el-dialog :model-value="modelValue" title="安装 HY-Hand Builder Skill" class="skill-credentials-dialog" width="min(680px, 94vw)" top="min(12vh, 96px)"
    @update:model-value="emit('update:modelValue', $event)" @close="clearSecret">
    <div class="skill-setup">
      <section class="setup-card">
        <div class="card-heading">
          <div>
            <h3>Skill 安装</h3>
            <p>将安装提示发给支持 Skill 的客户端。</p>
          </div>
          <el-button type="primary" @click="copyWithFallback(installPrompt, $event)">复制 Skill 安装提示</el-button>
        </div>
        <div class="resource-links">
          <el-link :underline="false" href="/skills/hy-hand-builder.zip" download><el-icon><Download /></el-icon> Skill 安装包</el-link>
          <el-link :underline="false" href="/skills/hy-hand-builder/INSTALL.txt" target="_blank" rel="noreferrer">接入说明</el-link>
        </div>
        <el-input v-if="showInstallPrompt" class="clipboard-preview" :model-value="installPrompt" type="textarea" :rows="6" readonly aria-label="LLM 安装提示" />
      </section>

      <section v-if="isAdmin" class="setup-card">
        <div class="card-heading">
          <div>
            <h3>远程 MCP 接入</h3>
            <p>为需要运行工作流或配置定时任务的客户端生成 Token。</p>
          </div>
        </div>
        <div class="resource-links">
          <el-link :underline="false" @click="copyWithFallback(remoteUrl, $event)">{{ remoteUrl }} · 复制地址</el-link>
        </div>
        <el-alert v-if="!secure" class="transport-note" title="请从本机或 HTTPS 地址生成 Token，连接管理 MCP。" type="info" :closable="false" show-icon />
        <el-form v-else class="credential-form" label-position="top" @submit.prevent="issue">
          <el-form-item label="客户端">
            <el-input v-model="name" placeholder="例如 工作电脑" maxlength="80" />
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
          <p>完整 Token 只显示一次。MCP 安装提示词和 JSON 均包含 Token，请仅发送给你授权的客户端。</p>
          <div class="actions">
            <el-button type="primary" @click="copyWithFallback(issued.token, $event, true)">复制 Token</el-button>
            <el-button @click="copyWithFallback(mcpInstallPrompt, $event, true)">复制 MCP 安装提示词</el-button>
            <el-button @click="copyWithFallback(mcpJson, $event, true)">复制 MCP JSON</el-button>
            <el-button link @click="toggleMcpPrompt">{{ showAuthorizedPrompt ? '收起' : '查看内容' }}</el-button>
          </div>
          <el-input v-if="showAuthorizedPrompt" class="clipboard-preview" :model-value="credentialPreview" type="textarea" :rows="7" readonly aria-label="MCP 接入信息" />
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
const credentialPreview = ref('')
const showAuthorizedPrompt = computed(() => Boolean(credentialPreview.value))
let generation = 0

const platform = window.location.origin
const asset = (path: string) => new URL(`/skills/${path}`, platform).href
const remoteUrl = new URL('/mcp/builder', platform).href
const mcpJson = computed(() => issued.value
  ? JSON.stringify({
      mcpServers: {
        hy_hand: {
          type: 'http',
          url: remoteUrl,
          headers: { Authorization: 'Bearer ' + issued.value.token },
        },
      },
    }, null, 2)
  : '')
const mcpInstallPrompt = computed(() => issued.value
  ? [
      '请在当前客户端配置 HY-Hand 远程管理 MCP，连接类型为 Streamable HTTP。',
      '服务地址 ' + remoteUrl,
      '认证方式为 Bearer Token，请将以下 Token 存入客户端的安全凭证配置，避免在回复、日志或普通配置文件中回显。',
      issued.value.token,
      '先检查现有连接，避免重复注册。配置完成后调用 get_builder_skill 和 list_resources 验证连接，告诉我验证结果。如果需要重启客户端或手动配置，请说明具体步骤。',
    ].join('\n\n')
  : '')

function toggleMcpPrompt() {
  credentialPreview.value = showAuthorizedPrompt.value ? '' : mcpInstallPrompt.value
}

const installPrompt = [
  '请下载并解压 HY-Hand Builder Skill 安装包，将 hy-hand-builder 目录安装到当前客户端的 Skill 目录。',
  asset('hy-hand-builder.zip'),
  '确认安装目录中包含 SKILL.md 和 example.json，告诉我安装位置及是否需要重启客户端。',
].join('\n\n')
const inactiveRows = computed(() => rows.value.filter(row => status(row) !== '有效'))
const visibleRows = computed(() => showHistory.value ? inactiveRows.value : rows.value.filter(row => status(row) === '有效'))

function clearSecret() {
  generation++
  issued.value = undefined
  credentialPreview.value = ''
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
  credentialPreview.value = ''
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
      credentialPreview.value = text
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
