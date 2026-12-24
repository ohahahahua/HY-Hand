<template>
  <el-container class="main-layout">
    <!-- 桌面端侧边栏 -->
    <el-aside v-if="!isMobile" width="200px" class="sidebar">
      <div class="logo">
        <h2>HY-Hand</h2>
        <p>Agent 管理平台</p>
      </div>
      <el-menu
        :default-active="activeMenu"
        :router="true"
        background-color="#001529"
        text-color="#fff"
        active-text-color="#1890ff"
      >
        <el-menu-item
          v-for="route in menuRoutes"
          :key="route.path"
          :index="route.path"
          :route="route.path"
        >
          <el-icon><component :is="route.meta?.icon" /></el-icon>
          <span>{{ route.meta?.title }}</span>
        </el-menu-item>
      </el-menu>
    </el-aside>

    <!-- 移动端抽屉菜单 -->
    <el-drawer
      v-if="isMobile"
      v-model="drawerVisible"
      direction="ltr"
      :size="260"
      :with-header="false"
      class="mobile-drawer"
    >
      <div class="sidebar mobile-sidebar">
        <div class="logo">
          <h2>HY-Hand</h2>
          <p>Agent 管理平台</p>
        </div>
        <el-menu
          :default-active="activeMenu"
          :router="true"
          background-color="#001529"
          text-color="#fff"
          active-text-color="#1890ff"
          @select="drawerVisible = false"
        >
          <el-menu-item
            v-for="route in menuRoutes"
            :key="route.path"
            :index="route.path"
            :route="route.path"
          >
            <el-icon><component :is="route.meta?.icon" /></el-icon>
            <span>{{ route.meta?.title }}</span>
          </el-menu-item>
        </el-menu>
      </div>
    </el-drawer>

    <el-container>
      <el-header class="header">
        <div class="header-left">
          <!-- 移动端汉堡菜单按钮 -->
          <el-button v-if="isMobile" text class="menu-btn" @click="drawerVisible = true">
            <el-icon :size="22"><Fold /></el-icon>
          </el-button>
          <h3>{{ currentTitle }}</h3>
        </div>
        <div class="header-right">
          <el-button text @click="handleRefresh">
            <el-icon><Refresh /></el-icon>
            <span class="btn-text">刷新</span>
          </el-button>

          <el-dropdown trigger="click" @command="handleUserCommand">
            <el-button text class="user-dropdown-btn">
              <el-icon><UserFilled /></el-icon>
              <span class="btn-text">{{ authStore.currentUser?.username || '用户' }}</span>
              <el-icon class="el-icon--right"><ArrowDown /></el-icon>
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item disabled>
                  <div class="user-info-item">
                    <span class="user-info-name">{{ authStore.currentUser?.username }}</span>
                    <el-tag size="small" :type="authStore.isAdmin ? 'danger' : 'info'">
                      {{ authStore.isAdmin ? '管理员' : '用户' }}
                    </el-tag>
                  </div>
                </el-dropdown-item>
                <el-dropdown-item command="skill">
                  <el-icon><Connection /></el-icon> 安装 Skill
                </el-dropdown-item>
                <el-dropdown-item divided command="password">
                  <el-icon><Lock /></el-icon> 修改密码
                </el-dropdown-item>
                <el-dropdown-item command="logout">
                  <el-icon><SwitchButton /></el-icon> 退出登录
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <el-main class="main-content">
        <router-view v-slot="{ Component }">
          <keep-alive>
            <component :is="Component" :key="$route.path" />
          </keep-alive>
        </router-view>
      </el-main>
    </el-container>

    <SkillCredentialsDialog v-model="skillDialogVisible" :is-admin="authStore.isAdmin" />

    <!-- 修改密码对话框 -->
    <el-dialog v-model="passwordDialogVisible" title="修改密码" width="420px" :close-on-click-modal="false">
      <el-form ref="pwdFormRef" :model="pwdForm" :rules="pwdRules" label-width="80px">
        <el-form-item label="原密码" prop="old_password">
          <el-input v-model="pwdForm.old_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="新密码" prop="new_password">
          <el-input v-model="pwdForm.new_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirm_password">
          <el-input v-model="pwdForm.confirm_password" type="password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pwdLoading" @click="handleChangePassword">确定</el-button>
      </template>
    </el-dialog>
  </el-container>
</template>

