package utils

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

func InitLogger() {
	logDir := "log"
	logFile := "access.log"
	path := filepath.Join(logDir, logFile)

	// 1. 确保日志目录存在
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		_ = os.MkdirAll(logDir, 0755)
	}

	// 2. 以追加模式打开文件，不存在则创建
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("Failed to create log file: %v", err)
	}

	// 3. 设置 Gin 的输出：同时输出到控制台和文件
	gin.DefaultWriter = io.MultiWriter(f, os.Stdout)

	// 4. 设置标准库 log 的输出（用于业务代码中的 log.Printf）
	log.SetOutput(gin.DefaultWriter)
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	log.Println("--- Logger Initialized ---")
}
