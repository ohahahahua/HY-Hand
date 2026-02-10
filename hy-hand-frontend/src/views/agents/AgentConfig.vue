<template>
  <div class="agent-config" v-loading="loading">
    <!-- 顶部工具栏 -->
    <div class="header">
      <div class="header-left">
        <el-button text @click="goBack">
          <el-icon><ArrowLeft /></el-icon>
          <span class="header-btn-text">返回</span>
        </el-button>
        <span class="agent-name">{{ agent?.name || '加载中...' }}</span>
        <el-tag v-if="agent?.status === 'running'" type="success" size="small">已上线</el-tag>
        <el-tag v-else type="info" size="small">未上线</el-tag>
      </div>
      <div class="header-right">
        <el-button @click="handleSave" :loading="saving" size="default">
          <el-icon><Check /></el-icon>
          <span class="header-btn-text">保存配置</span>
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
            size="default"
          >
            <el-icon><Upload /></el-icon>
            <span class="header-btn-text">上线</span>
          </el-button>
        </el-tooltip>
        <el-button
          v-else
          type="warning"
          @click="handleOffline"
          :loading="publishing"
          size="default"
        >
          <el-icon><Download /></el-icon>
          <span class="header-btn-text">下线</span>
        </el-button>
      </div>
    </div>

    <!-- 移动端面板切换 -->
    <div class="mobile-panel-tabs" v-if="isMobileView">
      <el-radio-group v-model="activeMobilePanel" size="small">
        <el-radio-button value="config">
          <el-icon><Setting /></el-icon>
          配置
        </el-radio-button>
        <el-radio-button value="debug">
          <el-icon><ChatDotRound /></el-icon>
          测试
        </el-radio-button>
      </el-radio-group>
    </div>

    <div class="main-content">
      <!-- 左侧配置区 -->
      <div class="config-panel" v-show="!isMobileView || activeMobilePanel === 'config'">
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
                MCP 工具绑定
                <el-tag size="small" type="info" style="margin-left: 8px">
                  {{ selectedTools.length }} 个 Server{{ boundToolsCount > 0 ? ` / ${boundToolsCount} 个工具` : '' }}
                </el-tag>
              </div>
              <!-- 已选择的 MCP Server 摘要 -->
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
                  <span v-else class="empty-text">点击绑定 MCP Server</span>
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
      <div class="debug-panel" v-show="!isMobileView || activeMobilePanel === 'debug'">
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
                  <!-- 主要内容（含流式 token 追加） -->
                  <div class="message-text" v-if="msg.content">
                    <MarkdownRenderer :content="msg.content" />
                    <span v-if="msg.streaming" class="cursor-blink">|</span>
                  </div>
                  <!-- 流式中且还没有 content 时显示等待动画 -->
                  <div v-if="msg.streaming && !msg.content && (!msg.steps || msg.steps.length === 0)" class="typing-indicator">
                    <span></span><span></span><span></span>
                  </div>
                  <!-- 思考链 steps（折叠在一起） -->
                  <details v-if="msg.steps && msg.steps.length > 0" class="message-steps-details" :open="false">
                    <summary class="steps-summary">
                      <span class="steps-icon">📋</span>
                      <span class="steps-label">查看详细过程</span>
                      <span class="steps-count">({{ msg.steps.length }} 步)</span>
                    </summary>
                    <div class="message-steps">
                      <div
                        v-for="(step, si) in buildDisplaySteps(msg.steps)"
                        :key="si"
                        class="step-item"
                        :class="'step-' + step.type"
                      >
                        <template v-if="step.type === 'thinking'">
                          <div class="step-header">
                            <span class="step-icon">💭</span>
                            <span class="step-label">思考过程</span>
                          </div>
                          <div class="step-content">
                            <MarkdownRenderer :content="step.content || ''" />
                          </div>
                        </template>
                        <template v-else-if="step.type === 'tool'">
                          <div class="step-header">
                            <span class="step-icon">🔌</span>
                            <span class="step-label">调用 Agent：</span>
                            <span class="step-text">{{ getToolAgentLabel(step) }}</span>
                          </div>
                          <div class="step-content">
                            <div v-if="step.result?.content" class="step-subsection">
                              <div class="step-subtitle">返回结果</div>
                              <MarkdownRenderer :content="step.result?.content || ''" />
                            </div>
                            <div v-if="step.error?.error" class="step-subsection">
                              <div class="step-subtitle">调用失败</div>
                              <div class="step-text step-error">{{ step.error?.error }}</div>
                            </div>
                          </div>
                        </template>
                        <template v-else-if="step.type === 'conclusion'">
                          <!-- conclusion 不单独展示，内容已经在 message-text 中 -->
                        </template>
                      </div>
                    </div>
                  </details>
                  <div class="message-time" v-if="msg.time">{{ msg.time }}</div>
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
    title="配置工具绑定（MCP Server）"
    width="650px"
  >
    <div class="dialog-tip">
      <el-icon><InfoFilled /></el-icon>
      选择要绑定到此 Agent 的 MCP Server，Agent 将获得其提供的所有工具
    </div>
    <div class="dialog-grid" v-if="mcpServers.length > 0">
      <div
        v-for="server in mcpServers"
        :key="server.id"
        class="dialog-card"
        :class="{ selected: selectedTools.includes(server.id), disabled: !server.enabled }"
        @click="server.enabled && toggleTool(server.id)"
      >
        <div class="dialog-card-icon tool">
          <el-icon><Connection /></el-icon>
        </div>
        <div class="dialog-card-info">
          <div class="dialog-card-name">
            {{ server.name }}
            <el-tag v-if="server.tools_count" size="small" type="info" style="margin-left: 6px;">
              {{ server.tools_count }} 工具
            </el-tag>
          </div>
          <div class="dialog-card-desc">{{ server.description || server.url || '无描述' }}</div>
        </div>
        <div class="dialog-card-status">
          <el-tag v-if="!server.enabled" type="danger" size="small">离线</el-tag>
          <el-tag v-else-if="server.source === 'push'" type="warning" size="small">外部</el-tag>
          <el-tag v-else type="success" size="small">在线</el-tag>
        </div>
        <el-icon v-if="selectedTools.includes(server.id)" class="dialog-card-check">
          <CircleCheck />
        </el-icon>
      </div>
    </div>
    <el-empty v-else description="暂无可用的 MCP Server">
      <el-button size="small" @click="$router.push('/mcp'); showToolDialog = false">
        前往 MCP 管理
      </el-button>
    </el-empty>
    <template #footer>
      <span class="dialog-footer-info">已绑定 {{ selectedTools.length }} 个 MCP Server</span>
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
import { http } from '@/api/request'
import type { Agent, LLMConfig } from '@/types'
import MarkdownRenderer from '@/components/MarkdownRenderer.vue'

