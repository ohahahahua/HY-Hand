package database

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/config"
	"github.com/hy-hand/backend/internal/database/models"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// DB 全局数据库实例
var DB *gorm.DB

// ensureDatabaseExists 确保数据库存在，如果不存在则创建
func ensureDatabaseExists(cfg *config.DatabaseConfig) error {
	// 先连接到默认的 postgres 数据库
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=postgres sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password,
	)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("failed to connect to postgres: %w", err)
	}
	defer db.Close()

	// 检查目标数据库是否存在
	var exists bool
	query := fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = '%s')", cfg.DBName)
	err = db.QueryRow(query).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check database existence: %w", err)
	}

	// 如果数据库不存在，则创建
	if !exists {
		log.Printf("Database '%s' does not exist, creating...", cfg.DBName)
		_, err = db.Exec(fmt.Sprintf("CREATE DATABASE %s", cfg.DBName))
		if err != nil {
			return fmt.Errorf("failed to create database: %w", err)
		}
		log.Printf("Database '%s' created successfully", cfg.DBName)
	} else {
		log.Printf("Database '%s' already exists", cfg.DBName)
	}

	return nil
}

// Connect 连接数据库（自动创建数据库如果不存在）
func Connect(cfg *config.DatabaseConfig) error {
	// 先确保数据库存在
	if err := ensureDatabaseExists(cfg); err != nil {
		return err
	}

	// 连接到目标数据库
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.DBName,
	)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("failed to connect database: %w", err)
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	pool.SetMaxOpenConns(24)
	pool.SetMaxIdleConns(8)
	pool.SetConnMaxIdleTime(time.Minute)

	DB = db
	return nil
}

// AutoMigrate 自动迁移数据库表
func AutoMigrate() error {
	// 执行自定义迁移：删除已废弃的列
	if err := runCustomMigrations(); err != nil {
		log.Printf("Warning: custom migration failed: %v", err)
	}

	err := DB.AutoMigrate(
		&models.LLMConfig{},
		&models.MCPServer{},
		&models.Agent{},
		&models.AgentMCPServerBinding{},
		&models.Session{},
		&models.TaskExecution{},
		&models.ExecutionJob{},
		&models.TaskAttempt{},
		&models.TaskContinuation{},
		&models.CallbackWait{},
		&models.CallbackEvent{},
		&models.ApprovalRequest{},
		&models.AgentCall{},
		&models.LLMCall{},
		&models.ToolCall{},
		&models.AgentSchedule{},
		&models.AgentScheduleRun{},
		&models.User{},
		&models.SkillToken{},
		&models.KnowledgeRevision{},
	)
	if err != nil {
		return err
	}

	// 执行依赖最新表结构的迁移（索引/约束）
	if err := runPostMigrations(); err != nil {
		log.Printf("Warning: post migration failed: %v", err)
	}

	// 初始化系统 Agent
	if err := initSystemAgents(); err != nil {
		log.Printf("Warning: failed to initialize system agents: %v", err)
	}

	// 初始化默认管理员用户
	if err := initAdminUser(); err != nil {
		log.Printf("Warning: failed to initialize admin user: %v", err)
	}

	return nil
}

