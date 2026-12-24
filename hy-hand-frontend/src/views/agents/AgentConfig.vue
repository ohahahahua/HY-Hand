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

                <!-- 深度思考开关（仅当模型支持时显示） -->
                <el-form-item 
                  v-if="thinkingCapability.mode !== ThinkingMode.NotSupported"
                  class="thinking-toggle-item"
                >
                  <template #label>
                    <div class="thinking-label">
                      <span>深度思考</span>
                      <el-tag 
                        :type="thinkingCapability.mode === ThinkingMode.Always ? 'warning' : 'success'" 
                        size="small"
                        style="margin-left: 8px;"
                      >
                        {{ thinkingCapability.label }}
                      </el-tag>
                    </div>
                  </template>
                  <div class="thinking-control">
                    <el-switch
                      v-model="thinkingEnabled"
                      :disabled="thinkingCapability.mode === ThinkingMode.Always"
                      active-text="开启"
                      inactive-text="关闭"
                    />
                    <div class="form-tip" style="margin-top: 4px;">
                      <template v-if="thinkingCapability.mode === ThinkingMode.Always">
                        该模型始终开启深度思考，不可关闭
                      </template>
                      <template v-else>
                        开启后模型会在回复前进行深度推理，适合复杂逻辑/数学/代码任务；关闭可加快响应速度
                      </template>
                    </div>
                  </div>
                </el-form-item>

                <!-- 使用视觉开关（仅当模型支持时显示） -->
                <el-form-item 
                  v-if="visionSupported"
                  class="thinking-toggle-item"
                >
                  <template #label>
                    <div class="thinking-label">
                      <span>使用视觉</span>
                    </div>
                  </template>
                  <div class="thinking-control">
                    <el-switch
                      v-model="config.use_vision"
                      active-text="开启"
                      inactive-text="关闭"
                    />
                    <div class="form-tip" style="margin-top: 4px;">
                      开启后测试输入区可上传图片附件，模型可分析图片/视频链接；关闭则仅文本模式
                    </div>
                  </div>
                </el-form-item>

                <!-- Push Notification 开关 -->
                <el-form-item class="thinking-toggle-item">
                  <template #label>
                    <div class="thinking-label">
                      <span>Push Notification</span>
                    </div>
                  </template>
                  <div class="thinking-control">
                    <el-switch
                      v-model="config.push_notifications"
                      active-text="开启"
                      inactive-text="关闭"
                    />
                    <div class="form-tip" style="margin-top: 4px;">
                      开启后 Agent 支持 A2A Push Notification 模式，任务状态变更时主动推送到客户端回调 URL
                    </div>
                  </div>
                </el-form-item>

                <!-- 重启时自动上线（仅非系统 Agent 显示） -->
                <el-form-item v-if="!agent?.is_system" class="thinking-toggle-item">
                  <template #label>
                    <div class="thinking-label">
                      <span>重启时自动上线</span>
                    </div>
                  </template>
                  <div class="thinking-control">
                    <el-switch
                      v-model="config.auto_start_on_boot"
                      active-text="开启"
                      inactive-text="关闭"
                    />
                    <div class="form-tip" style="margin-top: 4px;">
                      开启后 API 服务每次重启时会自动启动该 Agent，与系统 Agent 行为一致
                    </div>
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
              <div class="system-prompt-editor">
                <el-input
                  ref="systemPromptInputRef"
                  v-model="config.system_prompt"
                  type="textarea"
                  :rows="12"
                  @keydown="handleSystemPromptKeydown"
                  @keyup="handleSystemPromptKeyup"
                  placeholder="在这里定义 Agent 的角色、能力和行为规范...

例如：
你是一个专业的编程助手，擅长以下领域：
- Python、JavaScript、Go 等编程语言
- 代码审查和优化建议
- 调试和问题排查

