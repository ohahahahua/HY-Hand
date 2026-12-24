<template>
  <div class="agent-list">
    <!-- 顶部工具栏 -->
    <div class="toolbar">
      <!-- Agent 类型切换 -->
      <el-radio-group v-model="viewMode" @change="handleViewModeChange">
        <el-radio-button value="user">
          <el-icon><User /></el-icon>
          我的 Agent
        </el-radio-button>
        <el-radio-button value="system">
          <el-icon><Tools /></el-icon>
          系统 Agent
          <el-tooltip placement="bottom" :width="280">
            <template #content>
              <div style="line-height: 1.6;">
                <strong>系统 Agent</strong> 是平台内置的功能性 Agent，用于支持平台自身的功能运行。<br/><br/>
                系统 Agent 无法删除，但您可以为其配置 LLM 并上线以启用对应功能。
              </div>
            </template>
            <el-icon class="help-icon"><QuestionFilled /></el-icon>
          </el-tooltip>
        </el-radio-button>
      </el-radio-group>
      
      <el-divider direction="vertical" />
      
      <el-button type="primary" @click="handleCreate" :disabled="viewMode === 'system'">
        <el-icon><Plus /></el-icon>
        创建 Agent
      </el-button>
      <el-button @click="loadData">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
      <el-divider direction="vertical" />
      <el-button @click="handleExport" :disabled="viewMode === 'system'">
        <el-icon><Download /></el-icon>
        导出
      </el-button>
      <el-button @click="showImportDialog = true" :disabled="viewMode === 'system'">
        <el-icon><Upload /></el-icon>
        导入
      </el-button>
    </div>
    
    <!-- Agent 卡片列表 -->
    <div class="agent-grid" v-loading="loading">
      <div v-if="filteredAgents.length === 0 && !loading" class="empty-state">
        <el-empty :description="viewMode === 'system' ? '暂无系统 Agent' : '暂无 Agent'">
          <el-button v-if="viewMode !== 'system'" type="primary" @click="handleCreate">创建第一个 Agent</el-button>
        </el-empty>
      </div>
      
      <div
        v-for="agent in filteredAgents"
        :key="agent.id"
        class="agent-card"
        :class="{ online: agent.status === 'running', 'system-agent': agent.is_system }"
      >
        <!-- 系统 Agent 标识 -->
        <div v-if="agent.is_system" class="system-badge">
          <el-icon><Tools /></el-icon>
          系统
        </div>
        
        <!-- 状态指示器 -->
        <div class="status-indicator" :class="agent.status">
          <span class="status-dot"></span>
          <span class="status-text">{{ getStatusText(agent.status) }}</span>
        </div>

        <!-- 卡片内容 -->
        <div class="card-content" @click="handleConfig(agent)">
          <div class="agent-avatar" :class="{ 'system-avatar': agent.is_system }">
            <el-icon :size="32"><Tools v-if="agent.is_system" /><User v-else /></el-icon>
          </div>
          <h3 class="agent-name">{{ agent.name }}</h3>
          <p class="agent-desc">{{ agent.description || '暂无描述' }}</p>
          
          <!-- 系统 Agent 类型说明 -->
          <div v-if="agent.is_system && agent.system_type" class="system-type-info">
            <el-tag type="info" size="small">{{ getSystemTypeName(agent.system_type) }}</el-tag>
          </div>
          
          <!-- LLM 配置信息 -->
          <div class="agent-meta">
            <el-button v-if="auth.isAdmin && agent.config?.knowledge_revision" link type="primary"
              @click.stop="openKnowledge(agent.config.knowledge_revision)">查看知识库</el-button>
            <div class="meta-item" v-if="agent.config?.llm_config_id">
              <el-icon><Setting /></el-icon>
              <span :class="{ disabled: getLLMConfig(agent.config.llm_config_id)?.enabled === false }">
                {{ getLLMConfigName(agent.config.llm_config_id) }}
              </span>
              <el-tag 
                v-if="getLLMConfig(agent.config.llm_config_id)?.enabled === false" 
                type="danger" 
                size="small"
                style="margin-left: 4px;"
              >
                已禁用
              </el-tag>
            </div>
            <div class="meta-item" v-else>
              <el-icon><Warning /></el-icon>
              <span class="warning">{{ agent.is_system ? '请配置 LLM 以启用此功能' : '未配置模型' }}</span>
            </div>
          </div>
        </div>

        <!-- 操作按钮 -->
        <div class="card-actions">
          <el-tooltip
            v-if="agent.status !== 'running'"
            :content="getPublishDisabledReason(agent)"
            :disabled="canPublish(agent) && !processingAgents.has(agent.id)"
            placement="top"
          >
            <el-button
              type="success"
              size="small"
              @click.stop="handlePublish(agent)"
              :disabled="!canPublish(agent) || processingAgents.has(agent.id)"
            >
              <el-icon><Upload /></el-icon>
              上线
            </el-button>
          </el-tooltip>
          <el-button
            v-else
            type="warning"
            size="small"
            @click.stop="handleOffline(agent)"
            :disabled="processingAgents.has(agent.id)"
          >
            <el-icon><Download /></el-icon>
            下线
          </el-button>
          <el-button
            size="small"
            @click.stop="handleConfig(agent)"
          >
            <el-icon><Setting /></el-icon>
            配置
          </el-button>
          <el-dropdown v-if="!agent.is_system" trigger="click" @command="(cmd: string) => handleCommand(cmd, agent)">
            <el-button size="small" @click.stop>
              <el-icon><More /></el-icon>
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="edit">
                  <el-icon><Edit /></el-icon>
                  编辑信息
                </el-dropdown-item>
                <el-dropdown-item command="delete" divided>
                  <span style="color: #f56c6c">
                    <el-icon><Delete /></el-icon>
                    删除
                  </span>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <!-- 系统 Agent 不显示更多操作 -->
          <el-tooltip v-else content="系统 Agent 无法删除" placement="top">
            <el-button size="small" disabled @click.stop>
              <el-icon><Lock /></el-icon>
            </el-button>
          </el-tooltip>
        </div>
      </div>
    </div>

    <!-- 创建/编辑对话框 -->
    <el-dialog
      v-model="dialogVisible"
      :title="dialogTitle"
      width="500px"
      @close="resetForm"
    >
      <el-form :model="form" :rules="rules" ref="formRef" label-width="100px">
        <el-form-item label="Agent 名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入 Agent 名称" />
        </el-form-item>
        
        <el-form-item label="描述">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="3"
            placeholder="请输入 Agent 描述（可选）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">
          {{ isEdit ? '保存' : '创建' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 导入对话框 -->
    <el-drawer v-model="knowledgeVisible" title="Agent 知识库" size="min(600px, 100%)">
      <div v-loading="knowledgeLoading">
        <template v-if="knowledge">
          <p>{{ knowledge.workflow }} · {{ knowledge.revision.slice(0, 10) }}</p>
          <el-input v-model="knowledgeQuery" clearable placeholder="搜索标题、来源或原文" />
          <details v-for="section in filteredKnowledge" :key="section.title + section.source" class="knowledge-section">
            <summary>{{ section.title }}</summary>
            <p>{{ section.source }}</p>
            <div>{{ section.text }}</div>
          </details>
          <el-empty v-if="!filteredKnowledge.length" description="没有匹配的资料" />
        </template>
      </div>
    </el-drawer>
    <el-dialog v-model="showImportDialog" title="导入 Agent" width="600px">
      <el-alert type="info" :closable="false" style="margin-bottom: 15px;">
        支持导入之前导出的 JSON 配置文件，或粘贴 JSON 数据
      </el-alert>
      <el-upload
        action="#"
        :auto-upload="false"
        :show-file-list="false"
        accept=".json"
        @change="handleFileImport"
        style="margin-bottom: 15px;"
      >
        <el-button type="primary">
          <el-icon><Upload /></el-icon>
          选择文件
        </el-button>
      </el-upload>
      <el-input
        v-model="importData"
        type="textarea"
        :rows="10"
        placeholder="或在此粘贴 JSON 配置数据..."
      />
      <template #footer>
        <el-button @click="showImportDialog = false">取消</el-button>
        <el-button type="primary" @click="handleImport" :loading="importing">导入</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, onActivated, onDeactivated } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type FormInstance } from 'element-plus'
