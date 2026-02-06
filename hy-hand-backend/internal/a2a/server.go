package a2a

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/hy-hand/backend/pkg/logger"
)

// OnStopCallback Agent 停止时的回调函数
type OnStopCallback func(agentID string, reason string)

// Server A2A 服务器
type Server struct {
	agentID    string
	port       int
	card       *AgentCard
	handler    MessageHandler
	logger     logger.Logger
	httpServer *http.Server
	registry   *RegistryClient
	mu         sync.RWMutex
	stopCh     chan struct{}  // 停止信号
	heartbeatInterval   time.Duration
	heartbeatFailCount  int           // 心跳失败计数
	maxHeartbeatFails   int           // 最大允许失败次数
	onStop              OnStopCallback // 停止回调
}

// MessageHandler 消息处理器接口
type MessageHandler interface {
	HandleMessage(ctx context.Context, msg *Message) (*Message, error)
}

// ServerConfig 服务器配置
type ServerConfig struct {
	AgentID      string
	Port         int
	Card         *AgentCard
	Handler      MessageHandler
	RegistryURL  string
	Logger       logger.Logger
}

// NewServer 创建 A2A 服务器
func NewServer(config *ServerConfig) *Server {
	registry := NewRegistryClient(config.RegistryURL, config.Logger)
	
	return &Server{
		agentID:           config.AgentID,
		port:              config.Port,
		card:              config.Card,
		handler:           config.Handler,
		logger:            config.Logger,
		registry:          registry,
		stopCh:            make(chan struct{}),
		heartbeatInterval: 15 * time.Second, // 每 15 秒发送一次心跳
		maxHeartbeatFails: 3,                // 连续失败 3 次后自动停止
	}
}

// SetOnStopCallback 设置停止回调
func (s *Server) SetOnStopCallback(callback OnStopCallback) {
	s.onStop = callback
}

// Start 启动服务器
func (s *Server) Start(ctx context.Context) error {
	s.logger.Info("Starting A2A server for agent %s on port %d", s.agentID, s.port)
	
	// 重置停止信号通道
	s.stopCh = make(chan struct{})
	
	// 设置 HTTP 处理器
	mux := http.NewServeMux()
	mux.HandleFunc("/a2a/message", s.handleMessage)
	mux.HandleFunc("/a2a/card", s.handleGetCard)
	mux.HandleFunc("/health", s.handleHealth)
	
	// 创建 HTTP 服务器
	s.httpServer = &http.Server{
		Addr:    fmt.Sprintf(":%d", s.port),
		Handler: mux,
	}
	
	// 在后台启动服务器
	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.logger.Error("A2A server error: %v", err)
		}
	}()
	
	// 等待服务器启动
	time.Sleep(100 * time.Millisecond)
	
	// 注册到 Registry
	if err := s.registry.Register(ctx, s.card); err != nil {
		s.logger.Error("Failed to register agent: %v", err)
		return fmt.Errorf("failed to register agent: %w", err)
	}
	
	// 启动心跳协程
	go s.heartbeatLoop()
	
	s.logger.Info("A2A server started successfully")
	return nil
}

// heartbeatLoop 心跳循环
func (s *Server) heartbeatLoop() {
	ticker := time.NewTicker(s.heartbeatInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := s.registry.Heartbeat(ctx, s.agentID)
			cancel()
			
			if err != nil {
				s.heartbeatFailCount++
				s.logger.Warn("Failed to send heartbeat (%d/%d): %v", 
					s.heartbeatFailCount, s.maxHeartbeatFails, err)
				
				// 连续失败超过阈值，自动停止
				if s.heartbeatFailCount >= s.maxHeartbeatFails {
					s.logger.Error("Heartbeat failed %d times, auto-stopping agent %s", 
						s.heartbeatFailCount, s.agentID)
					
					// 异步停止，避免死锁
					go s.autoStop("heartbeat_failed")
					return
				}
			} else {
				// 成功则重置计数器
				if s.heartbeatFailCount > 0 {
					s.logger.Info("Heartbeat recovered after %d failures", s.heartbeatFailCount)
					s.heartbeatFailCount = 0
				}
			}
		case <-s.stopCh:
			s.logger.Info("Heartbeat loop stopped for agent %s", s.agentID)
			return
		}
	}
}

