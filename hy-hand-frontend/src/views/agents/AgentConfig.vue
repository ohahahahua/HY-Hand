<template>
  <div class="agent-config" v-loading="loading">
    <!-- 顶部工具栏 -->
    <div class="header">
      <div class="header-left">
        <el-button text @click="goBack">
          <el-icon><ArrowLeft /></el-icon>
          返回
        </el-button>
        <span class="agent-name">{{ agent?.name || '加载中...' }}</span>
        <el-tag v-if="agent?.status === 'running'" type="success" size="small">已上线</el-tag>
        <el-tag v-else type="info" size="small">未上线</el-tag>
      </div>
      <div class="header-right">
        <el-button @click="handleSave" :loading="saving">
          <el-icon><Check /></el-icon>
          保存配置
        </el-button>
        <el-tooltip
          v-if="agent?.status !== 'running'"
          :content="publishDisabledReason"
          :disabled="canPublish"
          placement="bottom"
        >
          <el-button
            type="success"
            @click="handlePublish"
            :loading="publishing"
            :disabled="!canPublish"
          >
            <el-icon><Upload /></el-icon>
            上线
          </el-button>
        </el-tooltip>
        <el-button
          v-else
          type="warning"
          @click="handleOffline"
          :loading="publishing"
        >
          <el-icon><Download /></el-icon>
          下线
        </el-button>
      </div>
    </div>

    <div class="main-content">
      <!-- 左侧配置区 -->
      <div class="config-panel">
        <el-scrollbar>
          <div class="config-content">
            <!-- LLM 配置 -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><Setting /></el-icon>
                模型配置
              </div>
              <el-form label-position="top">
                <el-form-item label="选择模型">
                  <el-select 
                    v-model="config.llm_config_id" 
                    placeholder="请选择 LLM 配置" 
                    style="width: 100%"
                    @visible-change="(visible: boolean) => visible && refreshLLMConfigs()"
                  >
                    <el-option
                      v-for="llm in llmConfigs"
                      :key="llm.id"
                      :label="`${llm.name} (${llm.provider}/${llm.model})`"
                      :value="llm.id"
                    >
                      <div style="display: flex; align-items: center; justify-content: space-between;">
                        <span :style="{ color: llm.enabled === false ? '#909399' : '' }">
                          {{ llm.name }} ({{ llm.provider }}/{{ llm.model }})
                        </span>
                        <el-tag v-if="llm.enabled === false" type="danger" size="small" style="margin-left: 8px;">
                          已禁用
                        </el-tag>
                      </div>
                    </el-option>
                  </el-select>
                  <div class="form-tip" v-if="llmConfigs.length === 0">
                    请先在 <router-link to="/llm" class="link">LLM 配置</router-link> 页面添加配置
                  </div>
                  <div class="form-tip warning" v-else-if="selectedLLMConfig && selectedLLMConfig.enabled === false">
                    <el-icon><WarningFilled /></el-icon>
                    当前选择的 LLM 已被禁用，无法上线
                  </div>
                </el-form-item>
              </el-form>
            </div>

            <!-- 系统提示词 -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><EditPen /></el-icon>
                系统提示词
                <el-button 
                  v-if="agent?.is_system" 
                  type="primary" 
                  link 
                  size="small" 
                  @click="handleResetSystemConfig"
                  :loading="resettingConfig"
                  style="margin-left: auto;"
                >
                  <el-icon><RefreshRight /></el-icon>
                  恢复默认
                </el-button>
              </div>
              <el-input
                v-model="config.system_prompt"
                type="textarea"
                :rows="12"
                placeholder="在这里定义 Agent 的角色、能力和行为规范...

例如：
你是一个专业的编程助手，擅长以下领域：
- Python、JavaScript、Go 等编程语言
- 代码审查和优化建议
- 调试和问题排查