import { agentApi } from '@/api/agent'
import { useAuthStore } from '@/stores/auth'
import { llmApi } from '@/api/llm'
import type { Agent, LLMConfig } from '@/types'

const router = useRouter()
const auth = useAuthStore()
const knowledgeVisible = ref(false)
const knowledgeLoading = ref(false)
const knowledgeQuery = ref('')
const knowledge = ref<Awaited<ReturnType<typeof agentApi.knowledge>>>()
const filteredKnowledge = computed(() => {
  const term = knowledgeQuery.value.trim().toLowerCase()
  return (knowledge.value?.sections || []).filter(section =>
    [section.title, section.source, section.text].some(value => value.toLowerCase().includes(term)))
})
const openKnowledge = async (revision: string) => {
  knowledge.value = undefined
  knowledgeQuery.value = ''
  knowledgeVisible.value = true
  knowledgeLoading.value = true
  try {
    knowledge.value = await agentApi.knowledge(revision)
  } catch {
    knowledgeVisible.value = false
    ElMessage.error('无法加载知识库')
  } finally {
    knowledgeLoading.value = false
  }
}

// 视图模式：user 用户 Agent，system 系统 Agent
const viewMode = ref<'user' | 'system'>('user')

// 数据
const agents = ref<Agent[]>([])
const llmConfigs = ref<LLMConfig[]>([])
const loading = ref(false)
const dialogVisible = ref(false)
const submitting = ref(false)
const isEdit = ref(false)
const currentAgent = ref<Agent | null>(null)
const formRef = ref<FormInstance>()

