# DashScope OSS 上传后视觉 API 访问失败调研

## 问题现象

- **现象**：OSS 上传成功，返回 URL 传给 compatible-mode chat，模型报错 `Failed to download multimodal content`
- **错误**：`<400> InternalError.Algo.InvalidParameter: Failed to download multimodal content`（code: `invalid_parameter_error`）

## 根因（已确认）

官方文档 [如何上传本地文件至临时存储空间并获取文件 URL](https://help.aliyun.com/zh/model-studio/get-temporary-file-url) 明确规定：

1. **URL 格式**：getPolicy 上传后应返回 `oss://key`（如 `oss://dashscope-instant/xxx/2024-07-18/xxx/media.mp4`），**不是** `https://host/key`

2. **调用时必须加 Header**：使用 oss:// 临时 URL 时，**必须在** 请求 Header 中添加 `X-DashScope-OssResourceResolve: enable`。  
   文档原文：*「若缺失此 Header，系统将无法解析 oss:// 链接，请求将失败」*

3. **对象为私有**：`data.x_oss_object_acl` 为 `private`，对象不可通过公开 HTTP GET 访问。DashScope 通过 oss:// 协议 + 上述 Header 在服务端内部解析访问。

**我们此前的问题**：
- 返回了 `https://dashscope-file-mgr.oss-.../key`（HTTP URL）
- 未加 `X-DashScope-OssResourceResolve: enable` Header
- 视觉后端尝试 HTTP GET 私有 OSS 对象 → 403 → `Failed to download multimodal content`

## 解决方案（已实现）

1. **`dashscope_upload.go`**：上传成功后返回 `oss://` + key，不再返回 https URL；`x-oss-object-acl` 严格使用 policy 返回值（或 `private`）

2. **`openai.go`**：当 baseURL 包含 `dashscope` 且消息中有 `oss://` 形式的多模态 URL 时，在 ChatWithTools / ChatWithToolsStream 的请求 Header 中添加 `X-DashScope-OssResourceResolve: enable`

## 参考

- [如何上传本地文件至临时存储空间并获取文件 URL](https://help.aliyun.com/zh/model-studio/get-temporary-file-url)
- [视觉理解 - 文件传入方式](https://help.aliyun.com/zh/model-studio/vision)：公网 URL 需带 Content-Length、Content-Type；临时 URL 需 oss:// + 上述 Header