请用清晰、专业的方式回答用户的问题。"
              />
            </div>

            <!-- 可调用的 Agent（A2A） -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><Share /></el-icon>
                可调用的 Agent（A2A）
                <el-tag size="small" type="info" style="margin-left: 8px">
                  {{ callableAgents.length }} 个
                </el-tag>
                <el-tooltip content="通过 A2A 协议，当前 Agent 可以调用选中的其他 Agent 来协作完成任务" placement="top">
                  <el-icon style="margin-left: 4px; cursor: help;"><QuestionFilled /></el-icon>
                </el-tooltip>
              </div>
              <!-- 已选择的 Agent 摘要 -->
              <div class="selection-summary" @click="showAgentDialog = true">
                <div class="summary-content">
                  <template v-if="callableAgents.length > 0">
                    <div class="selected-items">
                      <el-tag 
                        v-for="ag in callableAgents.slice(0, 3)" 
                        :key="ag.id" 
                        size="small"
                        type="primary"
                      >
                        {{ ag.name }}
                      </el-tag>
                      <el-tag v-if="callableAgents.length > 3" size="small" type="info">
                        +{{ callableAgents.length - 3 }}
                      </el-tag>
                    </div>
                  </template>
                  <span v-else class="empty-text">点击配置可调用的 Agent</span>
                </div>
                <el-button type="primary" link>
                  <el-icon><Setting /></el-icon>
                  配置
                </el-button>
              </div>
            </div>

            <!-- MCP 工具绑定 -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><Connection /></el-icon>
                工具绑定
                <el-tag size="small" type="info" style="margin-left: 8px">
                  {{ selectedTools.length }} 个工具
                </el-tag>
              </div>
              <!-- 已选择的工具摘要 -->
              <div class="selection-summary" @click="showToolDialog = true">
                <div class="summary-content">
                  <template v-if="selectedTools.length > 0">
                    <div class="selected-items">
                      <el-tag 
                        v-for="toolId in selectedTools.slice(0, 3)" 
                        :key="toolId" 
                        size="small"
                        type="success"
                      >
                        {{ getToolName(toolId) }}
                      </el-tag>
                      <el-tag v-if="selectedTools.length > 3" size="small" type="info">
                        +{{ selectedTools.length - 3 }}
                      </el-tag>
                    </div>
                  </template>
                  <span v-else class="empty-text">点击配置工具绑定</span>
                </div>
                <el-button type="primary" link>
                  <el-icon><Setting /></el-icon>
                  配置
                </el-button>
              </div>
            </div>

            <!-- Agent 能力 -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><Star /></el-icon>
                Agent 能力
                <el-tag size="small" type="info" style="margin-left: 8px">
                  {{ capabilities.length }} 个能力
                </el-tag>
              </div>
              <!-- 已配置的能力摘要 -->
              <div class="selection-summary" @click="showCapabilityDialog = true">
                <div class="summary-content">
                  <template v-if="capabilities.length > 0">
                    <div class="selected-items">
                      <el-tag 
                        v-for="(cap, index) in capabilities.slice(0, 3)" 
                        :key="index" 
                        size="small"
                        :type="cap.source === 'predefined' ? 'info' : cap.source === 'extracted' ? 'success' : 'warning'"
                      >
                        {{ cap.name }}
                      </el-tag>
                      <el-tag v-if="capabilities.length > 3" size="small" type="info">
                        +{{ capabilities.length - 3 }}
                      </el-tag>
                    </div>
                  </template>
                  <span v-else class="empty-text">点击配置 Agent 能力</span>
                </div>
                <el-button type="primary" link>
                  <el-icon><Setting /></el-icon>
                  配置
                </el-button>
              </div>
            </div>
          </div>
        </el-scrollbar>
      </div>

      <!-- 右侧对话测试区 -->
      <div class="debug-panel">
        <div class="debug-header">
          <span class="debug-title">
            <el-icon><ChatDotRound /></el-icon>
            对话测试
          </span>
          <el-button text @click="clearMessages">
            <el-icon><RefreshRight /></el-icon>
            清空对话
          </el-button>
        </div>

        <div class="chat-container">
          <el-scrollbar ref="chatScrollRef">
            <div class="chat-messages">
              <div v-if="messages.length === 0" class="empty-chat">
                <el-icon :size="48"><ChatDotRound /></el-icon>
                <p>发送消息开始测试</p>
              </div>
              <div
                v-for="(msg, index) in messages"
                :key="index"
                class="message"
                :class="msg.role"
              >
                <div class="message-avatar">
                  <el-icon v-if="msg.role === 'user'"><User /></el-icon>
                  <el-icon v-else><Monitor /></el-icon>
                </div>
                <div class="message-content">
                  <div class="message-text">{{ msg.content }}</div>
                  <div class="message-time" v-if="msg.time">{{ msg.time }}</div>
                </div>
              </div>
              <div v-if="chatLoading" class="message assistant">
                <div class="message-avatar">
                  <el-icon><Monitor /></el-icon>
                </div>
                <div class="message-content">
                  <div class="typing-indicator">
                    <span></span><span></span><span></span>
                  </div>
                </div>
              </div>
            </div>
          </el-scrollbar>
        </div>

        <div class="chat-input">
          <el-input
            v-model="inputMessage"
            placeholder="输入消息进行测试..."
            @keyup.enter="sendMessage"
            :disabled="chatLoading"
          >
            <template #append>
              <el-button
                type="primary"
                @click="sendMessage"
                :loading="chatLoading"
                :disabled="!inputMessage.trim()"
              >
                <el-icon><Promotion /></el-icon>
              </el-button>
            </template>
          </el-input>
        </div>
      </div>
    </div>
  </div>

  <!-- 能力编辑对话框 -->
  <el-dialog
    v-model="capabilityDialogVisible"
    :title="editingCapabilityIndex >= 0 ? '编辑能力' : '添加能力'"
    width="500px"
  >
    <el-form :model="capabilityForm" label-width="100px">
      <el-form-item label="能力名称" required>
        <el-input 
          v-model="capabilityForm.name" 
          placeholder="例如：text_analysis, code_review"
        />
      </el-form-item>
      <el-form-item label="能力描述">
        <el-input
          v-model="capabilityForm.description"
          type="textarea"
          :rows="2"
          placeholder="描述该能力的用途"
        />
      </el-form-item>
      <el-form-item label="输入模式">
        <el-input
          v-model="capabilityForm.input_schema_str"
          type="textarea"
          :rows="3"
          placeholder='JSON 格式，例如：{"text": "string", "options": "object"}'
        />
        <div class="form-tip">定义该能力接收的输入参数（JSON 格式）</div>
      </el-form-item>
      <el-form-item label="输出模式">
        <el-input
          v-model="capabilityForm.output_schema_str"
          type="textarea"
          :rows="3"
          placeholder='JSON 格式，例如：{"result": "string", "confidence": "number"}'
        />
        <div class="form-tip">定义该能力返回的输出格式（JSON 格式）</div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="capabilityDialogVisible = false">取消</el-button>
      <el-button type="primary" @click="saveCapability">保存</el-button>
    </template>
  </el-dialog>

  <!-- 可调用 Agent 配置对话框 -->
  <el-dialog
    v-model="showAgentDialog"
    title="配置可调用的 Agent（A2A）"
    width="650px"
  >
    <div class="dialog-tip">
      <el-icon><InfoFilled /></el-icon>
      通过 A2A 协议，当前 Agent 可以调用选中的其他 Agent 来协作完成任务
    </div>
    <div class="dialog-grid" v-if="availableAgents.length > 0">
      <div
        v-for="ag in availableAgents"
        :key="ag.id"
        class="dialog-card"
        :class="{ selected: isCallableAgent(ag.id), disabled: ag.status !== 'running' }"
        @click="toggleCallableAgent(ag)"
      >
        <div class="dialog-card-icon">
          <el-icon><UserFilled /></el-icon>
        </div>
        <div class="dialog-card-info">
          <div class="dialog-card-name">{{ ag.name }}</div>
          <div class="dialog-card-desc">{{ ag.description || '无描述' }}</div>
        </div>
        <div class="dialog-card-status">
          <el-tag v-if="ag.status === 'running'" type="success" size="small">在线</el-tag>
          <el-tag v-else type="info" size="small">离线</el-tag>
        </div>
        <el-icon v-if="isCallableAgent(ag.id)" class="dialog-card-check">
          <CircleCheck />
        </el-icon>
      </div>
    </div>
    <el-empty v-else description="没有其他可用的 Agent">
      <el-button size="small" @click="$router.push('/agents'); showAgentDialog = false">
        前往创建 Agent
      </el-button>
    </el-empty>
    <template #footer>
      <span class="dialog-footer-info">已选择 {{ callableAgents.length }} 个</span>
      <el-button @click="showAgentDialog = false">关闭</el-button>
    </template>
  </el-dialog>

  <!-- 工具绑定配置对话框 -->
  <el-dialog
    v-model="showToolDialog"
    title="配置工具绑定"
    width="650px"
  >
    <div class="dialog-tip">
      <el-icon><InfoFilled /></el-icon>
      选择要绑定到此 Agent 的 MCP 工具
    </div>
    <div class="dialog-grid" v-if="mcpServers.length > 0">
      <div
        v-for="server in mcpServers"
        :key="server.id"
        class="dialog-card"
        :class="{ selected: selectedTools.includes(server.id) }"
        @click="toggleTool(server.id)"
      >
        <div class="dialog-card-icon tool">
          <el-icon><Connection /></el-icon>
        </div>
        <div class="dialog-card-info">
          <div class="dialog-card-name">{{ server.name }}</div>
          <div class="dialog-card-desc">{{ server.description || '无描述' }}</div>
        </div>
        <el-icon v-if="selectedTools.includes(server.id)" class="dialog-card-check">
          <CircleCheck />
        </el-icon>
      </div>
    </div>
    <el-empty v-else description="暂无可用工具">
      <el-button size="small" @click="$router.push('/mcp'); showToolDialog = false">
        前往 MCP 管理
      </el-button>
    </el-empty>
    <template #footer>
      <span class="dialog-footer-info">已选择 {{ selectedTools.length }} 个</span>
      <el-button @click="showToolDialog = false">关闭</el-button>
    </template>
  </el-dialog>

  <!-- Agent 能力配置对话框 -->
  <el-dialog
    v-model="showCapabilityDialog"
    title="配置 Agent 能力"
    width="700px"
  >
    <div class="capability-dialog-header">
      <div class="dialog-tip" style="margin-bottom: 0;">
        <el-icon><InfoFilled /></el-icon>
        定义 Agent 具备的能力，供其他 Agent 调用时参考
      </div>
      <div class="capability-dialog-actions">
        <el-dropdown trigger="click" @command="handleCapabilityCommand">
          <el-button 
            type="success" 
            size="small"
            :loading="extractingCapabilities"
            :disabled="!config.llm_config_id"
          >
            <el-icon><MagicStick /></el-icon>
            自动获取
            <el-icon class="el-icon--right"><ArrowDown /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="model" :disabled="!config.llm_config_id">
                <el-icon><Cpu /></el-icon>
                获取模型能力
              </el-dropdown-item>
              <el-dropdown-item 
                command="prompt" 
                :disabled="!config.system_prompt"
                divided
              >
                <el-icon><Document /></el-icon>
                从提示词提取
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
        <el-button type="primary" size="small" @click="showAddCapabilityDialog">
          <el-icon><Plus /></el-icon>
          添加能力
        </el-button>
      </div>
    </div>
    <div class="capabilities-list-dialog" v-if="capabilities.length > 0">
      <div 
        v-for="(cap, index) in capabilities" 
        :key="index" 
        class="capability-card-dialog"
      >
        <div class="capability-info">
          <div class="capability-name">
            {{ cap.name }}
            <el-tag v-if="cap.source === 'predefined'" type="info" size="small">模型能力</el-tag>
            <el-tag v-else-if="cap.source === 'extracted'" type="success" size="small">提取</el-tag>
          </div>
          <div class="capability-desc">{{ cap.description || '无描述' }}</div>
        </div>
        <div class="capability-actions">
          <el-button text type="primary" size="small" @click="editCapability(index)">
            <el-icon><Edit /></el-icon>
          </el-button>
          <el-button text type="danger" size="small" @click="removeCapability(index)">
            <el-icon><Delete /></el-icon>
          </el-button>
        </div>
      </div>
    </div>
    <el-empty v-else description="暂无能力配置">
      <div class="empty-actions">
        <el-button 
          size="small" 
          type="success" 
          @click="getModelCapabilities"
          :loading="extractingCapabilities"
          :disabled="!config.llm_config_id"
        >
          <el-icon><Cpu /></el-icon>
          获取模型能力
        </el-button>
        <el-button size="small" type="primary" @click="showAddCapabilityDialog">
          手动添加
        </el-button>
      </div>
      <div class="empty-tip">模型能力来自预定义列表，无需调用 LLM</div>
    </el-empty>
    <template #footer>
      <span class="dialog-footer-info">共 {{ capabilities.length }} 个能力</span>
      <el-button @click="showCapabilityDialog = false">关闭</el-button>
    </template>
  </el-dialog>

  <!-- 从提示词提取能力对话框 -->
  <el-dialog
    v-model="extractDialogVisible"
    title="从提示词提取能力"
    width="500px"
  >
    <div class="extract-dialog-content">
      <!-- 系统 Agent 未就绪 -->
      <template v-if="!systemAgentStatus.ready">
        <el-alert type="warning" :closable="false" style="margin-bottom: 16px;">
          <template #title>
            <strong>系统 Agent 未就绪</strong>
          </template>
          <p style="margin: 8px 0 0 0;">{{ systemAgentStatus.message }}</p>
        </el-alert>
        
        <div class="system-agent-info">
          <div class="info-row">
            <span class="info-label">系统 Agent：</span>
            <span class="info-value">{{ systemAgentStatus.name || '能力提取 Agent' }}</span>
          </div>
          <div class="info-row">
            <span class="info-label">当前状态：</span>
            <el-tag :type="systemAgentStatus.status === 'running' ? 'success' : 'info'" size="small">
              {{ systemAgentStatus.status === 'running' ? '已上线' : '未上线' }}
            </el-tag>
          </div>
          <div class="info-row">
            <span class="info-label">LLM 配置：</span>
            <span class="info-value" :class="{ warning: !systemAgentStatus.llm_config_id }">
              {{ systemAgentStatus.llm_config_id ? '已配置' : '未配置' }}
            </span>
          </div>
        </div>
        
        <p class="extract-dialog-tip" style="margin-top: 16px;">
          请前往「系统 Agent」页面，为「能力提取 Agent」配置 LLM 后即可使用此功能。
        </p>
      </template>
      
      <!-- 系统 Agent 已就绪 -->
      <template v-else>
        <el-alert type="info" :closable="false" style="margin-bottom: 16px;">
          <p style="margin: 0;">
            系统将使用「<strong>{{ systemAgentStatus.name }}</strong>」分析当前的系统提示词，自动提取业务能力列表。
          </p>
        </el-alert>
        
        <div class="prompt-preview">
          <div class="preview-label">将要分析的提示词：</div>
          <div class="preview-content">{{ config.system_prompt.substring(0, 200) }}{{ config.system_prompt.length > 200 ? '...' : '' }}</div>
        </div>
      </template>
    </div>
    <template #footer>
      <el-button @click="extractDialogVisible = false">取消</el-button>
      <el-button 
        v-if="!systemAgentStatus.ready"
        type="primary" 
        @click="goToSystemAgent"
      >
        前往配置
      </el-button>
      <el-button 
        v-else
        type="primary" 
        @click="extractCapabilities"
        :loading="extractingCapabilities"
      >
        开始提取
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, onActivated, onDeactivated, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { agentApi } from '@/api/agent'
import { llmApi } from '@/api/llm'
import type { Agent, LLMConfig } from '@/types'

