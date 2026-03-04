<template>
  <div class="mcp-management">
    <el-card class="toolbar-card">
      <el-button type="primary" @click="handleCreate">
        <el-icon><Plus /></el-icon>
        添加 MCP Server
      </el-button>
      <el-button type="success" @click="handleImportFromURL">
        <el-icon><Link /></el-icon>
        从 URL 导入
      </el-button>
      <el-button @click="loadData">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>

      <el-divider direction="vertical" />

      <el-button type="warning" @click="goToDocs">
        <el-icon><Document /></el-icon>
        外部接入文档
      </el-button>
    </el-card>

    <el-card class="table-card">
      <el-table :data="servers" v-loading="loading">
        <el-table-column prop="id" label="ID" width="200" />
        <el-table-column prop="name" label="名称" width="180" />
        <el-table-column prop="type" label="类型" width="150" />
        <el-table-column prop="url" label="URL" min-width="250" show-overflow-tooltip />
        <el-table-column label="来源" width="100">
          <template #default="{ row }">
            <el-tag :type="row.source === 'push' ? 'warning' : row.source === 'pull' ? 'primary' : 'info'" size="small">
              {{ row.source === 'push' ? '外部注册' : row.source === 'pull' ? '平台拉取' : '手动创建' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="工具数" width="80" align="center">
          <template #default="{ row }">
            {{ row.tools_count || 0 }}
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'danger'" size="small">
              {{ row.enabled ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="handleEdit(row)">
              <el-icon><Edit /></el-icon>
              编辑
            </el-button>
            <el-button size="small" type="danger" @click="handleDelete(row)">
              <el-icon><Delete /></el-icon>
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 创建/编辑对话框 -->
    <el-dialog v-model="dialogVisible" :title="dialogTitle" width="600px" @close="resetForm">
      <el-form :model="form" :rules="rules" ref="formRef" label-width="100px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入 MCP Server 名称" />
        </el-form-item>
        <el-form-item label="类型" prop="type">
          <el-input v-model="form.type" placeholder="请输入类型" />
        </el-form-item>
        <el-form-item label="URL" prop="url">
          <el-input v-model="form.url" placeholder="请输入 URL" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item label="配置">
          <el-input
            v-model="configJson"
            type="textarea"
            :rows="5"
            placeholder="请输入 JSON 格式的配置"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">确定</el-button>
      </template>
    </el-dialog>

    <!-- 从 URL 导入对话框 -->
    <el-dialog v-model="importDialogVisible" title="从 URL 导入 MCP Server" width="600px">
      <el-form label-width="100px">
        <el-form-item label="Server URL">
          <el-input 
            v-model="importURL" 
            placeholder="请输入 MCP Server 的 URL，例如：http://localhost:3000/mcp"
          >
            <template #append>
              <el-button 
                type="primary" 
                @click="handleParseURL" 
                :loading="parsing"
                :disabled="!importURL.trim()"
              >
                解析
              </el-button>
            </template>
          </el-input>
        </el-form-item>
        
        <!-- 解析结果预览 -->
        <template v-if="parsedServer">
          <el-divider content-position="left">解析结果</el-divider>
          <el-form-item label="名称">
            <el-input v-model="parsedServer.name" />
          </el-form-item>
          <el-form-item label="描述">
            <el-input v-model="parsedServer.description" type="textarea" :rows="2" />
          </el-form-item>
          <el-form-item label="版本">
            <el-input v-model="parsedServer.version" disabled />
          </el-form-item>
          <el-form-item label="类型">
            <el-input v-model="parsedServer.type" disabled />
          </el-form-item>
          <el-form-item label="工具列表" v-if="parsedServer.tools && parsedServer.tools.length > 0">
            <el-tag 
              v-for="tool in parsedServer.tools" 
              :key="tool.name" 
              style="margin-right: 8px; margin-bottom: 8px;"
            >
              {{ tool.name }}
            </el-tag>
            <div class="form-tip">共 {{ parsedServer.tools.length }} 个工具</div>
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="importDialogVisible = false">取消</el-button>
        <el-button 
          type="primary" 
          @click="handleImportSubmit" 
          :loading="submitting"
          :disabled="!parsedServer"
        >
          导入
        </el-button>
      </template>
    </el-dialog>

  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onActivated } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type FormInstance } from 'element-plus'
import { http } from '@/api/request'
import type { MCPServer } from '@/types'

const router = useRouter()

// 数据
const servers = ref<MCPServer[]>([])
const loading = ref(false)
const dialogVisible = ref(false)
const submitting = ref(false)
const isEdit = ref(false)
const currentServer = ref<MCPServer | null>(null)
const formRef = ref<FormInstance>()

// 导入相关
const importDialogVisible = ref(false)
const importURL = ref('')
const parsing = ref(false)
const parsedServer = ref<any>(null)

// 跳转到文档中心
const goToDocs = () => {
  router.push({ path: '/docs', query: { doc: 'mcp-external-api' } })
}

// 表单
const form = reactive({
  name: '',
  type: '',
  url: '',
  enabled: true,
  config: {}
})

const configJson = ref('{}')

// 表单规则
const rules = {
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  type: [{ required: true, message: '请输入类型', trigger: 'blur' }],
  url: [{ required: true, message: '请输入 URL', trigger: 'blur' }]
}

// 对话框标题
const dialogTitle = computed(() => (isEdit.value ? '编辑 MCP Server' : '添加 MCP Server'))

// 加载数据
const loadData = async () => {
  loading.value = true
  try {
    servers.value = await http.get('/mcp/servers')
  } catch (error) {
    ElMessage.error('加载数据失败')
  } finally {
    loading.value = false
  }
}

// 创建
const handleCreate = () => {
  isEdit.value = false
  currentServer.value = null
  dialogVisible.value = true
}

// 编辑
const handleEdit = (server: MCPServer) => {
  isEdit.value = true
  currentServer.value = server
  form.name = server.name
  form.type = server.type
  form.url = server.url
  form.enabled = server.enabled !== false
  configJson.value = JSON.stringify(server.config || {}, null, 2)
  dialogVisible.value = true
}

// 提交
const handleSubmit = async () => {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (!valid) return

    try {
      form.config = JSON.parse(configJson.value || '{}')
    } catch (error) {
      ElMessage.error('配置 JSON 格式错误')
      return
    }

    submitting.value = true
    try {
      if (isEdit.value && currentServer.value) {
        await http.put(`/mcp/servers/${currentServer.value.id}`, form)
        ElMessage.success('更新成功')
      } else {
        await http.post('/mcp/servers', form)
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

// 删除
const handleDelete = async (server: MCPServer) => {
  try {
    await ElMessageBox.confirm(`确定要删除 MCP Server "${server.name}" 吗？`, '警告', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })

    await http.delete(`/mcp/servers/${server.id}`)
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
  form.type = ''
  form.url = ''
  form.enabled = true
  form.config = {}
  configJson.value = '{}'
  formRef.value?.resetFields()
}

// 从 URL 导入
const handleImportFromURL = () => {
  importURL.value = ''
  parsedServer.value = null
  importDialogVisible.value = true
}

// 解析 URL
const handleParseURL = async () => {
  if (!importURL.value.trim()) {
    ElMessage.warning('请输入 URL')
    return
  }

  parsing.value = true
  try {
    const result = await http.post('/mcp/servers/parse-url', {
      url: importURL.value.trim()
    })
    parsedServer.value = result
    ElMessage.success('解析成功')
  } catch (error: any) {
    ElMessage.error(error.response?.data?.details || '解析失败，请检查 URL 是否正确')
    parsedServer.value = null
  } finally {
    parsing.value = false
  }
}

// 提交导入
const handleImportSubmit = async () => {
  if (!parsedServer.value) {
    ElMessage.warning('请先解析 URL')
    return
  }

  submitting.value = true
  try {
    await http.post('/mcp/servers', {
      name: parsedServer.value.name,
      type: parsedServer.value.type,
      url: parsedServer.value.url,
      description: parsedServer.value.description,
      status: 'active',
      config: parsedServer.value.config
    })
    ElMessage.success('导入成功')
    importDialogVisible.value = false
    loadData()
  } catch (error) {
    ElMessage.error('导入失败')
  } finally {
    submitting.value = false
  }
}

// 初始加载
loadData()

// 从 keep-alive 缓存激活时刷新数据
onActivated(() => {
  loadData()
})
</script>

<style scoped>
.mcp-management {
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
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .toolbar-card :deep(.el-card__body) {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .table-card {
    height: auto;
    max-height: calc(100vh - 200px);
    overflow: auto;
  }
}
</style>
