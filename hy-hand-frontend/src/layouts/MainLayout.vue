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
          <el-button text>
            <el-icon><User /></el-icon>
            <span class="btn-text">管理员</span>
          </el-button>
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
  </el-container>
</template>

<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()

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

// 菜单路由
const menuRoutes = computed(() => {
  return router.getRoutes().filter(r => r.meta?.title && r.path !== '/' && !r.meta?.hidden)
})

// 当前激活的菜单
const activeMenu = computed(() => {
  return route.path
})

// 当前页面标题
const currentTitle = computed(() => {
  return route.meta?.title as string || 'HY-Hand'
})

// 刷新页面
const handleRefresh = () => {
  router.go(0)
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
  flex-shrink: 0;
}

.menu-btn {
  padding: 4px;
  margin-right: 4px;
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

  /* 移动端隐藏按钮文字，只显示图标 */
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