interface MCPServer {
  id: string
  name: string
  description: string
  enabled: boolean
}

interface CallableAgentConfig {
  id: string
  name: string
  description: string
}

interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  time?: string
}

const route = useRoute()
const router = useRouter()
const agentId = route.params.id as string

// 数据
const loading = ref(true)
const saving = ref(false)
const publishing = ref(false)
const agent = ref<Agent | null>(null)
const llmConfigs = ref<LLMConfig[]>([])
const mcpServers = ref<MCPServer[]>([])
const selectedTools = ref<string[]>([])

// 可调用的 Agent（A2A）
const availableAgents = ref<Agent[]>([]) // 其他所有 Agent
const callableAgents = ref<CallableAgentConfig[]>([]) // 当前 Agent 可调用的 Agent

// 配置对话框状态
const showAgentDialog = ref(false)
const showToolDialog = ref(false)
const showCapabilityDialog = ref(false)

// 能力配置
interface Capability {
  name: string
  description: string
  input_schema?: Record<string, any>
  output_schema?: Record<string, any>
  source?: 'predefined' | 'extracted' | 'manual'  // 能力来源
}
const capabilities = ref<Capability[]>([])
const capabilityDialogVisible = ref(false)
const editingCapabilityIndex = ref(-1)
const capabilityForm = reactive({
  name: '',
  description: '',
  input_schema_str: '',
  output_schema_str: ''
})
const extractingCapabilities = ref(false) // 正在提取能力
const resettingConfig = ref(false) // 正在恢复默认配置

