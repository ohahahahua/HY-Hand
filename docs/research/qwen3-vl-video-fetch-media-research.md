# Qwen3-VL-Plus 通过 fetch_media 查看视频：调研报告

## 调研日期

2026-03-03

## 背景

用户使用 qwen3-vl-plus，通过 fetch_media 拉取图片/视频 URL 后，模型「直接停」（无输出或异常终止）。本项目使用 DashScope OpenAI 兼容模式（`compatible-mode/v1`），Go 无官方 SDK，采用 HTTP 调用 OpenAI 规范接口。

---

## 1. 官方 API 格式要求

### 1.1 视频 vs 图片

| 类型 | type | 字段 | 官方要求 |
|------|------|------|----------|
| 图片 | `image_url` | `image_url.url` | ✅ 当前已按此实现 |
| 视频 | `video_url` | `video_url.url` | ✅ 已修复（此前错误使用 image_url） |

### 1.2 视频必须携带 fps 参数

阿里云 DashScope 视觉理解文档明确要求，`video_url` 的 content 项需与 `type`、`video_url` **同层级**携带 `fps` 参数：

```json
{
  "type": "video_url",
  "video_url": {"url": "https://xxx/1.mp4"},
  "fps": 2
}
```

- **fps**：抽帧频率，表示每隔 `1/fps` 秒抽取一帧
- 推荐值：`2`（即每 0.5 秒一帧）
- 静态/长视频：建议较低 fps 以提高处理效率
- 文档：[如何使用Qwen3.5模型实现视觉理解](https://help.aliyun.com/zh/model-studio/user-guide/vision/)

### 1.3 当前实现缺失

`buildOpenAIContent` 中 video_url 的构造为：

```go
map[string]interface{}{
    "type":      "video_url",
    "video_url": map[string]string{"url": p.VideoURL},
}
```

**缺少 `fps` 参数**，可能导致服务端抽帧策略异常或直接拒绝/停摆。

---

## 2. 视频限制（qwen3-vl-plus 系列）

| 维度 | 限制 |
|------|------|
| Base64 传入 | 编码后字符串 **< 10MB** |
| 公网 URL 传入 | 不超过 2GB |
| 视频时长 | 2 秒至 1 小时 |
| 格式 | MP4、AVI、MKV、MOV、FLV、WMV 等 |

本项目 `executeFetchMediaTool` 限制单文件 10MB，与 Base64 限制一致，边界情况下可能略超。

---

## 3. 已知「直接停」相关因素

1. **缺少 fps**：官方示例均带 `fps`，未传可能影响处理逻辑
2. **Base64 超限**：>10MB 时服务端可能静默失败
3. **视频过短**：<2 秒可能不符合要求
4. **URL 传入限制**：公网 URL 需包含 `Content-Length` 和 `Content-Type`，否则下载失败

---

## 4. 官方 SDK 情况

| 语言 | 官方 SDK | 说明 |
|------|----------|------|
| Python | ✅ dashscope | `pip install dashscope`，>=1.24.6 支持视觉 |
| Java | ✅ dashscope-sdk-java | Maven/Gradle，>=2.21.10 |
| Go | ❌ 无 | 官方建议用 OpenAI SDK + compatible-mode |

---

## 5. 已实现修改（2026-03-03）

1. ✅ **补充 fps 参数**：`ContentPart` 新增 `FPS` 字段；`executeFetchMediaTool` 视频 part 设置 `FPS: 2`
2. ✅ **Base64 限制**：原始文件限制 7MB（base64 后 <10MB）
3. ✅ **DashScope OSS 上传**：body >7MB 且配置 API Key 时，上传至 DashScope 临时 OSS（支持至 ~100MB，与 Dify 一致）
4. ✅ **URL 直传（兜底）**：无 API Key 且未使用代理时，传原始 URL（需公网可访问）

---

## 6. 参考

- [如何使用Qwen3.5模型实现视觉理解（图像与视频理解）](https://help.aliyun.com/zh/model-studio/user-guide/vision/)
- [DashScope API 参考](https://help.aliyun.com/zh/model-studio/qwen-api-via-dashscope)
- 本地缓存的 vision 文档：`aa7f96ef-27ec-450f-bfae-3213112ea9b5.txt`（行 1275–2400、3270–3335）
