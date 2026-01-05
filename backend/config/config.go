package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppUsername string
	AppPassword string
	DBPath      string
	JWTSecret   string
	StaticPath  string
}

func LoadConfig() *Config {
	// 加载 .env 文件
	err := godotenv.Load("./.env")
	if err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	return &Config{
		// 优先从环境变量读取，如果不存在则使用代码中的默认值
		AppUsername: getEnv("RSS_USER", "admin"),
		AppPassword: getEnv("RSS_PASS", "password"),
		DBPath:      getEnv("DB_PATH", "./data/rss.db"),
		JWTSecret:   getEnv("JWT_SECRET", "default-secret-key"),
		StaticPath:  getEnv("STATIC_PATH", "./dist"),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
