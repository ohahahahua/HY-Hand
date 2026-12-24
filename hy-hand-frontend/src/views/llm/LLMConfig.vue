<template>
  <div class="llm-config">
    <el-card class="toolbar-card">
      <el-button type="primary" @click="handleCreate">
        <el-icon><Plus /></el-icon>
        添加配置
      </el-button>
      <el-button @click="loadData">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
      <el-divider direction="vertical" />
      <el-button @click="handleExport">
        <el-icon><Download /></el-icon>
        导出
      </el-button>
      <el-button @click="showImportDialog = true">
        <el-icon><Upload /></el-icon>
        导入
      </el-button>
    </el-card>

    <el-card class="table-card">
      <el-table :data="configs" v-loading="loading">
        <el-table-column prop="name" label="名称" min-width="150" />
        <el-table-column prop="provider" label="提供商" width="120">
          <template #default="{ row }">
            <el-tag size="small">{{ row.provider }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="model" label="模型" min-width="180" show-overflow-tooltip />
        <el-table-column prop="is_default" label="默认" width="70" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.is_default" type="success" size="small">是</el-tag>
            <el-tag v-else type="info" size="small">否</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="enabled" label="启用" width="70" align="center">
          <template #default="{ row }">
            <el-switch
              v-model="row.enabled"
              @change="val => handleToggleEnabled(row, val === true)"
              :loading="row._toggling"
              size="small"
            />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="handleShowDetail(row)">
              详情
            </el-button>
            <el-button size="small" text type="primary" @click="handleEdit(row)">
              编辑
            </el-button>
            <el-button size="small" text type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 创建/编辑对话框 -->
    <el-dialog v-model="dialogVisible" :title="dialogTitle" width="600px" @close="resetForm">
      <el-form :model="form" :rules="rules" ref="formRef" label-width="120px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入配置名称" />
        </el-form-item>
        <el-form-item label="提供商" prop="provider">
          <el-select v-model="form.provider" placeholder="请选择提供商" style="width: 100%">
            <el-option
              v-for="provider in providers"
              :key="provider.name"
              :label="provider.name"
              :value="provider.name"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="模型" prop="model">
          <div style="display: flex; gap: 10px;">
            <el-select
              v-model="form.model"
              placeholder="请选择模型"
              style="flex: 1"
              filterable
              allow-create
            >
              <el-option
                v-for="model in availableModels"
                :key="model"
                :label="model"
                :value="model"
              />
            </el-select>
            <el-button 
              @click="handleFetchModels" 
              :loading="fetchingModels"
              :disabled="!form.api_key || (form.provider === 'custom' && !form.base_url)"
            >
              获取模型
            </el-button>
          </div>
          <div class="form-tip" v-if="form.provider === 'custom'">
            自定义提供商需要先填写 Base URL 和 API Key
          </div>
        </el-form-item>
        <el-form-item label="API Key" prop="api_key">
          <el-input
            v-model="form.api_key"
            type="password"
            placeholder="请输入 API Key"
            show-password
            @blur="handleApiKeyBlur"
          />
          <div class="form-tip" v-if="apiKeyStatus === 'valid'">
            <el-icon style="color: #67c23a;"><CircleCheck /></el-icon>
            API Key 验证通过
          </div>
          <div class="form-tip" v-else-if="apiKeyStatus === 'invalid'">
            <el-icon style="color: #f56c6c;"><CircleClose /></el-icon>
            API Key 验证失败
          </div>
          <div class="form-tip" v-else-if="apiKeyStatus === 'validating'">
            <el-icon class="is-loading"><Loading /></el-icon>
            验证中...
          </div>
        </el-form-item>
        <el-form-item label="Base URL">
          <el-input v-model="form.base_url" :placeholder="currentProviderDefaultURL || '请输入 Base URL（可选）'" />
          <div class="form-tip" v-if="currentProviderDefaultURL">
            默认: {{ currentProviderDefaultURL }}
          </div>
        </el-form-item>
        <el-form-item label="使用代理">
          <div style="display: flex; align-items: center; gap: 12px;">
            <el-switch v-model="proxyEnabled" @change="val => onProxyEnabledChange(val === true)" />
            <span style="color: #909399; font-size: 12px;">
              {{ proxyEnabled ? '已开启' : '未开启' }}
            </span>
          </div>
        </el-form-item>
        <el-form-item label="代理地址" v-if="proxyEnabled">
          <div style="display: flex; gap: 8px; width: 100%;">
            <el-input
              v-model="proxyHost"
              placeholder="输入 IP:端口，如 192.168.1.3:7897"
              style="flex: 1;"
              @input="onProxyHostInput"
            />
            <el-button
              @click="handleTestProxy"
              :loading="testingProxy"
              :disabled="!proxyHost"
            >
              测试代理
            </el-button>
          </div>
          <!-- 三种协议测试结果 -->
          <div v-if="proxyHost && hasProxyTestResults" style="margin-top: 8px;">
            <div
              v-for="item in generatedProxyURLs"
              :key="item.url"
              style="display: flex; align-items: center; gap: 8px; padding: 6px 10px; margin-bottom: 4px; border-radius: 6px;"
              :style="{
                background: form.proxy_url === item.url ? '#ecf5ff' : '#f5f7fa',
                border: form.proxy_url === item.url ? '1px solid #b3d8ff' : '1px solid #ebeef5'
              }"
            >
              <el-tag
                :type="item.status === 'success' ? 'success' : item.status === 'fail' ? 'danger' : 'info'"
                size="small"
                style="font-family: monospace; min-width: 70px; text-align: center;"
              >
                {{ item.scheme }}://
              </el-tag>
              <span style="flex: 1; font-size: 13px; font-family: monospace; color: #606266;">
                {{ item.url }}
              </span>
              <span v-if="item.status === 'success'" style="color: #67c23a; font-size: 12px; white-space: nowrap;">
                ✓ {{ item.latency }}ms
              </span>
              <span v-else-if="item.status === 'fail'" style="color: #f56c6c; font-size: 12px; white-space: nowrap;">
                ✗ 不可用
              </span>
              <span v-else-if="item.status === 'testing'" style="color: #909399; font-size: 12px;">
                测试中...
              </span>
              <el-tag v-if="form.proxy_url === item.url" type="success" size="small" effect="dark">
                已选用
              </el-tag>
            </div>
          </div>
          <div class="form-tip" v-if="form.proxy_url">
            当前使用: {{ form.proxy_url }}
          </div>
          <div class="form-tip" v-else-if="proxyHost">
            点击"测试代理"自动检测可用协议
          </div>
        </el-form-item>
        <el-form-item label="默认配置">
          <el-switch v-model="form.is_default" />
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="form.enabled" />
          <span style="margin-left: 8px; color: #909399; font-size: 12px;">
            {{ form.enabled ? '已启用' : '已禁用' }}
          </span>
        </el-form-item>
        <el-form-item label="其他配置">
          <el-input
            v-model="configJson"
            type="textarea"
            :rows="5"
            placeholder='请输入 JSON 格式的配置，例如：{"temperature": 0.7, "max_tokens": 2000}'
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">确定</el-button>
      </template>
    </el-dialog>

    <!-- 详情弹窗 -->
    <el-dialog v-model="detailVisible" title="配置详情" width="550px">
      <el-descriptions :column="1" border v-if="detailConfig">
        <el-descriptions-item label="ID">
          <span style="font-family: monospace; font-size: 12px;">{{ detailConfig.id }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="名称">{{ detailConfig.name }}</el-descriptions-item>
        <el-descriptions-item label="提供商">
          <el-tag size="small">{{ detailConfig.provider }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="模型">{{ detailConfig.model }}</el-descriptions-item>
        <el-descriptions-item label="Base URL">
          {{ detailConfig.base_url || '使用默认' }}
        </el-descriptions-item>
        <el-descriptions-item label="代理地址">
          {{ detailConfig.proxy_url || '无' }}
        </el-descriptions-item>
        <el-descriptions-item label="默认配置">
          <el-tag :type="detailConfig.is_default ? 'success' : 'info'" size="small">
            {{ detailConfig.is_default ? '是' : '否' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="启用状态">
          <el-tag :type="detailConfig.enabled ? 'success' : 'danger'" size="small">
            {{ detailConfig.enabled ? '已启用' : '已禁用' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="创建时间">{{ detailConfig.created_at }}</el-descriptions-item>
        <el-descriptions-item label="更新时间">{{ detailConfig.updated_at }}</el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
        <el-button type="primary" @click="detailVisible = false; handleEdit(detailConfig!)">编辑</el-button>
      </template>
    </el-dialog>

    <!-- 导入对话框 -->
    <el-dialog v-model="showImportDialog" title="导入 LLM 配置" width="600px">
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
import { ref, reactive, computed, watch, h, onActivated } from 'vue'
import { ElMessage, ElMessageBox, ElTooltip, type FormInstance } from 'element-plus'
import { llmApi } from '@/api/llm'
import type { LLMConfig, LLMProvider } from '@/types'

// 数据
const configs = ref<LLMConfig[]>([])
const providers = ref<LLMProvider[]>([])
const loading = ref(false)
const dialogVisible = ref(false)
const detailVisible = ref(false)
const detailConfig = ref<LLMConfig | null>(null)
const submitting = ref(false)
const isEdit = ref(false)
const currentConfig = ref<LLMConfig | null>(null)
const formRef = ref<FormInstance>()
const fetchingModels = ref(false)
const fetchedModels = ref<string[]>([])
const apiKeyStatus = ref<'idle' | 'validating' | 'valid' | 'invalid'>('idle')
const showImportDialog = ref(false)
const importData = ref('')
const importing = ref(false)

// 代理配置
const proxyEnabled = ref(false)
const proxyHost = ref('')
const testingProxy = ref(false)

// 代理测试结果
interface ProxyURLItem {
  scheme: string
  url: string
  status: '' | 'testing' | 'success' | 'fail'
  latency: number
}
const proxyTestResults = ref<Record<string, { success: boolean; latency: number }>>({})

// 自动生成三种协议地址
const generatedProxyURLs = computed<ProxyURLItem[]>(() => {
  const host = proxyHost.value.trim()
  if (!host) return []
  return ['http', 'https', 'socks5'].map(scheme => {
    const url = `${scheme}://${host}`
    const result = proxyTestResults.value[url]
    return {
      scheme,
      url,
      status: testingProxy.value ? 'testing' as const :
              result ? (result.success ? 'success' as const : 'fail' as const) : '' as const,
      latency: result?.latency || 0
    }
  })
})

// 是否有测试结果
const hasProxyTestResults = computed(() => {
  return testingProxy.value || Object.keys(proxyTestResults.value).length > 0
})

// 用户输入主机端口时
const onProxyHostInput = () => {
  const host = proxyHost.value.trim()
  // 如果用户粘贴了完整 URL，自动拆分
  const schemeMatch = host.match(/^(https?|socks5|socks5h):\/\/(.+)$/)
  if (schemeMatch) {
    proxyHost.value = schemeMatch[2]
  }
  // 清空旧的测试结果和选中状态，等用户点测试后自动选
  form.proxy_url = ''
  proxyTestResults.value = {}
}

// 测试代理连通性：并发测试三种协议，自动选最优
const handleTestProxy = async () => {
  const host = proxyHost.value.trim()
  if (!host) return

  testingProxy.value = true
  proxyTestResults.value = {}
  form.proxy_url = ''

  const urls = ['http', 'https', 'socks5'].map(s => `${s}://${host}`)

  try {
    const res = await llmApi.testProxy({ proxy_urls: urls })
    const results: Record<string, { success: boolean; latency: number }> = {}
    for (const r of res.results) {
      results[r.proxy_url] = { success: r.success, latency: r.latency_ms }
    }
    proxyTestResults.value = results

    // 自动选延迟最低的成功协议
    const successResults = res.results
      .filter(r => r.success)
      .sort((a, b) => a.latency_ms - b.latency_ms)

    if (successResults.length > 0) {
      form.proxy_url = successResults[0].proxy_url
      const total = res.results.length
      const ok = successResults.length
      ElMessage.success(`${ok}/${total} 种协议可用，已自动选择最优: ${successResults[0].proxy_url}（${successResults[0].latency_ms}ms）`)
    } else {
      ElMessage.error('所有协议均不可用，请检查代理地址和端口')
    }
  } catch {
    ElMessage.error('测试代理请求失败')
  } finally {
    testingProxy.value = false
  }
}

// 关闭代理时清空 proxy_url
const onProxyEnabledChange = (enabled: boolean) => {
  if (!enabled) {
    form.proxy_url = ''
  } else {
    const host = proxyHost.value.trim()
    if (host) {
      form.proxy_url = `http://${host}`
    }
  }
}

// 从完整 proxy_url 解析出主机端口（编辑回填用）
const parseProxyURL = (url: string) => {
  if (!url) {
    proxyEnabled.value = false
    proxyHost.value = ''
    return
  }
  proxyEnabled.value = true
  const match = url.match(/^(https?|socks5|socks5h):\/\/(.+)$/)
  if (match) {
    proxyHost.value = match[2]
  } else {
    proxyHost.value = url
  }
}

// 表单
const form = reactive({
  name: '',
  provider: '',
  model: '',
  api_key: '',
  base_url: '',
  proxy_url: '',
  is_default: false,
  enabled: true,  // 默认启用
  parameters: {}
})

const configJson = ref('{}')

// 表单规则
const rules = {
  name: [{ required: true, message: '请输入配置名称', trigger: 'blur' }],
  provider: [{ required: true, message: '请选择提供商', trigger: 'change' }],
  model: [{ required: true, message: '请选择模型', trigger: 'change' }],
  api_key: [{ required: true, message: '请输入 API Key', trigger: 'blur' }]
}

// 对话框标题
const dialogTitle = computed(() => (isEdit.value ? '编辑 LLM 配置' : '添加 LLM 配置'))

// 当前提供商的预定义模型列表
const currentProviderModels = computed(() => {
  const provider = providers.value.find((p) => p.name === form.provider)
  return provider?.models || []
})

// 可用模型列表（动态获取的优先，否则用预定义的）
const availableModels = computed(() => {
  if (fetchedModels.value.length > 0) {
    return fetchedModels.value
  }
  return currentProviderModels.value
})

// 当前提供商的默认 URL
const currentProviderDefaultURL = computed(() => {
  const provider = providers.value.find((p) => p.name === form.provider)
  return provider?.default_url || ''
})

// 当提供商改变时，清空获取的模型列表和验证状态
watch(() => form.provider, () => {
  fetchedModels.value = []
  apiKeyStatus.value = 'idle'
  form.model = ''
})

// 加载数据
const loadData = async () => {
  loading.value = true
  try {
    const [configList, providerList] = await Promise.all([llmApi.list(), llmApi.providers()])
    configs.value = configList
    providers.value = providerList
  } catch (error) {
    ElMessage.error('加载数据失败')
  } finally {
    loading.value = false
  }
}

// 创建配置
const handleCreate = () => {
  isEdit.value = false
  currentConfig.value = null
  fetchedModels.value = []
  dialogVisible.value = true
}

// API Key 失去焦点时重置验证状态（不再自动获取模型，由用户手动点击"获取模型"按钮）
const handleApiKeyBlur = () => {
  if (!form.api_key || !form.provider) {
    apiKeyStatus.value = 'idle'
    fetchedModels.value = []
  } else {
    // 有 API Key 但未验证，提示用户手动获取
    apiKeyStatus.value = 'idle'
  }
}

// 验证 API Key 并获取模型列表
const validateAndFetchModels = async () => {
  apiKeyStatus.value = 'validating'
  fetchingModels.value = true
  
  try {
    const result = await llmApi.fetchModels({
      provider: form.provider,
      api_key: form.api_key,
      base_url: form.base_url || undefined,
      proxy_url: form.proxy_url || undefined
    })
    fetchedModels.value = result.models || []
    
    if (fetchedModels.value.length > 0) {
      apiKeyStatus.value = 'valid'
      ElMessage.success(`验证通过，获取到 ${fetchedModels.value.length} 个模型`)
    } else {
      // 没有模型但没报错，可能是有效的
      apiKeyStatus.value = 'valid'
      ElMessage.warning('验证通过，但未获取到模型列表')
    }
  } catch (error) {
    apiKeyStatus.value = 'invalid'
    fetchedModels.value = []
    ElMessage.error('API Key 验证失败')
  } finally {
    fetchingModels.value = false
  }
}

// 手动获取模型列表
const handleFetchModels = async () => {
  if (!form.api_key) {
    ElMessage.warning('请先输入 API Key')
    return
  }
  if (form.provider === 'custom' && !form.base_url) {
    ElMessage.warning('自定义提供商需要填写 Base URL')
    return
  }

  await validateAndFetchModels()
}

// 查看详情
const handleShowDetail = (config: LLMConfig) => {
  detailConfig.value = config
  detailVisible.value = true
}

// 编辑配置
const handleEdit = (config: LLMConfig) => {
  isEdit.value = true
  currentConfig.value = config
  form.name = config.name
  form.provider = config.provider
  form.model = config.model
  form.api_key = config.api_key
  form.base_url = config.base_url || ''
  form.proxy_url = config.proxy_url || ''
  parseProxyURL(form.proxy_url)
  form.is_default = config.is_default
  form.enabled = config.enabled !== false  // 兼容旧数据
  configJson.value = JSON.stringify(config.parameters || {}, null, 2)
  dialogVisible.value = true
}

// 提交表单
const handleSubmit = async () => {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (!valid) return

    try {
      form.parameters = JSON.parse(configJson.value || '{}')
    } catch (error) {
      ElMessage.error('配置 JSON 格式错误')
      return
    }

    submitting.value = true
    try {
      if (isEdit.value && currentConfig.value) {
        await llmApi.update(currentConfig.value.id, form)
        ElMessage.success('更新成功')
      } else {
        await llmApi.create(form)
        ElMessage.success('创建成功')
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

// Agent 信息接口
interface AgentInfo {
  id: string
  name: string
  description: string
  status: string
}

// 获取状态标签样式
const getStatusStyle = (status: string) => {
  const styles: Record<string, string> = {
    running: 'background: #e1f3d8; color: #67c23a;',
    stopped: 'background: #f4f4f5; color: #909399;',
    error: 'background: #fef0f0; color: #f56c6c;'
  }
  return styles[status] || styles.stopped
}

// 获取状态文本
const getStatusText = (status: string) => {
  const texts: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    error: '错误'
  }
  return texts[status] || status
}

// 切换启用状态
const handleToggleEnabled = async (config: LLMConfig, enabled: boolean) => {
  // 启用操作直接执行
  if (enabled) {
    (config as any)._toggling = true
    try {
      await llmApi.toggleEnabled(config.id, true)
      ElMessage.success(`"${config.name}" 已启用`)
    } catch (error) {
      config.enabled = false
      ElMessage.error('操作失败')
    } finally {
      (config as any)._toggling = false
    }
    return
  }

  // 禁用操作需要检查是否有 Agent 在使用
  (config as any)._toggling = true
  try {
    // 先尝试禁用，后端会返回 409 如果有 Agent 在使用
    await llmApi.toggleEnabled(config.id, false)
    ElMessage.success(`"${config.name}" 已禁用`)
  } catch (error: any) {
    if (error.response?.status === 409) {
      // 有 Agent 在使用，显示确认对话框
      config.enabled = true  // 先恢复开关状态
      const agents: AgentInfo[] = error.response.data.agents || []
      showDisableConfirmDialog(config, agents)
    } else {
      config.enabled = true
      ElMessage.error('操作失败')
    }
  } finally {
    (config as any)._toggling = false
  }
}

// 显示禁用确认对话框
const showDisableConfirmDialog = (config: LLMConfig, agents: AgentInfo[]) => {
  ElMessageBox({
    title: '禁用警告',
    message: h('div', { style: 'margin: -10px -15px;' }, [
      h('div', { 
        style: 'display: flex; align-items: center; gap: 8px; padding: 10px 15px; background: #fff7e6; border-bottom: 1px solid #faecd8;' 
      }, [
        h('span', { style: 'color: #e6a23c; font-size: 16px;' }, '⚠'),
        h('span', { style: 'color: #303133; font-size: 13px; flex: 1;' }, [
          h('span', null, '配置 '),
          h('span', { style: 'color: #409eff; font-weight: 600;' }, config.name),
          h('span', null, ' 正在被使用')
        ]),
        h(ElTooltip, { 
          content: '禁用后，这些 Agent 将被强制下线',
          placement: 'top'
        }, {
          default: () => h('span', { 
            style: 'width: 18px; height: 18px; background: #e6a23c; border-radius: 50%; display: flex; align-items: center; justify-content: center; color: white; font-size: 11px; font-weight: bold; cursor: help;' 
          }, '?')
        })
      ]),
      h('div', { style: 'padding: 12px 15px; max-height: 240px; overflow-y: auto;' }, 
        agents.map(agent => 
          h('div', { 
            style: 'display: flex; align-items: center; gap: 10px; padding: 10px; background: #f9fafc; border-radius: 8px; margin-bottom: 8px; border: 1px solid #ebeef5;' 
          }, [
            h('div', { 
              style: 'width: 36px; height: 36px; background: linear-gradient(135deg, #409eff, #66b1ff); border-radius: 8px; display: flex; align-items: center; justify-content: center; flex-shrink: 0;' 
            }, h('span', { style: 'color: white; font-weight: 600; font-size: 14px;' }, agent.name.charAt(0).toUpperCase())),
            h('div', { style: 'flex: 1; min-width: 0;' }, [
              h('div', { style: 'display: flex; align-items: center; gap: 8px;' }, [
                h('span', { style: 'color: #303133; font-weight: 500; font-size: 14px;' }, agent.name),
                h('span', { 
                  style: `padding: 2px 8px; border-radius: 4px; font-size: 11px; ${getStatusStyle(agent.status)}` 
                }, getStatusText(agent.status))
              ]),
              agent.description ? h('p', { 
                style: 'color: #909399; font-size: 12px; margin: 4px 0 0 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;' 
              }, agent.description) : null
            ])
          ])
        )
      )
    ]),
    showCancelButton: true,
    confirmButtonText: '确认禁用',
    cancelButtonText: '取消',
    confirmButtonClass: 'el-button--warning',
    beforeClose: async (action, instance, done) => {
      if (action === 'confirm') {
        instance.confirmButtonLoading = true
        instance.confirmButtonText = '禁用中...'
        try {
          await llmApi.toggleEnabled(config.id, false, true)
          config.enabled = false
          ElMessage.success(`"${config.name}" 已禁用，相关 Agent 已下线`)
          done()
        } catch {
          ElMessage.error('禁用失败')
          instance.confirmButtonLoading = false
          instance.confirmButtonText = '确认禁用'
        }
      } else {
        done()
      }
    }
  })
}

// 删除配置
const handleDelete = async (config: LLMConfig) => {
  try {
    await ElMessageBox.confirm(
      `确定要删除配置 "${config.name}" 吗？`,
      '删除确认',
      {
        confirmButtonText: '删除',
        cancelButtonText: '取消',
        type: 'warning',
        confirmButtonClass: 'el-button--danger'
      }
    )
  } catch {
    return // 用户取消
  }
  
  try {
    await llmApi.delete(config.id)
    ElMessage.success(`"${config.name}" 已删除`)
    loadData()
  } catch (error: any) {
    if (error.response?.status === 409) {
      const agents: AgentInfo[] = error.response.data.agents || []
      showDeleteConflictDialog(config, agents)
    } else {
      ElMessage.error('删除失败')
    }
  }
}

// 显示删除冲突对话框
const showDeleteConflictDialog = (config: LLMConfig, agents: AgentInfo[]) => {
  ElMessageBox({
    title: '删除警告',
    message: h('div', { style: 'margin: -10px -15px;' }, [
      // 警告提示
      h('div', { 
        style: 'display: flex; align-items: center; gap: 8px; padding: 10px 15px; background: #fff7e6; border-bottom: 1px solid #faecd8;' 
      }, [
        h('span', { style: 'color: #e6a23c; font-size: 16px;' }, '⚠'),
        h('span', { style: 'color: #303133; font-size: 13px; flex: 1;' }, [
          h('span', null, '配置 '),
          h('span', { style: 'color: #409eff; font-weight: 600;' }, config.name),
          h('span', null, ' 正在被使用')
        ]),
        h(ElTooltip, { 
          content: '强制删除后，这些 Agent 将被下线，且配置将被清空',
          placement: 'top'
        }, {
          default: () => h('span', { 
            style: 'width: 18px; height: 18px; background: #e6a23c; border-radius: 50%; display: flex; align-items: center; justify-content: center; color: white; font-size: 11px; font-weight: bold; cursor: help;' 
          }, '?')
        })
      ]),
      // Agent 列表
      h('div', { style: 'padding: 12px 15px; max-height: 240px; overflow-y: auto;' }, 
        agents.map(agent => 
          h('div', { 
            style: 'display: flex; align-items: center; gap: 10px; padding: 10px; background: #f9fafc; border-radius: 8px; margin-bottom: 8px; border: 1px solid #ebeef5;' 
          }, [
            // 头像
            h('div', { 
              style: 'width: 36px; height: 36px; background: linear-gradient(135deg, #409eff, #66b1ff); border-radius: 8px; display: flex; align-items: center; justify-content: center; flex-shrink: 0;' 
            }, h('span', { style: 'color: white; font-weight: 600; font-size: 14px;' }, agent.name.charAt(0).toUpperCase())),
            // 信息
            h('div', { style: 'flex: 1; min-width: 0;' }, [
              h('div', { style: 'display: flex; align-items: center; gap: 8px;' }, [
                h('span', { style: 'color: #303133; font-weight: 500; font-size: 14px;' }, agent.name),
                h('span', { 
                  style: `padding: 2px 8px; border-radius: 4px; font-size: 11px; ${getStatusStyle(agent.status)}` 
                }, getStatusText(agent.status))
              ]),
              agent.description ? h('p', { 
                style: 'color: #909399; font-size: 12px; margin: 4px 0 0 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;' 
              }, agent.description) : null
            ])
          ])
        )
      )
    ]),
    showCancelButton: true,
    confirmButtonText: '强制删除',
    cancelButtonText: '取消',
    confirmButtonClass: 'el-button--danger',
    beforeClose: async (action, instance, done) => {
      if (action === 'confirm') {
        instance.confirmButtonLoading = true
        instance.confirmButtonText = '删除中...'
        try {
          await llmApi.delete(config.id, true)
          ElMessage.success('删除成功')
          loadData()
          done()
        } catch {
          ElMessage.error('删除失败')
          instance.confirmButtonLoading = false
          instance.confirmButtonText = '强制删除'
        }
      } else {
        done()
      }
    }
  })
}

// 重置表单
const resetForm = () => {
  form.name = ''
  form.provider = ''
  form.model = ''
  form.api_key = ''
  form.base_url = ''
  form.proxy_url = ''
  proxyEnabled.value = false
  proxyHost.value = ''
  proxyTestResults.value = {}
  form.is_default = false
  form.enabled = true
  form.parameters = {}
  configJson.value = '{}'
  fetchedModels.value = []
  apiKeyStatus.value = 'idle'
  formRef.value?.resetFields()
}

// 导出配置
const handleExport = async () => {
  try {
    const result = await llmApi.export()
    const blob = new Blob([JSON.stringify(result, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'llm-configs.json'
    a.click()
    URL.revokeObjectURL(url)
    ElMessage.success('导出成功')
  } catch (error) {
    ElMessage.error('导出失败')
  }
}

// 导入配置
const handleImport = async () => {
  if (!importData.value.trim()) {
    ElMessage.warning('请粘贴配置数据')
    return
  }

  try {
    const data = JSON.parse(importData.value)
    importing.value = true
    const result = await llmApi.import(data)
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

// 初始加载
loadData()

// 从 keep-alive 缓存激活时刷新数据
onActivated(() => {
  loadData()
})
</script>

<style scoped>
.llm-config {
  height: 100%;
}

.toolbar-card {
  margin-bottom: 20px;
}

.table-card {
  height: calc(100% - 100px);
}

.form-tip {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 4px;
}

.is-loading {
  animation: rotating 1s linear infinite;
}

@keyframes rotating {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .toolbar-card :deep(.el-card__body) {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .toolbar-card .el-divider--vertical {
    display: none;
  }

  .table-card {
    height: auto;
    max-height: calc(100vh - 200px);
    overflow: auto;
  }
}
</style>

<style>
/* 全局样式：修复 MessageBox 内容宽度 */
.el-message-box__message {
  width: 100%;
}
</style>