interface MCPServer {
  id: string
  name: string
  description: string
  url: string
  type: string
  enabled: boolean
  tools_count: number
  source: string
}

interface CallableAgentConfig {
  id: string
  name: string
  description: string
}

interface ChatStep {
  type: 'thinking' | 'token' | 'tool_call' | 'tool_result' | 'tool_error' | 'conclusion'
  content?: string
  agent_id?: string
  tool_name?: string
  arguments?: string
  error?: string
}

interface ToolGroupStep {
  type: 'tool'
  call?: ChatStep
  result?: ChatStep
  error?: ChatStep
}

type DisplayStep = ChatStep | ToolGroupStep

interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  time?: string
  steps?: ChatStep[]        // 思考链 / 任务链
  streaming?: boolean       // 是否正在流式接收
}

const resolveAgentName = (agentId?: string) => {
  if (!agentId) return ''
  const fromCallable = callableAgents.value.find(a => a.id === agentId)
  if (fromCallable) return fromCallable.name
  const fromAll = availableAgents.value.find(a => a.id === agentId)
  if (fromAll) return fromAll.name
  return agentId
}

const getToolAgentLabel = (step: ToolGroupStep) => {
  // 优先用 tool_name，如果没有再用 agent_id 解析名字
  if (step.call?.tool_name) {
    return step.call.tool_name
  }
  if (step.call?.agent_id) {
    return resolveAgentName(step.call.agent_id) || step.call.agent_id
  }
  return '未知 Agent'
}