// 配置
const config = reactive({
  llm_config_id: '',
  system_prompt: ''
})

// 获取当前选中的 LLM 配置
const selectedLLMConfig = computed(() => {
  return llmConfigs.value.find(c => c.id === config.llm_config_id)
})

// 是否可以上线
const canPublish = computed(() => {
  if (!config.llm_config_id) return false
  const llm = selectedLLMConfig.value
  return llm && llm.enabled !== false
})

// 上线按钮禁用原因
const publishDisabledReason = computed(() => {
  if (!config.llm_config_id) return '请先选择 LLM 配置'
  const llm = selectedLLMConfig.value
  if (llm && llm.enabled === false) return `LLM "${llm.name}" 已被禁用`
  return ''
})

// 对话测试
const messages = ref<ChatMessage[]>([])
const inputMessage = ref('')
const chatLoading = ref(false)
const chatScrollRef = ref()

// 加载数据
// 轮询定时器
let statusPollTimer: ReturnType<typeof setInterval> | null = null
const POLL_INTERVAL = 5000 // 5秒轮询一次

// 轮询 Agent 状态
const pollAgentStatus = async () => {
  try {
    const agentData = await agentApi.get(agentId)
    // 只更新状态，不覆盖用户正在编辑的配置
    if (agent.value && agent.value.status !== agentData.status) {
      agent.value.status = agentData.status
      // 如果状态变为停止，提示用户
      if (agentData.status === 'stopped') {
        ElMessage.warning('Agent 已下线')
      }
    }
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
    // 并行加载
    const [agentData, llmData, allAgents] = await Promise.all([
      agentApi.get(agentId),
      llmApi.list(),
      agentApi.list()
    ])
    
    agent.value = agentData
    llmConfigs.value = llmData
    
    // 过滤掉当前 Agent，得到其他可用 Agent
    availableAgents.value = allAgents.filter((a: Agent) => a.id !== agentId)
    
    // 填充配置
    if (agentData.config) {
      config.llm_config_id = agentData.config.llm_config_id || ''
      config.system_prompt = agentData.config.system_prompt || ''
      selectedTools.value = agentData.config.tools || []
      capabilities.value = agentData.config.capabilities || []
      callableAgents.value = agentData.config.callable_agents || []
    }
    
    // 加载 MCP 服务器（模拟数据，实际需要接口）
    // mcpServers.value = await mcpApi.list()
    mcpServers.value = [
      { id: '1', name: 'Web Search', description: '网页搜索工具', enabled: true },
      { id: '2', name: 'File Manager', description: '文件管理工具', enabled: true },
      { id: '3', name: 'Code Executor', description: '代码执行工具', enabled: true }
    ]
  } catch (error) {
    ElMessage.error('加载 Agent 配置失败')
    console.error(error)
  } finally {
    loading.value = false
  }
}