请用清晰、专业的方式回答用户的问题。"
                />
                <div v-if="showPromptAtMenu" class="prompt-at-menu">
                  <div class="prompt-at-menu-item" @click="openParamCreateDialog">
                    新增参数
                  </div>
                </div>
              </div>
            </div>

            <!-- 提示词参数 -->
            <div class="config-section">
              <div class="section-title">
                <el-icon><Tickets /></el-icon>
                提示词参数
                <el-tag size="small" type="info" style="margin-left: 8px">
                  {{ promptParams.length }} 个
                </el-tag>
              </div>
              <div class="form-tip" style="margin-bottom: 8px;" v-pre>
                支持占位符：<code>{{source:path.to.value}}</code> / <code>{{source:path.to.value|default=xxx}}</code>
              </div>
              <el-table v-if="promptParams.length > 0" :data="promptParams" size="small" border>
                <el-table-column label="参数键" min-width="200">
                  <template #default="{ row }">
                    <el-tag size="small" type="success">{{ row.key || `${row.source}:${row.path}` }}</el-tag>
                  </template>
                </el-table-column>
                <el-table-column prop="source" label="来源" width="100" />
                <el-table-column prop="path" label="路径" min-width="180" />
                <el-table-column prop="mcp_server_id" label="MCP 来源" min-width="180" show-overflow-tooltip />
                <el-table-column label="必填" width="90">
                  <template #default="{ row }">
                    <el-tag size="small" :type="row.required ? 'warning' : 'info'">
                      {{ row.required ? '是' : '否' }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column prop="default" label="默认值" min-width="140" show-overflow-tooltip />
                <el-table-column prop="tool_name" label="绑定工具" min-width="180" show-overflow-tooltip />
              </el-table>
              <el-empty v-else description="暂无参数" />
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
                <el-button
                  type="primary"
                  link
                  size="small"
                  style="margin-left: auto;"
                  :disabled="selectedTools.length === 0"
                  @click="openToolPolicyDialog"
                >
                  工具管理
                </el-button>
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
          <el-button text @click="rawDataDialogVisible = true" :disabled="messages.length === 0" title="查看对话未渲染的原始数据">
            <el-icon><Document /></el-icon>
            原始数据
          </el-button>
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
                  <!-- 用户消息：直接展示文本 -->
                  <template v-if="msg.role === 'user'">
                    <div class="message-text">
                      <MarkdownRenderer :content="msg.content" />
                    </div>
                  </template>

                  <!-- Assistant 消息：按 blocks 有序渲染（对标 Claude/DeepSeek） -->
                  <template v-else>
                    <!-- 等待态：流式刚开始，还没有任何 block -->
                    <div v-if="msg.streaming && (!msg.blocks || msg.blocks.length === 0)" class="typing-indicator">
                      <span></span><span></span><span></span>
                    </div>

                    <!-- 按时间顺序渲染每个 block -->
                    <template v-for="(block, bi) in msg.blocks" :key="bi">
                      <!-- ===== 思考块（Claude/DeepSeek 风格） ===== -->
                      <div v-if="block.type === 'thinking'" class="thinking-block" :class="{ 'is-streaming': (block as ThinkingBlock).streaming }">
                        <div class="thinking-header" @click="(block as ThinkingBlock).expanded = !(block as ThinkingBlock).expanded">
                          <div class="thinking-indicator">
                            <span v-if="(block as ThinkingBlock).streaming" class="thinking-spinner"></span>
                            <svg v-else class="thinking-done-icon" viewBox="0 0 16 16" fill="currentColor"><path d="M8 1a7 7 0 110 14A7 7 0 018 1zm3.3 5.3a.75.75 0 00-1.1-1.06L7 8.44 5.8 7.24a.75.75 0 10-1.1 1.06l1.75 1.75a.75.75 0 001.1 0l3.75-3.75z"/></svg>
                          </div>
                          <span class="thinking-label">
                            <template v-if="(block as ThinkingBlock).streaming">思考中{{ getThinkingElapsed(block as ThinkingBlock) }}</template>
                            <template v-else>已深度思考{{ getThinkingDuration(block as ThinkingBlock) }}</template>
                          </span>
                          <span class="thinking-toggle">
                            <svg v-if="(block as ThinkingBlock).expanded || (block as ThinkingBlock).streaming" viewBox="0 0 12 12" fill="currentColor"><path d="M2 4l4 4 4-4"/></svg>
                            <svg v-else viewBox="0 0 12 12" fill="currentColor"><path d="M4 2l4 4-4 4"/></svg>
                          </span>
                        </div>
                        <transition name="thinking-expand">
                          <div class="thinking-content" v-show="(block as ThinkingBlock).expanded || (block as ThinkingBlock).streaming">
                            <MarkdownRenderer :content="(block as ThinkingBlock).content" />
                            <span v-if="(block as ThinkingBlock).streaming" class="cursor-blink">|</span>
                          </div>
                        </transition>
                      </div>

                      <!-- ===== 工具调用块（ChatGPT 风格内联卡片） ===== -->
                      <div v-else-if="block.type === 'tool'" class="tool-block" :class="'tool-status-' + (block as ToolBlock).status">
                        <div class="tool-header" @click="(block as ToolBlock).expanded = !(block as ToolBlock).expanded">
                          <span class="tool-indicator">
                            <span v-if="(block as ToolBlock).status === 'calling'" class="tool-spinner"></span>
                            <svg v-else-if="(block as ToolBlock).status === 'done'" class="tool-done-icon" viewBox="0 0 16 16" fill="currentColor"><path d="M8 1a7 7 0 110 14A7 7 0 018 1zm3.3 5.3a.75.75 0 00-1.1-1.06L7 8.44 5.8 7.24a.75.75 0 10-1.1 1.06l1.75 1.75a.75.75 0 001.1 0l3.75-3.75z"/></svg>
                            <svg v-else class="tool-error-icon" viewBox="0 0 16 16" fill="currentColor"><path d="M8 1a7 7 0 110 14A7 7 0 018 1zm-.75 4v3.5a.75.75 0 101.5 0V5a.75.75 0 10-1.5 0zm.75 6.5a1 1 0 100-2 1 1 0 000 2z"/></svg>
                          </span>
                          <span class="tool-name">
                            <template v-if="(block as ToolBlock).status === 'calling'">正在调用</template>
                            <template v-else-if="(block as ToolBlock).status === 'done'">已调用</template>
                            <template v-else>调用失败</template>
                            {{ resolveToolBlockName(block as ToolBlock) }}
                          </span>
                          <span v-if="(block as ToolBlock).durationMs" class="tool-duration">{{ formatDuration((block as ToolBlock).durationMs) }}</span>
                          <span class="tool-toggle">
                            <svg v-if="(block as ToolBlock).expanded" viewBox="0 0 12 12" fill="currentColor"><path d="M2 4l4 4 4-4"/></svg>
                            <svg v-else viewBox="0 0 12 12" fill="currentColor"><path d="M4 2l4 4-4 4"/></svg>
                          </span>
                        </div>
                        <transition name="tool-expand">
                          <div class="tool-detail" v-show="(block as ToolBlock).expanded || (block as ToolBlock).status === 'calling'">
                            <div v-if="(block as ToolBlock).arguments?.trim()" class="tool-params-content">
                              <div class="tool-params-label">调用参数</div>
                              <pre class="tool-params-value">{{ formatToolArguments((block as ToolBlock).arguments || '') }}</pre>
                            </div>
                            <div v-if="(block as ToolBlock).result" class="tool-result-content">
                              <MarkdownRenderer :content="(block as ToolBlock).result || ''" />
                            </div>
                            <div v-if="(block as ToolBlock).error" class="tool-error-content">
                              {{ (block as ToolBlock).error }}
                            </div>
                          </div>
                        </transition>
                      </div>

                      <!-- ===== 中间步骤结果（ReAct 步骤摘要） ===== -->
                      <div v-else-if="block.type === 'intermediate'" class="intermediate-block">
                        <div class="intermediate-label">步骤结果</div>
                        <div class="intermediate-content">
                          <MarkdownRenderer :content="(block as IntermediateBlock).content" />
                        </div>
                      </div>

                      <!-- ===== 内容块（流式打字机渲染） ===== -->
                      <div v-else-if="block.type === 'content'" class="content-block">
                        <MarkdownRenderer :content="(block as ContentBlock).content" />
                        <span v-if="(block as ContentBlock).streaming" class="cursor-blink">|</span>
                      </div>
                    </template>
                  </template>

                  <div class="message-time" v-if="msg.time">{{ msg.time }}</div>
                </div>
              </div>
            </div>
          </el-scrollbar>
        </div>

        <div class="chat-input">
          <div class="chat-input-toolbar" v-if="mcpServers.length > 0 || callableAgents.length > 0">
            <el-checkbox v-model="streamLlmForTools" :disabled="chatLoading" size="small">
              工具调用时使用非流式（避免 arguments 流式传输慢）
            </el-checkbox>
          </div>
          <div class="chat-input-wrapper">
            <el-input
              v-model="inputMessage"
              type="textarea"
              :autosize="{ minRows: 2, maxRows: 6 }"
              placeholder="输入消息进行测试...（Enter 发送，Shift+Enter 换行）"
              :disabled="chatLoading"
              class="chat-input-textarea"
              @keydown.enter="handleChatEnter"
            />
            <div class="chat-input-actions">
              <el-upload
                v-if="visionSupported && config.use_vision"
                :auto-upload="false"
                :show-file-list="false"
                multiple
                accept="image/png,image/jpeg,image/webp,image/gif,video/mp4,video/webm,video/quicktime"
                :limit="8"
                :on-change="(f: any) => handleChatMediaSelect(f)"
              >
                <el-button
                  class="append-icon-btn"
                  :disabled="chatLoading"
                  title="添加图片/视频（可多选）"
                >
                  <el-badge :value="chatAttachments.length || undefined" :hidden="chatAttachments.length === 0" :max="9">
                    <el-icon><Link /></el-icon>
                  </el-badge>
                </el-button>
              </el-upload>
              <el-button
                v-if="visionSupported && config.use_vision && chatAttachments.length > 0"
                class="append-icon-btn append-clear-btn"
                :disabled="chatLoading"
                title="清空附件"
                @click="chatAttachments = []"
              >
                <el-icon><CircleClose /></el-icon>
              </el-button>
              <el-button
                v-if="chatLoading"
                type="danger"
                @click="stopConversation"
                title="停止生成"
              >
                <el-icon><VideoPause /></el-icon>
                停止
              </el-button>
              <el-button
                v-else
                type="primary"
                @click="sendMessage"
                :disabled="!inputMessage.trim() && chatAttachments.length === 0"
              >
                <el-icon><Promotion /></el-icon>
              </el-button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- 对话原始数据弹框 -->
  <el-dialog
    v-model="rawDataDialogVisible"
    title="对话原始数据（未渲染）"
    width="80%"
    class="raw-data-dialog"
  >
    <div class="raw-data-tabs">
      <el-radio-group v-model="rawDataActiveTab" size="small">
        <el-radio-button value="messages">messages（前端结构）</el-radio-button>
        <el-radio-button value="history">history（API 请求体）</el-radio-button>
      </el-radio-group>
    </div>
    <el-scrollbar height="480px" class="raw-data-scroll">
      <pre class="raw-data-pre">{{ rawDataFormatted }}</pre>
    </el-scrollbar>
    <template #footer>
      <el-button @click="copyRawData">复制</el-button>
      <el-button type="primary" @click="rawDataDialogVisible = false">关闭</el-button>
    </template>
  </el-dialog>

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
        @click="ag.status === 'running' && toggleCallableAgent(ag)"
      >
        <div class="dialog-card-icon">
          <el-icon><UserFilled /></el-icon>
        </div>
        <div class="dialog-card-info">
          <div class="dialog-card-name">{{ ag.name }}</div>
          <div class="dialog-card-desc">{{ ag.description || '无描述' }}</div>
          <div v-if="isCallableAgent(ag.id)" class="dialog-card-block" @click.stop>
            <el-select
              :model-value="getCallableAgentMode(ag.id)"
              placeholder="调用模式"
              size="small"
              style="width: 100%;"
              @update:model-value="(v: string) => setCallableAgentMode(ag.id, v)"
            >
              <el-option value="block" label="同步阻塞" />
              <el-option value="poll" label="非阻塞轮询" />
              <el-option value="fire" label="仅发起不轮询" />
            </el-select>
            <div v-if="getCallableAgentMode(ag.id) === 'fire'" class="dialog-card-tip">
              保存后若调用方为运行中 Agent，需重启该 Agent 后生效
            </div>
          </div>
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

  <!-- MCP 工具用途管理对话框 -->
  <el-dialog
    v-model="showToolPolicyDialog"
    title="MCP 工具管理"
    width="760px"
  >
    <div class="dialog-tip">
      <el-icon><InfoFilled /></el-icon>
      配置每个工具的用途：用于 Prompt 渲染（render）或允许 LLM 调用（llm）
    </div>
    <div v-if="selectedServersDetailed.length > 0" class="tool-policy-list">
      <div v-for="server in selectedServersDetailed" :key="server.id" class="tool-policy-server">
        <div class="tool-policy-server-header">
          <span class="tool-policy-server-name">{{ server.name }}</span>
          <el-tag size="small" type="info">{{ getServerTools(server).length }} tools</el-tag>
        </div>
        <div v-if="getServerTools(server).length > 0" class="tool-policy-tools">
          <div v-for="tool in getServerTools(server)" :key="server.id + '-' + tool.name" class="tool-policy-item">
            <div class="tool-policy-item-name">{{ tool.name }}</div>
            <div class="tool-policy-item-actions">
              <el-checkbox
                :model-value="isToolPolicyChecked(server.id, tool.name, 'render')"
                @change="checked => toggleToolPolicy(server.id, tool.name, 'render', checked === true)"
              >
                渲染
              </el-checkbox>
              <el-checkbox
                :model-value="isToolPolicyChecked(server.id, tool.name, 'llm')"
                @change="checked => toggleToolPolicy(server.id, tool.name, 'llm', checked === true)"
              >
                LLM
              </el-checkbox>
            </div>
          </div>
        </div>
        <el-empty v-else description="该 Server 无工具列表" :image-size="56" />
      </div>
    </div>
    <el-empty v-else description="请先绑定 MCP Server" />
    <template #footer>
      <el-button @click="refreshSelectedServerTools">刷新工具列表</el-button>
      <el-button @click="showToolPolicyDialog = false">关闭</el-button>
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

  <!-- @ 新增参数对话框 -->
  <el-dialog
    v-model="paramCreateDialogVisible"
    title="新增提示词参数"
    width="640px"
  >
    <div class="form-tip" style="margin-bottom: 12px;">
      先选择来源，再选择路径；MCP 参数建议绑定具体工具，避免回填歧义。
    </div>
    <el-form label-position="top">
      <el-form-item label="参数来源 source">
        <el-radio-group v-model="paramCreateForm.source">
          <el-radio-button label="user" value="user" />
          <el-radio-button label="mcp" value="mcp" />
          <el-radio-button label="session" value="session" />
          <el-radio-button label="agent" value="agent" />
        </el-radio-group>
      </el-form-item>
      <el-form-item v-if="paramCreateForm.source === 'mcp'" label="MCP 来源（Server）">
        <el-select
          v-model="paramCreateForm.mcp_server_id"
          filterable
          style="width: 100%"
          placeholder="先选择 MCP Server"
        >
          <el-option
            v-for="srv in selectedServersDetailed"
            :key="srv.id"
            :label="`${srv.name} (${srv.id})`"
            :value="srv.id"
          />
        </el-select>
      </el-form-item>
      <el-form-item v-if="paramCreateForm.source === 'mcp'" label="绑定工具名 tool_name（建议必选）">
        <el-select
          v-model="paramCreateForm.tool_name"
          filterable
          clearable
          style="width: 100%"
          :disabled="!paramCreateForm.mcp_server_id"
          placeholder="选择已注册工具"
        >
          <el-option
            v-for="opt in paramCreateToolOptions"
            :key="opt"
            :label="opt"
            :value="opt"
          />
        </el-select>
      </el-form-item>
      <el-form-item v-if="paramCreateForm.source !== 'mcp'" label="参数路径 path">
        <el-select
          v-model="paramCreateForm.path"
          filterable
          allow-create
          default-first-option
          style="width: 100%"
          :placeholder="paramCreatePathPlaceholder"
        >
          <el-option
            v-for="opt in paramCreatePathOptions"
            :key="opt"
            :label="opt"
            :value="opt"
          />
        </el-select>
      </el-form-item>
      <div v-else class="form-tip" style="margin-top: -4px; margin-bottom: 12px;">
        MCP 参数将按 Server + 工具名生成占位符键；注入时直接使用工具原始返回内容。
      </div>
      <el-form-item label="默认值 default（可选）">
        <el-input v-model="paramCreateForm.default" placeholder="例如 unknown" />
      </el-form-item>
      <el-alert v-if="paramCreateValidationError" :title="paramCreateValidationError" type="warning" :closable="false" />
      <div class="prompt-render-preview" style="margin-top: 12px;">
        <div class="preview-label">占位符预览</div>
        <el-input :model-value="paramCreateTokenPreview" readonly />
      </div>
    </el-form>
    <template #footer>
      <el-button @click="paramCreateDialogVisible = false">取消</el-button>
      <el-button type="primary" :disabled="!canConfirmCreateParam" @click="confirmCreatePromptParam">确认插入</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted, onActivated, onDeactivated, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { agentApi } from '@/api/agent'
import { llmApi } from '@/api/llm'
import { monitoringApi } from '@/api/monitoring'
import { http } from '@/api/request'
import type { Agent, LLMConfig } from '@/types'
import MarkdownRenderer from '@/components/MarkdownRenderer.vue'
import { detectThinking, ThinkingMode } from '@/utils/thinking'

interface MCPServer {
  id: string
  name: string
  description: string
  url: string
  type: string
  enabled: boolean
  tools_count: number
  source: string
  config?: Record<string, any>
}

interface MCPBinding {
  id: string
  agent_id: string
  mcp_server_id: string
  priority: number
  enabled: boolean
  config?: Record<string, any>
}

interface LiveToolsResponse {
  server_id: string
  name: string
  url: string
  tools: Array<{ name: string; description?: string }>
}

interface CallableAgentConfig {
  id: string
  name: string
  description: string
  block?: boolean  // true=同步阻塞（默认）, false=非阻塞
  poll?: boolean  // block=false 时：true=轮询直到完成, false=仅发起不轮询
}

interface PromptParamConfig {
  key: string
  source: string
  path: string
  required: boolean
  default?: string
  value?: string
  mcp_server_id?: string
  tool_name?: string
  mcp_args?: Record<string, any>
  ask_label?: string
  description?: string
}

// ===== 消息块（Block）模型：按时间顺序排列，对标 Claude/DeepSeek 渲染模式 =====

interface ThinkingBlock {
  type: 'thinking'
  content: string
  streaming: boolean
  expanded: boolean
  startTime: number
  endTime?: number
}

interface ToolBlock {
  type: 'tool'
  toolName: string
  toolCallContent?: string  // 工具调用时的展示文案（如 fetch_media 的「正在查看 <url>」）
  mcpServerId?: string
  toolId?: string
  arguments?: string
  agentId?: string
  status: 'calling' | 'done' | 'error'
  result?: string
  error?: string
  expanded: boolean
  traceId?: string
  spanId?: string
  parentSpanId?: string
  durationMs?: number
}

interface ContentBlock {
  type: 'content'
  content: string
  streaming: boolean
}

/** 中间步骤结果（ReAct：每步摘要，供下一步作为输入） */
interface IntermediateBlock {
  type: 'intermediate'
  content: string
}

type MessageBlock = ThinkingBlock | ToolBlock | ContentBlock | IntermediateBlock

interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  blocks?: MessageBlock[]     // assistant 消息的有序渲染块
  streaming?: boolean         // 是否正在流式接收
  time?: string
}

