<template>
  <div class="doc-center">
    <!-- 侧边栏 -->
    <aside class="doc-sidebar" :class="{ collapsed: sidebarCollapsed }">
      <div class="sidebar-header">
        <h3>文档中心</h3>
        <el-button text class="collapse-btn" @click="sidebarCollapsed = !sidebarCollapsed">
          <el-icon :size="16"><Fold v-if="!sidebarCollapsed" /><Expand v-else /></el-icon>
        </el-button>
      </div>
      <nav class="sidebar-nav">
        <div v-for="category in docCategories" :key="category.title" class="nav-category">
          <div class="category-title">
            <el-icon><component :is="category.icon" /></el-icon>
            <span>{{ category.title }}</span>
          </div>
          <ul class="category-items">
            <li
              v-for="item in category.items"
              :key="item.id"
              :class="{ active: currentDocId === item.id }"
              @click="selectDoc(item.id)"
            >
              <span class="item-dot"></span>
              <span class="item-title">{{ item.title }}</span>
            </li>
          </ul>
        </div>
      </nav>
    </aside>

    <!-- 移动端侧边栏遮罩 -->
    <div
      v-if="mobileSidebarVisible"
      class="sidebar-overlay"
      @click="mobileSidebarVisible = false"
    ></div>

    <!-- 移动端侧边栏 -->
    <aside v-if="mobileSidebarVisible" class="doc-sidebar mobile-sidebar">
      <div class="sidebar-header">
        <h3>文档中心</h3>
        <el-button text @click="mobileSidebarVisible = false">
          <el-icon :size="16"><Close /></el-icon>
        </el-button>
      </div>
      <nav class="sidebar-nav">
        <div v-for="category in docCategories" :key="category.title" class="nav-category">
          <div class="category-title">
            <el-icon><component :is="category.icon" /></el-icon>
            <span>{{ category.title }}</span>
          </div>
          <ul class="category-items">
            <li
              v-for="item in category.items"
              :key="item.id"
              :class="{ active: currentDocId === item.id }"
              @click="selectDoc(item.id); mobileSidebarVisible = false"
            >
              <span class="item-dot"></span>
              <span class="item-title">{{ item.title }}</span>
            </li>
          </ul>
        </div>
      </nav>
    </aside>

    <!-- 内容区 -->
    <main class="doc-content">
      <!-- 移动端顶栏 -->
      <div class="mobile-topbar">
        <el-button text @click="mobileSidebarVisible = true">
          <el-icon><Operation /></el-icon>
          <span>文档目录</span>
        </el-button>
      </div>

      <!-- 加载中 -->
      <div v-if="loading" class="doc-loading">
        <el-icon class="is-loading" :size="32"><Loading /></el-icon>
        <p>正在加载文档...</p>
      </div>

      <!-- 加载失败 -->
      <div v-else-if="loadError" class="doc-error">
        <el-empty description="文档加载失败">
          <template #image>
            <el-icon :size="64" color="#dcdfe6"><DocumentDelete /></el-icon>
          </template>
          <el-button type="primary" @click="loadDoc(currentDocId)">重新加载</el-button>
        </el-empty>
      </div>

      <!-- 文档内容 -->
      <article v-else-if="docContent" class="doc-article">
        <MarkdownRenderer :content="docContent" :copyable="true" />
      </article>

      <!-- 未选择文档 -->
      <div v-else class="doc-welcome">
        <el-empty description="请从左侧选择一篇文档">
          <template #image>
            <el-icon :size="64" color="#dcdfe6"><Document /></el-icon>
          </template>
        </el-empty>
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import MarkdownRenderer from '@/components/MarkdownRenderer.vue'

interface DocItem {
  id: string
  title: string
  file: string
}

interface DocCategory {
  title: string
  icon: string
  items: DocItem[]
}

// 文档目录配置 — 新增文档只需在这里添加条目
const docCategories: DocCategory[] = [
  {
    title: 'API 接入',
    icon: 'Connection',
    items: [
      { id: 'mcp-external-api', title: 'MCP 外部注册 API', file: '/docs/mcp-external-api.md' },
    ]
  },
]

// 构建 id -> item 的映射
const docMap = new Map<string, DocItem>()
docCategories.forEach(cat => {
  cat.items.forEach(item => {
    docMap.set(item.id, item)
  })
})

const route = useRoute()
const router = useRouter()

const currentDocId = ref('')
const docContent = ref('')
const loading = ref(false)
const loadError = ref(false)
const sidebarCollapsed = ref(false)
const mobileSidebarVisible = ref(false)

// 文档内容缓存
const docCache = new Map<string, string>()

