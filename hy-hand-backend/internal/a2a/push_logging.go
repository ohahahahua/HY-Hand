// push_logging.go 自定义 PushSender，失败时输出 method、url、body 等信息便于排查
package a2a

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/hy-hand/backend/pkg/logger"
)

var _tokenHeader = http.CanonicalHeaderKey("X-A2A-Notification-Token")

// LoggingPushSender 在 HTTP 推送失败时输出 method、url、body 摘要等，便于排查 callback 问题
type LoggingPushSender struct {
	client *http.Client
	log    logger.Logger
}

// NewLoggingPushSender 创建带详细日志的 PushSender
func NewLoggingPushSender(log logger.Logger) *LoggingPushSender {
	return &LoggingPushSender{
		client: &http.Client{Timeout: 30 * time.Second},
		log:    log,
	}
}

// SendPush 实现 a2asrv.PushSender 接口，失败时打印 method、url、body 摘要
func (s *LoggingPushSender) SendPush(ctx context.Context, config *a2a.PushConfig, task *a2a.Task) error {
	jsonData, err := json.Marshal(task)
	if err != nil {
		s.logErr(config.URL, nil, 0, fmt.Errorf("failed to serialize task: %w", err))
		return nil // 与 SDK 一致：不中断执行
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.URL, bytes.NewBuffer(jsonData))
	if err != nil {
		s.logErr(config.URL, nil, len(jsonData), fmt.Errorf("failed to create request: %w", err))
		return nil
	}

	req.Header.Set("Content-Type", "application/json")
	if config.Token != "" {
		req.Header.Set(_tokenHeader, config.Token)
	}
	if config.Auth != nil && config.Auth.Credentials != "" {
		for _, scheme := range config.Auth.Schemes {
			switch strings.ToLower(scheme) {
			case "bearer":
				req.Header.Set("Authorization", "Bearer "+config.Auth.Credentials)
			case "basic":
				req.Header.Set("Authorization", "Basic "+config.Auth.Credentials)
			}
		}
	}

	resp, err := s.client.Do(req)
	if err != nil {
		s.logErr(config.URL, nil, len(jsonData), fmt.Errorf("failed to send push: %w", err))
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		s.logErrWithBody(config.URL, resp.Status, len(jsonData), jsonData, respBody, fmt.Errorf("push endpoint returned %s", resp.Status))
		return nil
	}
	return nil
}

// logErr 统一输出失败时的 method、url、body_size 等
func (s *LoggingPushSender) logErr(url string, status *string, bodyLen int, err error) {
	if status != nil {
		s.log.Error("push sending failed method=POST url=%s body_size=%d status=%s err=%v", url, bodyLen, *status, err)
	} else {
		s.log.Error("push sending failed method=POST url=%s body_size=%d err=%v", url, bodyLen, err)
	}
}

// logErrWithBody 非 2xx 时输出 method、url、请求体摘要、响应体摘要
func (s *LoggingPushSender) logErrWithBody(url, status string, bodyLen int, reqBody, respBody []byte, err error) {
	s.log.Error("push sending failed method=POST url=%s body_size=%d status=%s err=%v", url, bodyLen, status, err)
	reqSnip := string(reqBody)
	if len(reqSnip) > 300 {
		reqSnip = reqSnip[:300] + "..."
	}
	respSnip := string(respBody)
	if len(respSnip) > 300 {
		respSnip = respSnip[:300] + "..."
	}
	s.log.Error("push request_body(truncated)=%s response_body(truncated)=%s", reqSnip, respSnip)
}