// ===== Block 辅助函数 =====

const resolveAgentName = (agentId?: string) => {
  if (!agentId) return ''
  const fromCallable = callableAgents.value.find(a => a.id === agentId)
  if (fromCallable) return fromCallable.name
  const fromAll = availableAgents.value.find(a => a.id === agentId)
  if (fromAll) return fromAll.name
  return agentId
}

/** 格式化工具调用耗时 */
const formatDuration = (ms?: number): string => {
  if (!ms) return ''
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

/** 获取思考过程的耗时显示（秒） */
const getThinkingDuration = (block: ThinkingBlock): string => {
  if (!block.endTime) return ''
  const seconds = Math.round((block.endTime - block.startTime) / 1000)
  return seconds > 0 ? ` (${seconds}秒)` : ''
}

/** API history 单条：支持 user / assistant+tool_calls / tool */
type HistoryItem = { role: string; content?: string; content_parts?: any[]; tool_calls?: any[]; tool_call_id?: string; name?: string }

/**
 * 从 messages 构建 API 所需的 history（含 tool_calls 与 tool 结果，符合 OpenAI 规范）
 */
const buildHistoryForApi = (msgs: ChatMessage[], _currentMessageContent: string): HistoryItem[] => {
  const out: HistoryItem[] = []
  const completed = msgs.filter(m => !m.streaming)
  const toProcess = completed
  if (completed.length > 0 && completed[completed.length - 1].role === 'user') {
    toProcess.pop() // 当前 user 消息作为 message 单独传，不放 history
  }
  for (const msg of toProcess) {
    if (msg.role === 'user') {
      out.push({ role: 'user', content: msg.content || '' })
      continue
    }
    if (msg.role === 'assistant') {
      const blocks = msg.blocks || []
      if (blocks.length === 0 && msg.content) {
        out.push({ role: 'assistant', content: msg.content })
        continue
      }
      let contentAcc = ''
      for (let i = 0; i < blocks.length; i++) {
        const b = blocks[i]
        if (b.type === 'thinking') continue
        if (b.type === 'content' || b.type === 'intermediate') {
          contentAcc += (contentAcc ? '\n\n' : '') + (b.content || '')
          continue
        }
        if (b.type === 'tool') {
          const tb = b as ToolBlock
          if (contentAcc) {
            out.push({ role: 'assistant', content: contentAcc })
            contentAcc = ''
          }
          const toolCalls: any[] = []
          const toolResults: Array<{ id: string; name: string; content: string }> = []
          let j = i
          while (j < blocks.length && blocks[j].type === 'tool') {
            const t = blocks[j] as ToolBlock
            const id = t.toolId || `call_${j}`
            const name = t.toolName || 'unknown'
            const args = t.arguments || '{}'
            toolCalls.push({ id, name, arguments: args })
            const resContent = t.error ? `Error: ${t.error}` : (t.result || '')
            toolResults.push({ id, name, content: resContent })
            j++
          }
          i = j - 1
          out.push({ role: 'assistant', tool_calls: toolCalls })
          for (const tr of toolResults) {
            out.push({ role: 'tool', tool_call_id: tr.id, name: tr.name, content: tr.content })
          }
        }
      }
      if (contentAcc) {
        out.push({ role: 'assistant', content: contentAcc })
      }
    }
  }
  return out
}

/** 解析工具块显示名称 */
/** 格式化工具参数为可读 JSON（带缩进） */
const formatToolArguments = (args: string | undefined): string => {
  if (!args || !args.trim()) return ''
  try {
    const parsed = JSON.parse(args)
    return JSON.stringify(parsed, null, 2)
  } catch {
    return args
  }
}

const resolveToolBlockName = (block: ToolBlock): string => {
  if (block.toolCallContent && block.toolCallContent.trim()) return block.toolCallContent
  if (block.toolName) return block.toolName
  if (block.agentId) return resolveAgentName(block.agentId) || block.agentId
  return '未知工具'
}

/** 结束当前正在流式的思考块 */
const endStreamingThinkingBlock = (blocks: MessageBlock[]) => {
  const lastBlock = blocks[blocks.length - 1]
  if (lastBlock && lastBlock.type === 'thinking' && (lastBlock as ThinkingBlock).streaming) {
    ;(lastBlock as ThinkingBlock).streaming = false
    ;(lastBlock as ThinkingBlock).expanded = false // 自动折叠
    ;(lastBlock as ThinkingBlock).endTime = Date.now()
  }
}

/** 结束当前正在流式的内容块 */
const endStreamingContentBlock = (blocks: MessageBlock[]) => {
  const lastBlock = blocks[blocks.length - 1]
  if (lastBlock && lastBlock.type === 'content' && (lastBlock as ContentBlock).streaming) {
    ;(lastBlock as ContentBlock).streaming = false
  }
}

// 思考计时器（用于实时显示思考秒数）
const thinkingTimerNow = ref(Date.now())
let thinkingTimerInterval: ReturnType<typeof setInterval> | null = null

const startThinkingTimer = () => {
  if (!thinkingTimerInterval) {
    thinkingTimerInterval = setInterval(() => {
      thinkingTimerNow.value = Date.now()
    }, 500)
  }
}

const stopThinkingTimer = () => {
  if (thinkingTimerInterval) {
    clearInterval(thinkingTimerInterval)
    thinkingTimerInterval = null
  }
}

/** 获取思考中的实时秒数显示 */
const getThinkingElapsed = (block: ThinkingBlock): string => {
  if (!block.streaming) return getThinkingDuration(block)
  const seconds = Math.round((thinkingTimerNow.value - block.startTime) / 1000)
  return seconds > 0 ? ` ${seconds}秒` : ''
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

const selectedServersDetailed = computed(() => {
  const selectedSet = new Set(selectedTools.value)
  const allMap = new Map(mcpServers.value.map((s) => [s.id, s]))
  const boundMap = new Map(boundMCPServersDetailed.value.map((s) => [s.id, s]))
  return selectedTools.value
    .map((id) => boundMap.get(id) || allMap.get(id))
    .filter((s): s is MCPServer => !!s && selectedSet.has(s.id))
})

const getServerTools = (server: MCPServer): Array<{ name: string; description?: string }> => {
  const live = liveServerToolsMap.value[server.id]
  if (Array.isArray(live) && live.length > 0) return live
  const raw = server?.config?.tools
  if (!Array.isArray(raw)) return []
  return raw
    .map((t: any) => ({
      name: String(t?.name || '').trim(),
      description: String(t?.description || '').trim(),
    }))
    .filter((t) => !!t.name)
}

const refreshSelectedServerTools = async () => {
  if (selectedTools.value.length === 0) {
    ElMessage.info('请先绑定 MCP Server')
    return
  }
  try {
    const results = await Promise.all(
      selectedTools.value.map((id) =>
        http.get<LiveToolsResponse>(`/mcp/servers/${id}/tools/live`)
          .then((res) => ({ id, tools: res.tools || [] }))
          .catch(() => ({ id, tools: [] as Array<{ name: string; description?: string }> }))
      )
    )
    const nextMap: Record<string, Array<{ name: string; description?: string }>> = { ...liveServerToolsMap.value }
    for (const item of results) {
      nextMap[item.id] = item.tools
    }
    liveServerToolsMap.value = nextMap
    ElMessage.success('工具列表已刷新')
  } catch (e) {
    ElMessage.warning('刷新工具列表失败，请检查 MCP Server 状态')
  }
}

const openToolPolicyDialog = async () => {
  showToolPolicyDialog.value = true
  await refreshSelectedServerTools()
}

const ensurePolicyEntry = (serverID: string) => {
  if (!bindingToolPolicies.value[serverID]) {
    bindingToolPolicies.value[serverID] = { render_tools: [], llm_tools: [] }
  }
  return bindingToolPolicies.value[serverID]
}

const isToolPolicyChecked = (serverID: string, toolName: string, usage: 'render' | 'llm') => {
  const policy = bindingToolPolicies.value[serverID]
  if (!policy) return false
  const list = usage === 'render' ? policy.render_tools : policy.llm_tools
  return list.includes(toolName)
}

const toggleToolPolicy = (serverID: string, toolName: string, usage: 'render' | 'llm', checked: boolean) => {
  const policy = ensurePolicyEntry(serverID)
  const list = usage === 'render' ? policy.render_tools : policy.llm_tools
  const idx = list.indexOf(toolName)
  if (checked && idx < 0) list.push(toolName)
  if (!checked && idx >= 0) list.splice(idx, 1)
}

// 数据
const loading = ref(true)
const saving = ref(false)
const publishing = ref(false)
const agent = ref<Agent | null>(null)
const llmConfigs = ref<LLMConfig[]>([])
const mcpServers = ref<MCPServer[]>([])
const boundMCPServersDetailed = ref<MCPServer[]>([])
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
const promptParams = ref<PromptParamConfig[]>([]) // 提示词参数

// 配置对话框状态
const showAgentDialog = ref(false)
const showToolDialog = ref(false)
const showCapabilityDialog = ref(false)
const showToolPolicyDialog = ref(false)
const bindingToolPolicies = ref<Record<string, { render_tools: string[]; llm_tools: string[] }>>({})
const liveServerToolsMap = ref<Record<string, Array<{ name: string; description?: string }>>>({})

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
  system_prompt: '',
  enable_thinking: null as boolean | null,  // null=模型默认, true=开启, false=关闭
  use_vision: true,                         // 是否使用视觉能力（需模型支持），影响是否允许上传图片
  push_notifications: false,                // 是否启用 A2A Push Notification
  auto_start_on_boot: false,                // 是否在 API 重启时自动上线（仅普通 Agent）
})
const systemPromptInputRef = ref()
const showPromptAtMenu = ref(false)
const atTriggerIndex = ref(-1)
const paramCreateDialogVisible = ref(false)
const paramCreateForm = reactive({
  source: 'user',
  mcp_server_id: '',
  path: 'message',
  default: '',
  tool_name: '',
})
const paramCreateToolOptions = ref<string[]>([])

