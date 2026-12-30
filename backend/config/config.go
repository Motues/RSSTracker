package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// 默认管理员账号：没有通过环境变量或界面修改时使用。
const (
	DefaultUsername = "admin"
	DefaultPassword = "password"
)

type Config struct {
	AppUsername string
	AppPassword string
	DBPath      string
	JWTSecret   string
	StaticPath  string
	// ListenAddr 服务监听地址：LISTEN_ADDR 优先，否则取 PORT（默认 14080）。
	ListenAddr string

	// AllowPrivateNetworks 是否允许抓取/探测私有网络与回环地址。
	// 默认允许（便于局域网部署），设为 false 时拒绝私有地址与重定向到私有地址（SSRF 防护）。
	AllowPrivateNetworks bool

	// ArticleRetentionDays 历史文章保留天数，0 表示不自动清理。
	// 仅作为默认值：界面里改过的值存在 settings 表中并优先生效。
	ArticleRetentionDays int
	// CleanupIntervalMinutes 清理任务执行间隔（分钟）
	CleanupIntervalMinutes int
	// FetchInterval 定时抓取间隔，例如 8h / 30m（同上，可被设置覆盖）
	FetchInterval string
	// FetchConcurrency 并发抓取的订阅源数量（1-32，可被设置覆盖）
	FetchConcurrency int

	// LoginMaxAttempts 同一 IP 连续登录失败次数上限
	LoginMaxAttempts int
	// LoginLockMinutes 触发上限后的锁定时长（分钟）
	LoginLockMinutes int

	// 日志配置：默认只输出 stdout，LOG_FILE 非空时同时写文件并轮转。
	LogFile       string
	LogLevel      string
	LogMaxSizeMB  int
	LogMaxBackups int
	LogMaxAgeDays int
}

func LoadConfig() *Config {
	// 加载 .env 文件
	err := godotenv.Load("./.env")
	if err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	return &Config{
		// 优先从环境变量读取，如果不存在则使用代码中的默认值
		AppUsername: getEnv("RSS_USER", DefaultUsername),
		AppPassword: getEnv("RSS_PASS", DefaultPassword),
		DBPath:      getEnv("DB_PATH", "./data/rss.db"),
		JWTSecret:   getEnv("JWT_SECRET", "default-secret-key"),
		StaticPath:  getEnv("STATIC_PATH", "./dist"),
		ListenAddr:  listenAddr(),

		AllowPrivateNetworks: getEnvBool("ALLOW_PRIVATE_NETWORKS", true),

		ArticleRetentionDays:   getEnvInt("ARTICLE_RETENTION_DAYS", 30),
		CleanupIntervalMinutes: getEnvInt("CLEANUP_INTERVAL_MINUTES", 720), // 默认 12 小时
		FetchInterval:          getEnv("FETCH_INTERVAL", "8h"),
		FetchConcurrency:       getEnvInt("FETCH_CONCURRENCY", 4),

		LoginMaxAttempts: getEnvInt("LOGIN_MAX_ATTEMPTS", 5),
		LoginLockMinutes: getEnvInt("LOGIN_LOCK_MINUTES", 15),

		LogFile:       getEnv("LOG_FILE", ""),
		LogLevel:      getEnv("LOG_LEVEL", "info"),
		LogMaxSizeMB:  getEnvInt("LOG_MAX_SIZE_MB", 10),
		LogMaxBackups: getEnvInt("LOG_MAX_BACKUPS", 5),
		LogMaxAgeDays: getEnvInt("LOG_MAX_AGE_DAYS", 30),
	}
}

// listenAddr 解析监听地址：LISTEN_ADDR 支持 ":14080" / "127.0.0.1:14080"，
// 否则用 PORT（默认 14080）拼成 ":14080"。
func listenAddr() string {
	if addr := strings.TrimSpace(os.Getenv("LISTEN_ADDR")); addr != "" {
		if !strings.Contains(addr, ":") {
			return ":" + addr
		}
		return addr
	}
	return ":" + getEnv("PORT", "14080")
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	value, exists := os.LookupEnv(key)
	if !exists || value == "" {
		return defaultValue
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		log.Printf("Warning: 环境变量 %s=%q 不是合法整数，使用默认值 %d", key, value, defaultValue)
		return defaultValue
	}
	return parsed
}

func getEnvBool(key string, defaultValue bool) bool {
	value, exists := os.LookupEnv(key)
	if !exists || strings.TrimSpace(value) == "" {
		return defaultValue
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		log.Printf("Warning: 环境变量 %s=%q 不是合法布尔值，使用默认值 %v", key, value, defaultValue)
		return defaultValue
	}
	return parsed
}
