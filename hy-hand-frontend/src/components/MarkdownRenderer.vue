<template>
  <div class="markdown-content" ref="contentRef" v-html="renderedHtml"></div>
</template>

<script setup lang="ts">
import { computed, ref, watch, nextTick, onMounted } from 'vue'
import { marked } from 'marked'
import hljs from 'highlight.js/lib/core'
import bash from 'highlight.js/lib/languages/bash'
import json from 'highlight.js/lib/languages/json'
import javascript from 'highlight.js/lib/languages/javascript'
import python from 'highlight.js/lib/languages/python'
import go from 'highlight.js/lib/languages/go'
import typescript from 'highlight.js/lib/languages/typescript'
import 'highlight.js/styles/github.css'

// 注册常用语言
hljs.registerLanguage('bash', bash)
hljs.registerLanguage('shell', bash)
hljs.registerLanguage('sh', bash)
hljs.registerLanguage('json', json)
hljs.registerLanguage('javascript', javascript)
hljs.registerLanguage('js', javascript)
hljs.registerLanguage('python', python)
hljs.registerLanguage('py', python)
hljs.registerLanguage('go', go)
hljs.registerLanguage('typescript', typescript)
hljs.registerLanguage('ts', typescript)

const props = withDefaults(defineProps<{
  content: string
  copyable?: boolean
}>(), {
  copyable: false
})

const contentRef = ref<HTMLElement>()

// 配置 marked + highlight.js
const renderer = new marked.Renderer()

renderer.code = function ({ text, lang }: { text: string; lang?: string }) {
  let highlighted: string
  if (lang && hljs.getLanguage(lang)) {
    highlighted = hljs.highlight(text, { language: lang }).value
  } else {
    highlighted = hljs.highlightAuto(text).value
  }
  const langLabel = lang ? `<span class="code-lang-label">${lang}</span>` : ''
  return `<div class="code-block-wrapper"><div class="code-block-header">${langLabel}<button class="code-copy-btn" data-code="${encodeURIComponent(text)}">复制</button></div><pre><code class="hljs${lang ? ` language-${lang}` : ''}">${highlighted}</code></pre></div>`
}

marked.use({
  renderer,
  breaks: true,
  gfm: true,
})

const renderedHtml = computed(() => {
  if (!props.content) return ''
  try {
    return marked.parse(props.content) as string
  } catch (error) {
    console.error('Markdown parse error:', error)
    return props.content
  }
})

// 注入复制按钮事件
const bindCopyButtons = () => {
  if (!contentRef.value) return
  const buttons = contentRef.value.querySelectorAll('.code-copy-btn')
  buttons.forEach((btn) => {
    const el = btn as HTMLElement
    // 移除旧的监听器（通过替换节点）
    const newBtn = el.cloneNode(true) as HTMLElement
    el.parentNode?.replaceChild(newBtn, el)
    newBtn.addEventListener('click', async () => {
      const code = decodeURIComponent(newBtn.getAttribute('data-code') || '')
      try {
        await navigator.clipboard.writeText(code)
        newBtn.textContent = '已复制!'
        newBtn.classList.add('copied')
        setTimeout(() => {
          newBtn.textContent = '复制'
          newBtn.classList.remove('copied')
        }, 2000)
      } catch {
        // fallback
        const textarea = document.createElement('textarea')
        textarea.value = code
        document.body.appendChild(textarea)
        textarea.select()
        document.execCommand('copy')
        document.body.removeChild(textarea)
        newBtn.textContent = '已复制!'
        newBtn.classList.add('copied')
        setTimeout(() => {
          newBtn.textContent = '复制'
          newBtn.classList.remove('copied')
        }, 2000)
      }
    })
  })
}

watch(renderedHtml, () => {
  nextTick(bindCopyButtons)
})

onMounted(() => {
  nextTick(bindCopyButtons)
})
</script>

<style scoped>
.markdown-content {
  line-height: 1.8;
  word-break: break-word;
  color: #1f2937;
}

/* 标题 */
.markdown-content :deep(h1) {
  font-size: 2em;
  font-weight: 700;
  margin: 0 0 16px 0;
  padding-bottom: 12px;
  border-bottom: 2px solid #e5e7eb;
  line-height: 1.3;
}

