package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// MockData 从 JSON 加载的模拟数据
type MockData struct {
	StartRequest      json.RawMessage `json:"start_request"`
	StartResponse     json.RawMessage `json:"start_response"`
	PollingInProgress json.RawMessage `json:"polling_in_progress"`
	PollingCompleted  json.RawMessage `json:"polling_completed"`
	PollingFailed     json.RawMessage `json:"polling_failed"`
	StreamEvents      []StreamEvent   `json:"stream_events"`
}

// StreamEvent 流式事件
type StreamEvent struct {
	EventType   string          `json:"event_type"`
	EventID     string          `json:"event_id,omitempty"`
	Interaction json.RawMessage `json:"interaction,omitempty"`
	Delta       json.RawMessage `json:"delta,omitempty"`
}

// InteractionState 交互状态
type InteractionState struct {
	ID        string
	Status    string // "in_progress", "completed", "failed"
	CreatedAt time.Time
	Progress  int // 0-100
}

var (
	mockData     MockData
	interactions = make(map[string]*InteractionState)
	mu           sync.RWMutex
)

func main() {
	// 加载 Mock 数据
	if err := loadMockData(); err != nil {
		log.Fatalf("Failed to load mock data: %v", err)
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// CORS
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, x-goog-api-key")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// Gemini Interactions API Mock
	r.POST("/v1beta/interactions", handleCreateInteraction)
	r.GET("/v1beta/interactions/:id", handleGetInteraction)

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "gemini-mock"})
	})

	port := os.Getenv("MOCK_PORT")
	if port == "" {
		port = "8090"
	}

	log.Printf("🚀 Gemini Mock Server running on port %s", port)
	log.Printf("📝 Mock Interactions API: http://localhost:%s/v1beta/interactions", port)
	
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func loadMockData() error {
	// 尝试多个可能的路径
	paths := []string{
		"/app/mock/deep_research_mock.json",           // Docker 挂载路径
		"internal/llm/mock/deep_research_mock.json",   // 本地开发路径
		"../internal/llm/mock/deep_research_mock.json",
		"hy-hand-backend/internal/llm/mock/deep_research_mock.json",
	}

	// 允许通过环境变量指定路径
	if envPath := os.Getenv("MOCK_DATA_PATH"); envPath != "" {
		paths = append([]string{envPath}, paths...)
	}

	var data []byte
	var err error
	for _, path := range paths {
		data, err = os.ReadFile(path)
		if err == nil {
			log.Printf("Loaded mock data from: %s", path)
			break
		}
	}

	if data == nil {
		return fmt.Errorf("mock data file not found in any of: %v", paths)
	}

	return json.Unmarshal(data, &mockData)
}