// 刷新 LLM 配置列表（下拉框展开时）
const refreshLLMConfigs = async () => {
  try {
    llmConfigs.value = await llmApi.list()
  } catch {
    // 静默失败
  }
}

// 恢复系统 Agent 默认配置
const handleResetSystemConfig = async () => {
  if (!agent.value?.is_system || !agent.value?.system_type) {
    ElMessage.error('非系统 Agent 无法恢复默认配置')
    return
  }

  if (agent.value.status === 'running') {
    ElMessage.warning('请先下线系统 Agent 后再恢复默认配置')
    return
  }

  resettingConfig.value = true
  try {
    const res = await agentApi.resetSystemAgentConfig(agent.value.system_type)
    ElMessage.success(res.message || '已恢复默认配置')
    
    // 更新本地数据
    if (res.agent) {
      agent.value = res.agent
      config.system_prompt = res.agent.config?.system_prompt || ''
      config.llm_config_id = res.agent.config?.llm_config_id || ''
    }
  } catch (error: any) {
    ElMessage.error(error.response?.data?.error || '恢复失败')
    console.error(error)
  } finally {
    resettingConfig.value = false
  }
}

// 保存配置
const handleSave = async () => {
  if (!config.llm_config_id) {
    ElMessage.warning('请选择 LLM 配置')
    return
  }
  
  saving.value = true
  try {
    await agentApi.update(agentId, {
      name: agent.value?.name,
      description: agent.value?.description,
      config: {
        llm_config_id: config.llm_config_id,
        system_prompt: config.system_prompt,
        tools: selectedTools.value,
        capabilities: capabilities.value,
        callable_agents: callableAgents.value
      }
    })
    ElMessage.success('配置保存成功')
  } catch (error) {
    ElMessage.error('保存失败')
    console.error(error)
  } finally {
    saving.value = false
  }
}

// 上线 Agent
const handlePublish = async () => {
  if (!config.llm_config_id) {
    ElMessage.warning('请先选择 LLM 配置')
    return
  }
  
  // 先保存配置
  await handleSave()
  
  publishing.value = true
  try {
    const updatedAgent = await agentApi.start(agentId) as any
    ElMessage.success('Agent 已上线')
    // 使用返回的数据立即更新状态
    if (updatedAgent?.status) {
      agent.value.status = updatedAgent.status
    }
  } catch (error) {
    ElMessage.error('上线失败')
    console.error(error)
  } finally {
    publishing.value = false
  }
}

// 下线 Agent
const handleOffline = async () => {
  publishing.value = true
  try {
    const updatedAgent = await agentApi.stop(agentId) as any
    ElMessage.success('Agent 已下线')
    // 使用返回的数据立即更新状态
    if (updatedAgent?.status) {
      agent.value.status = updatedAgent.status
    }
  } catch (error) {
    ElMessage.error('下线失败')
    console.error(error)
  } finally {
    publishing.value = false
  }
}

// 工具切换
const toggleTool = (toolId: string) => {
  const index = selectedTools.value.indexOf(toolId)
  if (index > -1) {
    selectedTools.value.splice(index, 1)
  } else {
    selectedTools.value.push(toolId)
  }
}

// 获取工具名称
const getToolName = (toolId: string) => {
  const tool = mcpServers.value.find(t => t.id === toolId)
  return tool?.name || toolId
}

// 可调用 Agent 相关
const isCallableAgent = (agentId: string) => {
  return callableAgents.value.some(a => a.id === agentId)
}

const toggleCallableAgent = (ag: Agent) => {
  const index = callableAgents.value.findIndex(a => a.id === ag.id)
  if (index > -1) {
    callableAgents.value.splice(index, 1)
  } else {
    callableAgents.value.push({
      id: ag.id,
      name: ag.name,
      description: ag.description || ''
    })
  }
}

// 能力管理
const showAddCapabilityDialog = () => {
  editingCapabilityIndex.value = -1
  capabilityForm.name = ''
  capabilityForm.description = ''
  capabilityForm.input_schema_str = ''
  capabilityForm.output_schema_str = ''
  capabilityDialogVisible.value = true
}

const editCapability = (index: number) => {
  const cap = capabilities.value[index]
  editingCapabilityIndex.value = index
  capabilityForm.name = cap.name
  capabilityForm.description = cap.description
  capabilityForm.input_schema_str = cap.input_schema ? JSON.stringify(cap.input_schema, null, 2) : ''
  capabilityForm.output_schema_str = cap.output_schema ? JSON.stringify(cap.output_schema, null, 2) : ''
  capabilityDialogVisible.value = true
}