const paramCreatePathOptions = computed(() => {
  const source = paramCreateForm.source
  const fromConfigured = promptParams.value
    .filter((p) => p.source === source && p.path)
    .map((p) => p.path.trim())

  const baseMap: Record<string, string[]> = {
    user: ['message', 'input', 'query', 'task'],
    session: ['id', 'messages', 'messages.last_user', 'metadata.callback_url'],
    agent: ['id', 'name', 'description'],
    mcp: ['server_id/tool_name'],
  }

  const all = [...(baseMap[source] || []), ...fromConfigured]
  return Array.from(new Set(all)).filter(Boolean)
})
const paramCreatePathPlaceholder = computed(() => {
  if (paramCreateForm.source === 'mcp') return '将自动使用 server_id/tool_name'
  if (paramCreateForm.source === 'user') return '例如 message / query / task'
  if (paramCreateForm.source === 'session') return '例如 id / metadata.callback_url'
  return '例如 id / name / description'
})

const buildMcpPath = (serverId: string, toolName: string) => {
  const sid = String(serverId || '').trim()
  const tn = String(toolName || '').trim()
  if (!sid || !tn) return ''
  return `${sid}/${tn}`
}
const paramCreateResolvedPath = computed(() => {
  if (paramCreateForm.source === 'mcp') return buildMcpPath(paramCreateForm.mcp_server_id, paramCreateForm.tool_name)
  return String(paramCreateForm.path || '').trim()
})

const loadMcpToolOptionsForParamCreate = async () => {
  const serverId = String(paramCreateForm.mcp_server_id || '').trim()
  if (!serverId) {
    paramCreateToolOptions.value = []
    return
  }
  const live = await http.get<LiveToolsResponse>(`/mcp/servers/${serverId}/tools/live`)
    .then((res) => res.tools || [])
    .catch(() => [] as Array<{ name: string; description?: string }>)
  liveServerToolsMap.value = {
    ...liveServerToolsMap.value,
    [serverId]: live,
  }
  const renderConfigured = (bindingToolPolicies.value[serverId]?.render_tools || [])
    .map((n) => String(n || '').trim())
    .filter(Boolean)
  if (renderConfigured.length > 0) {
    paramCreateToolOptions.value = Array.from(new Set(renderConfigured)).sort()
    return
  }
  paramCreateToolOptions.value = Array.from(
    new Set(live.map((t) => String(t?.name || '').trim()).filter(Boolean))
  ).sort()
}

const buildPromptParamKey = (source: string, path: string) => `${source.trim()}:${path.trim()}`
const promptTokenRegex = /\{\{\s*([a-zA-Z_][\w-]*)\s*:\s*([a-zA-Z0-9_./-]+)(?:\|default=([^}]+))?\s*\}\}/g

const getSystemPromptTextarea = (): HTMLTextAreaElement | null => {
  const inputComp = systemPromptInputRef.value as any
  return inputComp?.textarea || inputComp?.$el?.querySelector?.('textarea') || null
}

const normalizePromptParam = (param: PromptParamConfig): PromptParamConfig => {
  const source = (param.source || '').trim()
  const path = (param.path || '').trim()
  let mcpServerID = (param.mcp_server_id || '').trim()
  let toolName = (param.tool_name || '').trim()
  if (source === 'mcp' && path.includes('/')) {
    const firstSlash = path.indexOf('/')
    const sid = path.slice(0, firstSlash).trim()
    const tname = path.slice(firstSlash + 1).trim()
    if (!mcpServerID && sid) mcpServerID = sid
    if (!toolName && tname) toolName = tname
  }
  return {
    ...param,
    source,
    path,
    mcp_server_id: mcpServerID,
    tool_name: toolName,
    key: buildPromptParamKey(source, path),
  }
}

const syncPromptParamsFromSystemPrompt = () => {
  const text = config.system_prompt || ''
  const parsed: PromptParamConfig[] = []
  const seen = new Set<string>()

  let match: RegExpExecArray | null
  const regex = new RegExp(promptTokenRegex)
  while ((match = regex.exec(text)) !== null) {
    const source = (match[1] || '').trim()
    const path = (match[2] || '').trim()
    const defaultValue = (match[3] || '').trim()
    const key = buildPromptParamKey(source, path)
    if (!source || !path || seen.has(key)) continue
    seen.add(key)
    parsed.push({
      key,
      source,
      path,
      required: !defaultValue,
      default: defaultValue || '',
      value: '',
      tool_name: '',
      ask_label: '',
      description: '',
    })
  }

  if (parsed.length === 0) {
    promptParams.value = []
    return
  }

  // 保留已有人工配置字段（按 key 合并）
  const oldMap = new Map(promptParams.value.map((p) => [p.key, p]))
  promptParams.value = parsed.map((p) => {
    const old = oldMap.get(p.key)
    return old ? normalizePromptParam({ ...p, ...old }) : normalizePromptParam(p)
  })
}

watch(
  () => config.system_prompt,
  () => {
    syncPromptParamsFromSystemPrompt()
  }
)
watch(
  () => paramCreateForm.source,
  (source) => {
    if (source !== 'mcp') {
      paramCreateForm.mcp_server_id = ''
      paramCreateForm.tool_name = ''
      paramCreateToolOptions.value = []
      return
    }
    if (!paramCreateForm.mcp_server_id && selectedServersDetailed.value.length > 0) {
      paramCreateForm.mcp_server_id = selectedServersDetailed.value[0].id
    }
    if (paramCreateForm.mcp_server_id) {
      void loadMcpToolOptionsForParamCreate()
    }
  }
)
watch(
  () => paramCreateForm.mcp_server_id,
  () => {
    paramCreateForm.tool_name = ''
    if (paramCreateForm.source === 'mcp' && paramCreateForm.mcp_server_id) {
      void loadMcpToolOptionsForParamCreate()
    } else {
      paramCreateToolOptions.value = []
    }
  }
)

const buildTokenString = (source: string, path: string, defaultValue = '') => {
  const s = (source || '').trim()
  const p = (path || '').trim()
  const d = (defaultValue || '').trim()
  if (!s || !p) return ''
  return d ? `{{${s}:${p}|default=${d}}}` : `{{${s}:${p}}}`
}

const paramCreateValidationError = computed(() => {
  const source = (paramCreateForm.source || '').trim()
  const path = paramCreateResolvedPath.value
  if (!source) return '请选择参数来源'
  if (source === 'mcp' && !(paramCreateForm.mcp_server_id || '').trim()) return '请先选择 MCP Server'
  if (source === 'mcp' && !(paramCreateForm.tool_name || '').trim()) return 'MCP 参数请绑定工具名'
  if (!path) return '请填写参数路径'
  return ''
})
const canConfirmCreateParam = computed(() => !paramCreateValidationError.value)
const paramCreateTokenPreview = computed(() => {
  const token = buildTokenString(paramCreateForm.source, paramCreateResolvedPath.value, paramCreateForm.default)
  return token || '{{source:path}}'
})

const upsertPromptParamFromToken = (source: string, path: string, defaultValue = '') => {
  const normalized = normalizePromptParam({
    key: '',
    source,
    path,
    required: !defaultValue.trim(),
    default: defaultValue.trim(),
    value: '',
    mcp_server_id: '',
    tool_name: '',
    ask_label: '',
    description: '',
  })
  const idx = promptParams.value.findIndex((p) => normalizePromptParam(p).key === normalized.key)
  if (idx >= 0) {
    const current = normalizePromptParam(promptParams.value[idx])
    promptParams.value[idx] = {
      ...current,
      default: current.default || normalized.default,
      required: current.required && !normalized.default,
    }
  } else {
    promptParams.value.push(normalized)
  }
}

const insertTokenToPrompt = async (token: string, replaceAtIndex: number) => {
  const current = config.system_prompt || ''
  const textarea = getSystemPromptTextarea()

  if (!textarea) {
    if (replaceAtIndex >= 0 && replaceAtIndex < current.length) {
      config.system_prompt = `${current.slice(0, replaceAtIndex)}${token}${current.slice(replaceAtIndex + 1)}`
    } else {
      config.system_prompt = current ? `${current}\n${token}` : token
    }
  } else {
    const start = replaceAtIndex >= 0 ? replaceAtIndex : (textarea.selectionStart ?? current.length)
    const end = replaceAtIndex >= 0 ? replaceAtIndex + 1 : (textarea.selectionEnd ?? start)
    config.system_prompt = `${current.slice(0, start)}${token}${current.slice(end)}`
    await nextTick()
    const pos = start + token.length
    textarea.focus()
    textarea.setSelectionRange(pos, pos)
  }
}

const handleSystemPromptKeyup = (e: KeyboardEvent) => {
  const textarea = getSystemPromptTextarea()
  if (!textarea) return

  if (e.key === 'Escape') {
    showPromptAtMenu.value = false
    atTriggerIndex.value = -1
    return
  }

  const pos = textarea.selectionStart ?? 0
  const text = config.system_prompt || ''
  const prevChar = pos > 0 ? text[pos - 1] : ''
  if (prevChar === '@') {
    atTriggerIndex.value = pos - 1
    showPromptAtMenu.value = true
  } else if (showPromptAtMenu.value && !text.includes('@')) {
    showPromptAtMenu.value = false
    atTriggerIndex.value = -1
  }
}