// handleCreateInteraction 创建交互（启动研究）
func handleCreateInteraction(c *gin.Context) {
	// 检查是否需要流式响应
	if c.Query("alt") == "sse" {
		handleStreamInteraction(c)
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// 生成交互 ID
	interactionID := fmt.Sprintf("interaction_mock_%d", time.Now().UnixNano())

	// 创建状态
	mu.Lock()
	interactions[interactionID] = &InteractionState{
		ID:        interactionID,
		Status:    "in_progress",
		CreatedAt: time.Now(),
		Progress:  0,
	}
	mu.Unlock()

	// 启动后台模拟进度
	go simulateProgress(interactionID)

	// 返回启动响应
	c.JSON(200, gin.H{
		"id":         interactionID,
		"status":     "in_progress",
		"created_at": time.Now().Format(time.RFC3339),
	})
}

// handleGetInteraction 获取交互状态
func handleGetInteraction(c *gin.Context) {
	interactionID := c.Param("id")

	mu.RLock()
	state, ok := interactions[interactionID]
	mu.RUnlock()

	if !ok {
		c.JSON(404, gin.H{"error": "interaction not found"})
		return
	}

	// 根据状态返回不同的响应
	switch state.Status {
	case "completed":
		var resp map[string]interface{}
		json.Unmarshal(mockData.PollingCompleted, &resp)
		resp["id"] = interactionID
		c.JSON(200, resp)
	case "failed":
		var resp map[string]interface{}
		json.Unmarshal(mockData.PollingFailed, &resp)
		resp["id"] = interactionID
		c.JSON(200, resp)
	default:
		var resp map[string]interface{}
		json.Unmarshal(mockData.PollingInProgress, &resp)
		resp["id"] = interactionID
		// 更新进度
		if progress, ok := resp["progress"].(map[string]interface{}); ok {
			progress["percentage"] = state.Progress
			progress["steps_completed"] = state.Progress / 12
		}
		c.JSON(200, resp)
	}
}

// handleStreamInteraction 流式响应
func handleStreamInteraction(c *gin.Context) {
	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	interactionID := fmt.Sprintf("interaction_mock_%d", time.Now().UnixNano())

	// 设置 SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	// 发送 interaction.start 事件
	sendSSEEvent(c, "interaction.start", map[string]interface{}{
		"event_type": "interaction.start",
		"event_id":   "evt_001",
		"interaction": map[string]interface{}{
			"id":     interactionID,
			"status": "in_progress",
		},
	})

	// 模拟思考过程
	thoughts := []string{
		"开始分析研究主题。确定需要调研的关键维度：市场规模、主要玩家、技术趋势、政策环境。",
		"正在搜索最新的市场数据。发现相关行业数据和报告。",
		"识别主要竞争者。正在深入调研各家市场份额和产品策略。",
		"发现重要政策信息。正在分析政策对市场的影响。",
		"整理收集到的信息，开始撰写研究报告。",
	}

	for i, thought := range thoughts {
		time.Sleep(time.Duration(1+rand.Intn(2)) * time.Second) // 1-3秒延迟
		sendSSEEvent(c, "content.delta", map[string]interface{}{
			"event_type": "content.delta",
			"event_id":   fmt.Sprintf("evt_%03d", i+2),
			"delta": map[string]interface{}{
				"type": "thought_summary",
				"content": map[string]interface{}{
					"text": thought,
				},
			},
		})
		c.Writer.Flush()
	}

	// 模拟生成报告（逐段发送）
	time.Sleep(2 * time.Second)

	// 获取完整报告
	var completedResp map[string]interface{}
	json.Unmarshal(mockData.PollingCompleted, &completedResp)

	if outputs, ok := completedResp["outputs"].([]interface{}); ok && len(outputs) > 0 {
		if output, ok := outputs[0].(map[string]interface{}); ok {
			if text, ok := output["text"].(string); ok {
				// 分段发送报告
				chunks := splitIntoChunks(text, 200)
				for i, chunk := range chunks {
					sendSSEEvent(c, "content.delta", map[string]interface{}{
						"event_type": "content.delta",
						"event_id":   fmt.Sprintf("evt_text_%03d", i),
						"delta": map[string]interface{}{
							"type": "text",
							"text": chunk,
						},
					})
					c.Writer.Flush()
					time.Sleep(100 * time.Millisecond)
				}
			}
		}
	}

	// 发送完成事件
	sendSSEEvent(c, "interaction.complete", map[string]interface{}{
		"event_type": "interaction.complete",
		"event_id":   "evt_final",
		"interaction": map[string]interface{}{
			"id":     interactionID,
			"status": "completed",
		},
	})
	c.Writer.Flush()
}

// sendSSEEvent 发送 SSE 事件
func sendSSEEvent(c *gin.Context, eventType string, data interface{}) {
	jsonData, _ := json.Marshal(data)
	fmt.Fprintf(c.Writer, "event: %s\n", eventType)
	fmt.Fprintf(c.Writer, "data: %s\n\n", string(jsonData))
}

// simulateProgress 模拟研究进度
func simulateProgress(interactionID string) {
	// 模拟 30-60 秒完成
	duration := 30 + rand.Intn(30)
	steps := 10
	stepDuration := time.Duration(duration/steps) * time.Second

	for i := 1; i <= steps; i++ {
		time.Sleep(stepDuration)

		mu.Lock()
		if state, ok := interactions[interactionID]; ok {
			state.Progress = i * 10
			if i == steps {
				state.Status = "completed"
			}
		}
		mu.Unlock()
	}
}

// splitIntoChunks 将文本分割成多个块
func splitIntoChunks(text string, chunkSize int) []string {
	var chunks []string
	runes := []rune(text)
	for i := 0; i < len(runes); i += chunkSize {
		end := i + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[i:end]))
	}
	return chunks
}