const removeCapability = (index: number) => {
  capabilities.value.splice(index, 1)
  ElMessage.success('能力已移除，请保存配置')
}

// 处理能力获取下拉菜单命令
const handleCapabilityCommand = (command: string) => {
  if (command === 'model') {
    getModelCapabilities()
  } else if (command === 'prompt') {
    showExtractDialog()
  }
}

// 获取模型预定义能力（无需调用 LLM）
const getModelCapabilities = async () => {
  if (!config.llm_config_id) {
    ElMessage.warning('请先选择 LLM 配置')
    return
  }

  extractingCapabilities.value = true
  try {
    const response = await agentApi.getModelCapabilities(config.llm_config_id)
    const predefined = response.capabilities || []
    
    if (predefined.length === 0) {
      ElMessage.warning('该模型没有预定义的能力')
      return
    }

    // 合并到现有能力（去重）
    const existingNames = new Set(capabilities.value.map(c => c.name))
    let addedCount = 0
    for (const cap of predefined) {
      if (!existingNames.has(cap.name)) {
        capabilities.value.push({
          name: cap.name,
          description: cap.description,
          source: 'predefined'
        })
        addedCount++
      }
    }

    if (addedCount > 0) {
      ElMessage.success(`成功获取 ${addedCount} 个模型能力，请保存配置`)
    } else {
      ElMessage.info('所有模型能力已存在')
    }
  } catch (error: any) {
    ElMessage.error('获取模型能力失败: ' + (error.message || '未知错误'))
  } finally {
    extractingCapabilities.value = false
  }
}

// 从提示词提取能力对话框
const extractDialogVisible = ref(false)

// 系统 Agent 状态
const systemAgentStatus = reactive({
  id: '',
  name: '',
  description: '',
  status: '',
  llm_config_id: '',
  ready: false,
  message: ''
})

// 加载系统 Agent 状态
const loadSystemAgentStatus = async () => {
  try {
    const status = await agentApi.getSystemAgentStatus('capability-extractor')
    Object.assign(systemAgentStatus, status)
  } catch (error) {
    systemAgentStatus.ready = false
    systemAgentStatus.message = '无法获取系统 Agent 状态'
  }
}

const showExtractDialog = async () => {
  if (!config.system_prompt.trim()) {
    ElMessage.warning('请先输入系统提示词')
    return
  }
  // 加载系统 Agent 状态
  await loadSystemAgentStatus()
  extractDialogVisible.value = true
}

// 前往系统 Agent 配置页
const goToSystemAgent = () => {
  extractDialogVisible.value = false
  router.push(`/agents/${systemAgentStatus.id}/config`)
}

// 从提示词提取能力（使用系统 Agent）
const extractCapabilities = async () => {
  if (!config.system_prompt.trim()) {
    ElMessage.warning('请先输入系统提示词')
    return
  }

  extractDialogVisible.value = false
  extractingCapabilities.value = true
  
  try {
    const response = await agentApi.extractCapabilities({
      system_prompt: config.system_prompt
    })
    
    // 检查是否有错误
    if (response.code) {
      if (response.code === 'SYSTEM_AGENT_NO_LLM') {
        ElMessage.warning(response.message || '系统 Agent 未配置 LLM')
        return
      }
      ElMessage.error(response.message || '提取能力失败')
      return
    }

    const extracted = response.capabilities || []
    if (extracted.length === 0) {
      ElMessage.warning(response.warning || '未能从提示词中提取到能力，请手动添加')
      return
    }

    // 合并到现有能力（去重）
    const existingNames = new Set(capabilities.value.map(c => c.name))
    let addedCount = 0
    for (const cap of extracted) {
      if (!existingNames.has(cap.name)) {
        capabilities.value.push({
          name: cap.name,
          description: cap.description,
          source: 'extracted'
        })
        addedCount++
      }
    }

    if (addedCount > 0) {
      ElMessage.success(`成功提取并添加 ${addedCount} 个能力，请保存配置`)
    } else {
      ElMessage.info('所有提取的能力已存在')
    }
  } catch (error: any) {
    ElMessage.error('提取能力失败: ' + (error.message || '未知错误'))
  } finally {
    extractingCapabilities.value = false
  }
}

const saveCapability = () => {
  if (!capabilityForm.name.trim()) {
    ElMessage.warning('请输入能力名称')
    return
  }
  
  const cap: Capability = {
    name: capabilityForm.name.trim(),
    description: capabilityForm.description.trim()
  }
  
  // 解析输入模式
  if (capabilityForm.input_schema_str.trim()) {
    try {
      cap.input_schema = JSON.parse(capabilityForm.input_schema_str)
    } catch {
      ElMessage.error('输入模式 JSON 格式无效')
      return
    }
  }
  
  // 解析输出模式
  if (capabilityForm.output_schema_str.trim()) {
    try {
      cap.output_schema = JSON.parse(capabilityForm.output_schema_str)
    } catch {
      ElMessage.error('输出模式 JSON 格式无效')
      return
    }
  }
  
  if (editingCapabilityIndex.value >= 0) {
    capabilities.value[editingCapabilityIndex.value] = cap
    ElMessage.success('能力已更新，请保存配置')
  } else {
    capabilities.value.push(cap)
    ElMessage.success('能力已添加，请保存配置')
  }
  
  capabilityDialogVisible.value = false
}

