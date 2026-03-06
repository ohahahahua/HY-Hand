package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/hy-hand/backend/internal/llm"
	"github.com/hy-hand/backend/pkg/logger"
)

// dashScopeUploadPolicy getPolicy 返回的凭证
type dashScopeUploadPolicy struct {
	Policy              string `json:"policy"`
	Signature           string `json:"signature"`
	UploadDir           string `json:"upload_dir"`
	UploadHost          string `json:"upload_host"`
	OSSAccessKeyID      string `json:"oss_access_key_id"`
	XOSSObjectACL      string `json:"x_oss_object_acl"`
	XOSSForbidOverwrite string `json:"x_oss_forbid_overwrite"`
	MaxFileSizeMB       int    `json:"max_file_size_mb"`
}

// dashScopePolicyResponse getPolicy API 响应
type dashScopePolicyResponse struct {
	RequestID string                `json:"request_id"`
	Data      dashScopeUploadPolicy `json:"data"`
	Code      string                `json:"code"`
	Message   string                `json:"message"`
}

// UploadToDashScopeOSS 将媒体文件上传至 DashScope 临时 OSS，返回可被视觉模型拉取的 URL
// 统一媒体处理流程：无论大小均上传 OSS；单文件上限约 100MB
func UploadToDashScopeOSS(ctx context.Context, apiKey, model string, body []byte, mimeType string, lg logger.Logger) (fileURL string, err error) {
	if lg != nil {
		lg.Info("[dashscope_upload] 开始 model=%s bodyLen=%d mime=%s", model, len(body), mimeType)
	}
	if apiKey == "" || model == "" {
		return "", fmt.Errorf("api_key and model required for DashScope upload")
	}
	if len(body) == 0 {
		return "", fmt.Errorf("empty body")
	}
	ext := ".bin"
	if strings.HasPrefix(mimeType, "image/") {
		ext = ".jpg"
		if strings.Contains(mimeType, "png") {
			ext = ".png"
		} else if strings.Contains(mimeType, "gif") {
			ext = ".gif"
		} else if strings.Contains(mimeType, "webp") {
			ext = ".webp"
		}
	} else if strings.HasPrefix(mimeType, "video/") {
		ext = ".mp4"
		if strings.Contains(mimeType, "webm") {
			ext = ".webm"
		}
	}
	filename := fmt.Sprintf("media%d%s", time.Now().UnixNano(), ext)

	// 1. 获取上传凭证
	policyURL := fmt.Sprintf("https://dashscope.aliyuncs.com/api/v1/uploads?action=getPolicy&model=%s", url.QueryEscape(model))
	if lg != nil {
		lg.Info("[dashscope_upload] getPolicy URL=%s", policyURL)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", policyURL, nil)
	if err != nil {
		return "", fmt.Errorf("create policy request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	client, err := llm.NewHTTPClient("", 30*time.Second)
	if err != nil {
		return "", fmt.Errorf("create http client: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("get policy: %w", err)
	}
	defer resp.Body.Close()
	policyBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read policy response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := fmt.Sprintf("[dashscope_upload] getPolicy 失败 status=%d body=%s", resp.StatusCode, string(policyBody))
		if lg != nil {
			lg.Warn(msg)
		} else {
			log.Print(msg)
		}
		return "", fmt.Errorf("get policy failed status=%d body=%s", resp.StatusCode, string(policyBody))
	}
	var policyResp dashScopePolicyResponse
	if err := json.Unmarshal(policyBody, &policyResp); err != nil {
		return "", fmt.Errorf("parse policy: %w", err)
	}
	// 检查 API 层错误（HTTP 200 时可能仍返回 code 表示失败）
	if policyResp.Code != "" && policyResp.Code != "200" && policyResp.Code != "0" {
		return "", fmt.Errorf("getPolicy API error code=%s message=%s", policyResp.Code, policyResp.Message)
	}
	if policyResp.Data.UploadHost == "" || policyResp.Data.UploadDir == "" {
		if lg != nil {
			lg.Warn("[dashscope_upload] policy 响应异常 upload_host=%q upload_dir=%q raw=%s", policyResp.Data.UploadHost, policyResp.Data.UploadDir, string(policyBody))
		} else {
			log.Printf("[dashscope_upload] policy 响应异常 upload_host=%q upload_dir=%q raw=%s", policyResp.Data.UploadHost, policyResp.Data.UploadDir, string(policyBody))
		}
		return "", fmt.Errorf("invalid policy response: upload_host or upload_dir empty")
	}
	if lg != nil {
		lg.Info("[dashscope_upload] getPolicy 成功 upload_host=%s upload_dir=%s maxFileSizeMB=%d x_oss_object_acl=%q", policyResp.Data.UploadHost, policyResp.Data.UploadDir, policyResp.Data.MaxFileSizeMB, policyResp.Data.XOSSObjectACL)
	}
	if policyResp.Data.MaxFileSizeMB > 0 && len(body) > policyResp.Data.MaxFileSizeMB*1024*1024 {
		return "", fmt.Errorf("file too large: %d bytes, max %dMB", len(body), policyResp.Data.MaxFileSizeMB)
	}

	// 2. 上传到 OSS
	key := strings.TrimSuffix(policyResp.Data.UploadDir, "/") + "/" + filename
	uploadURL := strings.TrimSuffix(policyResp.Data.UploadHost, "/")
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("OSSAccessKeyId", policyResp.Data.OSSAccessKeyID)
	_ = w.WriteField("Signature", policyResp.Data.Signature)
	_ = w.WriteField("policy", policyResp.Data.Policy)
	_ = w.WriteField("key", key)
	// x-oss-object-acl: 严格使用 policy 返回值；对象为私有，调用时需用 oss:// 且加 X-DashScope-OssResourceResolve: enable
	if policyResp.Data.XOSSObjectACL != "" {
		_ = w.WriteField("x-oss-object-acl", policyResp.Data.XOSSObjectACL)
	} else {
		_ = w.WriteField("x-oss-object-acl", "private")
	}
	if policyResp.Data.XOSSForbidOverwrite != "" {
		_ = w.WriteField("x-oss-forbid-overwrite", policyResp.Data.XOSSForbidOverwrite)
	}
	_ = w.WriteField("success_action_status", "200")
	part, err := w.CreateFormFile("file", path.Base(filename))
	if err != nil {
		return "", fmt.Errorf("create form file: %w", err)
	}
	if _, err := part.Write(body); err != nil {
		return "", fmt.Errorf("write file part: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("close multipart: %w", err)
	}
	uploadReq, err := http.NewRequestWithContext(ctx, "POST", uploadURL, &buf)
	if err != nil {
		return "", fmt.Errorf("create upload request: %w", err)
	}
	uploadReq.Header.Set("Content-Type", w.FormDataContentType())
	aclVal := policyResp.Data.XOSSObjectACL
	if aclVal == "" {
		aclVal = "private"
	}
	forbidVal := policyResp.Data.XOSSForbidOverwrite
	if forbidVal == "" {
		forbidVal = "(空)"
	}
	if lg != nil {
		lg.Info("[dashscope_upload] OSS 上传 POST %s key=%s bodySize=%d x-oss-object-acl=%q x-oss-forbid-overwrite=%s success_action_status=200", uploadURL, key, buf.Len(), aclVal, forbidVal)
	}
	uploadResp, err := client.Do(uploadReq)
	if err != nil {
		if lg != nil {
			lg.Warn("[dashscope_upload] OSS 请求失败: %v", err)
		} else {
			log.Printf("[dashscope_upload] OSS 请求失败: %v", err)
		}
		return "", fmt.Errorf("upload to OSS: %w", err)
	}
	defer uploadResp.Body.Close()
	uploadBody, _ := io.ReadAll(uploadResp.Body)
	if uploadResp.StatusCode != http.StatusOK {
		if lg != nil {
			lg.Warn("[dashscope_upload] OSS 上传失败 status=%d body=%s", uploadResp.StatusCode, string(uploadBody))
		} else {
			log.Printf("[dashscope_upload] OSS 上传失败 status=%d body=%s", uploadResp.StatusCode, string(uploadBody))
		}
		return "", fmt.Errorf("OSS upload failed status=%d body=%s", uploadResp.StatusCode, string(uploadBody))
	}
	// 官方要求：返回 oss://key，调用时需在 Header 加 X-DashScope-OssResourceResolve: enable
	fileURL = "oss://" + key
	if lg != nil {
		lg.Info("[dashscope_upload] 上传成功 fileURL=%s", fileURL)
	}
	return fileURL, nil
}