const buildDisplaySteps = (steps?: ChatStep[]): DisplayStep[] => {
  if (!steps || steps.length === 0) return []
  const grouped: DisplayStep[] = []
  let currentTool: ToolGroupStep | null = null

  steps.forEach((step) => {
    if (step.type === 'tool_call') {
      currentTool = { type: 'tool', call: step }
      grouped.push(currentTool)
      return
    }

    if (step.type === 'tool_result' || step.type === 'tool_error') {
      if (currentTool && !currentTool.result && !currentTool.error) {
        if (step.type === 'tool_result') currentTool.result = step
        if (step.type === 'tool_error') currentTool.error = step
      } else {
        grouped.push({
          type: 'tool',
          result: step.type === 'tool_result' ? step : undefined,
          error: step.type === 'tool_error' ? step : undefined,
        })
      }
      return
    }

    currentTool = null
    grouped.push(step)
  })

  return grouped
}

const route = useRoute()
const router = useRouter()
const agentId = route.params.id as string

// 移动端检测
const isMobileView = ref(false)
const activeMobilePanel = ref<'config' | 'debug'>('config')

const checkMobileView = () => {
  isMobileView.value = window.innerWidth <= 768
}

// 数据
const loading = ref(true)
const saving = ref(false)
const publishing = ref(false)
const agent = ref<Agent | null>(null)
const llmConfigs = ref<LLMConfig[]>([])
const mcpServers = ref<MCPServer[]>([])
const selectedTools = ref<string[]>([])
const boundToolsCount = computed(() => {
  return selectedTools.value.reduce((sum, id) => {
    const srv = mcpServers.value.find(s => s.id === id)
    return sum + (srv?.tools_count ?? 0)
  }, 0)
})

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
    const [agentData, llmData, allAgents, allMCPServers, boundMCPServers] = await Promise.all([
      agentApi.get(agentId),
      llmApi.list(),
      agentApi.list(),
      http.get<MCPServer[]>('/mcp/servers'),
      http.get<MCPServer[]>(`/mcp/agents/${agentId}/servers`).catch(() => [] as MCPServer[])
    ])
    
    agent.value = agentData
    llmConfigs.value = llmData
    
    // 过滤掉当前 Agent，得到其他可用 Agent
    availableAgents.value = allAgents.filter((a: Agent) => a.id !== agentId)
    
    // 加载所有 MCP Server（真实数据）
    mcpServers.value = allMCPServers || []
    
    // 已绑定的 MCP Server ID 列表
    selectedTools.value = (boundMCPServers || []).map((s: MCPServer) => s.id)
    
    // 填充配置
    if (agentData.config) {
      config.llm_config_id = agentData.config.llm_config_id || ''
      config.system_prompt = agentData.config.system_prompt || ''
      capabilities.value = agentData.config.capabilities || []
      callableAgents.value = agentData.config.callable_agents || []
    }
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
    // 1. 保存 Agent 基本配置（不含 MCP 绑定，绑定走独立 API）
    await agentApi.update(agentId, {
      name: agent.value?.name,
      description: agent.value?.description,
      config: {
        llm_config_id: config.llm_config_id,
        system_prompt: config.system_prompt,
        capabilities: capabilities.value,
        callable_agents: callableAgents.value
      }
    })

    // 2. 同步 MCP 绑定关系
    await syncMCPBindings()

    ElMessage.success('配置保存成功')
  } catch (error) {
    ElMessage.error('保存失败')
    console.error(error)
  } finally {
    saving.value = false
  }
}

// 同步 MCP 绑定关系（对比当前选中与后端已绑定，增删差异部分）
const syncMCPBindings = async () => {
  try {
    // 获取后端当前已绑定的 MCP Server
    const currentBindings = await http.get<MCPServer[]>(`/mcp/agents/${agentId}/servers`).catch(() => [] as MCPServer[])
    const currentIds = new Set((currentBindings || []).map((s: MCPServer) => s.id))
    const selectedIds = new Set(selectedTools.value)

    // 需要新增的绑定
    const toAdd = selectedTools.value.filter(id => !currentIds.has(id))
    // 需要删除的绑定
    const toRemove = [...currentIds].filter(id => !selectedIds.has(id))

    // 并行执行绑定和解绑
    const promises: Promise<any>[] = []
    for (const mcpServerId of toAdd) {
      promises.push(
        http.post('/mcp/bindings', { agent_id: agentId, mcp_server_id: mcpServerId, enabled: true })
      )
    }
    for (const mcpServerId of toRemove) {
      promises.push(
        http.delete('/mcp/bindings', { params: { agent_id: agentId, mcp_server_id: mcpServerId } })
      )
    }

    if (promises.length > 0) {
      await Promise.all(promises)
    }
  } catch (error) {
    console.error('Failed to sync MCP bindings:', error)
    // 绑定同步失败不阻断整体保存
  }
}