// 根据视图模式过滤 Agent
const filteredAgents = computed(() => {
  if (viewMode.value === 'system') {
    return agents.value.filter(a => a.is_system === true)
  }
  return agents.value.filter(a => !a.is_system)
})

// 系统 Agent 类型名称映射
const getSystemTypeName = (systemType: string) => {
  const map: Record<string, string> = {
    'capability-extractor': '能力提取'
  }
  return map[systemType] || systemType
}

// 切换视图模式
const handleViewModeChange = () => {
  // 切换时可以做一些处理，比如重新加载数据
}

// 导入导出
const showImportDialog = ref(false)
const importData = ref('')
const importing = ref(false)

// 防止重复点击上线/下线按钮（0.5秒内不可重复操作）
const processingAgents = ref<Set<string>>(new Set())

// 表单
const form = reactive({
  name: '',
  description: ''
})

// 表单规则
const rules = {
  name: [{ required: true, message: '请输入 Agent 名称', trigger: 'blur' }]
}

// 对话框标题
const dialogTitle = computed(() => (isEdit.value ? '编辑 Agent' : '创建 Agent'))

// 加载数据
// 轮询定时器
let statusPollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 5000 // 5秒轮询一次

// 轮询 Agent 状态（静默刷新，不显示 loading）
const pollAgentStatus = async () => {
  try {
    const agentData = await agentApi.list()
    // 检查状态变化
    for (const newAgent of agentData) {
      const oldAgent = agents.value.find(a => a.id === newAgent.id)
      if (oldAgent && oldAgent.status !== newAgent.status) {
        if (newAgent.status === 'stopped' && oldAgent.status === 'running') {
          ElMessage.warning(`Agent "${newAgent.name}" 已下线`)
        }
      }
    }
    agents.value = agentData
  } catch (error) {
    console.error('Failed to poll agent status:', error)
  }
}