const handleChatEnter = (event: Event) => {
  if (!(event instanceof KeyboardEvent) || event.shiftKey) return
  event.preventDefault()
  sendMessage()
}

const handleSystemPromptKeydown = (e: Event) => {
  if (!(e instanceof KeyboardEvent) || e.key !== 'Backspace') return

  const textarea = getSystemPromptTextarea()
  if (!textarea) return

  const start = textarea.selectionStart ?? 0
  const end = textarea.selectionEnd ?? 0
  if (start !== end || start <= 0) return

  const text = config.system_prompt || ''
  const regex = new RegExp(promptTokenRegex)
  let match: RegExpExecArray | null
  while ((match = regex.exec(text)) !== null) {
    const token = String(match[0] || '')
    const tokenStart = match.index
    const tokenEnd = tokenStart + token.length
    if (start === tokenEnd || (start > tokenStart && start < tokenEnd)) {
      textarea.setSelectionRange(tokenStart, tokenEnd)
      // 让浏览器执行默认 Backspace（删除选区），以保留原生撤回栈。
      return
    }
  }
}

const openParamCreateDialog = async () => {
  showPromptAtMenu.value = false
  paramCreateForm.source = 'user'
  paramCreateForm.mcp_server_id = ''
  paramCreateForm.path = 'message'
  paramCreateForm.default = ''
  paramCreateForm.tool_name = ''
  paramCreateToolOptions.value = []
  paramCreateDialogVisible.value = true
}

const confirmCreatePromptParam = async () => {
  if (paramCreateValidationError.value) {
    ElMessage.warning(paramCreateValidationError.value)
    return
  }
  const source = paramCreateForm.source.trim()
  const path = paramCreateResolvedPath.value
  const token = buildTokenString(source, path, paramCreateForm.default)
  if (!token) return

  await insertTokenToPrompt(token, atTriggerIndex.value)

  upsertPromptParamFromToken(source, path, paramCreateForm.default)
  if (source === 'mcp' && paramCreateForm.tool_name.trim()) {
    const key = buildPromptParamKey(source, path)
    const idx = promptParams.value.findIndex((p) => normalizePromptParam(p).key === key)
    if (idx >= 0) {
      promptParams.value[idx] = {
        ...promptParams.value[idx],
        mcp_server_id: paramCreateForm.mcp_server_id.trim(),
        tool_name: paramCreateForm.tool_name.trim(),
      }
    }
  }
  atTriggerIndex.value = -1

  paramCreateDialogVisible.value = false
  ElMessage.success('参数已插入到提示词')
}

const getParamDisplayName = (param: PromptParamConfig) =>
  param.ask_label?.trim() || `${param.source}:${param.path}`

const renderPromptWithParams = (template: string, params: PromptParamConfig[]) => {
  const regex = new RegExp(promptTokenRegex)
  const paramMap = new Map(
    params.map((p) => {
      const normalized = normalizePromptParam(p)
      return [normalized.key, normalized]
    })
  )
  const unresolved = new Set<string>()

  const renderedPrompt = template.replace(regex, (full, sourceRaw, pathRaw, defaultRaw) => {
    const source = String(sourceRaw || '').trim()
    const path = String(pathRaw || '').trim()
    const inlineDefault = String(defaultRaw || '').trim()
    const key = buildPromptParamKey(source, path)
    const param = paramMap.get(key)

    const configuredValue = (param?.value || '').trim()
    const configuredDefault = (param?.default || '').trim()
    const finalDefault = inlineDefault || configuredDefault

    if (configuredValue) return configuredValue
    if (finalDefault) return finalDefault

    const required = param ? param.required : true
    if (required) {
      unresolved.add(param ? getParamDisplayName(param) : key)
    }
    return full
  })

  return {
    renderedPrompt,
    unresolved: Array.from(unresolved),
  }
}

const renderResult = computed(() => renderPromptWithParams(config.system_prompt || '', promptParams.value))

const normalizeToolName = (name: string) => (name || '').trim().toLowerCase()
const normalizeServerID = (id: string) => (id || '').trim().toLowerCase()

const matchToolName = (configuredToolName: string, actualToolName: string) => {
  const expected = normalizeToolName(configuredToolName)
  const actual = normalizeToolName(actualToolName)
  if (!expected) return true
  if (!actual) return false
  return actual === expected || actual.endsWith(`/${expected}`) || actual.includes(expected)
}
const matchServerID = (configuredServerID: string, actualServerID: string) => {
  const expected = normalizeServerID(configuredServerID)
  if (!expected) return true
  const actual = normalizeServerID(actualServerID)
  if (!actual) return false
  return actual === expected
}

const autoFillMcpParamsFromToolResults = (silent = false) => {
  // 收集最近工具结果（从新到旧）
  const toolResults: Array<{ toolName: string; mcpServerId: string; result: string }> = []
  for (let i = messages.value.length - 1; i >= 0; i--) {
    const msg = messages.value[i]
    if (!msg.blocks) continue
    for (let j = msg.blocks.length - 1; j >= 0; j--) {
      const b = msg.blocks[j]
      if (b.type === 'tool' && (b as ToolBlock).status === 'done' && (b as ToolBlock).result) {
        toolResults.push({
          toolName: (b as ToolBlock).toolName || '',
          mcpServerId: (b as ToolBlock).mcpServerId || '',
          result: (b as ToolBlock).result || '',
        })
      }
    }
  }

  if (toolResults.length === 0) {
    if (!silent) ElMessage.info('暂无可用于回填的工具结果')
    return
  }

  let filled = 0
  promptParams.value = promptParams.value.map((param) => {
    const normalized = normalizePromptParam(param)
    if (normalized.source !== 'mcp') return normalized
    if ((normalized.value || '').trim()) return normalized

    for (const tr of toolResults) {
      if (!matchServerID(normalized.mcp_server_id || '', tr.mcpServerId || '')) continue
      if (!matchToolName(normalized.tool_name || '', tr.toolName || '')) continue
      const raw = String(tr.result || '').trim()
      if (!raw) continue
      filled++
      return {
        ...normalized,
        // MCP 参数统一注入原始结果，不在前端做结构化解析。
        value: raw,
      }
    }
    return normalized
  })

  if (filled > 0) {
    if (!silent) ElMessage.success(`已自动回填 ${filled} 个 mcp 参数`)
  } else {
    if (!silent) ElMessage.info('未在最近工具结果中匹配到可回填值')
  }
}

const getUserParamValueFromInput = (path: string, input: string): string => {
  const normalizedPath = (path || '').trim().toLowerCase()
  const text = (input || '').trim()
  if (!text) return ''

  // 通用字段：直接使用整句自然语言
  if (['message', 'input', 'query', 'task', 'text', 'raw'].includes(normalizedPath)) {
    return text
  }

  // 尝试从自然语言中提取结构化片段：key: value 或 key=value
  const escapedPath = normalizedPath.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const pattern = new RegExp(`${escapedPath}\\s*[:=]\\s*([^,，;；\\n]+)`, 'i')
  const match = text.match(pattern)
  if (match && match[1]) {
    return match[1].trim()
  }
  return ''
}

const autoFillUserParamsFromInput = (input: string, silent = false) => {
  const text = (input || '').trim()
  if (!text) return

  let filled = 0
  promptParams.value = promptParams.value.map((param) => {
    const normalized = normalizePromptParam(param)
    if (normalized.source !== 'user') return normalized
    if ((normalized.value || '').trim()) return normalized

    const extracted = getUserParamValueFromInput(normalized.path, text)
    if (!extracted) return normalized

    filled++
    return {
      ...normalized,
      value: extracted,
    }
  })

  if (!silent && filled > 0) {
    ElMessage.success(`已从用户输入自动填充 ${filled} 个 user 参数`)
  }
}

// 获取当前选中的 LLM 配置
const selectedLLMConfig = computed(() => {
  return llmConfigs.value.find(c => c.id === config.llm_config_id)
})

// 检测当前选中模型的深度思考能力
const thinkingCapability = computed(() => {
  const llm = selectedLLMConfig.value
  if (!llm) return { mode: ThinkingMode.NotSupported, label: '不支持' }
  return detectThinking(llm.provider, llm.model)
})