// 上线 Agent
const handlePublish = async () => {
  if (publishing.value) return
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
    // API 完成后再冷却 2 秒，防止状态切换后误触反向操作
    setTimeout(() => { publishing.value = false }, 2000)
  }
}

// 下线 Agent
const handleOffline = async () => {
  if (publishing.value) return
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
    // API 完成后再冷却 2 秒，防止状态切换后误触反向操作
    setTimeout(() => { publishing.value = false }, 2000)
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

// 当前流式请求的 AbortController
let currentStreamController: AbortController | null = null

// 发送消息（测试对话 — SSE 流式）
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

  await nextTick()
  scrollToBottom()

  // 创建一条 assistant 消息，后续实时更新
  const assistantMsg: ChatMessage = {
    role: 'assistant',
    content: '',
    steps: [],
    streaming: true,
    time: new Date().toLocaleTimeString()
  }
  messages.value.push(assistantMsg)
  chatLoading.value = true

  currentStreamController = agentApi.testStream(
    agentId,
    {
      message: content,
      llm_config_id: config.llm_config_id,
      system_prompt: config.system_prompt,
      callable_agents: callableAgents.value
    },
    // onEvent: 每收到一个 SSE 事件
    (event) => {
      const step: ChatStep = {
        type: event.type as ChatStep['type'],
        content: event.data.content,
        agent_id: event.data.agent_id,
        tool_name: event.data.tool_name,
        arguments: event.data.arguments,
        error: event.data.error
      }

      // token 类型：追加到 content（打字机效果）
      if (event.type === 'token') {
        assistantMsg.content += event.data.content || ''
      }
      // conclusion: 如果之前没有 token 流（非流式 LLM），用 conclusion 作为最终内容
      else if (event.type === 'conclusion') {
        if (!assistantMsg.content) {
          assistantMsg.content = event.data.content || ''
        }
      }
      // final: 后端最终事件
      else if (event.type === 'final') {
        if (!assistantMsg.content) {
          assistantMsg.content = event.data.message || ''
        }
      } else if (event.type === 'tool_call') {
        // 如果模型输出了 tool_code / JSON 指令，清理显示内容
        const contentLower = assistantMsg.content.toLowerCase()
        if (contentLower.includes('tool_code') || contentLower.includes('call_agent') || contentLower.includes('"action"')) {
          assistantMsg.content = ''
        }
      }

      // 所有非 token 类型的 step 都记录到 steps 中展示
      if (event.type !== 'token' && event.type !== 'final') {
        if (step.type === 'thinking' && !step.content) {
          // 空思考不展示
        } else {
          assistantMsg.steps!.push(step)
        }
      }

      // 触发响应式更新
      messages.value = [...messages.value]
      nextTick(() => scrollToBottom())
    },
    // onError
    (error) => {
      assistantMsg.content = assistantMsg.content || `错误: ${error.message}`
      assistantMsg.streaming = false
      chatLoading.value = false
      messages.value = [...messages.value]
    },
    // onDone
    () => {
      assistantMsg.streaming = false
      chatLoading.value = false
      currentStreamController = null
      messages.value = [...messages.value]
      nextTick(() => scrollToBottom())
    }
  )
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
  checkMobileView()
  window.addEventListener('resize', checkMobileView)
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
  window.removeEventListener('resize', checkMobileView)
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
  gap: 10px;
  margin-bottom: 20px;
  max-width: 100%;
}

.message.user {
  justify-content: flex-end;
}

.message.assistant {
  justify-content: flex-start;
  align-items: flex-start;
}

.message-avatar {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  font-size: 12px;
  margin-top: 2px;
}

.message.user .message-avatar {
  background: #409eff;
  color: #fff;
  order: 2;
}

.message.assistant .message-avatar {
  background: #f0f0f0;
  color: #606266;
}

.message-content {
  flex: 1;
  min-width: 0;
}

.message.user .message-content {
  max-width: 70%;
  order: 1;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}

.message.assistant .message-content {
  max-width: 100%;
}

.message-text {
  padding: 12px 16px;
  border-radius: 8px;
  font-size: 14px;
  line-height: 1.8;
  word-break: break-word;
  width: 100%;
}