// 启动状态轮询
const startStatusPolling = () => {
  stopStatusPolling()
  statusPollTimer = setInterval(pollAgentStatus, POLL_INTERVAL)
}

// 停止状态轮询
const stopStatusPolling = () => {
  if (statusPollTimer) {
    clearInterval(statusPollTimer)
    statusPollTimer = null
  }
}

const loadData = async () => {
  loading.value = true
  try {
    const [agentData, llmData] = await Promise.all([
      agentApi.list(),
      llmApi.list()
    ])
    agents.value = agentData
    llmConfigs.value = llmData
  } catch (error) {
    ElMessage.error('加载数据失败')
  } finally {
    loading.value = false
  }
}

// 获取 LLM 配置名称
const getLLMConfigName = (configId: string) => {
  const config = llmConfigs.value.find(c => c.id === configId)
  return config ? `${config.provider}/${config.model}` : configId
}

// 获取 LLM 配置
const getLLMConfig = (configId: string) => {
  return llmConfigs.value.find(c => c.id === configId)
}

// 检查是否可以上线
const canPublish = (agent: Agent) => {
  if (!agent.config?.llm_config_id) return false
  const llm = getLLMConfig(agent.config.llm_config_id)
  return llm && llm.enabled !== false
}

// 获取上线按钮禁用原因
const getPublishDisabledReason = (agent: Agent) => {
  if (!agent.config?.llm_config_id) return '请先配置 LLM 模型'
  const llm = getLLMConfig(agent.config.llm_config_id)
  if (llm && llm.enabled === false) return `LLM "${llm.name}" 已被禁用`
  return ''
}

// 获取状态文本
const getStatusText = (status: string) => {
  const map: Record<string, string> = {
    stopped: '未上线',
    starting: '启动中',
    running: '已上线',
    stopping: '停止中',
    error: '异常'
  }
  return map[status] || status
}

// 创建 Agent
const handleCreate = () => {
  isEdit.value = false
  currentAgent.value = null
  dialogVisible.value = true
}

// 编辑 Agent
const handleEdit = (agent: Agent) => {
  isEdit.value = true
  currentAgent.value = agent
  form.name = agent.name
  form.description = agent.description || ''
  dialogVisible.value = true
}

// 配置 Agent
const handleConfig = (agent: Agent) => {
  router.push(`/agents/${agent.id}/config`)
}

// 上线 Agent
const handlePublish = async (agent: Agent) => {
  if (!agent.config?.llm_config_id) {
    ElMessage.warning('请先配置 LLM 模型')
    handleConfig(agent)
    return
  }
  
  // 防止重复点击（防抖：在 API 完成后再冷却 2 秒）
  if (processingAgents.value.has(agent.id)) return
  processingAgents.value.add(agent.id)
  
  try {
    const updatedAgent = await agentApi.start(agent.id) as Agent
    ElMessage.success(`Agent "${agent.name}" 已上线`)
    // 使用返回的数据立即更新状态
    const index = agents.value.findIndex(a => a.id === agent.id)
    if (index !== -1 && updatedAgent?.status) {
      agents.value[index] = { ...agents.value[index], ...updatedAgent }
    }
  } catch (error) {
    ElMessage.error('上线失败')
  } finally {
    // API 完成后再冷却 2 秒，防止状态切换后误触反向操作
    setTimeout(() => processingAgents.value.delete(agent.id), 2000)
  }
}

// 下线 Agent
const handleOffline = async (agent: Agent) => {
  // 防止重复点击（防抖：在 API 完成后再冷却 2 秒）
  if (processingAgents.value.has(agent.id)) return
  processingAgents.value.add(agent.id)
  
  try {
    const updatedAgent = await agentApi.stop(agent.id) as Agent
    ElMessage.success(`Agent "${agent.name}" 已下线`)
    // 使用返回的数据立即更新状态
    const index = agents.value.findIndex(a => a.id === agent.id)
    if (index !== -1 && updatedAgent?.status) {
      agents.value[index] = { ...agents.value[index], ...updatedAgent }
    }
  } catch (error) {
    ElMessage.error('下线失败')
  } finally {
    // API 完成后再冷却 2 秒，防止状态切换后误触反向操作
    setTimeout(() => processingAgents.value.delete(agent.id), 2000)
  }
}

