<template>
  <div class="deep-research">
    <!-- 工具栏 -->
    <el-card class="toolbar-card">
      <el-button type="primary" @click="showNewResearchDialog = true">
        <el-icon><Search /></el-icon>
        新建研究
      </el-button>
      <el-button @click="loadTasks">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
    </el-card>

    <!-- 任务列表 -->
    <el-card class="content-card">
      <el-table :data="tasks" v-loading="loading">
        <el-table-column prop="query" label="研究主题" min-width="250" show-overflow-tooltip />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)" size="small">
              {{ getStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="progress" label="进度" width="150">
          <template #default="{ row }">
            <el-progress 
              v-if="row.status === 'in_progress' && row.progress" 
              :percentage="row.progress.percentage" 
              :stroke-width="8"
              style="width: 100px;"
            />
            <span v-else-if="row.status === 'completed'">100%</span>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column prop="duration_seconds" label="耗时" width="100">
          <template #default="{ row }">
            {{ row.duration_seconds ? formatDuration(row.duration_seconds) : '-' }}
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button 
              v-if="row.status === 'completed'" 
              size="small" 
              text 
              type="primary" 
              @click="viewReport(row)"
            >
              查看报告
            </el-button>
            <el-button 
              v-if="row.status === 'in_progress'" 
              size="small" 
              text 
              type="warning" 
              @click="handleCancel(row)"
            >
              取消
            </el-button>
            <el-button 
              size="small" 
              text 
              type="danger" 
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 新建研究对话框 -->
    <el-dialog v-model="showNewResearchDialog" title="新建深度研究" width="600px">
      <el-form :model="newResearch" label-width="100px">
        <el-form-item label="LLM 配置" required>
          <el-select v-model="newResearch.llm_config_id" placeholder="选择 Gemini 配置" style="width: 100%">
            <el-option
              v-for="config in geminiConfigs"
              :key="config.id"
              :label="config.name"
              :value="config.id"
            >
              <span>{{ config.name }}</span>
              <span style="color: #909399; margin-left: 10px;">{{ config.model }}</span>
            </el-option>
          </el-select>
          <div class="form-tip">
            <el-icon><InfoFilled /></el-icon>
            Deep Research 需要 Gemini API Key
          </div>
        </el-form-item>
        <el-form-item label="研究主题" required>
          <el-input
            v-model="newResearch.query"
            type="textarea"
            :rows="4"
            placeholder="请详细描述您要研究的主题，例如：研究2025年中国新能源汽车市场竞争格局，包括市场规模、主要玩家、技术趋势和政策环境..."
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showNewResearchDialog = false">取消</el-button>
        <el-button 
          type="primary" 
          @click="startResearch" 
          :loading="starting"
          :disabled="!newResearch.llm_config_id || !newResearch.query"
        >
          开始研究
        </el-button>
      </template>
    </el-dialog>

    <!-- 研究报告对话框 -->
    <el-dialog 
      v-model="showReportDialog" 
      :title="'研究报告 - ' + (currentTask?.query || '')" 
      width="80%"
      top="5vh"
    >
      <div v-if="currentTask" class="report-container">
        <!-- 元信息 -->
        <div class="report-meta">
          <el-descriptions :column="isMobile ? 2 : 4" border size="small">
            <el-descriptions-item label="状态">
              <el-tag :type="getStatusType(currentTask.status)" size="small">
                {{ getStatusText(currentTask.status) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="耗时">
              {{ currentTask.duration_seconds ? formatDuration(currentTask.duration_seconds) : '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="搜索次数">
              {{ currentTask.usage?.search_queries || '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="阅读网页">
              {{ currentTask.usage?.urls_read || '-' }}
            </el-descriptions-item>
          </el-descriptions>
        </div>

        <!-- 思考过程 -->
        <el-collapse v-if="currentTask.thinking_summaries?.length" style="margin-bottom: 20px;">
          <el-collapse-item title="思考过程" name="thinking">
            <el-timeline>
              <el-timeline-item
                v-for="(thought, index) in currentTask.thinking_summaries"
                :key="index"
                :timestamp="formatTime(thought.timestamp)"
                placement="top"
              >
                {{ thought.content }}
              </el-timeline-item>
            </el-timeline>
          </el-collapse-item>
        </el-collapse>

        <!-- 报告内容 -->
        <div class="report-content" v-html="renderMarkdown(currentTask.report || '')"></div>

        <!-- 引用来源 -->
        <div v-if="currentTask.citations?.length" class="report-citations">
          <h4>引用来源</h4>
          <div v-for="citation in currentTask.citations" :key="citation.index" class="citation-item">
            <span class="citation-index">[{{ citation.index }}]</span>
            <a :href="citation.url" target="_blank" rel="noopener">{{ citation.title }}</a>
            <p class="citation-snippet">{{ citation.snippet }}</p>
          </div>
        </div>
      </div>
      <template #footer>
        <el-button @click="showReportDialog = false">关闭</el-button>
        <el-button type="primary" @click="copyReport">复制报告</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { researchApi, type ResearchTask } from '@/api/research'
import { llmApi } from '@/api/llm'
import { marked } from 'marked'

// 移动端检测
const isMobile = ref(window.innerWidth <= 768)
const onResize = () => { isMobile.value = window.innerWidth <= 768 }

// 数据
const tasks = ref<ResearchTask[]>([])
const loading = ref(false)
const showNewResearchDialog = ref(false)
const showReportDialog = ref(false)
const starting = ref(false)
const currentTask = ref<ResearchTask | null>(null)
const llmConfigs = ref<any[]>([])

// 新研究表单
const newResearch = ref({
  llm_config_id: '',
  query: ''
})

// 筛选出 Gemini 配置
const geminiConfigs = computed(() => {
  return llmConfigs.value.filter(c => c.provider === 'gemini' && c.enabled)
})

// 轮询定时器
let pollTimer: number | null = null

// 加载任务列表
const loadTasks = async () => {
  loading.value = true
  try {
    const result = await researchApi.listTasks()
    tasks.value = result.tasks || []
  } catch (error) {
    ElMessage.error('加载任务列表失败')
  } finally {
    loading.value = false
  }
}

// 加载 LLM 配置
const loadLLMConfigs = async () => {
  try {
    llmConfigs.value = await llmApi.list()
  } catch (error) {
    console.error('加载 LLM 配置失败', error)
  }
}

// 开始研究
const startResearch = async () => {
  if (!newResearch.value.llm_config_id || !newResearch.value.query) {
    ElMessage.warning('请填写完整信息')
    return
  }

  starting.value = true
  try {
    const result = await researchApi.start({
      llm_config_id: newResearch.value.llm_config_id,
      query: newResearch.value.query
    })
    ElMessage.success('研究任务已启动')
    showNewResearchDialog.value = false
    newResearch.value = { llm_config_id: '', query: '' }
    loadTasks()
    // 启动轮询
    startPolling()
  } catch (error: any) {
    ElMessage.error(error.response?.data?.error || '启动研究任务失败')
  } finally {
    starting.value = false
  }
}

// 启动轮询
const startPolling = () => {
  if (pollTimer) return
  pollTimer = window.setInterval(() => {
    // 检查是否有进行中的任务
    const hasInProgress = tasks.value.some(t => t.status === 'in_progress' || t.status === 'pending')
    if (hasInProgress) {
      loadTasks()
    } else {
      stopPolling()
    }
  }, 10000) // 每 10 秒轮询一次
}

// 停止轮询
const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

// 查看报告
const viewReport = (task: ResearchTask) => {
  currentTask.value = task
  showReportDialog.value = true
}

// 取消任务
const handleCancel = async (task: ResearchTask) => {
  try {
    await ElMessageBox.confirm('确定要取消此研究任务吗？', '取消确认', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })
    await researchApi.cancel(task.id)
    ElMessage.success('任务已取消')
    loadTasks()
  } catch (error) {
    // 用户取消或请求失败
  }
}

// 删除任务
const handleDelete = async (task: ResearchTask) => {
  try {
    await ElMessageBox.confirm('确定要删除此研究任务吗？', '删除确认', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning'
    })
    await researchApi.delete(task.id)
    ElMessage.success('任务已删除')
    loadTasks()
  } catch (error) {
    // 用户取消或请求失败
  }
}

// 复制报告
const copyReport = () => {
  if (currentTask.value?.report) {
    navigator.clipboard.writeText(currentTask.value.report)
    ElMessage.success('报告已复制到剪贴板')
  }
}

// 渲染 Markdown
const renderMarkdown = (content: string) => {
  return marked(content)
}

// 格式化时间
const formatTime = (time: string) => {
  if (!time) return '-'
  return new Date(time).toLocaleString()
}

// 格式化时长
const formatDuration = (seconds: number) => {
  if (seconds < 60) return `${seconds}秒`
  const minutes = Math.floor(seconds / 60)
  const secs = seconds % 60
  return `${minutes}分${secs}秒`
}

// 获取状态类型
const getStatusType = (status: string) => {
  const types: Record<string, 'info' | 'warning' | 'success' | 'danger'> = {
    pending: 'info',
    in_progress: 'warning',
    completed: 'success',
    failed: 'danger',
    cancelled: 'info'
  }
  return types[status] || 'info'
}

// 获取状态文本
const getStatusText = (status: string) => {
  const texts: Record<string, string> = {
    pending: '等待中',
    in_progress: '研究中',
    completed: '已完成',
    failed: '失败',
    cancelled: '已取消'
  }
  return texts[status] || status
}

// 生命周期
onMounted(() => {
  loadTasks()
  loadLLMConfigs()
  window.addEventListener('resize', onResize)
  // 如果有进行中的任务，启动轮询
  if (tasks.value.some(t => t.status === 'in_progress' || t.status === 'pending')) {
    startPolling()
  }
})

onUnmounted(() => {
  stopPolling()
  window.removeEventListener('resize', onResize)
})
</script>

<style scoped>
.deep-research {
  height: 100%;
}

.toolbar-card {
  margin-bottom: 20px;
}

.content-card {
  height: calc(100% - 100px);
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .toolbar-card :deep(.el-card__body) {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .content-card {
    height: auto;
    max-height: calc(100vh - 200px);
    overflow: auto;
  }

  .report-container {
    max-height: 60vh;
  }

  .report-meta :deep(.el-descriptions) {
    --el-descriptions-table-border: 1px solid #ebeef5;
  }

  .report-content {
    padding: 12px;
    font-size: 14px;
  }
}

.form-tip {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 4px;
}

.report-container {
  max-height: 70vh;
  overflow-y: auto;
}

.report-meta {
  margin-bottom: 20px;
}

.report-content {
  background: #f5f7fa;
  padding: 20px;
  border-radius: 8px;
  line-height: 1.8;
}

.report-content :deep(h1),
.report-content :deep(h2),
.report-content :deep(h3) {
  margin-top: 20px;
  margin-bottom: 10px;
  color: #303133;
}

.report-content :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 15px 0;
}

.report-content :deep(th),
.report-content :deep(td) {
  border: 1px solid #dcdfe6;
  padding: 8px 12px;
  text-align: left;
}

.report-content :deep(th) {
  background: #f5f7fa;
}

.report-citations {
  margin-top: 20px;
  padding-top: 20px;
  border-top: 1px solid #ebeef5;
}

.report-citations h4 {
  margin-bottom: 15px;
  color: #303133;
}

.citation-item {
  margin-bottom: 12px;
  padding: 10px;
  background: #f9fafc;
  border-radius: 4px;
}

.citation-index {
  color: #409eff;
  font-weight: bold;
  margin-right: 8px;
}

.citation-item a {
  color: #409eff;
  text-decoration: none;
}

.citation-item a:hover {
  text-decoration: underline;
}

.citation-snippet {
  color: #909399;
  font-size: 12px;
  margin-top: 4px;
}
</style>