// autoStop 自动停止（心跳失败等情况触发）
func (s *Server) autoStop(reason string) {
	s.logger.Info("Auto-stopping agent %s, reason: %s", s.agentID, reason)
	
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	// 停止服务器
	if err := s.Stop(ctx); err != nil {
		s.logger.Error("Failed to auto-stop agent: %v", err)
	}
	
	// 调用回调通知主服务
	if s.onStop != nil {
		s.onStop(s.agentID, reason)
	}
	
	// 退出进程，让容器停止
	s.logger.Info("Exiting process, reason: %s", reason)
	os.Exit(1)
}

// Stop 停止服务器
func (s *Server) Stop(ctx context.Context) error {
	s.logger.Info("Stopping A2A server for agent %s", s.agentID)
	
	// 停止心跳循环
	select {
	case <-s.stopCh:
		// 已经关闭
	default:
		close(s.stopCh)
	}
	
	// 从 Registry 注销
	if err := s.registry.Unregister(ctx, s.agentID); err != nil {
		s.logger.Warn("Failed to unregister agent: %v", err)
	}
	
	// 关闭 HTTP 服务器
	if s.httpServer != nil {
		if err := s.httpServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("failed to shutdown server: %w", err)
		}
	}
	
	s.logger.Info("A2A server stopped")
	return nil
}

// handleMessage 处理消息
func (s *Server) handleMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	// 解析消息
	var msg Message
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		s.logger.Error("Failed to decode message: %v", err)
		http.Error(w, "Invalid message format", http.StatusBadRequest)
		return
	}
	
	s.logger.Debug("Received message type %s from %s", msg.Type, msg.From)
	
	// 处理消息
	response, err := s.handler.HandleMessage(r.Context(), &msg)
	if err != nil {
		s.logger.Error("Failed to handle message: %v", err)
		
		// 返回错误响应
		errorMsg := NewMessage(
			MessageTypeError,
			s.agentID,
			msg.From,
			&ErrorInfo{
				Code:    "PROCESSING_ERROR",
				Message: err.Error(),
			},
		)
		s.writeJSONResponse(w, errorMsg, http.StatusInternalServerError)
		return
	}
	
	// 返回响应
	s.writeJSONResponse(w, response, http.StatusOK)
}

// handleGetCard 获取 Agent Card
func (s *Server) handleGetCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	s.mu.RLock()
	card := s.card
	s.mu.RUnlock()
	
	s.writeJSONResponse(w, card, http.StatusOK)
}

// handleHealth 健康检查
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.writeJSONResponse(w, map[string]string{
		"status": "healthy",
		"agent":  s.agentID,
	}, http.StatusOK)
}

// writeJSONResponse 写 JSON 响应
func (s *Server) writeJSONResponse(w http.ResponseWriter, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		s.logger.Error("Failed to encode response: %v", err)
	}
}

// SendMessage 发送消息到其他 Agent
func (s *Server) SendMessage(ctx context.Context, targetAgent string, msg *Message) (*Message, error) {
	// 从 Registry 获取目标 Agent 的信息
	targetCard, err := s.registry.GetAgent(ctx, targetAgent)
	if err != nil {
		return nil, fmt.Errorf("failed to get target agent: %w", err)
	}
	
	// 发送 HTTP 请求
	msgJSON, err := msg.ToJSON()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}
	
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		targetCard.Endpoint+"/a2a/message",
		bytes.NewBuffer(msgJSON),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()
	
	// 解析响应
	var response Message
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	
	return &response, nil
}

// UpdateCard 更新 Agent Card
func (s *Server) UpdateCard(card *AgentCard) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.card = card
	
	// 更新 Registry
	if err := s.registry.UpdateAgent(context.Background(), card); err != nil {
		return fmt.Errorf("failed to update registry: %w", err)
	}
	
	return nil
}