// 深度思考开关的显示值（双向绑定用）
// - Always 模式：始终 true，不可修改
// - Hybrid 模式：由 config.enable_thinking 控制，默认 true
// - NotSupported：不显示开关
const thinkingEnabled = computed({
  get() {
    if (thinkingCapability.value.mode === ThinkingMode.Always) return true
    if (thinkingCapability.value.mode === ThinkingMode.Hybrid) {
      return config.enable_thinking !== false // null 或 true 都视为开启
    }
    return false
  },
  set(val: boolean) {
    if (thinkingCapability.value.mode === ThinkingMode.Hybrid) {
      config.enable_thinking = val
    }
    // Always 模式忽略设置
  }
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
// 工具调用时使用非流式：true=传 stream_llm:false，避免 arguments 流式过慢；默认 true
const streamLlmForTools = ref(true)
const chatScrollRef = ref()
const rawDataDialogVisible = ref(false)
const rawDataActiveTab = ref<'messages' | 'history'>('messages')
const rawDataFormatted = computed(() => {
  if (messages.value.length === 0) return '[]'
  if (rawDataActiveTab.value === 'history') {
    const history = buildHistoryForApi(messages.value, inputMessage.value)
    return JSON.stringify(history, null, 2)
  }
  return JSON.stringify(messages.value, null, 2)
})
const copyRawData = async () => {
  try {
    await navigator.clipboard.writeText(rawDataFormatted.value)
    ElMessage.success('已复制到剪贴板')
  } catch {
    ElMessage.error('复制失败')
  }
}
const chatSessionId = ref('')

// 视觉能力：根据所选 LLM 是否支持 vision
const visionSupported = ref(false)
const chatAttachments = ref<Array<{ data: string; mime_type: string }>>([])

watch(
  () => config.llm_config_id,
  async (id) => {
    if (!id) {
      visionSupported.value = false
      config.use_vision = false
      chatAttachments.value = []
      return
    }
    try {
      const res = await agentApi.getModelCapabilities(id)
      const detailed = (res as any).detailed_capabilities || []
      visionSupported.value = detailed.some((c: any) => c?.id === 'vision')
      if (!visionSupported.value) {
        config.use_vision = false
        chatAttachments.value = []
      }
    } catch {
      visionSupported.value = false
      config.use_vision = false
      chatAttachments.value = []
    }
  },
  { immediate: true }
)

// 选择聊天图片/视频（转 base64），支持多选
const handleChatMediaSelect = (uploadFile: any) => {
  const file = uploadFile?.raw
  if (!file || chatAttachments.value.length >= 8) return
  const reader = new FileReader()
  reader.onload = () => {
    const data = (reader.result as string).split(',')[1]
    if (data) {
      const mime = file.type || (file.name?.match(/\.(mp4|webm|mov)$/i) ? 'video/mp4' : 'image/png')
      chatAttachments.value.push({ data, mime_type: mime })
    }
  }
  reader.readAsDataURL(file)
}

// 通过后端 API 创建会话，获取 SessionID
const ensureSession = async () => {
  if (chatSessionId.value) return
  try {
    const session = await monitoringApi.createSession({ agent_id: route.params.id as string })
    chatSessionId.value = session.id
  } catch (e) {
    console.error('Failed to create session:', e)
    // 降级：本地生成（避免阻塞对话）
    chatSessionId.value = crypto?.randomUUID?.() || `session-${Date.now()}-${Math.random().toString(16).slice(2)}`
  }
}

// 保存当前对话消息到后端（静默执行，不阻塞 UI）
const saveMessages = () => {
  if (!chatSessionId.value || messages.value.length === 0) return
  // 清理临时 UI 状态后保存
  const cleanMessages = messages.value.map(msg => ({
    role: msg.role,
    content: msg.content,
    blocks: msg.blocks?.map(b => {
      if (b.type === 'thinking') return { ...b, streaming: false }
      if (b.type === 'content') return { ...b, streaming: false }
      return b
    }),
    time: msg.time,
  }))
  monitoringApi.saveSessionMessages(chatSessionId.value, cleanMessages).catch(e => {
    console.error('Failed to save session messages:', e)
  })
}

// 还原会话：从后端加载消息并恢复到对话窗口
const restoreSession = async (sessionId: string) => {
  try {
    const savedMessages = await monitoringApi.getSessionMessages(sessionId)
    if (!savedMessages || !Array.isArray(savedMessages) || savedMessages.length === 0) {
      ElMessage.info('该会话无消息记录')
      return
    }
    // 恢复 SessionID 和消息
    chatSessionId.value = sessionId
    messages.value = savedMessages.map((msg: any) => ({
      role: msg.role,
      content: msg.content,
      blocks: msg.blocks?.map((b: any) => ({
        ...b,
        streaming: false,
        expanded: b.type === 'thinking' ? false : (b.expanded ?? false),
      })),
      streaming: false,
      time: msg.time,
    }))
    nextTick(() => scrollToBottom())
    ElMessage.success('会话已还原')
  } catch (e) {
    console.error('Failed to restore session:', e)
    ElMessage.error('还原会话失败')
  }
}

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
    const [agentData, llmData, allAgents, allMCPServers, boundMCPServers, bindings] = await Promise.all([
      agentApi.get(agentId),
      llmApi.list(),
      agentApi.list(),
      http.get<MCPServer[]>('/mcp/servers'),
      http.get<MCPServer[]>(`/mcp/agents/${agentId}/servers`).catch(() => [] as MCPServer[]),
      http.get<MCPBinding[]>(`/mcp/agents/${agentId}/bindings`).catch(() => [] as MCPBinding[])
    ])
    
    agent.value = agentData
    llmConfigs.value = llmData
    
    // 过滤掉当前 Agent，得到其他可用 Agent
    availableAgents.value = allAgents.filter((a: Agent) => a.id !== agentId)
    
    // 加载所有 MCP Server（真实数据）
    mcpServers.value = allMCPServers || []
    boundMCPServersDetailed.value = boundMCPServers || []
    liveServerToolsMap.value = {}
    
    // 已绑定的 MCP Server ID 列表
    selectedTools.value = (boundMCPServers || []).map((s: MCPServer) => s.id)
    const policyMap: Record<string, { render_tools: string[]; llm_tools: string[] }> = {}
    for (const b of bindings || []) {
      const cfg = b?.config || {}
      const tp = cfg?.tool_policies || {}
      policyMap[b.mcp_server_id] = {
        render_tools: Array.isArray(tp.render_tools) ? tp.render_tools.map((x: any) => String(x)) : [],
        llm_tools: Array.isArray(tp.llm_tools) ? tp.llm_tools.map((x: any) => String(x)) : [],
      }
    }
    bindingToolPolicies.value = policyMap
    
    // 填充配置
    if (agentData.config) {
      config.llm_config_id = agentData.config.llm_config_id || ''
      config.system_prompt = agentData.config.system_prompt || ''
      config.enable_thinking = agentData.config.enable_thinking ?? null
      config.use_vision = agentData.config.use_vision !== false
      config.push_notifications = agentData.config.push_notifications === true
      config.auto_start_on_boot = agentData.config.auto_start_on_boot === true
      capabilities.value = agentData.config.capabilities || []
      callableAgents.value = agentData.config.callable_agents || []
      promptParams.value = (agentData.config.prompt_params || []).map((p: PromptParamConfig) => normalizePromptParam(p))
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
    // 构建配置对象，仅当模型支持思考时才保存 enable_thinking
    // callable_agents 需显式包含 block/poll，避免后端解析时 poll 缺失导致默认轮询
    const callableAgentsToSave = callableAgents.value.map((a) => {
      const item: Record<string, any> = { id: a.id, name: a.name, description: a.description || '' }
      item.block = a.block !== false
      if (a.block === false) item.poll = a.poll !== false
      return item
    })
    const saveConfig: Record<string, any> = {
      llm_config_id: config.llm_config_id,
      system_prompt: config.system_prompt,
      capabilities: capabilities.value,
      callable_agents: callableAgentsToSave,
      prompt_params: promptParams.value.map(normalizePromptParam),
    }
    if (thinkingCapability.value.mode !== ThinkingMode.NotSupported) {
      saveConfig.enable_thinking = config.enable_thinking
    }
    saveConfig.use_vision = config.use_vision
    saveConfig.push_notifications = config.push_notifications
    if (!agent.value?.is_system) {
      saveConfig.auto_start_on_boot = config.auto_start_on_boot === true
    }
    await agentApi.update(agentId, {
      name: agent.value?.name,
      description: agent.value?.description,
      config: saveConfig,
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

    // 需要删除的绑定
    const toRemove = [...currentIds].filter(id => !selectedIds.has(id))

    // 并行执行绑定和解绑
    const promises: Promise<any>[] = []
    for (const mcpServerId of selectedTools.value) {
      const policy = bindingToolPolicies.value[mcpServerId] || { render_tools: [], llm_tools: [] }
      promises.push(
        http.post('/mcp/bindings', {
          agent_id: agentId,
          mcp_server_id: mcpServerId,
          enabled: true,
          config: {
            tool_policies: {
              render_tools: policy.render_tools,
              llm_tools: policy.llm_tools,
            },
          },
        })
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
    if (agent.value && updatedAgent?.status) {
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
    if (agent.value && updatedAgent?.status) {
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
    delete bindingToolPolicies.value[toolId]
  } else {
    selectedTools.value.push(toolId)
    if (!bindingToolPolicies.value[toolId]) {
      bindingToolPolicies.value[toolId] = { render_tools: [], llm_tools: [] }
    }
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
      description: ag.description || '',
      block: true
    })
  }
}

type CallableMode = 'block' | 'poll' | 'fire'
const getCallableAgentMode = (agentId: string): CallableMode => {
  const a = callableAgents.value.find(x => x.id === agentId)
  if (!a || a.block !== false) return 'block'
  return a.poll !== false ? 'poll' : 'fire'
}

const setCallableAgentMode = (agentId: string, mode: string) => {
  if (mode !== 'block' && mode !== 'poll' && mode !== 'fire') return
  const a = callableAgents.value.find(x => x.id === agentId)
  if (!a) return
  if (mode === 'block') {
    a.block = true
    delete a.poll
  } else {
    a.block = false
    a.poll = mode === 'poll'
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
// 当前正在流式的 assistant 消息（用于 stop 时同步收尾，确保 history 含中止内容以便下次继续）
let currentStreamingAssistantMsg: ChatMessage | null = null

/** 结束 assistant 流式状态：结束 blocks、未完成 tool 标为已停止，符合主流「终止后保留部分内容继续对话」的逻辑 */
const finishStreamingAssistant = (msg: ChatMessage) => {
  for (const block of msg.blocks || []) {
    if (block.type === 'thinking') {
      ;(block as ThinkingBlock).streaming = false
      ;(block as ThinkingBlock).expanded = false
      if (!(block as ThinkingBlock).endTime) (block as ThinkingBlock).endTime = Date.now()
    } else if (block.type === 'content') {
      ;(block as ContentBlock).streaming = false
    } else if (block.type === 'tool' && (block as ToolBlock).status === 'calling') {
      const tb = block as ToolBlock
      tb.status = 'done'
      if (!tb.result && !tb.error) tb.result = '(已停止)'
    }
  }
  msg.streaming = false
}

// 发送消息（测试对话 — SSE 流式）
const sendMessage = async () => {
  const content = inputMessage.value.trim()
  const hasAttachments = config.use_vision && chatAttachments.value.length > 0
  if ((!content && !hasAttachments) || chatLoading.value) return

  // 若存在未结束的流，先同步收尾再终止，确保 history 含已生成内容
  if (currentStreamController) {
    if (currentStreamingAssistantMsg) {
      finishStreamingAssistant(currentStreamingAssistantMsg)
      currentStreamingAssistantMsg = null
    }
    currentStreamController.abort()
    currentStreamController = null
    stopThinkingTimer()
    chatLoading.value = false
    messages.value = [...messages.value]
    await nextTick()
  }

  if (!config.llm_config_id) {
    ElMessage.warning('请先选择 LLM 配置')
    return
  }

  // 确保会话已创建（首次发消息时调用后端接口）
  await ensureSession()

  // 添加用户消息（含附件时补充说明）
  const attachCount = chatAttachments.value.length
  const imgCount = chatAttachments.value.filter((a) => a.mime_type?.startsWith('image/')).length
  const vidCount = attachCount - imgCount
  const attachLabel =
    imgCount > 0 && vidCount > 0
      ? `${imgCount} 张图片 ${vidCount} 个视频`
      : imgCount > 0
        ? `${imgCount} 张图片`
        : `${vidCount} 个视频`
  let displayContent = content || `(${attachLabel})`
  if (hasAttachments && content) {
    displayContent = `${content} [${attachLabel}]`
  } else if (hasAttachments) {
    displayContent = `[${attachLabel}]${content ? ' ' + content : ''}`
  }
  messages.value.push({
    role: 'user',
    content: displayContent,
    time: new Date().toLocaleTimeString()
  })
  inputMessage.value = ''
  const attachmentsToSend = [...chatAttachments.value]
  chatAttachments.value = []

  await nextTick()
  scrollToBottom()

  // 创建一条 assistant 消息，后续实时更新
  const assistantMsg: ChatMessage = {
    role: 'assistant',
    content: '',
    blocks: [],
    streaming: true,
    time: new Date().toLocaleTimeString()
  }
  messages.value.push(assistantMsg)
  currentStreamingAssistantMsg = assistantMsg
  chatLoading.value = true

  // 构建多轮对话历史：包含 tool_calls 与 tool 结果（符合 OpenAI 规范）
  const history = buildHistoryForApi(messages.value, content)

  // 构造测试参数，包含深度思考开关
  autoFillUserParamsFromInput(content, true)
  autoFillMcpParamsFromToolResults(true)
  const render = renderPromptWithParams(config.system_prompt, promptParams.value)
  if (render.unresolved.length > 0) {
    ElMessage.info(`检测到未补齐参数：${render.unresolved.join('、')}，将由模型继续追问或调用工具补全`)
  }

  const testPayload: Parameters<typeof agentApi.testStream>[1] = {
    message: content || '',
    llm_config_id: config.llm_config_id,
    session_id: chatSessionId.value,
    system_prompt: render.renderedPrompt,
    history: history.length > 0 ? history : undefined,
    callable_agents: callableAgents.value,
    prompt_params: promptParams.value.map(normalizePromptParam),
  }
  // 仅当模型支持思考时，传入 enable_thinking
  if (thinkingCapability.value.mode !== ThinkingMode.NotSupported) {
    testPayload.enable_thinking = thinkingEnabled.value
  }
  // streamLlmForTools=true 表示用户勾选「使用非流式」，则传 stream_llm: false
  if (streamLlmForTools.value) {
    testPayload.stream_llm = false
  }
  // 视觉：根据配置控制 fetch_media 与提示词；附件仅在有内容时传入
  if (visionSupported.value) {
    testPayload.use_vision = config.use_vision
    if (config.use_vision && attachmentsToSend.length > 0) {
      testPayload.attachments = attachmentsToSend
    }
  }

  // 启动思考计时器
  startThinkingTimer()

  currentStreamController = agentApi.testStream(
    agentId,
    testPayload,
    // onEvent: 每收到一个 SSE 事件 — 构建有序 blocks
    (event) => {
      const blocks = assistantMsg.blocks!

      // ===== thinking: 思考 token（实时流式，逐 token 追加） =====
      if (event.type === 'thinking') {
        const thinkingContent = event.data.content || ''
        if (!thinkingContent) return // 空思考跳过

        const lastBlock = blocks[blocks.length - 1]
        if (lastBlock && lastBlock.type === 'thinking' && (lastBlock as ThinkingBlock).streaming) {
          // 追加到当前思考块
          ;(lastBlock as ThinkingBlock).content += thinkingContent
        } else {
          // 创建新的思考块
          blocks.push({
            type: 'thinking',
            content: thinkingContent,
            streaming: true,
            expanded: true,
            startTime: Date.now(),
          } as ThinkingBlock)
        }
      }
      // ===== token: 内容 token（打字机效果） =====
      else if (event.type === 'token') {
        const tokenContent = event.data.content || ''
        // 结束当前思考块（如果有）
        endStreamingThinkingBlock(blocks)

        const lastBlock = blocks[blocks.length - 1]
        if (lastBlock && lastBlock.type === 'content' && (lastBlock as ContentBlock).streaming) {
          ;(lastBlock as ContentBlock).content += tokenContent
        } else {
          blocks.push({
            type: 'content',
            content: tokenContent,
            streaming: true,
          } as ContentBlock)
        }
        assistantMsg.content += tokenContent // 累积完整内容用于历史
      }
      // ===== thinking_done: 思考结束（在工具调用前单独发送） =====
      else if (event.type === 'thinking_done') {
        endStreamingThinkingBlock(blocks)
      }
      // ===== tool_call: 工具调用开始（来自 LLM 流 OnToolCallStart 或执行器） =====
      else if (event.type === 'tool_call') {
        endStreamingThinkingBlock(blocks)
        endStreamingContentBlock(blocks)

        // 清理内容中的 tool_code/JSON 指令残留
        const lastContentBlock = blocks.filter(b => b.type === 'content').pop() as ContentBlock | undefined
        if (lastContentBlock) {
          const lower = lastContentBlock.content.toLowerCase()
          if (lower.includes('tool_code') || lower.includes('call_agent') || lower.includes('"action"')) {
            lastContentBlock.content = ''
            assistantMsg.content = ''
          }
        }

        const toolId = event.data.tool_id
        const toolName = event.data.tool_name || ''
        let existing = toolId ? blocks.find((b): b is ToolBlock => b.type === 'tool' && (b as ToolBlock).toolId === toolId) : null
        if (!existing && (toolId || toolName)) {
          // OnToolCallStart 可能用空 tool_id 创建，用最后处于 calling 且缺 tool_id 或缺 arguments 的块兜底
          const pending = [...blocks].reverse().find((b): b is ToolBlock =>
            b.type === 'tool' && (b as ToolBlock).status === 'calling' &&
            (!(b as ToolBlock).toolId || (b as ToolBlock).toolId === toolId) &&
            (!toolName || (b as ToolBlock).toolName === toolName || !(b as ToolBlock).toolName)
          ) as ToolBlock | undefined
          if (pending) existing = pending
        }
        if (existing) {
          if (toolId) existing.toolId = toolId
          if (toolName) existing.toolName = toolName
          if (event.data.content != null) existing.toolCallContent = event.data.content
          if (event.data.arguments !== undefined) existing.arguments = event.data.arguments
          if (event.data.mcp_server_id != null || event.data.server_id != null) existing.mcpServerId = event.data.mcp_server_id || event.data.server_id || ''
          if (event.data.agent_id != null) existing.agentId = event.data.agent_id
        } else {
          blocks.push({
            type: 'tool',
            toolName,
            toolCallContent: event.data.content || '',
            mcpServerId: event.data.mcp_server_id || event.data.server_id || '',
            toolId,
            arguments: event.data.arguments,
            agentId: event.data.agent_id,
            status: 'calling',
            expanded: false,
            traceId: event.data.trace_id,
            spanId: event.data.span_id,
            parentSpanId: event.data.parent_span_id,
          } as ToolBlock)
        }
      }
      // ===== plan_progress: create_plan 步骤进度，更新展示避免长时间只显示「执行中」 =====
      else if (event.type === 'plan_progress') {
        const toolId = event.data.tool_id
        const content = event.data.content || ''
        const meta = event.data.metadata || {}
        const step = meta.step
        const total = meta.total
        const progressText = content || (typeof step === 'number' && typeof total === 'number' ? `步骤 ${step}/${total} 执行中` : '执行计划中')
        for (let i = blocks.length - 1; i >= 0; i--) {
          const b = blocks[i]
          if (b.type !== 'tool' || (b as ToolBlock).status !== 'calling') continue
          const tb = b as ToolBlock
          if (tb.toolName === 'create_plan' && (toolId ? tb.toolId === toolId : true)) {
            tb.toolCallContent = progressText
            break
          }
        }
      }
      // ===== tool_result: 工具调用完成（优先按 tool_id 精确匹配，避免 create_plan 等一直显示执行中） =====
      else if (event.type === 'tool_result') {
        const toolId = event.data.tool_id
        const toolName = event.data.tool_name
        for (let i = blocks.length - 1; i >= 0; i--) {
          const b = blocks[i]
          if (b.type !== 'tool' || (b as ToolBlock).status !== 'calling') continue
          const tb = b as ToolBlock
          const match = (toolId && tb.toolId === toolId) || (toolName && tb.toolName === toolName) || (!toolId && !toolName)
          if (match) {
            tb.status = 'done'
            tb.result = event.data.content
            tb.durationMs = event.data.duration_ms
            tb.expanded = true // 完成后保持展开以显示结果
            break
          }
        }
      }
      // ===== tool_error: 工具调用失败（同样按 tool_id 精确匹配） =====
      else if (event.type === 'tool_error') {
        const toolId = event.data.tool_id
        const toolName = event.data.tool_name
        for (let i = blocks.length - 1; i >= 0; i--) {
          const b = blocks[i]
          if (b.type !== 'tool' || (b as ToolBlock).status !== 'calling') continue
          const tb = b as ToolBlock
          const match = (toolId && tb.toolId === toolId) || (toolName && tb.toolName === toolName) || (!toolId && !toolName)
          if (match) {
            tb.status = 'error'
            tb.error = event.data.error
            tb.durationMs = event.data.duration_ms
            tb.expanded = true // 失败后保持展开以显示错误
            break
          }
        }
      }
      // ===== missing_params: 渲染阶段缺参（硬阻断） =====
      else if (event.type === 'missing_params') {
        endStreamingThinkingBlock(blocks)
        endStreamingContentBlock(blocks)
        const text = event.data?.content || event.data?.ask_message || '请先补充必要参数后再继续。'
        assistantMsg.content = text
        blocks.push({
          type: 'content',
          content: text,
          streaming: false,
        } as ContentBlock)
      }
      // ===== intermediate: 中间步骤结果（ReAct 步骤摘要，有 Content+ToolCalls 时） =====
      else if (event.type === 'intermediate') {
        endStreamingThinkingBlock(blocks)
        endStreamingContentBlock(blocks)
        const content = event.data.content || ''
        if (content) {
          assistantMsg.content += (assistantMsg.content ? '\n\n' : '') + content
          blocks.push({
            type: 'intermediate',
            content,
          } as IntermediateBlock)
        }
      }
      // ===== conclusion: 最终结论（plan-execute 合成阶段等） =====
      else if (event.type === 'conclusion') {
        endStreamingThinkingBlock(blocks)
        endStreamingContentBlock(blocks)
        const content = event.data.content || ''
        if (content) {
          assistantMsg.content += (assistantMsg.content ? '\n\n' : '') + content
          blocks.push({
            type: 'content',
            content,
            streaming: false,
          } as ContentBlock)
        }
      }
      // ===== final: 后端最终事件 =====
      else if (event.type === 'final') {
        if (!assistantMsg.content) {
          assistantMsg.content = event.data.message || ''
          blocks.push({
            type: 'content',
            content: event.data.message || '',
            streaming: false,
          } as ContentBlock)
        }
      }

      // 触发响应式更新（智能滚动：用户已滚上去阅读时不强制拉回底部）
      messages.value = [...messages.value]
      nextTick(() => scrollToBottomIfNear())
    },
    // onError
    (error) => {
      stopThinkingTimer()
      if (!assistantMsg.content) {
        assistantMsg.content = `错误: ${error.message}`
        assistantMsg.blocks!.push({
          type: 'content',
          content: `错误: ${error.message}`,
          streaming: false,
        } as ContentBlock)
      }
      assistantMsg.streaming = false
      chatLoading.value = false
      messages.value = [...messages.value]
    },
    // onDone(ctrl) - 仅当 ctrl 仍为当前流时清理，避免旧流 onDone 误清空新流控制器
    (ctrl) => {
      stopThinkingTimer()
      finishStreamingAssistant(assistantMsg)
      chatLoading.value = false
      if (currentStreamController === ctrl) {
        currentStreamController = null
        if (currentStreamingAssistantMsg === assistantMsg) currentStreamingAssistantMsg = null
      }
      messages.value = [...messages.value]
      nextTick(() => scrollToBottomIfNear())

      // 流式结束后自动保存对话到后端
      saveMessages()
    }
  )
}

// 停止当前对话生成（同步收尾 assistant，符合主流「保留部分内容继续对话」逻辑）
const stopConversation = () => {
  if (currentStreamingAssistantMsg) {
    finishStreamingAssistant(currentStreamingAssistantMsg)
    currentStreamingAssistantMsg = null
  }
  if (currentStreamController) {
    currentStreamController.abort()
    currentStreamController = null
  }
  stopThinkingTimer()
  chatLoading.value = false
  messages.value = [...messages.value]
  nextTick(() => scrollToBottomIfNear())
  saveMessages()
}

// 清空对话
const clearMessages = () => {
  stopThinkingTimer()
  if (currentStreamController) {
    currentStreamController.abort()
    currentStreamController = null
  }
  messages.value = []
  chatSessionId.value = '' // 重置，下次发消息时会创建新会话
}

// 滚动到底部（强制）
const scrollToBottom = () => {
  if (chatScrollRef.value) {
    const scrollbar = chatScrollRef.value
    scrollbar.setScrollTop(scrollbar.wrapRef.scrollHeight)
  }
}

// 智能滚动：仅当用户已在底部附近时才滚动，避免打断用户阅读上方内容
const NEAR_BOTTOM_THRESHOLD = 120
const scrollToBottomIfNear = () => {
  if (!chatScrollRef.value) return
  const scrollbar = chatScrollRef.value
  const wrap = scrollbar.wrapRef
  if (!wrap) return
  const { scrollTop, scrollHeight, clientHeight } = wrap
  const nearBottom = scrollTop + clientHeight >= scrollHeight - NEAR_BOTTOM_THRESHOLD
  if (nearBottom) {
    scrollbar.setScrollTop(scrollHeight)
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

// 从 keep-alive 缓存激活时重新加载全部数据并恢复轮询
onActivated(() => {
  loadData()
  startStatusPolling()
})

// keep-alive 缓存时停止轮询
onDeactivated(() => {
  stopStatusPolling()
})

onUnmounted(() => {
  stopStatusPolling()
  stopThinkingTimer()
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

.thinking-label {
  display: flex;
  align-items: center;
}

.thinking-control {
  display: flex;
  flex-direction: column;
}

.thinking-toggle-item {
  margin-bottom: 8px;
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
  gap: 8px;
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

/* ===== 思考块（Claude/DeepSeek 风格） ===== */
.thinking-block {
  margin-bottom: 12px;
  border-left: 2px solid #d4d4d8;
  padding-left: 12px;
  transition: border-color 0.3s;
}

.thinking-block.is-streaming {
  border-left-color: #a78bfa;
}

.thinking-header {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  padding: 6px 0;
  user-select: none;
  font-size: 13px;
  color: #71717a;
  transition: color 0.2s;
}

.thinking-header:hover {
  color: #52525b;
}

.thinking-indicator {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  width: 16px;
  height: 16px;
}

.thinking-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid #e4e4e7;
  border-top-color: #a78bfa;
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.thinking-done-icon {
  width: 16px;
  height: 16px;
  color: #a78bfa;
}

.thinking-label {
  font-weight: 500;
  flex: 1;
}

.thinking-toggle {
  flex-shrink: 0;
  display: flex;
  align-items: center;
}

.thinking-toggle svg {
  width: 12px;
  height: 12px;
  opacity: 0.5;
  transition: transform 0.2s;
}

.thinking-content {
  padding: 8px 0 12px 0;
  font-size: 13px;
  line-height: 1.7;
  color: #71717a;
}

.thinking-content :deep(.markdown-content) {
  color: #71717a;
  font-size: 13px;
}

.thinking-content :deep(.markdown-content strong) {
  color: #52525b;
}

/* 思考块展开/折叠动画 */
.thinking-expand-enter-active,
.thinking-expand-leave-active {
  transition: all 0.25s ease;
  overflow: hidden;
  max-height: 2000px;
}

.thinking-expand-enter-from,
.thinking-expand-leave-to {
  max-height: 0;
  opacity: 0;
}

/* ===== 工具调用块（ChatGPT 风格内联卡片） ===== */
.tool-block {
  margin-bottom: 12px;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
  background: #fafbfc;
  overflow: hidden;
  transition: all 0.2s;
}

.tool-block:hover {
  border-color: #d4d4d8;
}

.tool-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  cursor: pointer;
  user-select: none;
  font-size: 13px;
  color: #52525b;
  transition: background 0.2s;
}

.tool-header:hover {
  background: #f4f4f5;
}

.tool-indicator {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  width: 16px;
  height: 16px;
}

.tool-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid #e4e4e7;
  border-top-color: #3b82f6;
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

.tool-done-icon {
  width: 16px;
  height: 16px;
  color: #22c55e;
}

.tool-error-icon {
  width: 16px;
  height: 16px;
  color: #ef4444;
}

.tool-name {
  font-weight: 500;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-duration {
  margin-left: auto;
  font-size: 11px;
  color: #a1a1aa;
  background: #f4f4f5;
  padding: 2px 8px;
  border-radius: 4px;
  font-family: 'SF Mono', 'Monaco', 'Menlo', monospace;
  flex-shrink: 0;
}

.tool-toggle {
  flex-shrink: 0;
  display: flex;
  align-items: center;
}

.tool-toggle svg {
  width: 12px;
  height: 12px;
  opacity: 0.4;
}

.tool-detail {
  padding: 0 14px 12px 14px;
  border-top: 1px solid #e4e7ed;
}

.tool-params-content {
  margin-top: 8px;
  font-size: 12px;
}

.tool-params-label {
  font-weight: 600;
  color: #6b7280;
  margin-bottom: 4px;
}

.tool-params-value {
  margin: 0;
  padding: 8px 10px;
  background: #f4f4f5;
  border-radius: 6px;
  font-family: 'SF Mono', 'Monaco', 'Menlo', monospace;
  font-size: 11px;
  line-height: 1.5;
  color: #374151;
  overflow-x: auto;
  white-space: pre-wrap;
  word-break: break-word;
}

.tool-result-content {
  padding-top: 10px;
  font-size: 13px;
  line-height: 1.7;
  color: #374151;
  max-height: 300px;
  overflow-y: auto;
}

.tool-error-content {
  padding-top: 10px;
  font-size: 13px;
  color: #ef4444;
  line-height: 1.6;
}

/* 工具状态变化 */
.tool-status-calling {
  border-color: #bfdbfe;
  background: #f0f7ff;
}

.tool-status-error {
  border-color: #fecaca;
  background: #fef2f2;
}

/* 工具展开/折叠动画 */
.tool-expand-enter-active,
.tool-expand-leave-active {
  transition: all 0.2s ease;
  overflow: hidden;
}

.tool-expand-enter-from,
.tool-expand-leave-to {
  opacity: 0;
}

/* ===== 中间步骤结果块（ReAct） ===== */
.intermediate-block {
  margin-bottom: 12px;
  padding: 12px 16px;
  background: #f0fdf4;
  border: 1px solid #86efac;
  border-radius: 8px;
}

.intermediate-label {
  font-size: 12px;
  font-weight: 600;
  color: #166534;
  margin-bottom: 6px;
}

.intermediate-content {
  font-size: 14px;
  line-height: 1.8;
  color: #1f2937;
}

/* ===== 内容块 ===== */
.content-block {
  font-size: 14px;
  line-height: 1.8;
  color: #1f2937;
}

/* 流式打字光标 */
.cursor-blink {
  animation: blink 1s step-end infinite;
  color: #a78bfa;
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

.chat-input-wrapper {
  display: flex;
  flex-direction: row;
  align-items: stretch;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
  overflow: hidden;
}

.chat-input-textarea {
  flex: 1;
  min-width: 0;
}

.chat-input-textarea :deep(.el-textarea__inner) {
  border: none;
  border-radius: 0;
  box-shadow: none;
  max-height: 120px;
  overflow-y: auto;
}

.chat-input-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 12px;
  border-left: 1px solid var(--el-border-color);
  background: var(--el-fill-color-blank);
}

.chat-input-actions .append-icon-btn {
  margin: 0;
  padding: 0 12px;
  border: none;
  border-radius: 4px;
  color: var(--el-text-color-regular);
}

.chat-input-actions .append-icon-btn:hover {
  color: var(--el-color-primary);
}

.chat-input-actions .append-clear-btn:hover {
  color: var(--el-color-danger);
}

.chat-input-actions .el-button--primary {
  border-radius: 4px;
}

.chat-input-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
  flex-wrap: wrap;
}

.chat-input-toolbar .attachment-count {
  font-size: 12px;
  color: #909399;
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

.prompt-params-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.system-prompt-editor {
  position: relative;
}

.prompt-at-menu {
  position: absolute;
  top: 8px;
  right: 8px;
  min-width: 140px;
  background: #fff;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.12);
  z-index: 30;
}

.prompt-at-menu-item {
  padding: 10px 12px;
  font-size: 13px;
  color: #303133;
  cursor: pointer;
}

.prompt-at-menu-item:hover {
  background: #f5f7fa;
}

.prompt-param-card {
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  padding: 12px;
  background: #fafbfc;
}

.prompt-param-footer {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
}

.prompt-param-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.prompt-param-meta {
  font-size: 12px;
  color: #909399;
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}

.tool-policy-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 420px;
  overflow-y: auto;
}

.tool-policy-server {
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  padding: 12px;
  background: #fafbfc;
}

.tool-policy-server-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.tool-policy-server-name {
  font-size: 14px;
  font-weight: 600;
  color: #303133;
}

.tool-policy-tools {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tool-policy-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 10px;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  background: #fff;
}

.tool-policy-item-name {
  font-size: 13px;
  color: #303133;
}

.tool-policy-item-actions {
  display: flex;
  align-items: center;
  gap: 14px;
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

.dialog-card-block {
  margin-top: 6px;
  font-size: 12px;
}

.dialog-card-block .el-switch {
  --el-switch-font-size: 12px;
}

.dialog-card-tip {
  margin-top: 4px;
  font-size: 11px;
  color: #909399;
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

/* 对话原始数据弹框 */
.raw-data-tabs {
  margin-bottom: 12px;
}
.raw-data-scroll {
  border: 1px solid #e4e7ed;
  border-radius: 6px;
  background: #1e1e1e;
}
.raw-data-pre {
  margin: 0;
  padding: 16px;
  font-family: 'SF Mono', 'Monaco', 'Menlo', 'Consolas', monospace;
  font-size: 12px;
  line-height: 1.5;
  color: #d4d4d4;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
