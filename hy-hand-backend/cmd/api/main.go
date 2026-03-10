package main

import (
	"fmt"
	"log"

	"github.com/hy-hand/backend/internal/api"
	"github.com/hy-hand/backend/internal/config"
	"github.com/hy-hand/backend/internal/database"
	_ "github.com/hy-hand/backend/internal/llm/providers" // 注册 LLM 提供商
	"github.com/hy-hand/backend/pkg/logger"
)

func main() {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 设置日志
	logger.SetupLogger(cfg.Log.Level)
	log.Println("Starting HY-Hand API Server...")

	// 连接数据库
	if err := database.Connect(&cfg.Database); err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	log.Println("Database connected")

	// 自动迁移数据库表
	if err := database.AutoMigrate(); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}
	log.Println("Database migrated")

	// 设置路由
	r := api.SetupRoutes(database.DB, cfg)

	// 启动服务器
	addr := fmt.Sprintf(":%s", cfg.Server.APIPort)
	log.Printf("API Server listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