// 加载文档
const loadDoc = async (docId: string) => {
  if (!docId) return

  const item = docMap.get(docId)
  if (!item) {
    loadError.value = true
    return
  }

  // 检查缓存
  if (docCache.has(docId)) {
    docContent.value = docCache.get(docId)!
    loadError.value = false
    return
  }

  loading.value = true
  loadError.value = false
  docContent.value = ''

  try {
    const response = await fetch(item.file)
    if (!response.ok) throw new Error(`HTTP ${response.status}`)
    const text = await response.text()
    docCache.set(docId, text)
    docContent.value = text
  } catch (error) {
    console.error('Failed to load doc:', error)
    loadError.value = true
  } finally {
    loading.value = false
  }
}

// 选择文档
const selectDoc = (docId: string) => {
  currentDocId.value = docId
  router.replace({ query: { doc: docId } })
  loadDoc(docId)
}

// 监听路由参数变化
watch(() => route.query.doc, (newDoc) => {
  if (newDoc && typeof newDoc === 'string' && newDoc !== currentDocId.value) {
    currentDocId.value = newDoc
    loadDoc(newDoc)
  }
})

// 初始化
onMounted(() => {
  const docId = route.query.doc as string
  if (docId && docMap.has(docId)) {
    currentDocId.value = docId
    loadDoc(docId)
  } else {
    // 默认选中第一篇文档
    const firstDoc = docCategories[0]?.items[0]
    if (firstDoc) {
      selectDoc(firstDoc.id)
    }
  }
})
</script>

<style scoped>
.doc-center {
  display: flex;
  height: 100%;
  background: #fff;
  border-radius: 8px;
  overflow: hidden;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06);
}

/* ========== 侧边栏 ========== */
.doc-sidebar {
  width: 260px;
  min-width: 260px;
  border-right: 1px solid #e5e7eb;
  background: #f9fafb;
  display: flex;
  flex-direction: column;
  transition: width 0.2s, min-width 0.2s;
  overflow: hidden;
}

.doc-sidebar.collapsed {
  width: 0;
  min-width: 0;
  border-right: none;
}

.sidebar-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 16px 12px;
  border-bottom: 1px solid #e5e7eb;
  flex-shrink: 0;
}

.sidebar-header h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: #111827;
  white-space: nowrap;
}

.collapse-btn {
  padding: 4px;
  color: #6b7280;
}

.sidebar-nav {
  flex: 1;
  overflow-y: auto;
  padding: 12px 0;
}

.nav-category {
  margin-bottom: 8px;
}

.category-title {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  font-size: 13px;
  font-weight: 600;
  color: #6b7280;
  text-transform: uppercase;
  letter-spacing: 0.3px;
  white-space: nowrap;
}

.category-items {
  list-style: none;
  margin: 0;
  padding: 0;
}

.category-items li {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px 8px 24px;
  cursor: pointer;
  font-size: 14px;
  color: #4b5563;
  transition: all 0.15s;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.category-items li:hover {
  background: #e5e7eb;
  color: #111827;
}

.category-items li.active {
  background: #eff6ff;
  color: #1d4ed8;
  font-weight: 500;
}

.item-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #d1d5db;
  flex-shrink: 0;
  transition: background 0.15s;
}

.category-items li.active .item-dot {
  background: #3b82f6;
}

.category-items li:hover .item-dot {
  background: #9ca3af;
}

/* ========== 内容区 ========== */
.doc-content {
  flex: 1;
  overflow-y: auto;
  min-width: 0;
}

.doc-article {
  max-width: 860px;
  margin: 0 auto;
  padding: 32px 40px 64px;
}

/* ========== 状态页 ========== */
.doc-loading {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 300px;
  color: #9ca3af;
  gap: 12px;
}

.doc-error,
.doc-welcome {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 400px;
}

/* ========== 移动端 ========== */
.mobile-topbar {
  display: none;
  padding: 8px 12px;
  border-bottom: 1px solid #e5e7eb;
  background: #f9fafb;
}

.sidebar-overlay {
  display: none;
}

.mobile-sidebar {
  display: none;
}

@media screen and (max-width: 768px) {
  .doc-sidebar:not(.mobile-sidebar) {
    display: none;
  }

  .mobile-topbar {
    display: block;
  }

  .sidebar-overlay {
    display: block;
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background: rgba(0, 0, 0, 0.3);
    z-index: 99;
  }

  .mobile-sidebar {
    display: flex;
    position: fixed;
    top: 0;
    left: 0;
    bottom: 0;
    z-index: 100;
    box-shadow: 2px 0 12px rgba(0, 0, 0, 0.1);
  }

  .doc-article {
    padding: 20px 16px 48px;
  }
}
</style>
