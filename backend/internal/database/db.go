package database

import (
	"log"
	"os"
	"path/filepath"
	"rss-tracker-backend/config"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

func InitDB(cfg *config.Config) {
	// 确保数据库目录存在
	dir := filepath.Dir(cfg.DBPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, os.ModePerm)
	}

	var err error
	DB, err = gorm.Open(sqlite.Open(cfg.DBPath), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 自动迁移表结构
	err = DB.AutoMigrate(&Feed{}, &Article{})
	if err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}
}