// 处理下拉菜单命令
const handleCommand = (command: string, agent: Agent) => {
  if (command === 'edit') {
    handleEdit(agent)
  } else if (command === 'delete') {
    handleDelete(agent)
  }
}

// 提交表单
const handleSubmit = async () => {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (!valid) return

    const submitData = {
      name: form.name,
      description: form.description,
      config: currentAgent.value?.config || {}
    }

    submitting.value = true
    try {
      if (isEdit.value && currentAgent.value) {
        await agentApi.update(currentAgent.value.id, submitData)
        ElMessage.success('更新成功')
      } else {
        const newAgent = await agentApi.create(submitData)
        ElMessage.success('创建成功')
        // 创建后跳转到配置页面
        router.push(`/agents/${newAgent.id}/config`)
      }
      dialogVisible.value = false
      loadData()
    } catch (error) {
      ElMessage.error(isEdit.value ? '更新失败' : '创建失败')
    } finally {
      submitting.value = false
    }
  })
}

// 删除 Agent
const handleDelete = async (agent: Agent) => {
  if (agent.status === 'running') {
    ElMessage.warning('请先下线 Agent')
    return
  }
  
  try {
    await ElMessageBox.confirm(`确定要删除 Agent "${agent.name}" 吗？`, '警告', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })

    await agentApi.delete(agent.id)
    ElMessage.success('删除成功')
    loadData()
  } catch (error: any) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 重置表单
const resetForm = () => {
  form.name = ''
  form.description = ''
  formRef.value?.resetFields()
}