<script setup lang="ts">
import { computed, ref, reactive, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { useAuthStore } from '@/stores/auth'
import { authApi } from '@/api/auth'
import SkillCredentialsDialog from '@/views/automation/SkillCredentialsDialog.vue'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

// 移动端检测
const isMobile = ref(false)
const drawerVisible = ref(false)

const checkMobile = () => {
  isMobile.value = window.innerWidth <= 768
  if (!isMobile.value) {
    drawerVisible.value = false
  }
}

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})

// 菜单路由 - 根据角色过滤 adminOnly 路由
const menuRoutes = computed(() => {
  return router.getRoutes().filter((r: any) => {
    if (!r.meta?.title || r.path === '/' || r.meta?.hidden || r.aliasOf) return false
    if (r.meta?.public) return false
    if (r.meta?.adminOnly && !authStore.isAdmin) return false
    return true
  })
})

const activeMenu = computed(() => String(route.meta.activeMenu || route.path))

const currentTitle = computed(() => (route.meta?.title as string) || 'HY-Hand')

const handleRefresh = () => router.go(0)
const skillDialogVisible = ref(false)

// 用户下拉菜单
function handleUserCommand(command: string) {
  switch (command) {
    case 'skill':
      skillDialogVisible.value = true
      break
    case 'password':
      passwordDialogVisible.value = true
      break
    case 'logout':
      authStore.logout()
      break
  }
}

// 修改密码
const passwordDialogVisible = ref(false)
const pwdLoading = ref(false)
const pwdFormRef = ref<FormInstance>()
const pwdForm = reactive({
  old_password: '',
  new_password: '',
  confirm_password: '',
})

const pwdRules: FormRules = {
  old_password: [{ required: true, message: '请输入原密码', trigger: 'blur' }],
  new_password: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '密码至少6位', trigger: 'blur' },
  ],
  confirm_password: [
    { required: true, message: '请确认新密码', trigger: 'blur' },
    {
      validator: (_rule: any, value: string, callback: any) => {
        if (value !== pwdForm.new_password) {
          callback(new Error('两次密码不一致'))
        } else {
          callback()
        }
      },
      trigger: 'blur',
    },
  ],
}

async function handleChangePassword() {
  if (!pwdFormRef.value) return
  const valid = await pwdFormRef.value.validate().catch(() => false)
  if (!valid) return

  pwdLoading.value = true
  try {
    await authApi.changePassword({
      old_password: pwdForm.old_password,
      new_password: pwdForm.new_password,
    })
    ElMessage.success('密码修改成功，请重新登录')
    passwordDialogVisible.value = false
    pwdForm.old_password = ''
    pwdForm.new_password = ''
    pwdForm.confirm_password = ''
    authStore.logout()
  } catch (err: any) {
    const msg = err?.response?.data?.error || '修改密码失败'
    ElMessage.error(msg)
  } finally {
    pwdLoading.value = false
  }
}
</script>

<style scoped>
.main-layout {
  height: 100vh;
}

.sidebar {
  background-color: #001529;
  color: #fff;
  height: 100%;
}

.mobile-sidebar {
  height: 100vh;
}

.logo {
  padding: 20px;
  text-align: center;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}

.logo h2 {
  color: #1890ff;
  margin: 0 0 8px 0;
  font-size: 24px;
}

.logo p {
  color: rgba(255, 255, 255, 0.65);
  margin: 0;
  font-size: 12px;
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background-color: #fff;
  border-bottom: 1px solid #f0f0f0;
  padding: 0 20px;
  height: 56px;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.header-left h3 {
  margin: 0;
  font-size: 18px;
  color: #000000d9;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.header-right {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-shrink: 0;
}

.menu-btn {
  padding: 4px;
  margin-right: 4px;
}

.user-dropdown-btn {
  display: flex;
  align-items: center;
  gap: 4px;
}

.user-info-item {
  display: flex;
  align-items: center;
  gap: 8px;
}

.user-info-name {
  font-weight: 600;
  color: #303133;
}

.main-content {
  background-color: #f0f2f5;
  padding: 20px;
  overflow: auto;
}

/* 移动端样式 */
@media screen and (max-width: 768px) {
  .header {
    padding: 0 12px;
    height: 50px;
  }

  .header-left h3 {
    font-size: 16px;
  }

  .main-content {
    padding: 12px;
  }

  .btn-text {
    display: none;
  }
}
</style>

<style>
/* 移动端抽屉样式（需要全局生效） */
.mobile-drawer .el-drawer__body {
  padding: 0 !important;
  background-color: #001529;
}
</style>
