<template>
  <router-view />
</template>

<script setup lang="ts">
// 应用根组件
</script>

<style>
#app {
  height: 100vh;
  width: 100vw;
  overflow: hidden;
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial,
    'Noto Sans', sans-serif, 'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol',
    'Noto Color Emoji';
  -webkit-text-size-adjust: 100%;
  -webkit-tap-highlight-color: transparent;
}

/* ========== 全局响应式样式 ========== */

/* 移动端对话框全宽 */
@media screen and (max-width: 768px) {
  /* 所有 el-dialog 在移动端接近全宽 */
  .el-dialog {
    --el-dialog-width: 92vw !important;
    width: 92vw !important;
    margin: 8vh auto !important;
  }

  /* el-message-box 移动端适配 */
  .el-message-box {
    width: 90vw !important;
    max-width: 90vw !important;
  }

  /* 表格在移动端可横向滚动 */
  .el-table {
    width: 100%;
  }

  .el-table__body-wrapper {
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
  }

  /* 按钮最小触摸尺寸 */
  .el-button--small {
    min-height: 32px;
    padding: 5px 11px;
  }

  /* 移动端 descriptions 单列显示 */
  .el-descriptions--border .el-descriptions__body {
    display: block;
  }
}

/* 平板断点 */
@media screen and (max-width: 1024px) and (min-width: 769px) {
  .el-dialog {
    --el-dialog-width: 80vw !important;
    width: 80vw !important;
  }
}
</style>
