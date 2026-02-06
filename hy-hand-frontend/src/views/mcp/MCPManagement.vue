<template>
  <div class="mcp-management">
    <el-card class="toolbar-card">
      <el-button type="primary" @click="handleCreate">
        <el-icon><Plus /></el-icon>
        添加 MCP Server
      </el-button>
      <el-button @click="loadData">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
    </el-card>

    <el-card class="table-card">
      <el-table :data="servers" v-loading="loading">
        <el-table-column prop="id" label="ID" width="200" />
        <el-table-column prop="name" label="名称" width="180" />
        <el-table-column prop="type" label="类型" width="150" />
        <el-table-column prop="url" label="URL" min-width="250" show-overflow-tooltip />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'">
              {{ row.status }}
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
        <el-form-item label="状态" prop="status">
          <el-select v-model="form.status" placeholder="请选择状态" style="width: 100%">
            <el-option label="Active" value="active" />
            <el-option label="Inactive" value="inactive" />
          </el-select>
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
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed } from 'vue'
import { ElMessage, ElMessageBox, type FormInstance } from 'element-plus'
import { http } from '@/api/request'
import type { MCPServer } from '@/types'

// 数据
const servers = ref<MCPServer[]>([])
const loading = ref(false)
const dialogVisible = ref(false)
const submitting = ref(false)
const isEdit = ref(false)
const currentServer = ref<MCPServer | null>(null)
const formRef = ref<FormInstance>()

// 表单
const form = reactive({
  name: '',
  type: '',
  url: '',
  status: 'active',
  config: {}
})

const configJson = ref('{}')

// 表单规则
const rules = {
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  type: [{ required: true, message: '请输入类型', trigger: 'blur' }],
  url: [{ required: true, message: '请输入 URL', trigger: 'blur' }],
  status: [{ required: true, message: '请选择状态', trigger: 'change' }]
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
  form.status = server.status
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
  form.status = 'active'
  form.config = {}
  configJson.value = '{}'
  formRef.value?.resetFields()
}

// 初始加载
loadData()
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
</style>