// 发送消息（测试对话）
const sendMessage = async () => {
  const content = inputMessage.value.trim()
  if (!content || chatLoading.value) return
  
  if (!config.llm_config_id) {
    ElMessage.warning('请先选择 LLM 配置')
    return
  }
  
  // 添加用户消息
  messages.value.push({
    role: 'user',
    content,
    time: new Date().toLocaleTimeString()
  })
  inputMessage.value = ''
  
  // 滚动到底部
  await nextTick()
  scrollToBottom()
  
  // 调用测试 API
  chatLoading.value = true
  try {
    const response = await agentApi.test(agentId, {
      message: content,
      llm_config_id: config.llm_config_id,
      system_prompt: config.system_prompt,
      callable_agents: callableAgents.value
    })
    
    messages.value.push({
      role: 'assistant',
      content: response.message || response.result || '无响应',
      time: new Date().toLocaleTimeString()
    })
  } catch (error: any) {
    messages.value.push({
      role: 'assistant',
      content: `错误: ${error.response?.data?.error || error.message || '请求失败'}`,
      time: new Date().toLocaleTimeString()
    })
  } finally {
    chatLoading.value = false
    await nextTick()
    scrollToBottom()
  }
}

// 清空对话
const clearMessages = () => {
  messages.value = []
}

// 滚动到底部
const scrollToBottom = () => {
  if (chatScrollRef.value) {
    const scrollbar = chatScrollRef.value
    scrollbar.setScrollTop(scrollbar.wrapRef.scrollHeight)
  }
}

// 返回
const goBack = () => {
  router.push('/agents')
}

// 页面可见性变化时控制轮询
const handleVisibilityChange = () => {
  if (document.visibilityState === 'visible') {
    refreshLLMConfigs()
    pollAgentStatus() // 立即刷新一次状态
    startStatusPolling() // 恢复轮询
  } else {
    stopStatusPolling() // 页面不可见时停止轮询
  }
}

onMounted(() => {
  loadData()
  startStatusPolling()
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

// 从 keep-alive 缓存激活时刷新 LLM 配置并恢复轮询
onActivated(() => {
  refreshLLMConfigs()
  pollAgentStatus() // 立即刷新一次状态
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
.agent-config {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #f5f7fa;
}

.header {
  height: 56px;
  background: #fff;
  border-bottom: 1px solid #e4e7ed;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 20px;
  flex-shrink: 0;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 16px;
}

.agent-name {
  font-size: 16px;
  font-weight: 600;
  color: #303133;
}

.main-content {
  flex: 1;
  display: flex;
  overflow: hidden;
}

/* 左侧配置区 */
.config-panel {
  width: 50%;
  background: #fff;
  border-right: 1px solid #e4e7ed;
  display: flex;
  flex-direction: column;
}

.config-content {
  padding: 20px;
}

.config-section {
  margin-bottom: 24px;
}

.section-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: #303133;
  margin-bottom: 16px;
}

.form-tip {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
}

.form-tip.warning {
  color: #e6a23c;
  display: flex;
  align-items: center;
  gap: 4px;
}

.link {
  color: #409eff;
  text-decoration: none;
}

.link:hover {
  text-decoration: underline;
}

/* 工具网格 */
.tools-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.tool-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
  position: relative;
}

.tool-card:hover {
  border-color: #409eff;
  background: #f5f7fa;
}

.tool-card.selected {
  border-color: #409eff;
  background: #ecf5ff;
}

.tool-icon {
  width: 40px;
  height: 40px;
  background: #e6f0ff;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #409eff;
  font-size: 20px;
}

.tool-info {
  flex: 1;
  min-width: 0;
}

.tool-name {
  font-size: 14px;
  font-weight: 500;
  color: #303133;
}

.tool-desc {
  font-size: 12px;
  color: #909399;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-check {
  color: #409eff;
  font-size: 18px;
}

/* 右侧对话区 */
.debug-panel {
  width: 50%;
  display: flex;
  flex-direction: column;
  background: #fafbfc;
}

.debug-header {
  height: 48px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 16px;
  border-bottom: 1px solid #e4e7ed;
  background: #fff;
}

.debug-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 500;
  color: #303133;
}

.chat-container {
  flex: 1;
  overflow: hidden;
}

.chat-messages {
  padding: 16px;
  min-height: 100%;
}

.empty-chat {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 300px;
  color: #909399;
}

.empty-chat p {
  margin-top: 16px;
  font-size: 14px;
}

.message {
  display: flex;
  gap: 12px;
  margin-bottom: 16px;
}

.message.user {
  flex-direction: row-reverse;
}

.message-avatar {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.message.user .message-avatar {
  background: #409eff;
  color: #fff;
}

.message.assistant .message-avatar {
  background: #e6f0ff;
  color: #409eff;
}

.message-content {
  max-width: 70%;
}

.message-text {
  padding: 12px 16px;
  border-radius: 12px;
  font-size: 14px;
  line-height: 1.6;
  word-break: break-word;
}

.message.user .message-text {
  background: #409eff;
  color: #fff;
  border-bottom-right-radius: 4px;
}

.message.assistant .message-text {
  background: #fff;
  color: #303133;
  border-bottom-left-radius: 4px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.05);
}

.message-time {
  font-size: 11px;
  color: #909399;
  margin-top: 4px;
  text-align: right;
}

.message.user .message-time {
  text-align: left;
}

/* 输入提示动画 */
.typing-indicator {
  display: flex;
  gap: 4px;
  padding: 8px 0;
}

.typing-indicator span {
  width: 8px;
  height: 8px;
  background: #909399;
  border-radius: 50%;
  animation: typing 1.4s infinite ease-in-out both;
}

.typing-indicator span:nth-child(1) { animation-delay: -0.32s; }
.typing-indicator span:nth-child(2) { animation-delay: -0.16s; }

@keyframes typing {
  0%, 80%, 100% { transform: scale(0.6); opacity: 0.5; }
  40% { transform: scale(1); opacity: 1; }
}

.chat-input {
  padding: 16px;
  background: #fff;
  border-top: 1px solid #e4e7ed;
}

.chat-input :deep(.el-input-group__append) {
  padding: 0;
}

.chat-input :deep(.el-input-group__append .el-button) {
  border-radius: 0 4px 4px 0;
  margin: 0;
}

/* 能力列表样式 */
.capabilities-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.capability-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  background: #f5f7fa;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
  transition: all 0.2s;
}

