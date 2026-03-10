<template>
  <div class="user-management">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>用户管理</span>
          <el-button type="primary" @click="openCreateDialog">
            <el-icon><Plus /></el-icon> 新建用户
          </el-button>
        </div>
      </template>

      <el-table :data="users" v-loading="loading" stripe>
        <el-table-column prop="username" label="用户名" min-width="120" />
        <el-table-column prop="email" label="邮箱" min-width="180">
          <template #default="{ row }">
            {{ row.email || '-' }}
          </template>
        </el-table-column>
        <el-table-column prop="role" label="角色" width="100" align="center">
          <template #default="{ row }">
            <el-tag :type="row.role === 'admin' ? 'danger' : 'info'" size="small">
              {{ row.role === 'admin' ? '管理员' : '用户' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100" align="center">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'warning'" size="small">
              {{ row.status === 'active' ? '正常' : '已禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="last_login_at" label="最后登录" min-width="160">
          <template #default="{ row }">
            {{ row.last_login_at ? formatTime(row.last_login_at) : '从未登录' }}
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" min-width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openEditDialog(row)">编辑</el-button>
            <el-button size="small" type="warning" @click="openResetPwdDialog(row)">重置密码</el-button>
            <el-button
              size="small"
              type="danger"
              :disabled="row.id === currentUserId"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 新建 / 编辑对话框 -->
    <el-dialog
      v-model="formDialogVisible"
      :title="isEditing ? '编辑用户' : '新建用户'"
      width="480px"
      :close-on-click-modal="false"
    >
      <el-form ref="formRef" :model="form" :rules="formRules" label-width="80px">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="form.username" :disabled="isEditing" placeholder="请输入用户名" />
        </el-form-item>
        <el-form-item label="邮箱" prop="email">
          <el-input v-model="form.email" placeholder="请输入邮箱（可选）" />
        </el-form-item>
        <el-form-item v-if="!isEditing" label="密码" prop="password">
          <el-input v-model="form.password" type="password" show-password placeholder="至少6位" />
        </el-form-item>
        <el-form-item label="角色" prop="role">
          <el-select v-model="form.role" style="width: 100%">
            <el-option label="管理员" value="admin" />
            <el-option label="普通用户" value="user" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="isEditing" label="状态" prop="status">
          <el-select v-model="form.status" style="width: 100%">
            <el-option label="正常" value="active" />
            <el-option label="禁用" value="disabled" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="formDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="formLoading" @click="handleSubmit">确定</el-button>
      </template>
    </el-dialog>

    <!-- 重置密码对话框 -->
    <el-dialog
      v-model="resetPwdVisible"
      title="重置密码"
      width="400px"
      :close-on-click-modal="false"
    >
      <el-form ref="resetPwdFormRef" :model="resetPwdForm" :rules="resetPwdRules" label-width="80px">
        <el-form-item label="目标用户">
          <el-input :model-value="resetPwdUser?.username" disabled />
        </el-form-item>
        <el-form-item label="新密码" prop="new_password">
          <el-input v-model="resetPwdForm.new_password" type="password" show-password placeholder="至少6位" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="resetPwdVisible = false">取消</el-button>
        <el-button type="primary" :loading="resetPwdLoading" @click="handleResetPassword">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { userApi } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import type { User } from '@/types'
import dayjs from 'dayjs'

const authStore = useAuthStore()
const currentUserId = computed(() => authStore.currentUser?.id)

const users = ref<User[]>([])
const loading = ref(false)

function formatTime(t: string) {
  return dayjs(t).format('YYYY-MM-DD HH:mm')
}

async function fetchUsers() {
  loading.value = true
  try {
    const res = await userApi.list()
    users.value = (res as any).data || []
  } catch {
    ElMessage.error('获取用户列表失败')
  } finally {
    loading.value = false
  }
}

onMounted(fetchUsers)

// 新建 / 编辑
const formDialogVisible = ref(false)
const isEditing = ref(false)
const editingId = ref('')
const formLoading = ref(false)
const formRef = ref<FormInstance>()
const form = reactive({
  username: '',
  email: '',
  password: '',
  role: 'user',
  status: 'active',
})

const formRules = computed<FormRules>(() => ({
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: isEditing.value
    ? []
    : [
        { required: true, message: '请输入密码', trigger: 'blur' },
        { min: 6, message: '密码至少6位', trigger: 'blur' },
      ],
  role: [{ required: true, message: '请选择角色', trigger: 'change' }],
}))

function openCreateDialog() {
  isEditing.value = false
  editingId.value = ''
  form.username = ''
  form.email = ''
  form.password = ''
  form.role = 'user'
  form.status = 'active'
  formDialogVisible.value = true
}

function openEditDialog(user: User) {
  isEditing.value = true
  editingId.value = user.id
  form.username = user.username
  form.email = user.email || ''
  form.password = ''
  form.role = user.role
  form.status = user.status
  formDialogVisible.value = true
}

async function handleSubmit() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  formLoading.value = true
  try {
    if (isEditing.value) {
      await userApi.update(editingId.value, {
        email: form.email || undefined,
        role: form.role,
        status: form.status,
      })
      ElMessage.success('用户已更新')
    } else {
      await userApi.create({
        username: form.username,
        email: form.email || undefined,
        password: form.password,
        role: form.role,
      })
      ElMessage.success('用户已创建')
    }
    formDialogVisible.value = false
    fetchUsers()
  } catch (err: any) {
    const msg = err?.response?.data?.error || '操作失败'
    ElMessage.error(msg)
  } finally {
    formLoading.value = false
  }
}

async function handleDelete(user: User) {
  try {
    await ElMessageBox.confirm(`确定删除用户 "${user.username}" 吗？此操作不可恢复。`, '确认删除', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
    await userApi.delete(user.id)
    ElMessage.success('用户已删除')
    fetchUsers()
  } catch (err: any) {
    if (err !== 'cancel') {
      const msg = err?.response?.data?.error || '删除失败'
      ElMessage.error(msg)
    }
  }
}

// 重置密码
const resetPwdVisible = ref(false)
const resetPwdLoading = ref(false)
const resetPwdUser = ref<User | null>(null)
const resetPwdFormRef = ref<FormInstance>()
const resetPwdForm = reactive({ new_password: '' })

const resetPwdRules: FormRules = {
  new_password: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '密码至少6位', trigger: 'blur' },
  ],
}

function openResetPwdDialog(user: User) {
  resetPwdUser.value = user
  resetPwdForm.new_password = ''
  resetPwdVisible.value = true
}

async function handleResetPassword() {
  if (!resetPwdFormRef.value || !resetPwdUser.value) return
  const valid = await resetPwdFormRef.value.validate().catch(() => false)
  if (!valid) return

  resetPwdLoading.value = true
  try {
    await userApi.resetPassword(resetPwdUser.value.id, resetPwdForm.new_password)
    ElMessage.success('密码已重置')
    resetPwdVisible.value = false
  } catch (err: any) {
    const msg = err?.response?.data?.error || '重置密码失败'
    ElMessage.error(msg)
  } finally {
    resetPwdLoading.value = false
  }
}
</script>

<style scoped>
.user-management {
  max-width: 1200px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-header span {
  font-size: 16px;
  font-weight: 600;
}
</style>
