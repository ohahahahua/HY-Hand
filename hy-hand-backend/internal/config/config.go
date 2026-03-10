package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config 全局配置
type Config struct {
	Database DatabaseConfig
	Server   ServerConfig
	Dify     DifyConfig
	Log      LogConfig
	MCP      MCPConfig
	JWT      JWTConfig
}

// JWTConfig JWT 认证配置
type JWTConfig struct {
	Secret        string
	AccessExpiry  int // Access Token 过期时间（小时）
	RefreshExpiry int // Refresh Token 过期时间（天）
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

// MCPConfig MCP 外部注册配置
type MCPConfig struct {
	RegisterAPIKey   string // 外部 MCP 注册时需要的 API Key
	HeartbeatTimeout int    // 心跳超时阈值（秒），默认 180
	PullScanInterval int    // Pull 模式调度器扫描间隔（秒），默认 30
	PullMaxFailures  int    // Pull 模式连续失败次数阈值，默认 5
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
		MCP: MCPConfig{
			RegisterAPIKey:   getEnv("MCP_REGISTER_API_KEY", ""),
			HeartbeatTimeout: getEnvInt("MCP_HEARTBEAT_TIMEOUT", 180),
			PullScanInterval: getEnvInt("MCP_PULL_SCAN_INTERVAL", 30),
			PullMaxFailures:  getEnvInt("MCP_PULL_MAX_FAILURES", 5),
		},
		JWT: JWTConfig{
			Secret:        getEnv("JWT_SECRET", "hy-hand-default-jwt-secret-change-me"),
			AccessExpiry:  getEnvInt("JWT_ACCESS_EXPIRY_HOURS", 2),
			RefreshExpiry: getEnvInt("JWT_REFRESH_EXPIRY_DAYS", 7),
		},
	}, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}
