// Package config 负责从环境变量加载应用配置，并在启动时校验关键字段。
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 是应用的运行时配置，全部字段都有安全的本地开发默认值。
type Config struct {
	Address          string
	DatabasePath     string
	ScheduleInterval time.Duration
	ExecuteInterval  time.Duration
	PurgeMaxAttempts int
	BatchSize        int
	LogLevel         string
}

// Load 从环境变量加载配置。若环境变量缺失则使用默认值，
// 非法值会在 Validate 阶段返回错误。
func Load() Config {
	return Config{
		Address:          getString("RETENTIO_ADDRESS", "127.0.0.1:8080"),
		DatabasePath:     getString("RETENTIO_DATABASE", "./data/retentio.db"),
		ScheduleInterval: getDuration("RETENTIO_SCHEDULE_INTERVAL", 5*time.Second),
		ExecuteInterval:  getDuration("RETENTIO_EXECUTE_INTERVAL", 5*time.Second),
		PurgeMaxAttempts: getInt("RETENTIO_PURGE_MAX_ATTEMPTS", 3),
		BatchSize:        getInt("RETENTIO_BATCH_SIZE", 100),
		LogLevel:         getString("RETENTIO_LOG_LEVEL", "info"),
	}
}

// Validate 校验配置的合法性与安全性。
func (c Config) Validate() error {
	if c.Address == "" {
		return fmt.Errorf("监听地址不能为空")
	}
	if c.DatabasePath == "" {
		return fmt.Errorf("数据库路径不能为空")
	}
	if c.ScheduleInterval <= 0 {
		return fmt.Errorf("调度间隔必须为正数")
	}
	if c.ExecuteInterval <= 0 {
		return fmt.Errorf("执行间隔必须为正数")
	}
	if c.PurgeMaxAttempts < 1 {
		return fmt.Errorf("清除任务最大尝试次数必须至少为 1")
	}
	if c.BatchSize < 1 {
		return fmt.Errorf("批处理大小必须至少为 1")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("非法日志级别: %q", c.LogLevel)
	}
	return nil
}

// getString 读取环境变量，缺失时返回默认值。
func getString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

// getInt 读取整数环境变量，缺失或非法时返回默认值。
func getInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// getDuration 读取时长环境变量，缺失或非法时返回默认值。
func getDuration(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}