.message.user .message-text {
  background: #fff;
  color: #303133;
  border-radius: 8px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  width: fit-content;
  max-width: 100%;
}

.message.assistant .message-text {
  background: transparent;
  color: #303133;
  padding: 0;
}

.message-time {
  font-size: 12px;
  color: #909399;
  margin-top: 6px;
  padding: 0 4px;
}

.message.user .message-time {
  text-align: right;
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

/* 思考链 steps - 统一折叠 */
.message-steps-details {
  margin-top: 12px;
  border: none;
}

.message-steps-details > summary {
  list-style: none;
  cursor: pointer;
  padding: 10px 14px;
  background: #f7f8fa;
  border-radius: 8px;
  font-size: 13px;
  color: #606266;
  display: flex;
  align-items: center;
  gap: 8px;
  transition: all 0.2s;
  border: 1px solid transparent;
}

.message-steps-details > summary:hover {
  background: #f0f2f5;
  border-color: #e4e7ed;
}

.message-steps-details > summary::-webkit-details-marker {
  display: none;
}

.steps-icon {
  font-size: 16px;
  line-height: 1;
}

.steps-label {
  font-weight: 400;
  flex: 1;
}

.steps-count {
  font-size: 12px;
  color: #909399;
  background: #fff;
  padding: 2px 8px;
  border-radius: 10px;
}

.message-steps {
  margin-top: 10px;
  padding: 10px 14px;
  background: #fafbfc;
  border-radius: 8px;
}

.step-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  margin-bottom: 10px;
  border-radius: 8px;
  font-size: 13px;
  line-height: 1.7;
  color: #606266;
  background: #fff;
  border: 1px solid #e8eaed;
}

.step-item:last-child {
  margin-bottom: 0;
}

.step-header {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 500;
}

.step-icon {
  flex-shrink: 0;
  font-size: 16px;
  line-height: 1;
}

.step-label {
  flex-shrink: 0;
  font-weight: 500;
  color: #606266;
  font-size: 13px;
}

.step-content {
  padding-left: 24px;
  color: #303133;
  font-size: 13px;
  line-height: 1.7;
}

.step-subsection {
  margin-top: 8px;
}

.step-subtitle {
  font-size: 12px;
  font-weight: 600;
  color: #909399;
  margin-bottom: 6px;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.step-text {
  word-break: break-word;
  color: #606266;
}

.step-thinking {
  background: #f9f9fb;
}

.step-tool {
  background: #f5f9ff;
  border-color: #d9ecff;
}

.step-error {
  color: #f56c6c;
}

/* 流式打字光标 */
.cursor-blink {
  animation: blink 1s step-end infinite;
  color: #409eff;
  font-weight: bold;
}

@keyframes blink {
  0%, 100% { opacity: 1; }
  50% { opacity: 0; }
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

/* 移动端面板切换 */
.mobile-panel-tabs {
  display: flex;
  justify-content: center;
  padding: 8px 12px;
  background: #fff;
  border-bottom: 1px solid #e4e7ed;
  flex-shrink: 0;
}

.mobile-panel-tabs .el-radio-button :deep(.el-radio-button__inner) {
  display: flex;
  align-items: center;
  gap: 4px;
}

/* 移动端适配 */
@media screen and (max-width: 768px) {
  .header {
    padding: 0 12px;
    height: 48px;
    gap: 8px;
  }

  .header-left {
    gap: 8px;
    min-width: 0;
  }

  .agent-name {
    font-size: 14px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 120px;
  }

  .header-btn-text {
    display: none;
  }

  .header-right {
    gap: 4px;
  }

  .main-content {
    flex-direction: column;
  }

  .config-panel {
    width: 100% !important;
    border-right: none !important;
    border-bottom: 1px solid #e4e7ed;
    flex: 1;
    min-height: 0;
  }

  .debug-panel {
    width: 100% !important;
    flex: 1;
    min-height: 0;
  }

  .config-content {
    padding: 12px;
  }

  .config-section {
    margin-bottom: 16px;
  }

  .section-title {
    font-size: 14px;
    margin-bottom: 12px;
  }

  .tools-grid {
    grid-template-columns: 1fr;
  }

  .callable-agents-grid {
    grid-template-columns: 1fr;
  }

  .chat-input {
    padding: 10px;
  }

  .message-content {
    max-width: 85%;
  }
}
</style>