.capability-card:hover {
  border-color: #409eff;
  background: #f0f7ff;
}

.capability-info {
  flex: 1;
  min-width: 0;
}

.capability-name {
  font-size: 14px;
  font-weight: 500;
  color: #303133;
  margin-bottom: 4px;
}

.capability-desc {
  font-size: 12px;
  color: #909399;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.capability-actions {
  display: flex;
  gap: 4px;
  margin-left: 12px;
}

/* 可调用 Agent 网格 */
.callable-agents-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.agent-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
  position: relative;
}

.agent-card:hover:not(.disabled) {
  border-color: #409eff;
  background: #f5f7fa;
}

.agent-card.selected {
  border-color: #409eff;
  background: #ecf5ff;
}

.agent-card.disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.agent-icon {
  width: 40px;
  height: 40px;
  background: #e8f4ff;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #409eff;
  font-size: 20px;
}

.agent-info {
  flex: 1;
  min-width: 0;
}

.agent-card-name {
  font-size: 14px;
  font-weight: 500;
  color: #303133;
}

.agent-card-desc {
  font-size: 12px;
  color: #909399;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-status {
  margin-right: 24px;
}

.agent-check {
  position: absolute;
  right: 12px;
  top: 50%;
  transform: translateY(-50%);
  color: #409eff;
  font-size: 18px;
}

/* 能力获取下拉菜单 */
.dropdown-hint {
  font-size: 11px;
  color: #909399;
  margin-left: 8px;
}

/* 空状态操作 */
.empty-actions {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
}

.empty-tip {
  font-size: 12px;
  color: #909399;
}

/* 提取对话框 */
.extract-dialog-content {
  padding: 0 10px;
}

.extract-dialog-tip {
  font-size: 14px;
  color: #606266;
  margin-bottom: 16px;
  line-height: 1.6;
}

/* 系统 Agent 信息 */
.system-agent-info {
  background: #f5f7fa;
  border-radius: 8px;
  padding: 16px;
}

.system-agent-info .info-row {
  display: flex;
  align-items: center;
  margin-bottom: 8px;
}

.system-agent-info .info-row:last-child {
  margin-bottom: 0;
}

.system-agent-info .info-label {
  font-size: 13px;
  color: #909399;
  width: 100px;
}

.system-agent-info .info-value {
  font-size: 13px;
  color: #303133;
}

.system-agent-info .info-value.warning {
  color: #e6a23c;
}

/* 提示词预览 */
.prompt-preview {
  background: #f5f7fa;
  border-radius: 8px;
  padding: 12px;
}

.prompt-preview .preview-label {
  font-size: 12px;
  color: #909399;
  margin-bottom: 8px;
}

.prompt-preview .preview-content {
  font-size: 13px;
  color: #606266;
  line-height: 1.5;
  max-height: 100px;
  overflow: hidden;
}

.llm-option {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
}

.llm-option-info {
  font-size: 12px;
  color: #909399;
}

/* 能力来源标签 */
.capability-name {
  display: flex;
  align-items: center;
  gap: 8px;
}

.capability-name .el-tag {
  font-size: 10px;
}

/* 选择摘要样式 */
.selection-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  background: #f5f7fa;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
}

.selection-summary:hover {
  border-color: #409eff;
  background: #f0f7ff;
}

.summary-content {
  flex: 1;
  min-width: 0;
}

.selected-items {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.empty-text {
  color: #909399;
  font-size: 13px;
}

/* 配置对话框样式 */
.dialog-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 10px 12px;
  background: #ecf5ff;
  border-radius: 6px;
  font-size: 13px;
  color: #409eff;
  margin-bottom: 16px;
}

.dialog-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 400px;
  overflow-y: auto;
}

.dialog-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
}

.dialog-card:hover:not(.disabled) {
  border-color: #409eff;
  background: #f5f7fa;
}

.dialog-card.selected {
  border-color: #409eff;
  background: #ecf5ff;
}

.dialog-card.disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.dialog-card-icon {
  width: 40px;
  height: 40px;
  background: #e8f4ff;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #409eff;
  font-size: 20px;
  flex-shrink: 0;
}

.dialog-card-icon.tool {
  background: #f0f9eb;
  color: #67c23a;
}

.dialog-card-info {
  flex: 1;
  min-width: 0;
}

.dialog-card-name {
  font-size: 14px;
  font-weight: 500;
  color: #303133;
  margin-bottom: 2px;
}

.dialog-card-desc {
  font-size: 12px;
  color: #909399;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dialog-card-status {
  flex-shrink: 0;
}

.dialog-card-check {
  color: #409eff;
  font-size: 20px;
  flex-shrink: 0;
}

.dialog-footer-info {
  float: left;
  line-height: 32px;
  font-size: 13px;
  color: #909399;
}

/* 能力配置对话框 */
.capability-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}

.capability-dialog-actions {
  display: flex;
  gap: 8px;
}

.capabilities-list-dialog {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 350px;
  overflow-y: auto;
}

.capability-card-dialog {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  background: #f5f7fa;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
  transition: all 0.2s;
}

.capability-card-dialog:hover {
  border-color: #409eff;
  background: #f0f7ff;
}
</style>