.markdown-content :deep(h2) {
  font-size: 1.5em;
  font-weight: 600;
  margin: 32px 0 12px 0;
  padding-bottom: 8px;
  border-bottom: 1px solid #e5e7eb;
  line-height: 1.4;
}

.markdown-content :deep(h3) {
  font-size: 1.25em;
  font-weight: 600;
  margin: 24px 0 8px 0;
  line-height: 1.4;
}

.markdown-content :deep(h4) {
  font-size: 1.1em;
  font-weight: 600;
  margin: 20px 0 8px 0;
  line-height: 1.4;
}

/* 段落 */
.markdown-content :deep(p) {
  margin: 10px 0;
  line-height: 1.8;
}

/* 列表 */
.markdown-content :deep(ul),
.markdown-content :deep(ol) {
  margin: 10px 0;
  padding-left: 28px;
}

.markdown-content :deep(li) {
  margin: 4px 0;
  line-height: 1.7;
}

/* 行内代码 */
.markdown-content :deep(code) {
  background: #f1f5f9;
  padding: 2px 6px;
  border-radius: 4px;
  font-family: 'JetBrains Mono', 'Fira Code', 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 0.875em;
  color: #e11d48;
}

/* 代码块容器 */
.markdown-content :deep(.code-block-wrapper) {
  margin: 16px 0;
  border-radius: 8px;
  overflow: hidden;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
}

.markdown-content :deep(.code-block-header) {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 6px 12px;
  background: #f1f5f9;
  border-bottom: 1px solid #e2e8f0;
  min-height: 32px;
}

.markdown-content :deep(.code-lang-label) {
  font-size: 12px;
  color: #64748b;
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.markdown-content :deep(.code-copy-btn) {
  font-size: 12px;
  color: #64748b;
  background: transparent;
  border: 1px solid #cbd5e1;
  border-radius: 4px;
  padding: 2px 10px;
  cursor: pointer;
  transition: all 0.2s;
  font-family: inherit;
  line-height: 1.5;
}

.markdown-content :deep(.code-copy-btn:hover) {
  color: #1e40af;
  border-color: #93c5fd;
  background: #eff6ff;
}

.markdown-content :deep(.code-copy-btn.copied) {
  color: #16a34a;
  border-color: #86efac;
  background: #f0fdf4;
}

.markdown-content :deep(pre) {
  background: #f8fafc;
  padding: 16px;
  margin: 0;
  overflow-x: auto;
}

.markdown-content :deep(pre code) {
  background: none;
  padding: 0;
  color: #334155;
  font-size: 0.85em;
  line-height: 1.7;
}

/* 引用 */
.markdown-content :deep(blockquote) {
  border-left: 4px solid #3b82f6;
  padding: 12px 16px;
  margin: 16px 0;
  background: #eff6ff;
  border-radius: 0 6px 6px 0;
  color: #1e40af;
}

.markdown-content :deep(blockquote p) {
  margin: 4px 0;
}

/* 链接 */
.markdown-content :deep(a) {
  color: #2563eb;
  text-decoration: none;
  border-bottom: 1px solid transparent;
  transition: border-color 0.2s;
}

.markdown-content :deep(a:hover) {
  border-bottom-color: #2563eb;
}

/* 表格 */
.markdown-content :deep(table) {
  border-collapse: collapse;
  width: 100%;
  margin: 16px 0;
  font-size: 0.9em;
}

.markdown-content :deep(th),
.markdown-content :deep(td) {
  border: 1px solid #e2e8f0;
  padding: 10px 14px;
  text-align: left;
}

.markdown-content :deep(th) {
  background: #f1f5f9;
  font-weight: 600;
  color: #475569;
}

.markdown-content :deep(tr:nth-child(even)) {
  background: #f8fafc;
}

/* 图片 */
.markdown-content :deep(img) {
  max-width: 100%;
  height: auto;
  border-radius: 8px;
  margin: 12px 0;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.1);
}

/* 分割线 */
.markdown-content :deep(hr) {
  border: none;
  border-top: 1px solid #e5e7eb;
  margin: 28px 0;
}

/* 粗体和斜体 */
.markdown-content :deep(strong) {
  font-weight: 600;
  color: #111827;
}

.markdown-content :deep(em) {
  font-style: italic;
}
</style>