// initSystemAgents 初始化系统 Agent
func initSystemAgents() error {
	// 遍历所有系统 Agent 默认配置
	for agentID, defaults := range models.SystemAgentDefaults {
		var existing models.Agent
		result := DB.Where("id = ?", agentID).First(&existing)

		if result.Error != nil {
			// 不存在，创建新的系统 Agent
			systemType := ""
			switch agentID {
			case models.SystemAgentIDCapabilityExtractor:
				systemType = models.SystemAgentTypeCapabilityExtractor
			case models.SystemAgentIDPromptRenderer:
				systemType = models.SystemAgentTypePromptRenderer
			}

			agent := &models.Agent{
				ID:          agentID,
				Name:        defaults.Name,
				Description: defaults.Description,
				IsSystem:    true,
				SystemType:  systemType,
				Status:      "stopped",
				Config:      defaults.Config,
			}

			if err := DB.Create(agent).Error; err != nil {
				return fmt.Errorf("failed to create system agent %s: %w", agentID, err)
			}
			log.Printf("System agent '%s' created successfully", defaults.Name)
		} else {
			// 已存在，确保 is_system 和 system_type 字段正确
			systemType := ""
			switch agentID {
			case models.SystemAgentIDCapabilityExtractor:
				systemType = models.SystemAgentTypeCapabilityExtractor
			case models.SystemAgentIDPromptRenderer:
				systemType = models.SystemAgentTypePromptRenderer
			}

			updates := map[string]interface{}{
				"is_system":   true,
				"system_type": systemType,
			}

			// 如果 config 中没有 system_prompt，则恢复默认值
			if existing.Config == nil {
				existing.Config = models.JSONB{}
			}
			if _, hasPrompt := existing.Config["system_prompt"]; !hasPrompt {
				updates["config"] = defaults.Config
				updates["name"] = defaults.Name
				updates["description"] = defaults.Description
			}

			if err := DB.Model(&existing).Updates(updates).Error; err != nil {
				log.Printf("Warning: failed to update system agent %s: %v", agentID, err)
			} else {
				log.Printf("System agent '%s' updated", defaults.Name)
			}
		}
	}

	return nil
}

// initAdminUser 初始化默认管理员用户（仅在无 admin 用户时创建）
func initAdminUser() error {
	var count int64
	DB.Model(&models.User{}).Where("role = ?", models.RoleAdmin).Count(&count)
	if count > 0 {
		return nil
	}

	defaultPassword := "admin123"
	hash, err := bcrypt.GenerateFromPassword([]byte(defaultPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash default admin password: %w", err)
	}

	admin := &models.User{
		ID:           uuid.New().String(),
		Username:     "admin",
		Email:        "admin@hy-hand.local",
		PasswordHash: string(hash),
		Role:         models.RoleAdmin,
		Status:       models.UserStatusActive,
	}

	if err := DB.Create(admin).Error; err != nil {
		return fmt.Errorf("failed to create default admin user: %w", err)
	}

	log.Printf("=== Default admin user created ===")
	log.Printf("  Username: admin")
	log.Printf("  Password: %s", defaultPassword)
	log.Printf("  !! Please change the default password immediately !!")
	log.Printf("==================================")

	return nil
}

// runCustomMigrations 执行自定义迁移
func runCustomMigrations() error {
	// 删除 agents 表中已废弃的 type 列
	if DB.Migrator().HasColumn(&models.Agent{}, "type") {
		log.Println("Dropping deprecated 'type' column from agents table...")
		if err := DB.Migrator().DropColumn(&models.Agent{}, "type"); err != nil {
			return fmt.Errorf("failed to drop type column: %w", err)
		}
		log.Println("Column 'type' dropped successfully")
	}

	// 将 mcp_servers 中空字符串 mcp_token 修正为 NULL，以配合 uniqueIndex 允许多条非 Push 记录共存
	if DB.Migrator().HasTable(&models.MCPServer{}) {
		DB.Exec("UPDATE mcp_servers SET mcp_token = NULL WHERE mcp_token = ''")
	}

	// 删除 mcp_servers 表中已废弃的 external_mcp_id 列及其索引
	if DB.Migrator().HasColumn(&models.MCPServer{}, "external_mcp_id") {
		log.Println("Dropping deprecated 'external_mcp_id' column and indexes from mcp_servers table...")
		// 先删除依赖该列的索引
		DB.Exec("DROP INDEX IF EXISTS idx_mcp_source_external_id")
		DB.Exec("DROP INDEX IF EXISTS idx_mcp_external_id")
		if err := DB.Exec("ALTER TABLE mcp_servers DROP COLUMN IF EXISTS external_mcp_id").Error; err != nil {
			return fmt.Errorf("failed to drop external_mcp_id column: %w", err)
		}
		log.Println("Column 'external_mcp_id' dropped successfully")
	}

	return nil
}

// runPostMigrations 执行依赖最新表结构的迁移
func runPostMigrations() error {
	if !DB.Migrator().HasTable(&models.MCPServer{}) {
		return nil
	}

	// external_mcp_id 已废弃，不再需要相关索引

	return nil
}

// Close 关闭数据库连接
func Close() error {
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
