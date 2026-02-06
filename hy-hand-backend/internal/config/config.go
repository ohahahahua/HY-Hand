package config

import (
	"os"

	"github.com/joho/godotenv"
)

// Config 全局配置
type Config struct {
	Database DatabaseConfig
	Server   ServerConfig
	Dify     DifyConfig
	Log      LogConfig
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

// ServerConfig 服务器配置
type ServerConfig struct {
	APIPort      string
	AgentPort    string
	RegistryPort string
}

// DifyConfig Dify 配置
type DifyConfig struct {
	APIURL          string
	ConsoleAPIKey   string
}

// LogConfig 日志配置
type LogConfig struct {
	Level string
}

// Load 加载配置
func Load() (*Config, error) {
	// 加载 .env 文件
	_ = godotenv.Load()

	return &Config{
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			DBName:   getEnv("DB_NAME", "hy_hand"),
		},
		Server: ServerConfig{
			APIPort:      getEnv("API_PORT", "8080"),
			AgentPort:    getEnv("AGENT_PORT", "8081"),
			RegistryPort: getEnv("REGISTRY_PORT", "8082"),
		},
		Dify: DifyConfig{
			APIURL:        getEnv("DIFY_API_URL", "http://localhost:5001"),
			ConsoleAPIKey: getEnv("DIFY_CONSOLE_API_KEY", ""),
		},
		Log: LogConfig{
			Level: getEnv("LOG_LEVEL", "info"),
		},
	}, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
