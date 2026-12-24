package taskruntime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

var capabilityClient = &http.Client{
	Timeout:       3 * time.Second,
	Transport:     &http.Transport{},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func CheckAgent(ctx context.Context, id string) error {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return errors.New("Agent ID 无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://agent-"+id+":8080/health", nil)
	if err != nil {
		return err
	}
	res, err := capabilityClient.Do(req)
	if err != nil {
		return errors.New("无法确认 Agent 异步执行能力")
	}
	defer res.Body.Close()
	var caps struct {
		AsyncTasks bool `json:"async_tasks"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&caps) != nil || !caps.AsyncTasks {
		return errors.New("Agent 尚未启用异步执行")
	}
	return nil
}