// 导出 Agent
const handleExport = async () => {
  try {
    const result = await agentApi.export()
    const blob = new Blob([JSON.stringify(result, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'agents.json'
    a.click()
    URL.revokeObjectURL(url)
    ElMessage.success('导出成功')
  } catch (error) {
    ElMessage.error('导出失败')
  }
}

// 导入 Agent
const handleImport = async () => {
  if (!importData.value.trim()) {
    ElMessage.warning('请粘贴配置数据')
    return
  }
  try {
    const data = JSON.parse(importData.value)
    importing.value = true
    const result = await agentApi.import(data)
    ElMessage.success(`导入完成：成功 ${result.imported} 个，跳过 ${result.skipped} 个`)
    if (result.errors.length > 0) {
      console.warn('导入错误:', result.errors)
    }
    showImportDialog.value = false
    importData.value = ''
    loadData()
  } catch (error) {
    ElMessage.error('导入失败，请检查数据格式')
  } finally {
    importing.value = false
  }
}

// 选择文件导入
const handleFileImport = (uploadFile: any) => {
  const file = uploadFile.raw
  if (!file) return

  const reader = new FileReader()
  reader.onload = (e) => {
    importData.value = e.target?.result as string
  }
  reader.readAsText(file)
}

// 页面可见性变化时控制轮询
const handleVisibilityChange = () => {
  if (document.visibilityState === 'visible') {
    loadData()
    startStatusPolling()
  } else {
    stopStatusPolling()
  }
}

onMounted(() => {
  loadData()
  startStatusPolling()
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

// 从 keep-alive 缓存激活时刷新数据并恢复轮询
onActivated(() => {
  loadData()
  startStatusPolling()
})

// keep-alive 缓存时停止轮询
onDeactivated(() => {
  stopStatusPolling()
})

onUnmounted(() => {
  stopStatusPolling()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.agent-list {
  height: 100%;
  padding: 20px;
  background: #f5f7fa;
}

.toolbar {
  margin-bottom: 20px;
  display: flex;
  gap: 12px;
}

/* 卡片网格 */
.agent-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 20px;
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .agent-list {
    padding: 12px;
  }

  .toolbar {
    flex-wrap: wrap;
    gap: 8px;
  }

  .toolbar .el-divider--vertical {
    display: none;
  }

  .agent-grid {
    grid-template-columns: 1fr;
    gap: 12px;
  }
}

.empty-state {
  grid-column: 1 / -1;
  padding: 60px 0;
}

/* Agent 卡片 */
.agent-card {
  background: #fff;
  border-radius: 12px;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.04);
  border: 1px solid #e4e7ed;
  overflow: hidden;
  transition: all 0.3s ease;
  position: relative;
}

.agent-card:hover {
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.08);
  transform: translateY(-2px);
}

.agent-card.online {
  border-color: #67c23a;
}

.agent-card.online::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 3px;
  background: linear-gradient(90deg, #67c23a, #95d475);
}

/* 状态指示器 */
.status-indicator {
  position: absolute;
  top: 12px;
  right: 12px;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 12px;
  font-size: 12px;
  background: #f4f4f5;
  color: #909399;
}

.status-indicator.running {
  background: #f0f9eb;
  color: #67c23a;
}

.status-indicator.error {
  background: #fef0f0;
  color: #f56c6c;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.status-indicator.running .status-dot {
  animation: pulse 2s infinite;
}

@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.5; }
}

/* 卡片内容 */
.card-content {
  padding: 24px 20px 16px;
  cursor: pointer;
}

.agent-avatar {
  width: 56px;
  height: 56px;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  margin-bottom: 16px;
}

.agent-name {
  font-size: 18px;
  font-weight: 600;
  color: #303133;
  margin: 0 0 8px;
}

.agent-desc {
  font-size: 13px;
  color: #909399;
  margin: 0;
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  min-height: 40px;
}

/* Meta 信息 */
.agent-meta {
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid #f0f0f0;
}

.meta-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #606266;
}

.meta-item .el-icon {
  color: #909399;
}

.meta-item .warning {
  color: #e6a23c;
}

.meta-item .disabled {
  color: #c0c4cc;
  text-decoration: line-through;
}

/* 操作按钮 */
.card-actions {
  display: flex;
  gap: 8px;
  padding: 12px 20px 16px;
  border-top: 1px solid #f5f5f5;
  background: #fafafa;
}

.card-actions .el-button {
  flex: 1;
}

.card-actions .el-button:last-child {
  flex: 0;
}

/* 系统 Agent 样式 */
.agent-card.system-agent {
  border-color: #409eff;
  background: linear-gradient(180deg, #f0f7ff 0%, #fff 100%);
}

.agent-card.system-agent::after {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 3px;
  background: linear-gradient(90deg, #409eff, #79bbff);
}

.agent-card.system-agent.online::before {
  top: 3px;
}

.system-badge {
  position: absolute;
  top: 12px;
  left: 12px;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border-radius: 12px;
  font-size: 11px;
  background: #ecf5ff;
  color: #409eff;
  font-weight: 500;
}

.system-avatar {
  background: linear-gradient(135deg, #409eff 0%, #79bbff 100%) !important;
}

.system-type-info {
  margin-top: 8px;
}

/* 工具栏样式调整 */
.toolbar {
  align-items: center;
  flex-wrap: wrap;
}

.toolbar .el-radio-group {
  margin-right: 4px;
}

.toolbar .el-radio-button :deep(.el-radio-button__inner) {
  display: flex;
  align-items: center;
  gap: 4px;
}

/* 帮助图标 */
.help-icon {
  margin-left: 4px;
  font-size: 14px;
  color: #909399;
  cursor: help;
}

.knowledge-section { padding: 14px 0; border-bottom: 1px solid var(--el-border-color-light); overflow-wrap: anywhere; }
.knowledge-section summary { cursor: pointer; font-weight: 600; }
.knowledge-section p { color: var(--el-text-color-secondary); font-size: 12px; }
.knowledge-section div { white-space: pre-wrap; line-height: 1.7; }
.help-icon:hover {
  color: #409eff;
}
</style>
